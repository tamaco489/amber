package notifier

import (
	"context"
	"log/slog"
	"time"

	"github.com/tamaco489/amber/backend/internal/deploy"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// 戻しの通知
//
// ECS は、失敗したデプロイ (F) を戻すとき、新しいデプロイを作らず、戻し先のデプロイ (T) を進め直す。
// 戻しのイベント (進行中で reason が rolling back) と、そのあとの完了のイベントは T のデプロイ ID しか持たず、F のスレッドには届かない。
// そのため、ECS のサービスデプロイから F と T を結び付け (internal/ecs)、F のスレッドと親に、戻し先と戻り終わったことを書く。
//
//   - F の失敗のイベント: F のサービスデプロイの rollback を読む。もう戻し始めていれば「T に戻している」を書く (まだなら、次の 2 つに任せる)
//   - T の戻しのイベント: T に戻しているサービスデプロイを探し、F に「T に戻している」を書く
//   - T の完了のイベント: T に戻している・戻し終わったサービスデプロイを探し、F に「T に戻している」(まだなら) と「T に戻り終わった」を書く。
//     T の親にも、戻ってきたこと (回数と最後の時刻) を足す
//
// 戻しと完了のイベントは、F の側に書けるときは、T のスレッドには返信しない (戻っただけなのに、T を新しく出したように読めるため)。
// 戻しを引けない、F の親が無いなど、F の側に書けないときは、通知がどこにも出なくならないよう、T のスレッドに返信する。
//
// 失敗のイベントと戻しのイベントは、届く順が入れ替わることがある。どの順で届いても、同じ返信が 1 件ずつ付くよう、
// 手順の印のキーは、イベント ID ではなく F のデプロイ ID で作る (rollback#<F>#<手順>)。
// 戻しを引けなくても (権限が無い、サービスデプロイが見つからないなど)、通知は止めずにログに残す。

// 完了のイベントの時刻と、戻り終わった時刻がこの範囲なら、その完了は、この戻しによるものとみなす
const rollbackCompletionWindow = 2 * time.Minute

// 戻しの手順の名前 (手順の印のキーの末尾)
const (
	stepRollingBackReply  = "rolling-back-reply"  // F のスレッドに「T に戻している」を書く
	stepRollingBackParent = "rolling-back-parent" // F の親に、戻し先を書く
	stepRolledBackReply   = "rolled-back-reply"   // F のスレッドに「T に戻り終わった」を書く
	stepRolledBackParent  = "rolled-back-parent"  // F の親を「Failed (rolled back to T)」にする
	stepArrivedParent     = "arrived-parent"      // T の親に、戻ってきたことを足す
)

// rollbackStepKey は、戻しの手順の印のキー
func rollbackStepKey(rb *deploy.Rollback, step string) string {
	return "rollback#" + rb.From + "#" + step
}

// followRollback は、イベントに関わる戻し (rbs) を、失敗したデプロイと戻し先のデプロイの、スレッドと親に書く
func (n *Notifier) followRollback(ctx context.Context, ev *deploy.Event, rbs []*deploy.Rollback) error {
	for _, rb := range rbs {
		if err := n.noteRollback(ctx, ev, rb); err != nil {
			return err
		}
	}
	return nil
}

// notedOnFailed は、戻し先のデプロイのイベントの中身を、失敗したデプロイの側に書けるか
//   - 完了のイベントで引く戻しには、同じバージョンに前に戻ったものも入るため、今の戻しだけで判断する
//   - 今の戻しが無いか、失敗したデプロイの親が 1 つでも無ければ false
func (n *Notifier) notedOnFailed(ctx context.Context, ev *deploy.Event, rbs []*deploy.Rollback) (bool, error) {
	found := false
	for _, rb := range rbs {
		if !currentRollback(ev, rb) {
			continue
		}
		failed, err := n.Store.GetParent(ctx, rb.From)
		if err != nil {
			return false, err
		}
		if failed == nil {
			return false, nil
		}
		found = true
	}
	return found, nil
}

// currentRollback は、イベントが、この戻しによるものか
//   - 戻し終わった戻しは、戻り終わった時刻がイベントの時刻に近いものだけを、今の戻しとみなす
func currentRollback(ev *deploy.Event, rb *deploy.Rollback) bool {
	if !rb.Done {
		return true
	}
	return ev.Time.Sub(rb.FinishedAt).Abs() <= rollbackCompletionWindow
}

// lookupRollbacks は、イベントに関わる戻しを引く。引けなければログに残し、nil を返す
//   - 失敗のイベントでは、そのデプロイからの戻し、戻しと完了のイベントでは、そのデプロイへの戻しを引く
//   - 戻しのイベントでは、戻し終わった戻し (同じ版に前に戻ったもの) を外す。済んでいなかった前の戻しを、今になって書かないようにするため
func (n *Notifier) lookupRollbacks(ctx context.Context, ev *deploy.Event) []*deploy.Rollback {
	if ev.ServiceARN == "" {
		return nil
	}

	var rbs []*deploy.Rollback
	var err error
	switch ev.Kind {
	case deploy.KindFailed:
		rbs, err = n.rollbackFrom(ctx, ev)
	case deploy.KindRollback:
		rbs, err = n.rollbacksTo(ctx, ev, false)
	case deploy.KindCompleted:
		rbs, err = n.rollbacksTo(ctx, ev, true)
	case deploy.KindStarted, deploy.KindInProgress:
	}
	if err != nil {
		slog.WarnContext(ctx, "failed to look up rollbacks", "id", ev.ID, "deployment_id", ev.DeploymentID, "error", err)
		return nil
	}
	return rbs
}

// rollbackFrom は、失敗したデプロイからの戻しを、並びにして返す
func (n *Notifier) rollbackFrom(ctx context.Context, ev *deploy.Event) ([]*deploy.Rollback, error) {
	rb, err := n.ECS.RollbackFrom(ctx, ev)
	if err != nil || rb == nil {
		return nil, err
	}
	return []*deploy.Rollback{rb}, nil
}

// rollbacksTo は、イベントのデプロイへの戻しを返す。withDone が false なら、戻し終わったものを外す
func (n *Notifier) rollbacksTo(ctx context.Context, ev *deploy.Event, withDone bool) ([]*deploy.Rollback, error) {
	rbs, err := n.ECS.RollbacksTo(ctx, ev)
	if err != nil {
		return nil, err
	}
	if withDone {
		return rbs, nil
	}
	var out []*deploy.Rollback
	for _, rb := range rbs {
		if rb.Done {
			continue
		}
		out = append(out, rb)
	}
	return out, nil
}

// noteRollback は、1 つの戻しを、失敗したデプロイ (F) と戻し先のデプロイ (T) の、スレッドと親に書く
//   - 戻し先のデプロイの完了のイベントで見つけた戻しは、サービスデプロイがまだ ROLLBACK_IN_PROGRESS でも、戻り終わったとみなす
//     (完了のイベントは、戻し先のデプロイが落ち着いたこと、つまり戻り終わったことを表すため)
//   - F の親が無ければ (F の通知を出していない、TTL で消えたなど)、何も書かない
func (n *Notifier) noteRollback(ctx context.Context, ev *deploy.Event, rb *deploy.Rollback) error {
	failed, err := n.Store.GetParent(ctx, rb.From)
	if err != nil {
		return err
	}
	if failed == nil {
		slog.WarnContext(ctx, "skip rollback; the parent of the failed deployment is missing", "id", ev.ID, "from", rb.From, "to", rb.To)
		return nil
	}
	target, err := n.Store.GetParent(ctx, rb.To)
	if err != nil {
		return err
	}
	to := rollbackTarget(rb, target)

	if err := n.noteRollingBack(ctx, failed, rb, to, eventTimeOr(rb.StartedAt, ev)); err != nil {
		return err
	}
	if !rb.Done && ev.Kind != deploy.KindCompleted {
		return nil
	}
	at := eventTimeOr(rb.FinishedAt, ev)
	if err := n.noteRolledBack(ctx, failed, rb, to, at); err != nil {
		return err
	}
	return n.noteArrived(ctx, target, rb, at)
}

// noteRollingBack は、F のスレッドに「T に戻している」を書き、F の親に戻し先を書く
func (n *Notifier) noteRollingBack(ctx context.Context, failed *deploy.Parent, rb *deploy.Rollback, to string, at time.Time) error {
	err := n.step(ctx, rollbackStepKey(rb, stepRollingBackReply), func() error {
		_, err := n.Slack.PostMessage(ctx, slack.RollingBackReply(failed, rb, to, at))
		return err
	})
	if err != nil {
		return err
	}
	return n.step(ctx, rollbackStepKey(rb, stepRollingBackParent), func() error {
		return n.updateParent(ctx, rb.From, func(p *deploy.Parent) bool { return p.ApplyRollbackStarted(to) })
	})
}

// noteRolledBack は、F のスレッドに「T に戻り終わった」を書き、F の親を「Failed (rolled back to T)」にする
func (n *Notifier) noteRolledBack(ctx context.Context, failed *deploy.Parent, rb *deploy.Rollback, to string, at time.Time) error {
	err := n.step(ctx, rollbackStepKey(rb, stepRolledBackReply), func() error {
		_, err := n.Slack.PostMessage(ctx, slack.RolledBackReply(failed, rb, to, at))
		return err
	})
	if err != nil {
		return err
	}
	return n.step(ctx, rollbackStepKey(rb, stepRolledBackParent), func() error {
		return n.updateParent(ctx, rb.From, func(p *deploy.Parent) bool { return p.ApplyRolledBack(to, at) })
	})
}

// noteArrived は、T の親に、F から戻ってきたことを足す。T の親が無ければ何もしない
func (n *Notifier) noteArrived(ctx context.Context, target *deploy.Parent, rb *deploy.Rollback, at time.Time) error {
	if target == nil {
		return nil
	}
	return n.step(ctx, rollbackStepKey(rb, stepArrivedParent), func() error {
		return n.updateParent(ctx, rb.To, func(p *deploy.Parent) bool { return p.ApplyRollbackArrived(rb.From, at) })
	})
}

// rollbackTarget は、通知に出す戻し先の版。戻し先の親にバージョンがあればそれを、無ければデプロイ ID を返す
func rollbackTarget(rb *deploy.Rollback, target *deploy.Parent) string {
	if target == nil || target.Version == "" {
		return rb.To
	}
	return target.Version
}

// eventTimeOr は、t がゼロ値でなければ t を、ゼロ値ならイベントの時刻を返す
func eventTimeOr(t time.Time, ev *deploy.Event) time.Time {
	if t.IsZero() {
		return ev.Time
	}
	return t
}
