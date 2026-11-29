package slack_test

import (
	"testing"

	"github.com/tamaco489/amber/backend/internal/deploy"
	"github.com/tamaco489/amber/backend/internal/slack"
)

func TestRollbackReply(t *testing.T) {
	failed := parentWith(deploy.StatusFailed)
	rb := &deploy.Rollback{From: testDeployment, To: "ecs-svc/111"}

	tests := map[string]struct {
		msg        slack.Message
		wantHeader string
		wantColor  string
	}{
		"戻している": {
			msg:        slack.RollingBackReply(failed, rb, "v2", testTime),
			wantHeader: ":rewind: Rolling back to v2: prd-amber-api",
			wantColor:  slack.ColorDanger,
		},
		"戻り終わった": {
			msg:        slack.RolledBackReply(failed, rb, "v2", testTime),
			wantHeader: ":leftwards_arrow_with_hook: Rolled back to v2: prd-amber-api",
			wantColor:  slack.ColorSuccess,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if tt.msg.ThreadTS != testParentTS || tt.msg.Channel != testChannel {
				t.Errorf("thread_ts = %q, channel = %q", tt.msg.ThreadTS, tt.msg.Channel)
			}
			assertMessage(t, tt.msg, tt.wantHeader, tt.wantColor, []string{
				"*Service*\nprd-amber-api",
				"*Target version*\nv2",
				"*Failed deployment ID*\n" + testDeployment,
				"*Target deployment ID*\necs-svc/111",
				"2026-11-23 11:12:30 (JST)",
			}, nil)
		})
	}
}
