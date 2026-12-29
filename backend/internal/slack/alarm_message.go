package slack

import (
	"time"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

// ALARM の投稿と、OK に戻ったことの投稿の帯の色と見出し
var (
	alarmLook   = replyLook{color: ColorDanger, title: ":rotating_light: Alarm"}
	alarmOKLook = replyLook{color: ColorSuccess, title: ":white_check_mark: Back to OK"}
)

// AlarmParentMessage は、ALARM の投稿の本文を組み立てる
//   - reason は ALARM になったときの理由を省かずに載せる (OK に戻ったあとも、なぜ鳴ったかを読めるようにする)
func AlarmParentMessage(p *alarm.Parent) Message {
	return message(p.Channel, "", alarmLook.title+": "+p.Name, alarmLook.color,
		Block{Type: "section", Fields: []Text{
			field("Alarm", p.Name),
			field("Status", "ALARM"),
			field("Alarmed at", FormatJST(p.AlarmedAt)),
		}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: "*Reason*\n" + escape(p.Reason)}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: linkText(link{label: "CloudWatch alarm", url: p.ConsoleURL()})}},
	)
}

// AlarmOKMessage は、OK に戻ったことの投稿の本文を組み立てる (ALARM の投稿とは別の投稿)
//   - parent は解消した ALARM の投稿、permalink はそのリンク (引けなかったときは空)
func AlarmOKMessage(ev *alarm.Event, parent *alarm.Parent, permalink string) Message {
	duration := ev.Time.Truncate(time.Second).Sub(parent.AlarmedAt)
	return message(parent.Channel, "", alarmOKLook.title+": "+ev.Name, alarmOKLook.color,
		Block{Type: "section", Fields: []Text{
			field("Alarm", ev.Name),
			field("State", string(ev.PreviousState)+" → "+string(ev.State)),
			field("Duration", duration.String()),
		}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: "*Reason*\n" + escape(ev.Reason)}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: linkText(link{label: "ALARM post", url: permalink})}},
		Block{Type: "context", Elements: []Text{{Type: "mrkdwn", Text: FormatJST(ev.Time)}}},
	)
}
