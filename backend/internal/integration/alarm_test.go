package integration_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/tamaco489/amber/backend/internal/ecs"
	"github.com/tamaco489/amber/backend/internal/notifier"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// TestNotifyAlarm は、アラームの生のイベント (ALARM → OK) を順に渡し、Slack に届くALARM と OK の 2 件の投稿とスタンプを確かめる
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
	if len(parents) != 2 {
		t.Fatalf("parents = %d, want 2", len(parents))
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

	// OK の投稿 (緑)。ALARM の投稿とは別の投稿で、返信にしない
	if len(fs.replies()) != 0 {
		t.Errorf("replies = %d, want 0", len(fs.replies()))
	}
	ok := parents[1]
	assertAlarmMessage(t, ok, mentions+"*:white_check_mark: Back to OK: prd-amber-api-target-5xx*", slack.ColorSuccess, []string{
		"*State*\nALARM → OK",
		"*Duration*\n5m0s",
		"*Reason*\n" + mrkdwn(testOKReason),
		"<https://example.slack.com/archives/" + testAlertChannel + "/p" + testParentTS + "|ALARM post>",
		"2026-11-23 11:17:30 (JST)",
	})
	if ok.Channel != testAlertChannel {
		t.Errorf("ok channel = %q, want %q", ok.Channel, testAlertChannel)
	}

	// ALARM の投稿は書き換えず、スタンプを付ける
	if len(fs.updates) != 0 {
		t.Errorf("updates = %d, want 0", len(fs.updates))
	}
	want := []reaction{{channel: testAlertChannel, ts: testParentTS, name: "white_check_mark"}}
	if !slices.Equal(fs.reactions, want) {
		t.Errorf("reactions = %+v, want %+v", fs.reactions, want)
	}

	// デプロイのチャンネルには投稿しない
	for _, m := range fs.posts {
		if m.Channel == testChannel {
			t.Errorf("posted to the deployment channel: %q", m.Text)
		}
	}
}
