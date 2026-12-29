package notifier

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// 戻しのテストで使う値
//   - 失敗したデプロイ (F) は testDeployment、戻し先のデプロイ (T) は targetDeployment
const (
	targetDeployment = "ecs-svc/111"
	failedTS         = "1700000000.900001" // F の親の ts
	targetTS         = "1700000000.900002" // T の親の ts
	otherDeployment  = "ecs-svc/2222"      // 同じ T に戻った、別の失敗したデプロイ
	otherTS          = "1700000000.900003" // その親の ts
)

// 戻しの時刻
var (
	rollbackStartedAt  = testTime.Add(10 * time.Second)
	rollbackFinishedAt = testTime.Add(time.Minute)
)

// 戻しのイベント (T のデプロイ ID で届く)
var (
	evTargetRollback  = ecsEventOf("ev-target-rollback", targetDeployment, deploy.ECSInProgress, "ECS deployment circuit breaker: rolling back to deploymentId ecs-svc/111.")
	evTargetCompleted = ecsEventOf("ev-target-completed", targetDeployment, deploy.ECSCompleted, "ECS deployment ecs-svc/111 completed.")
)

// 戻しの様子
var (
	rbInProgress = &deploy.Rollback{From: testDeployment, To: targetDeployment, StartedAt: rollbackStartedAt}
	rbDone       = &deploy.Rollback{From: testDeployment, To: targetDeployment, Done: true, StartedAt: rollbackStartedAt, FinishedAt: rollbackFinishedAt}
)

// rollbackParents は、F (デプロイ中) と T (完了) の親を置いたテーブルを作る
func rollbackParents() *fakeStore {
	st := newFakeStore()
	st.parents[testDeployment] = deploy.Parent{DeploymentID: testDeployment, TS: failedTS, Channel: testChannel, Service: testService, Status: deploy.StatusDeploying, Version: "v9", Rev: 1}
	st.parents[targetDeployment] = deploy.Parent{DeploymentID: targetDeployment, TS: targetTS, Channel: testChannel, Service: testService, Status: deploy.StatusCompleted, Version: "v8", CompletedAt: testTime, Rev: 1}
	return st
}

