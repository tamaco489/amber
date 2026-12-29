package integration_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
	"github.com/tamaco489/amber/backend/internal/ecs"
	"github.com/tamaco489/amber/backend/internal/notifier"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// 戻しのテストで使う値
//   - 戻し先 (v8) は ecs-svc/111、失敗する版 (v9) は testDeployment
const (
	v8Deployment = "ecs-svc/111"
	arnPrefix    = "arn:aws:ecs:ap-northeast-1:111122223333:"
)

// 戻しの時刻 (戻り終わったのは、JST では 2026-11-23 11:13:30)
var (
	rollbackStartedAt  = testTime.Add(10 * time.Second)
	rollbackFinishedAt = testTime.Add(time.Minute)
)

// サービスデプロイの詳細
//   - v8 は済んでいる。v9 は進行中 → 戻している → 戻し終わった、と進む
var (
	sdV8 = serviceDeployment("111", "sd-v8", types.ServiceDeploymentStatusSuccessful)
	sdV9 = serviceDeployment("1234567890", "sd-v9", types.ServiceDeploymentStatusInProgress)
)

// serviceDeployment は、対象のサービスリビジョンの ID が revisionID、ID が id のサービスデプロイの詳細を作る
func serviceDeployment(revisionID, id string, status types.ServiceDeploymentStatus) types.ServiceDeployment {
	return types.ServiceDeployment{
		ServiceDeploymentArn:  aws.String(arnPrefix + "service-deployment/prd-amber/prd-amber-api/" + id),
		TargetServiceRevision: &types.ServiceRevisionSummary{Arn: aws.String(arnPrefix + "service-revision/prd-amber/prd-amber-api/" + revisionID)},
		Status:                status,
	}
}

// rollingBack は、v9 のサービスデプロイを、v8 に戻している (done なら戻し終わった) ものにする
func rollingBack(done bool) types.ServiceDeployment {
	d := sdV9
	d.Status = types.ServiceDeploymentStatusRollbackInProgress
	d.Rollback = &types.Rollback{
		ServiceRevisionArn: aws.String(arnPrefix + "service-revision/prd-amber/prd-amber-api/111"),
		StartedAt:          aws.Time(rollbackStartedAt),
	}
	if !done {
		return d
	}
	d.Status = types.ServiceDeploymentStatusRollbackSuccessful
	d.FinishedAt = aws.Time(rollbackFinishedAt)
	return d
}

// 戻しのイベント
var (
	evV8Started   = startedEventOf("ev-v8-started", v8Deployment, "v8", true)
	evV8Progress  = ecsEventOf("ev-v8-in-progress", v8Deployment, deploy.ECSInProgress, "ECS deployment ecs-svc/111 in progress.")
	evV8Completed = ecsEventOf("ev-v8-completed", v8Deployment, deploy.ECSCompleted, "ECS deployment ecs-svc/111 completed.")
	evV9Started   = startedEventOf("ev-v9-started", testDeployment, "v9", true)
	evV9Progress  = ecsEventOf("ev-v9-in-progress", testDeployment, deploy.ECSInProgress, "ECS deployment ecs-svc/1234567890 in progress.")
	evV9Failed    = ecsEventOf("ev-v9-failed", testDeployment, deploy.ECSFailed, "ECS deployment circuit breaker: tasks failed to start.")
	evV8Rollback  = ecsEventOf("ev-v8-rollback", v8Deployment, deploy.ECSInProgress, "ECS deployment circuit breaker: rolling back to deploymentId ecs-svc/111.")
	evV8Returned  = ecsEventOf("ev-v8-returned", v8Deployment, deploy.ECSCompleted, "ECS deployment ecs-svc/111 completed.")
)

