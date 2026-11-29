package integration_test

import (
	"strings"
	"testing"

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

// assertTexts は、投稿の text を、順に確かめる
func assertTexts(t *testing.T, kind string, msgs []slack.Message, want []string) {
	t.Helper()
	if len(msgs) != len(want) {
		t.Fatalf("%ss = %d, want %d", kind, len(msgs), len(want))
	}
	for i, w := range want {
		if got := msgs[i].Text; got != w {
			t.Errorf("%s %d text = %q, want %q", kind, i, got, w)
		}
	}
}

// assertAlarmMessage は、本文 (text)、帯の色、ブロックの文を確かめる
func assertAlarmMessage(t *testing.T, m slack.Message, wantText, wantColor string, wantBody []string) {
	t.Helper()
	if m.Text != wantText {
		t.Errorf("text = %q, want %q", m.Text, wantText)
	}
	if got := colorOf(m); got != wantColor {
		t.Errorf("color = %q, want %q", got, wantColor)
	}
	body := bodyOf(m)
	for _, w := range wantBody {
		if !strings.Contains(body, w) {
			t.Errorf("body does not contain %q:\n%s", w, body)
		}
	}
}

// mrkdwn は、Slack に届く本文に埋め込まれた形 (&、<、> をエスケープした形) にする
//   - アラームの理由は「OK -> ALARM」のように > を含むため、本文では &gt; になる
func mrkdwn(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