// TestHandleRollback は、戻しの流れ (F と T のスレッドへの返信の数、F と T の親) を確かめる
//   - 届く順の入れ替わりと、再試行での重複で、結果が変わらないことを確かめる
func TestHandleRollback(t *testing.T) {
	// rollbackCall は、1 回の呼び出しと、そのときの ECS の様子
	type rollbackCall struct {
		ev   events.CloudWatchEvent // 渡すイベント
		from *deploy.Rollback       // F からの戻し (失敗のイベントで引く)
		to   []*deploy.Rollback     // T への戻し (戻しと完了のイベントで引く)
	}

	inProgress := []*deploy.Rollback{rbInProgress}
	done := []*deploy.Rollback{rbDone}

	tests := map[string]struct {
		calls             []rollbackCall
		wantFailedReplies int  // F のスレッドへの返信の数 (失敗の返信を含む)
		wantTargetReplies int  // T のスレッドへの返信の数
		wantRolledBack    bool // F の親が戻り終わったか
	}{
		"失敗 → 戻し → 完了の順に届く": {
			calls: []rollbackCall{
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"戻しが失敗より先に届く": {
			calls: []rollbackCall{
				{ev: evTargetRollback, to: inProgress},
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"失敗を受けた時点で、まだ戻し始めていない": {
			calls: []rollbackCall{
				{ev: evFailed},
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"戻しのイベントを見落としても、完了で戻している・戻り終わったを書く": {
			calls: []rollbackCall{
				{ev: evFailed},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"完了のときにサービスデプロイがまだ ROLLBACK_IN_PROGRESS でも、戻り終わったとみなす": {
			calls: []rollbackCall{
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetCompleted, to: inProgress},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"完了が失敗より先に届く": {
			calls: []rollbackCall{
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetCompleted, to: done},
				{ev: evFailed, from: rbDone},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"同じイベントが 2 回ずつ届いても、返信は重ならない": {
			calls: []rollbackCall{
				{ev: evFailed, from: rbInProgress},
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetCompleted, to: done},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"戻している間は、戻り終わったを書かない": {
			calls: []rollbackCall{
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetRollback, to: inProgress},
			},
			wantFailedReplies: 2,
		},
		"戻しのイベントで引けず、完了で引けたら、戻しの返信だけが T に残る": {
			calls: []rollbackCall{
				{ev: evFailed},
				{ev: evTargetRollback},
				{ev: evTargetCompleted, to: done},
			},
			wantFailedReplies: 3,
			wantTargetReplies: 1,
			wantRolledBack:    true,
		},
		"返信を止めたイベントが、戻しを引けないときに再配送されても、返信は増えない": {
			calls: []rollbackCall{
				{ev: evFailed, from: rbInProgress},
				{ev: evTargetRollback, to: inProgress},
				{ev: evTargetRollback},
				{ev: evTargetCompleted, to: done},
				{ev: evTargetCompleted},
			},
			wantFailedReplies: 3,
			wantRolledBack:    true,
		},
		"戻しのイベントでは、前に戻り終わった戻しを書かない": {
			calls: []rollbackCall{
				{ev: evFailed},
				{ev: evTargetRollback, to: done},
			},
			wantFailedReplies: 1,
			wantTargetReplies: 1,
		},
		"戻しを引けなければ、T のスレッドに返信する": {
			calls: []rollbackCall{
				{ev: evFailed},
				{ev: evTargetRollback},
				{ev: evTargetCompleted},
			},
			wantFailedReplies: 1,
			wantTargetReplies: 2,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fs := &fakeSlack{}
			st := rollbackParents()
			fe := &fakeECS{}
			n := newTestNotifier(fs, st, fe)

			for i, c := range tt.calls {
				fe.from, fe.to = c.from, c.to
				if err := n.Handle(t.Context(), c.ev); err != nil {
					t.Fatalf("call %d (%s): %v", i, c.ev.ID, err)
				}
			}

			if got := len(fs.thread(failedTS)); got != tt.wantFailedReplies {
				t.Errorf("replies in the failed thread = %d, want %d", got, tt.wantFailedReplies)
			}
			if got := len(fs.thread(targetTS)); got != tt.wantTargetReplies {
				t.Errorf("replies in the target thread = %d, want %d", got, tt.wantTargetReplies)
			}
			failed := st.parents[testDeployment]
			if failed.Status != deploy.StatusFailed && tt.wantRolledBack {
				t.Errorf("failed status = %q, want failed", failed.Status)
			}
			if got := !failed.RolledBackAt.IsZero(); got != tt.wantRolledBack {
				t.Errorf("rolled back = %v (at %v), want %v", got, failed.RolledBackAt, tt.wantRolledBack)
			}
			assertRollbacksFrom(t, st, tt.wantRolledBack)
			if tt.wantFailedReplies > 1 && failed.RollbackTo != "v8" {
				t.Errorf("rollback to = %q, want v8", failed.RollbackTo)
			}
		})
	}
}

// assertRollbacksFrom は、T の親に、F から戻ってきたことが (arrived なら) 1 回だけ残っているかを確かめる
func assertRollbacksFrom(t *testing.T, st *fakeStore, arrived bool) {
	t.Helper()
	var want []string
	if arrived {
		want = []string{testDeployment}
	}
	if got := st.parents[targetDeployment].RollbacksFrom; !reflect.DeepEqual(got, want) {
		t.Errorf("rollbacks from = %v, want %v", got, want)
	}
}

// TestHandleRollbackTwice は、同じ版に 2 回戻ったとき、前の戻しを書き直さず、T の親に 2 回と数えることを確かめる
func TestHandleRollbackTwice(t *testing.T) {
	fs := &fakeSlack{}
	st := rollbackParents()
	st.parents[otherDeployment] = deploy.Parent{DeploymentID: otherDeployment, TS: otherTS, Channel: testChannel, Service: testService, Status: deploy.StatusFailed, Version: "v10", Rev: 1}
	fe := &fakeECS{}
	n := newTestNotifier(fs, st, fe)

	otherDone := &deploy.Rollback{From: otherDeployment, To: targetDeployment, Done: true, FinishedAt: rollbackFinishedAt.Add(time.Hour)}

	fe.to = []*deploy.Rollback{rbDone}
	if err := n.Handle(t.Context(), evTargetCompleted); err != nil {
		t.Fatal(err)
	}
	fe.to = []*deploy.Rollback{rbDone, otherDone}
	if err := n.Handle(t.Context(), ecsEventOf("ev-target-completed-2", targetDeployment, deploy.ECSCompleted, "completed")); err != nil {
		t.Fatal(err)
	}

	if got := len(fs.thread(failedTS)); got != 2 {
		t.Errorf("replies in the first failed thread = %d, want 2", got)
	}
	if got := len(fs.thread(otherTS)); got != 2 {
		t.Errorf("replies in the second failed thread = %d, want 2", got)
	}
	target := st.parents[targetDeployment]
	if want := []string{testDeployment, otherDeployment}; !reflect.DeepEqual(target.RollbacksFrom, want) {
		t.Errorf("rollbacks from = %v, want %v", target.RollbacksFrom, want)
	}
	if !target.LastRollbackAt.Equal(otherDone.FinishedAt) {
		t.Errorf("last rollback at = %v, want %v", target.LastRollbackAt, otherDone.FinishedAt)
	}
}

// TestHandleRollbackRetry は、戻しの手順が途中で失敗しても、流し直しで返信が重ならないことを確かめる
func TestHandleRollbackRetry(t *testing.T) {
	fs := &fakeSlack{}
	st := rollbackParents()
	fe := &fakeECS{}
	n := newTestNotifier(fs, st, fe)

	// 失敗のイベントを、まだ戻し始めていないときに処理し終える
	if err := n.Handle(t.Context(), evFailed); err != nil {
		t.Fatal(err)
	}

	// 再試行で戻しを見つけ、戻し先を書く親の書き換え (chat.update) で失敗する
	fs.failures = map[string]int{"chat.update": 1}
	fe.from = rbDone
	if err := n.Handle(t.Context(), evFailed); err == nil {
		t.Fatal("want an error")
	}
	if err := n.Handle(t.Context(), evFailed); err != nil {
		t.Fatal(err)
	}

	if got := len(fs.thread(failedTS)); got != 3 {
		t.Errorf("replies in the failed thread = %d, want 3", got)
	}
	assertRollbacksFrom(t, st, true)
}

// TestHandleRollbackWithoutFailedParent は、F の親が無ければ、戻しを書かず、T のスレッドに返信することを確かめる
func TestHandleRollbackWithoutFailedParent(t *testing.T) {
	fs := &fakeSlack{}
	st := rollbackParents()
	delete(st.parents, testDeployment)
	fe := &fakeECS{to: []*deploy.Rollback{rbDone}}
	n := newTestNotifier(fs, st, fe)

	if err := n.Handle(t.Context(), evTargetCompleted); err != nil {
		t.Fatal(err)
	}

	// T のスレッドへの、完了の返信だけ
	if got := len(fs.replies()); got != 1 {
		t.Errorf("replies = %d, want 1", got)
	}
	assertRollbacksFrom(t, st, false)
}

// TestHandleRollbackOldOnly は、前に戻り終わった戻ししか引けない完了は、T のスレッドに返信することを確かめる
func TestHandleRollbackOldOnly(t *testing.T) {
	fs := &fakeSlack{}
	st := rollbackParents()
	old := &deploy.Rollback{From: testDeployment, To: targetDeployment, Done: true, FinishedAt: testTime.Add(-time.Hour)}
	n := newTestNotifier(fs, st, &fakeECS{to: []*deploy.Rollback{old}})

	if err := n.Handle(t.Context(), evTargetCompleted); err != nil {
		t.Fatal(err)
	}

	if got := len(fs.thread(targetTS)); got != 1 {
		t.Errorf("replies in the target thread = %d, want 1", got)
	}
}

// TestHandleRollbackLookupError は、戻しを引けなくても、エラーを返さないことを確かめる
func TestHandleRollbackLookupError(t *testing.T) {
	fs := &fakeSlack{}
	st := rollbackParents()
	n := newTestNotifier(fs, st, &fakeECS{rollbackErr: errors.New("AccessDeniedException")})

	if err := n.Handle(t.Context(), evFailed); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := len(fs.thread(failedTS)); got != 1 {
		t.Errorf("replies in the failed thread = %d, want 1", got)
	}
}
