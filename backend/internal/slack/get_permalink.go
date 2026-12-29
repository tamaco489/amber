package slack

import (
	"context"
	"net/url"
)

// GetPermalink は、メッセージへのリンクの URL を返す
//   - ボットトークンの権限の追加は要らない
//
// DOC: https://docs.slack.dev/reference/methods/chat.getPermalink
func (c *Client) GetPermalink(ctx context.Context, channel, ts string) (string, error) {
	var res struct {
		Permalink string `json:"permalink"`
	}
	params := url.Values{"channel": {channel}, "message_ts": {ts}}
	if err := c.get(ctx, "chat.getPermalink", params, &res); err != nil {
		return "", err
	}
	return res.Permalink, nil
}
