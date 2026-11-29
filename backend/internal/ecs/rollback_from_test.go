package ecs

import (
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

func TestRollbackFrom(t *testing.T) {
	ev := &deploy.Event{DeploymentID: testDeployment, ServiceARN: testServiceARN}

	tests := map[string]struct {
		api  *fakeAPI
		want *deploy.Rollback
	}{
		"戻している": {
			api: &fakeAPI{
				pages:   [][]types.ServiceDeploymentBrief{{brief("111", "sd-old"), brief("1234567890", "sd-failed")}},
				details: details(detail("1234567890", "sd-failed", "111", types.ServiceDeploymentStatusRollbackInProgress)),
			},
			want: &deploy.Rollback{From: testDeployment, To: "ecs-svc/111", StartedAt: testStartedAt},
		},
		"戻し終わった": {
			api: &fakeAPI{
				pages:   [][]types.ServiceDeploymentBrief{{brief("1234567890", "sd-failed")}},
				details: details(detail("1234567890", "sd-failed", "111", types.ServiceDeploymentStatusRollbackSuccessful)),
			},
			want: &deploy.Rollback{From: testDeployment, To: "ecs-svc/111", Done: true, StartedAt: testStartedAt, FinishedAt: testFinishedAt},
		},
		"まだ戻し始めていなければ nil": {
			api: &fakeAPI{
				pages:   [][]types.ServiceDeploymentBrief{{brief("1234567890", "sd-failed")}},
				details: details(detail("1234567890", "sd-failed", "", types.ServiceDeploymentStatusInProgress)),
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.api).RollbackFrom(t.Context(), ev)
			if err != nil {
				t.Fatalf("err = %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rollback = %+v, want %+v", got, tt.want)
			}
			if len(tt.api.describeCalls) != 1 {
				t.Fatalf("describe calls = %d, want 1", len(tt.api.describeCalls))
			}
			if arns := tt.api.describeCalls[0].ServiceDeploymentArns; len(arns) != 1 || arns[0] != serviceDeploymentARNPrefix+"sd-failed" {
				t.Errorf("describe arns = %v", arns)
			}
		})
	}
}

func TestRollbackFromError(t *testing.T) {
	ev := &deploy.Event{DeploymentID: testDeployment, ServiceARN: testServiceARN}

	tests := map[string]struct {
		api          *fakeAPI
		wantNotFound bool // ErrNotFound か
	}{
		"一覧に無い": {
			api:          &fakeAPI{pages: [][]types.ServiceDeploymentBrief{{brief("111", "sd-old")}}},
			wantNotFound: true,
		},
		"一覧の API のエラー": {
			api: &fakeAPI{err: errors.New("AccessDeniedException")},
		},
		"詳細の API のエラー": {
			api: &fakeAPI{
				pages:       [][]types.ServiceDeploymentBrief{{brief("1234567890", "sd-failed")}},
				describeErr: errors.New("AccessDeniedException"),
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.api).RollbackFrom(t.Context(), ev)

			if err == nil {
				t.Fatalf("rollback = %+v, want an error", got)
			}
			if got != nil {
				t.Errorf("rollback = %+v, want nil", got)
			}
			if errors.Is(err, ErrNotFound) != tt.wantNotFound {
				t.Errorf("err = %v, want not found = %v", err, tt.wantNotFound)
			}
		})
	}
}
