package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/tamaco489/amber/backend/internal/ecs"
	"github.com/tamaco489/amber/backend/internal/notifier"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// TestNotifyAlarm は、アラームの生のイベント (ALARM → OK) を順に渡し、Slack に届く親、返信、親の書き換えの本文を確かめる
func TestNotifyAlarm(t *testing.T) {
	ids, err := slack.ParseUserIDs(`{"tamaco489": "U0TEST", "someone": "U0OTHER"}`)
	if err != nil {
		t.Fatalf("parse user ids: %v", err)
	}
	fs := &fakeSlack{}
	n := &notifier.Notifier{
		Slack:        fs,
		Store:        newFakeStore(),
		ECS:          ecs.New(&fakeECSAPI{}),
		Channel:      testChannel,
		AlertChannel: testAlertChannel,
		Service:      testService,
		UserIDs:      ids,
		Now:          func() time.Time { return testTime },
		Sleep:        func(context.Context, time.Duration) error { return nil },
	}

	for _, ev := range []events.CloudWatchEvent{
		alarmRawEvent(t, "ev-alarm", "2026-11-23T02:12:30Z", "OK", "ALARM", testAlarmReason),
		alarmRawEvent(t, "ev-ok", "2026-11-23T02:17:30Z", "ALARM", "OK", testOKReason),
	} {
		if err := n.Handle(t.Context(), ev); err != nil {
			t.Fatalf("handle %s: %v", ev.ID, err)
		}
	}

	const mentions = "<@U0OTHER> <@U0TEST>\n"

	// ALARM の親 (赤)
	parents := fs.parents()
	if len(parents) != 1 {
		t.Fatalf("parents = %d, want 1", len(parents))
	}
	parent := parents[0]
	assertAlarmMessage(t, parent, mentions+"*:rotating_light: Alarm: prd-amber-api-target-5xx*", slack.ColorDanger, []string{
		"*Alarm*\nprd-amber-api-target-5xx",
		"*Status*\nALARM",
		"*Alarmed at*\n2026-11-23 11:12:30 (JST)",
		"*Reason*\n" + mrkdwn(testAlarmReason),
		"<" + testAlarmURL + "|CloudWatch alarm>",
	})
	if parent.Channel != testAlertChannel {
		t.Errorf("parent channel = %q, want %q", parent.Channel, testAlertChannel)
	}

	// OK の返信 (緑)
	replies := fs.thread(testParentTS)
	if len(replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(replies))
	}
	assertAlarmMessage(t, replies[0], mentions+"*:white_check_mark: Back to OK: prd-amber-api-target-5xx*", slack.ColorSuccess, []string{
		"*State*\nALARM → OK",
		"*Reason*\n" + mrkdwn(testOKReason),
		"2026-11-23 11:17:30 (JST)",
	})

	// 親の書き換え (緑の「解消した」)
	if len(fs.updates) != 1 {
		t.Fatalf("updates = %d, want 1", len(fs.updates))
	}
	update := fs.updates[0]
	if update.TS != testParentTS {
		t.Errorf("update ts = %q, want %q", update.TS, testParentTS)
	}
	assertAlarmMessage(t, update, mentions+"*:white_check_mark: Alarm resolved: prd-amber-api-target-5xx*", slack.ColorSuccess, []string{
		"*Status*\nOK (resolved)",
		"*Alarmed at*\n2026-11-23 11:12:30 (JST)",
		"*Resolved at*\n2026-11-23 11:17:30 (JST)",
		"*Reason*\n" + mrkdwn(testAlarmReason),
	})

	// デプロイのチャンネルには投稿しない
	for _, m := range fs.posts {
		if m.Channel == testChannel {
			t.Errorf("posted to the deployment channel: %q", m.Text)
		}
	}
}
