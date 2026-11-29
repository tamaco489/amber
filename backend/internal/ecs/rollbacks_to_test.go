package ecs

import (
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

func TestRollbacksTo(t *testing.T) {
	// 戻し先のデプロイ (ecs-svc/111) のイベント
	ev := &deploy.Event{DeploymentID: "ecs-svc/111", ServiceARN: testServiceARN}

	tests := map[string]struct {
		api  *fakeAPI
		want []*deploy.Rollback
	}{
		"戻し先が同じものだけを返す": {
			api: &fakeAPI{
				pages: [][]types.ServiceDeploymentBrief{{brief("201", "sd-a"), brief("202", "sd-b"), brief("203", "sd-c")}},
				details: details(
					detail("201", "sd-a", "111", types.ServiceDeploymentStatusRollbackSuccessful),
					detail("202", "sd-b", "111", types.ServiceDeploymentStatusRollbackInProgress),
					detail("203", "sd-c", "999", types.ServiceDeploymentStatusRollbackInProgress),
				),
			},
			want: []*deploy.Rollback{
				{From: "ecs-svc/201", To: "ecs-svc/111", Done: true, StartedAt: testStartedAt, FinishedAt: testFinishedAt},
				{From: "ecs-svc/202", To: "ecs-svc/111", StartedAt: testStartedAt},
			},
		},
		"戻しが無ければ nil": {
			api: &fakeAPI{},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.api).RollbacksTo(t.Context(), ev)
			if err != nil {
				t.Fatalf("err = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rollbacks = %+v, want %+v", got, tt.want)
			}
			if len(tt.api.calls) != 1 {
				t.Fatalf("list calls = %d, want 1", len(tt.api.calls))
			}
			if got := tt.api.calls[0].Status; !reflect.DeepEqual(got, rollbackStatuses) {
				t.Errorf("status filter = %v, want %v", got, rollbackStatuses)
			}
		})
	}
}

func TestRollbacksToError(t *testing.T) {
	ev := &deploy.Event{DeploymentID: "ecs-svc/111", ServiceARN: testServiceARN}

	tests := map[string]struct {
		ev  *deploy.Event
		api *fakeAPI
	}{
		"一覧の API のエラー": {
			ev:  ev,
			api: &fakeAPI{err: errors.New("AccessDeniedException")},
		},
		"詳細の API のエラー": {
			ev: ev,
			api: &fakeAPI{
				pages:       [][]types.ServiceDeploymentBrief{{brief("201", "sd-a")}},
				describeErr: errors.New("AccessDeniedException"),
			},
		},
		"サービスの ARN が無い": {
			ev:  &deploy.Event{DeploymentID: "ecs-svc/111"},
			api: &fakeAPI{},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.api).RollbacksTo(t.Context(), tt.ev)

			if err == nil {
				t.Fatalf("rollbacks = %+v, want an error", got)
			}
			if got != nil {
				t.Errorf("rollbacks = %+v, want nil", got)
			}
		})
	}
}
