package slack_test

import (
	"testing"
	"time"

	"github.com/tamaco489/amber/backend/internal/alarm"
	"github.com/tamaco489/amber/backend/internal/slack"
)

func TestAlarmParentMessage(t *testing.T) {
	tests := map[string]struct {
		parent     *alarm.Parent
		wantHeader string
		wantColor  string
		wantBody   []string
		notInBody  []string
	}{
		"ALARM の間は赤": {
			parent:     alarmParent(),
			wantHeader: ":rotating_light: Alarm: prd-amber-api-target-5xx",
			wantColor:  slack.ColorDanger,
			wantBody: []string{
				"*Alarm*\nprd-amber-api-target-5xx",
				"*Status*\nALARM",
				"*Alarmed at*\n2026-11-23 11:12:30 (JST)",
				"*Reason*\n" + testAlarmReason,
				"<" + testAlarmURL + "|CloudWatch alarm>",
			},
		},
		"リージョンが分からなければ、リンクを none にする": {
			parent:    &alarm.Parent{Name: testAlarmName, TS: testParentTS, Channel: testAlertChannel, AlarmedAt: testTime},
			wantBody:  []string{"CloudWatch alarm: none", "*Reason*\nnone"},
			notInBody: []string{"<https://"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			msg := slack.AlarmParentMessage(tt.parent)
			assertMessage(t, msg, tt.wantHeader, tt.wantColor, tt.wantBody, tt.notInBody)
			if msg.Channel != testAlertChannel || msg.TS != "" || msg.ThreadTS != "" {
				t.Errorf("channel = %q, ts = %q, thread_ts = %q", msg.Channel, msg.TS, msg.ThreadTS)
			}
		})
	}
}

func TestAlarmOKMessage(t *testing.T) {
	ev := &alarm.Event{
		ID:            "ev-ok",
		Kind:          alarm.KindOK,
		Name:          testAlarmName,
		State:         alarm.StateOK,
		PreviousState: alarm.StateAlarm,
		Reason:        "Threshold Crossed: 1 out of the last 1 datapoints was not greater than or equal to the threshold (5.0).",
		Time:          testTime.Add(5 * time.Minute),
	}

	tests := map[string]struct {
		permalink string // ALARM の投稿のリンク
		wantLink  string
	}{
		"ALARM の投稿へのリンクを載せる": {
			permalink: "https://example.slack.com/archives/C0ALERT/p1",
			wantLink:  "<https://example.slack.com/archives/C0ALERT/p1|ALARM post>",
		},
		"リンクを引けなければ none にする": {
			wantLink: "ALARM post: none",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			msg := slack.AlarmOKMessage(ev, alarmParent(), tt.permalink)

			assertMessage(t, msg, ":white_check_mark: Back to OK: prd-amber-api-target-5xx", slack.ColorSuccess,
				[]string{
					"*Alarm*\nprd-amber-api-target-5xx",
					"*State*\nALARM → OK",
					"*Duration*\n5m0s",
					"*Reason*\n" + ev.Reason,
					tt.wantLink,
					"2026-11-23 11:17:30 (JST)",
				}, nil)
			if msg.Channel != testAlertChannel || msg.TS != "" || msg.ThreadTS != "" {
				t.Errorf("channel = %q, ts = %q, thread_ts = %q", msg.Channel, msg.TS, msg.ThreadTS)
			}
		})
	}
}
