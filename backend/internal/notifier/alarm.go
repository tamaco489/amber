package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"

	"github.com/tamaco489/amber/backend/internal/alarm"
	"github.com/tamaco489/amber/backend/internal/dynamodb"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// アラームの通知
//
// ALARM になったら、アラートのチャンネルに親を投稿する (赤)。OK に戻ったら、その親のスレッドに返信し (緑)、親を「解消した」の形に書き換える。
// アラームには起動した人がいないため、親の投稿・書き換えと OK の返信で、対応表にいる全員にメンションする。
//
//   - 親は、アラームの名前ごとに 1 つだけテーブルに残す。新しい ALARM が届くと、新しい親を投稿して置き換える
//     (解消しないまま次の ALARM が届いたとき (ALARM → データ不足 → ALARM など) は、前の親は赤のまま残る)
//   - OK が届いたときに、解消していない親が無ければ (ALARM の通知が落ちた、TTL で消えたなど)、投稿せずにログに残して終える
//   - 手順の印は、デプロイと同じ仕組み (step.go) を使い、キーはイベント ID で作る (<イベント ID>#alarm-parent、<イベント ID>#alarm-reply)

// アラームの手順の名前 (手順の印のキーの末尾)
const (
	stepAlarmParent = "alarm-parent" // ALARM: 親を投稿する / OK: 親を解消した形に書き換える
	stepAlarmReply  = "alarm-reply"  // OK: 親のスレッドに、OK に戻ったことを返信する
)

// handleAlarm は、アラームの状態の変化のイベントを処理する
func (n *Notifier) handleAlarm(ctx context.Context, raw events.CloudWatchEvent) error {
	ev, err := alarm.ParseEvent(raw)
	if errors.Is(err, alarm.ErrUnsupported) {
		slog.WarnContext(ctx, "skip unsupported alarm event", "id", raw.ID, "error", err)
		return nil
	}
	if err != nil {
		return err
	}
	if n.AlertChannel == "" {
		slog.WarnContext(ctx, "skip alarm event; SLACK_ALERT_CHANNEL_ID is not set", "id", ev.ID, "alarm", ev.Name)
		return nil
	}

	log := slog.With("id", ev.ID, "kind", ev.Kind.String(), "alarm", ev.Name)
	log.InfoContext(ctx, "handle alarm event")

	switch ev.Kind {
	case alarm.KindAlarm:
		err = n.openAlarm(ctx, ev)
	case alarm.KindOK:
		err = n.resolveAlarm(ctx, ev)
	}
	if err != nil {
		return err
	}

	log.InfoContext(ctx, "handled alarm event")
	return nil
}

// alarmStepKey は、アラームの手順の印のキー
func alarmStepKey(ev *alarm.Event, step string) string {
	return ev.ID + "#" + step
}

// alarmMessage は、全員へのメンションを付けた、ALARM の親の本文を組み立てる (chat.postMessage と chat.update の両方で使う)
//   - chat.update は本文をまるごと置き換えるため、書き換えるときもメンションを付け直す (付けないと、メンションが消える)
func (n *Notifier) alarmMessage(p *alarm.Parent) slack.Message {
	return slack.WithMentions(slack.AlarmParentMessage(p), n.UserIDs.All())
}

// openAlarm は、ALARM の親を投稿し、テーブルに残す
//   - 印を付けられた呼び出しだけが投稿する (同じイベントの再試行で、親が 2 つできないようにする)
//   - 投稿したあと、テーブルに残す前に止まったときは、印を外さない。印の期限が切れてからの再試行で、親がもう 1 つ付きうる (デプロイの親と同じ)
func (n *Notifier) openAlarm(ctx context.Context, ev *alarm.Event) error {
	key := alarmStepKey(ev, stepAlarmParent)
	res, err := n.Store.Claim(ctx, key, n.now())
	if err != nil {
		return err
	}
	if res == dynamodb.ClaimDone {
		return nil
	}
	if res == dynamodb.ClaimBusy {
		return fmt.Errorf("%s: %w", key, ErrBusy)
	}

	p := alarm.NewParent(ev, n.AlertChannel)
	ts, err := n.Slack.PostMessage(ctx, n.alarmMessage(p))
	if err != nil {
		n.release(ctx, key)
		return fmt.Errorf("%s: %w", key, err)
	}

	p.TS = ts
	if err := n.Store.PutAlarm(ctx, p, n.now()); err != nil {
		return err
	}
	return n.Store.Done(ctx, key, n.now())
}

// resolveAlarm は、ALARM の親のスレッドに OK に戻ったことを返信し、親を「解消した」の形に書き換える
//   - 解消していない親が無ければ、ログに残して終える
//   - 書き換えは、テーブルに残してから chat.update を呼ぶ。chat.update の前に止まっても、再試行で、このイベントが解消した親として書き換えをやり直す (alarm.Parent.OpenFor)
func (n *Notifier) resolveAlarm(ctx context.Context, ev *alarm.Event) error {
	p, err := n.Store.GetAlarm(ctx, ev.Name)
	if err != nil {
		return err
	}
	if p == nil || !p.OpenFor(ev) {
		slog.WarnContext(ctx, "skip ok; no open alarm parent", "id", ev.ID, "alarm", ev.Name)
		return nil
	}

	err = n.step(ctx, alarmStepKey(ev, stepAlarmReply), func() error {
		_, err := n.Slack.PostMessage(ctx, slack.WithMentions(slack.AlarmOKReply(ev, p), n.UserIDs.All()))
		return err
	})
	if err != nil {
		return err
	}

	return n.step(ctx, alarmStepKey(ev, stepAlarmParent), func() error {
		next := *p
		next.Resolve(ev)
		if err := n.Store.PutAlarm(ctx, &next, n.now()); err != nil {
			return err
		}
		return n.Slack.UpdateMessage(ctx, n.alarmMessage(&next))
	})
}
