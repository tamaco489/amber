package slack

import "strings"

// WithMention は、本文 (text) の先頭で、Slack のユーザーにメンションする。userID が空なら、そのまま返す
//   - メンションは <@ユーザー ID> で書く。GitHub のユーザー名では届かない
//   - text に入れる。text は、色の帯の上に出る本文と、通知のポップアップに使われる
//   - メンションのあとで改行し、見出しを次の行に出す。同じ行に並べると、見出しが読みにくいため
//
// DOC: https://docs.slack.dev/messaging/formatting-message-text#mentioning-users
// DOC: https://docs.slack.dev/messaging/formatting-message-text#line-breaks
func WithMention(msg Message, userID string) Message {
	if userID == "" {
		return msg
	}
	msg.Text = "<@" + userID + ">\n" + msg.Text
	return msg
}

// WithMentions は、本文 (text) の先頭で、複数の Slack のユーザーにメンションする。userIDs が空なら、そのまま返す
//   - メンションは空白で区切って 1 行に並べ、WithMention と同じく、改行してから見出しを出す
func WithMentions(msg Message, userIDs []string) Message {
	if len(userIDs) == 0 {
		return msg
	}
	mentions := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		mentions = append(mentions, "<@"+id+">")
	}
	msg.Text = strings.Join(mentions, " ") + "\n" + msg.Text
	return msg
}
