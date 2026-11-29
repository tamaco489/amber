package slack

import "github.com/tamaco489/amber/backend/internal/alarm"

// アラームの親の帯の色と見出し
//   - ALARM の間は赤、OK に戻ったら緑にし、見出しを「解消した」にする (チャンネルを見て、まだ鳴っているものだけを赤で見分けられるようにする)
var (
	alarmOpenLook     = look{color: ColorDanger, emoji: ":rotating_light:", verb: "Alarm", status: "ALARM"}
	alarmResolvedLook = look{color: ColorSuccess, emoji: ":white_check_mark:", verb: "Alarm resolved", status: "OK (resolved)"}
)

// アラームが OK に戻ったことの返信の帯の色と見出し
var alarmOKLook = replyLook{color: ColorSuccess, title: ":white_check_mark: Back to OK"}

// alarmParentLook は、親の状態ごとの帯の色と見出し
func alarmParentLook(p *alarm.Parent) look {
	if p.Resolved() {
		return alarmResolvedLook
	}
	return alarmOpenLook
}

// alarmParentFields は、アラームの親の 2 列の項目。OK に戻った時刻は、戻ったときだけ足す
func alarmParentFields(l look, p *alarm.Parent) []Text {
	fields := []Text{
		field("Alarm", p.Name),
		field("Status", l.status),
		field("Alarmed at", FormatJST(p.AlarmedAt)),
	}
	if !p.Resolved() {
		return fields
	}
	return append(fields, field("Resolved at", FormatJST(p.ResolvedAt)))
}

// AlarmParentMessage は、ALARM の親の投稿の本文を組み立てる (chat.postMessage と chat.update の両方で使う)
//   - reason は ALARM になったときの理由を省かずに載せる (OK に戻ったあとも、なぜ鳴ったかを親で読めるようにする)
func AlarmParentMessage(p *alarm.Parent) Message {
	l := alarmParentLook(p)
	msg := message(p.Channel, "", l.emoji+" "+l.verb+": "+p.Name, l.color,
		Block{Type: "section", Fields: alarmParentFields(l, p)},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: "*Reason*\n" + escape(p.Reason)}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: linkText(link{label: "CloudWatch alarm", url: p.ConsoleURL()})}},
	)
	msg.TS = p.TS
	return msg
}

// AlarmOKReply は、ALARM の親 (parent) のスレッドに書く、OK に戻ったことの返信
func AlarmOKReply(ev *alarm.Event, parent *alarm.Parent) Message {
	return message(parent.Channel, parent.TS, alarmOKLook.title+": "+ev.Name, alarmOKLook.color,
		Block{Type: "section", Fields: []Text{
			field("Alarm", ev.Name),
			field("State", string(ev.PreviousState)+" → "+string(ev.State)),
		}},
		Block{Type: "section", Text: &Text{Type: "mrkdwn", Text: "*Reason*\n" + escape(ev.Reason)}},
		Block{Type: "context", Elements: []Text{{Type: "mrkdwn", Text: FormatJST(ev.Time)}}},
	)
}
