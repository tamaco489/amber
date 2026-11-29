package alarm

import (
	"testing"
	"time"
)

func TestParentResolve(t *testing.T) {
	p := NewParent(&Event{ID: "ev-alarm", Name: testAlarmName, Region: testRegion, Reason: testReason, Time: testTime.Add(500 * time.Millisecond)}, "C0ALERT")
	if !p.AlarmedAt.Equal(testTime) {
		t.Errorf("alarmed at = %v, want %v", p.AlarmedAt, testTime)
	}
	if p.Resolved() {
		t.Fatal("new parent is resolved")
	}

	ok := &Event{ID: "ev-ok", Time: testTime.Add(time.Minute)}
	p.Resolve(ok)
	if !p.Resolved() || !p.ResolvedAt.Equal(testTime.Add(time.Minute)) || p.ResolvedBy != "ev-ok" {
		t.Errorf("parent = %+v", p)
	}
}

func TestParentOpenFor(t *testing.T) {
	tests := map[string]struct {
		parent *Parent
		ev     *Event
		want   bool
	}{
		"まだ解消していない親は、どの OK でも解消してよい": {
			parent: &Parent{Name: testAlarmName},
			ev:     &Event{ID: "ev-ok"},
			want:   true,
		},
		"同じ OK のイベントが解消した親は、書き換えをやり直してよい": {
			parent: &Parent{Name: testAlarmName, ResolvedAt: testTime, ResolvedBy: "ev-ok"},
			ev:     &Event{ID: "ev-ok"},
			want:   true,
		},
		"ほかの OK のイベントが解消した親は、解消しない": {
			parent: &Parent{Name: testAlarmName, ResolvedAt: testTime, ResolvedBy: "ev-ok-1"},
			ev:     &Event{ID: "ev-ok-2"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tt.parent.OpenFor(tt.ev); got != tt.want {
				t.Errorf("OpenFor = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestParentConsoleURL(t *testing.T) {
	tests := map[string]struct {
		parent *Parent
		want   string
	}{
		"アラームのページの URL を組む": {
			parent: &Parent{Name: testAlarmName, Region: testRegion},
			want:   "https://ap-northeast-1.console.aws.amazon.com/cloudwatch/home?region=ap-northeast-1#alarmsV2:alarm/prd-amber-api-target-5xx",
		},
		"リージョンが分からなければ空": {
			parent: &Parent{Name: testAlarmName},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tt.parent.ConsoleURL(); got != tt.want {
				t.Errorf("ConsoleURL = %q, want %q", got, tt.want)
			}
		})
	}
}