// TestNotifyRollback は、v8 を出したあと、v9 が失敗して v8 に戻る流れの生のイベントを渡し、
// v9 (失敗したデプロイ) のスレッドと親、v8 (戻し先) の親に、Slack に届く本文を確かめる
//   - 失敗と戻しのイベントの届く順が入れ替わっても、v9 の親と v8 の親の見え方が同じになることを確かめる
func TestNotifyRollback(t *testing.T) {
	// step は、1 つのイベントと、そのときのサービスデプロイの様子
	type step struct {
		ev   events.CloudWatchEvent
		v9SD types.ServiceDeployment // v9 のサービスデプロイ
	}

	inProgress, done := rollingBack(false), rollingBack(true)
	deployV8ThenV9 := []step{
		{ev: evV8Started, v9SD: sdV9},
		{ev: evV8Progress, v9SD: sdV9},
		{ev: evV8Completed, v9SD: sdV9},
		{ev: evV9Started, v9SD: sdV9},
		{ev: evV9Progress, v9SD: sdV9},
	}

	tests := map[string]struct {
		steps          []step
		wantV9Replies  []string // v9 のスレッドへの返信の見出し (届いた順)
		wantV9Rolled   bool     // v9 の親が「戻り終わった」になるか
		wantV8Arrivals string   // v8 の親の Rollbacks to this version の欄 (空なら欄が無い)
	}{
		"失敗 → 戻し → 完了の順に届く": {
			steps: append(append([]step{}, deployV8ThenV9...),
				step{ev: evV9Failed, v9SD: inProgress},
				step{ev: evV8Rollback, v9SD: inProgress},
				step{ev: evV8Returned, v9SD: done},
			),
			wantV9Replies: []string{
				":rocket: Deploy started: v9",
				":hourglass_flowing_sand: Deployment in progress: prd-amber-api",
				":x: Deployment failed: prd-amber-api",
				":rewind: Rolling back to v8: prd-amber-api",
				":leftwards_arrow_with_hook: Rolled back to v8: prd-amber-api",
			},
			wantV9Rolled:   true,
			wantV8Arrivals: "1 (last: 2026-11-23 11:13:30 (JST))",
		},
		"戻しが失敗より先に届く": {
			steps: append(append([]step{}, deployV8ThenV9...),
				step{ev: evV8Rollback, v9SD: inProgress},
				step{ev: evV9Failed, v9SD: inProgress},
				step{ev: evV8Returned, v9SD: done},
			),
			wantV9Replies: []string{
				":rocket: Deploy started: v9",
				":hourglass_flowing_sand: Deployment in progress: prd-amber-api",
				":rewind: Rolling back to v8: prd-amber-api",
				":x: Deployment failed: prd-amber-api",
				":leftwards_arrow_with_hook: Rolled back to v8: prd-amber-api",
			},
			wantV9Rolled:   true,
			wantV8Arrivals: "1 (last: 2026-11-23 11:13:30 (JST))",
		},
		"失敗を受けた時点で、まだ戻し始めていない": {
			steps: append(append([]step{}, deployV8ThenV9...),
				step{ev: evV9Failed, v9SD: sdV9},
				step{ev: evV8Rollback, v9SD: inProgress},
				step{ev: evV8Returned, v9SD: done},
			),
			wantV9Replies: []string{
				":rocket: Deploy started: v9",
				":hourglass_flowing_sand: Deployment in progress: prd-amber-api",
				":x: Deployment failed: prd-amber-api",
				":rewind: Rolling back to v8: prd-amber-api",
				":leftwards_arrow_with_hook: Rolled back to v8: prd-amber-api",
			},
			wantV9Rolled:   true,
			wantV8Arrivals: "1 (last: 2026-11-23 11:13:30 (JST))",
		},
		"戻している途中": {
			steps: append(append([]step{}, deployV8ThenV9...),
				step{ev: evV9Failed, v9SD: inProgress},
				step{ev: evV8Rollback, v9SD: inProgress},
			),
			wantV9Replies: []string{
				":rocket: Deploy started: v9",
				":hourglass_flowing_sand: Deployment in progress: prd-amber-api",
				":x: Deployment failed: prd-amber-api",
				":rewind: Rolling back to v8: prd-amber-api",
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fs := &fakeSlack{}
			st := newFakeStore()
			api := &fakeECSAPI{}
			n := &notifier.Notifier{
				Slack:   fs,
				Store:   st,
				ECS:     ecs.New(api),
				Channel: testChannel,
				Service: testService,
				Now:     func() time.Time { return testTime },
				Sleep:   func(context.Context, time.Duration) error { return nil },
			}

			for _, s := range tt.steps {
				api.setDetails(sdV8, s.v9SD)
				if err := n.Handle(t.Context(), s.ev); err != nil {
					t.Fatalf("handle %s: %v", s.ev.ID, err)
				}
				// 再試行で同じイベントがもう一度届いても、見え方は変わらない
				if err := n.Handle(t.Context(), s.ev); err != nil {
					t.Fatalf("handle %s again: %v", s.ev.ID, err)
				}
			}

			v9TS := st.parents[testDeployment].TS
			v8TS := st.parents[v8Deployment].TS

			var replies []string
			for _, r := range fs.thread(v9TS) {
				replies = append(replies, headerOf(r))
			}
			if strings.Join(replies, "\n") != strings.Join(tt.wantV9Replies, "\n") {
				t.Errorf("v9 replies:\n%s\nwant:\n%s", strings.Join(replies, "\n"), strings.Join(tt.wantV9Replies, "\n"))
			}

			// 戻し先 (前のバージョン) のスレッドには、戻しと戻り終わったことの返信が増えない
			wantV8Replies := []string{
				":rocket: Deploy started: v8",
				":hourglass_flowing_sand: Deployment in progress: prd-amber-api",
				":white_check_mark: Deployment completed: prd-amber-api",
			}
			var v8Replies []string
			for _, r := range fs.thread(v8TS) {
				v8Replies = append(v8Replies, headerOf(r))
			}
			if strings.Join(v8Replies, "\n") != strings.Join(wantV8Replies, "\n") {
				t.Errorf("v8 replies:\n%s\nwant:\n%s", strings.Join(v8Replies, "\n"), strings.Join(wantV8Replies, "\n"))
			}

			assertV9Parent(t, fs.lastUpdateOf(v9TS), tt.wantV9Rolled)
			assertV8Parent(t, fs.lastUpdateOf(v8TS), tt.wantV8Arrivals)
		})
	}
}

