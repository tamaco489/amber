package slack_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tamaco489/amber/backend/internal/alarm"
	"github.com/tamaco489/amber/backend/internal/deploy"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// headerOf は、タイトル (text の太字の中身)
func headerOf(m slack.Message) string {
	return strings.Trim(m.Text, "*")
}

// colorOf は、帯の色
func colorOf(m slack.Message) string {
	if len(m.Attachments) == 0 {
		return ""
	}
	return m.Attachments[0].Color
}

// bodyOf は、ブロックの mrkdwn の文をつなげたもの (項目の値を確かめるため)
func bodyOf(m slack.Message) string {
	var b strings.Builder
	for _, a := range m.Attachments {
		for _, blk := range a.Blocks {
			writeBlock(&b, blk)
		}
	}
	return b.String()
}

func writeBlock(b *strings.Builder, blk slack.Block) {
	if blk.Text != nil {
		writeLine(b, blk.Text.Text)
	}
	for _, f := range blk.Fields {
		writeLine(b, f.Text)
	}
	for _, e := range blk.Elements {
		writeLine(b, e.Text)
	}
}

func writeLine(b *strings.Builder, s string) {
	b.WriteString(s)
	b.WriteByte('\n')
}

// テストで使う値
const (
	testChannel    = "C0TEST"
	testService    = "prd-amber-api"
	testDeployment = "ecs-svc/1234567890"
	testParentTS   = "1700000000.000001"
	testTaskDef    = "arn:aws:ecs:ap-northeast-1:111122223333:task-definition/prd-amber-api:7"
	testRunURL     = "https://github.com/tamaco489/amber/actions/runs/1"
	testECSURL     = "https://ap-northeast-1.console.aws.amazon.com/ecs/v2/clusters/prd-amber/services/prd-amber-api/deployments/abc?region=ap-northeast-1"
)

// testTime は、テストの時刻 (JST では 2026-11-23 11:12:30)
var testTime = time.Date(2026, 11, 23, 2, 12, 30, 0, time.UTC)

// startedEvent は、開始のイベントの値
func startedEvent(pushed bool) *deploy.Event {
	return &deploy.Event{
		ID:             "ev-started",
		Kind:           deploy.KindStarted,
		DeploymentID:   testDeployment,
		Service:        testService,
		Time:           testTime,
		Version:        "v3",
		Actor:          "tamaco489",
		RunURL:         testRunURL,
		TaskDefinition: testTaskDef,
		Pushed:         pushed,
	}
}

// ecsEvent は、ECS のイベントの値
func ecsEvent(kind deploy.Kind, reason string) *deploy.Event {
	return &deploy.Event{
		ID:           "ev-ecs",
		Kind:         kind,
		DeploymentID: testDeployment,
		Service:      testService,
		Time:         testTime,
		Reason:       reason,
	}
}

// parentWith は、値の埋まった親の投稿を、状態 status で作る
func parentWith(status deploy.Status) *deploy.Parent {
	return &deploy.Parent{
		DeploymentID:     testDeployment,
		TS:               testParentTS,
		Channel:          testChannel,
		Service:          testService,
		Status:           status,
		Version:          "v3",
		Actor:            "tamaco489",
		RunURL:           testRunURL,
		TaskDefinition:   testTaskDef,
		ECSDeploymentURL: testECSURL,
	}
}

// アラームのテストで使う値
const (
	testAlertChannel = "C0ALERT"
	testAlarmName    = "prd-amber-api-target-5xx"
	testAlarmReason  = "Threshold Crossed: 1 out of the last 1 datapoints was greater than or equal to the threshold (5.0)."
	testAlarmURL     = "https://ap-northeast-1.console.aws.amazon.com/cloudwatch/home?region=ap-northeast-1#alarmsV2:alarm/prd-amber-api-target-5xx"
)

// alarmParent は、ALARM の親の投稿の値。resolved なら、OK に戻った形にする
func alarmParent(resolved bool) *alarm.Parent {
	p := &alarm.Parent{
		Name:      testAlarmName,
		TS:        testParentTS,
		Channel:   testAlertChannel,
		Region:    "ap-northeast-1",
		Reason:    testAlarmReason,
		AlarmedAt: testTime,
	}
	if resolved {
		p.ResolvedAt = testTime.Add(5 * time.Minute)
		p.ResolvedBy = "ev-ok"
	}
	return p
}

// assertMessage は、見出し、帯の色、本文を確かめる。空の値と nil は確かめない
func assertMessage(t *testing.T, msg slack.Message, wantHeader, wantColor string, wantBody, notInBody []string) {
	t.Helper()
	if wantHeader != "" && headerOf(msg) != wantHeader {
		t.Errorf("header = %q, want %q", headerOf(msg), wantHeader)
	}
	if wantColor != "" && colorOf(msg) != wantColor {
		t.Errorf("color = %q, want %q", colorOf(msg), wantColor)
	}
	body := bodyOf(msg)
	for _, w := range wantBody {
		if !strings.Contains(body, w) {
			t.Errorf("body does not contain %q:\n%s", w, body)
		}
	}
	for _, u := range notInBody {
		if strings.Contains(body, u) {
			t.Errorf("body contains %q:\n%s", u, body)
		}
	}
}
