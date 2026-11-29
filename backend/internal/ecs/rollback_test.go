package ecs

import (
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

func TestToRollback(t *testing.T) {
	tests := map[string]struct {
		d    types.ServiceDeployment
		want *deploy.Rollback
	}{
		"戻している": {
			d:    detail("1234567890", "sd-failed", "111", types.ServiceDeploymentStatusRollbackInProgress),
			want: &deploy.Rollback{From: "ecs-svc/1234567890", To: "ecs-svc/111", StartedAt: testStartedAt},
		},
		"戻し終わった": {
			d:    detail("1234567890", "sd-failed", "111", types.ServiceDeploymentStatusRollbackSuccessful),
			want: &deploy.Rollback{From: "ecs-svc/1234567890", To: "ecs-svc/111", Done: true, StartedAt: testStartedAt, FinishedAt: testFinishedAt},
		},
		"戻していない": {
			d: detail("1234567890", "sd-failed", "", types.ServiceDeploymentStatusInProgress),
		},
		"対象のサービスリビジョンが無い": {
			d: types.ServiceDeployment{Rollback: &types.Rollback{}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := toRollback(&tt.d); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rollback = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDescribeServiceDeploymentsBatches(t *testing.T) {
	arns := make([]string, describeBatchSize+1)
	for i := range arns {
		arns[i] = serviceDeploymentARNPrefix + "sd"
	}
	api := &fakeAPI{}

	if _, err := New(api).describeServiceDeployments(t.Context(), arns); err != nil {
		t.Fatalf("err = %v", err)
	}

	if len(api.describeCalls) != 2 {
		t.Fatalf("describe calls = %d, want 2", len(api.describeCalls))
	}
	if got := len(api.describeCalls[0].ServiceDeploymentArns); got != describeBatchSize {
		t.Errorf("first batch = %d, want %d", got, describeBatchSize)
	}
	if got := len(api.describeCalls[1].ServiceDeploymentArns); got != 1 {
		t.Errorf("second batch = %d, want 1", got)
	}
}
