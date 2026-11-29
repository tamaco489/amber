package slack

import (
	"time"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// 失敗したデプロイのスレッドに書く、戻しの返信の帯の色と見出し
//   - 戻している間は、ECS の戻しの返信 (Rollback started) と同じ赤にする
//   - 戻り終わったら、本番が前の版で動いていることを示すため、緑にする
var (
	rollingBackLook = replyLook{color: ColorDanger, title: ":rewind: Rolling back to "}
	rolledBackLook  = replyLook{color: ColorSuccess, title: ":leftwards_arrow_with_hook: Rolled back to "}
)

// RollingBackReply は、失敗したデプロイ (parent) のスレッドに書く、戻し先の版 (to) に戻していることの返信
//   - rb.To は、戻し先のデプロイ ID
func RollingBackReply(parent *deploy.Parent, rb *deploy.Rollback, to string, at time.Time) Message {
	return rollbackReply(rollingBackLook, parent, rb, to, at)
}

// RolledBackReply は、失敗したデプロイ (parent) のスレッドに書く、戻し先の版 (to) に戻り終わったことの返信
func RolledBackReply(parent *deploy.Parent, rb *deploy.Rollback, to string, at time.Time) Message {
	return rollbackReply(rolledBackLook, parent, rb, to, at)
}

// rollbackReply は、戻しの返信を組み立てる
func rollbackReply(l replyLook, parent *deploy.Parent, rb *deploy.Rollback, to string, at time.Time) Message {
	return message(parent.Channel, parent.TS, l.title+to+": "+parent.Service, l.color,
		Block{Type: "section", Fields: []Text{
			field("Service", parent.Service),
			field("Target version", to),
		}},
		Block{Type: "section", Fields: []Text{
			field("Failed deployment ID", rb.From),
			field("Target deployment ID", rb.To),
		}},
		Block{Type: "context", Elements: []Text{{Type: "mrkdwn", Text: FormatJST(at)}}},
	)
}