// assertV9Parent は、失敗したデプロイ (v9) の親の見出しと Status の欄を確かめる
func assertV9Parent(t *testing.T, parent slack.Message, rolled bool) {
	t.Helper()
	wantHeader, wantStatus := ":x: Failed to deploy v9: prd-amber-api (rolling back to v8)", "*Status*\nFailed (rolling back to v8)"
	if rolled {
		wantHeader, wantStatus = ":x: Failed to deploy v9: prd-amber-api (rolled back to v8)", "*Status*\nFailed (rolled back to v8)"
	}
	if got := headerOf(parent); got != wantHeader {
		t.Errorf("v9 parent header = %q, want %q", got, wantHeader)
	}
	if got := colorOf(parent); got != slack.ColorDanger {
		t.Errorf("v9 parent color = %q, want %q", got, slack.ColorDanger)
	}
	body := bodyOf(parent)
	if !strings.Contains(body, wantStatus) {
		t.Errorf("v9 parent body does not contain %q:\n%s", wantStatus, body)
	}
	wantAt := "*Rolled back at*\n2026-11-23 11:13:30 (JST)"
	if strings.Contains(body, wantAt) != rolled {
		t.Errorf("v9 parent body contains %q = %v, want %v:\n%s", wantAt, !rolled, rolled, body)
	}
}

// assertV8Parent は、戻し先 (v8) の親が、完了のまま、戻ってきた回数を持つかを確かめる
func assertV8Parent(t *testing.T, parent slack.Message, arrivals string) {
	t.Helper()
	if got, want := headerOf(parent), ":white_check_mark: Deployed v8: prd-amber-api"; got != want {
		t.Errorf("v8 parent header = %q, want %q", got, want)
	}
	body := bodyOf(parent)
	if arrivals == "" {
		if strings.Contains(body, "Rollbacks to this version") {
			t.Errorf("v8 parent body has rollbacks:\n%s", body)
		}
		return
	}
	if want := "*Rollbacks to this version*\n" + arrivals; !strings.Contains(body, want) {
		t.Errorf("v8 parent body does not contain %q:\n%s", want, body)
	}
}
