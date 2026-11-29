package slack_test

import (
	"testing"

	"github.com/tamaco489/amber/backend/internal/slack"
)

func TestWithMention(t *testing.T) {
	msg := slack.Message{Channel: testChannel, Text: "*:rocket: Deploying v3: prd-amber-api*"}

	tests := map[string]struct {
		userID string
		want   string
	}{
		"本文の先頭でメンションし、改行して本文を次の行に出す": {
			userID: "U0123ABCD",
			want:   "<@U0123ABCD>\n*:rocket: Deploying v3: prd-amber-api*",
		},
		"ユーザー ID が空なら、本文を変えない": {
			want: "*:rocket: Deploying v3: prd-amber-api*",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := slack.WithMention(msg, tt.userID)
			if got.Text != tt.want {
				t.Errorf("text = %q, want %q", got.Text, tt.want)
			}
			if got.Channel != msg.Channel {
				t.Errorf("channel = %q, want %q", got.Channel, msg.Channel)
			}
		})
	}
}

func TestWithMentions(t *testing.T) {
	msg := slack.Message{Channel: testChannel, Text: "*:rotating_light: Alarm: prd-amber-api-target-5xx*"}

	tests := map[string]struct {
		userIDs []string
		want    string
	}{
		"全員を 1 行に並べてメンションし、改行して本文を次の行に出す": {
			userIDs: []string{"U0123ABCD", "W0456EFGH"},
			want:    "<@U0123ABCD> <@W0456EFGH>\n*:rotating_light: Alarm: prd-amber-api-target-5xx*",
		},
		"1 人だけなら、WithMention と同じ形": {
			userIDs: []string{"U0123ABCD"},
			want:    "<@U0123ABCD>\n*:rotating_light: Alarm: prd-amber-api-target-5xx*",
		},
		"ユーザー ID が無ければ、本文を変えない": {
			want: "*:rotating_light: Alarm: prd-amber-api-target-5xx*",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := slack.WithMentions(msg, tt.userIDs).Text; got != tt.want {
				t.Errorf("text = %q, want %q", got, tt.want)
			}
		})
	}
}
