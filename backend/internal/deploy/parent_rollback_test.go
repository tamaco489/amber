package deploy_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

func TestParentApplyRollbackStarted(t *testing.T) {
	tests := map[string]struct {
		from        deploy.Parent
		wantStatus  deploy.Status
		wantChanged bool
	}{
		"デプロイ中なら、ロールバック中に進め、戻し先を残す": {
			from:        deploy.Parent{Status: deploy.StatusDeploying},
			wantStatus:  deploy.StatusRollingBack,
			wantChanged: true,
		},
		"失敗が先に届いていれば、失敗のまま、戻し先を残す": {
			from:        deploy.Parent{Status: deploy.StatusFailed},
			wantStatus:  deploy.StatusFailed,
			wantChanged: true,
		},
		"反映済みなら変わらない": {
			from:       deploy.Parent{Status: deploy.StatusFailed, RollbackTo: "v8"},
			wantStatus: deploy.StatusFailed,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			p := tt.from

			changed := p.ApplyRollbackStarted("v8")

			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
			if p.Status != tt.wantStatus || p.RollbackTo != "v8" {
				t.Errorf("parent = %+v, want status %q and rollback to v8", p, tt.wantStatus)
			}
		})
	}
}

func TestParentApplyRolledBack(t *testing.T) {
	earlier := testTime.Add(-time.Minute)

	tests := map[string]struct {
		from        deploy.Parent
		at          time.Time
		wantAt      time.Time
		wantChanged bool
	}{
		"失敗に進め、戻り終わった時刻を残す": {
			from:        deploy.Parent{Status: deploy.StatusRollingBack, RollbackTo: "v8"},
			at:          testTime.Add(500 * time.Millisecond),
			wantAt:      testTime,
			wantChanged: true,
		},
		"失敗のイベントより先でも、失敗にする": {
			from:        deploy.Parent{Status: deploy.StatusDeploying},
			at:          testTime,
			wantAt:      testTime,
			wantChanged: true,
		},
		"最初に反映した時刻を残す": {
			from:   deploy.Parent{Status: deploy.StatusFailed, RollbackTo: "v8", RolledBackAt: earlier},
			at:     testTime,
			wantAt: earlier,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			p := tt.from

			changed := p.ApplyRolledBack("v8", tt.at)

			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
			if p.Status != deploy.StatusFailed || p.RollbackTo != "v8" {
				t.Errorf("parent = %+v, want failed and rollback to v8", p)
			}
			if !p.RolledBackAt.Equal(tt.wantAt) {
				t.Errorf("rolled back at = %v, want %v", p.RolledBackAt, tt.wantAt)
			}
		})
	}
}

func TestParentApplyRollbackArrived(t *testing.T) {
	later := testTime.Add(time.Hour)

	tests := map[string]struct {
		from        []string
		last        time.Time
		arrive      string
		at          time.Time
		wantFrom    []string
		wantLast    time.Time
		wantChanged bool
	}{
		"初めて戻ってきた": {
			arrive:      "ecs-svc/2",
			at:          testTime,
			wantFrom:    []string{"ecs-svc/2"},
			wantLast:    testTime,
			wantChanged: true,
		},
		"別のデプロイから戻ってきたら、並べ替えて足し、遅い時刻を残す": {
			from:        []string{"ecs-svc/2"},
			last:        testTime,
			arrive:      "ecs-svc/1",
			at:          later,
			wantFrom:    []string{"ecs-svc/1", "ecs-svc/2"},
			wantLast:    later,
			wantChanged: true,
		},
		"同じ戻しは 2 回数えない": {
			from:     []string{"ecs-svc/2"},
			last:     testTime,
			arrive:   "ecs-svc/2",
			at:       testTime,
			wantFrom: []string{"ecs-svc/2"},
			wantLast: testTime,
		},
		"前の戻しが遅れて届いても、最後の時刻は戻らない": {
			from:        []string{"ecs-svc/2"},
			last:        later,
			arrive:      "ecs-svc/1",
			at:          testTime,
			wantFrom:    []string{"ecs-svc/1", "ecs-svc/2"},
			wantLast:    later,
			wantChanged: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			p := deploy.Parent{Status: deploy.StatusCompleted, RollbacksFrom: tt.from, LastRollbackAt: tt.last}

			changed := p.ApplyRollbackArrived(tt.arrive, tt.at)

			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
			if !reflect.DeepEqual(p.RollbacksFrom, tt.wantFrom) {
				t.Errorf("rollbacks from = %v, want %v", p.RollbacksFrom, tt.wantFrom)
			}
			if !p.LastRollbackAt.Equal(tt.wantLast) {
				t.Errorf("last rollback at = %v, want %v", p.LastRollbackAt, tt.wantLast)
			}
			if p.Status != deploy.StatusCompleted {
				t.Errorf("status = %q, want completed", p.Status)
			}
		})
	}
}

func TestParentApplyRollbackArrivedDoesNotShare(t *testing.T) {
	stored := make([]string, 1, 4)
	stored[0] = "ecs-svc/9"
	p := deploy.Parent{RollbacksFrom: stored}

	p.ApplyRollbackArrived("ecs-svc/1", testTime)

	// 足すときに並べ替えても、読み出した元の並びは変わらない
	if stored[0] != "ecs-svc/9" || len(stored) != 1 {
		t.Errorf("stored = %v, want [ecs-svc/9]", stored)
	}
}
