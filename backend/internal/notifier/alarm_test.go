package notifier

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/tamaco489/amber/backend/internal/alarm"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// TestHandleAlarm は、アラームの流れ (投稿の数、スタンプ、メンション、再試行での重複) を確かめる
//   - Slack に届く本文の中身 (見出し、色、項目) は、slack の単体テストと integration の結合テストで確かめる
func TestHandleAlarm(t *testing.T) {
	type call struct {
		ev      events.CloudWatchEvent // 渡すイベント
		fail    string                 // このイベントで 1 回だけ失敗させる Slack のメソッド (空なら失敗させない)
		putErr  bool                   // このイベントで 1 回だけ PutAlarm を失敗させる
		wantErr bool                   // エラーになるか
	}

	tests := map[string]struct {
		setup         func(st *fakeStore) // 前もって親を仕込む
		noChannel     bool                // アラートのチャンネルを空にする
		calls         []call              // 順に渡すイベント
		wantPosts     int                 // チャンネルへの投稿の数 (ALARM と OK)
		wantReactions int                 // スタンプの数
		wantResolved  bool                // テーブルの親が解消しているか
	}{
		"ALARM で、親を 1 つ作る": {
			calls:     []call{{ev: evAlarm}},
			wantPosts: 1,
		},
		"同じ ALARM が 2 回届いても、親は 1 つ": {
			calls:     []call{{ev: evAlarm}, {ev: evAlarm}},
			wantPosts: 1,
		},
		"親の投稿の失敗のあとに流し直しても、親は 1 つ": {
			calls:     []call{{ev: evAlarm, fail: "chat.postMessage", wantErr: true}, {ev: evAlarm}},
			wantPosts: 1,
		},
		"ALARM → OK で、OK を別に投稿し、親にスタンプを付ける": {
			calls:         []call{{ev: evAlarm}, {ev: evOK}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"同じ OK が 2 回届いても、OK の投稿とスタンプは 1 回": {
			calls:         []call{{ev: evAlarm}, {ev: evOK}, {ev: evOK}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"OK の投稿の失敗のあとに流し直しても、OK の投稿は 1 件": {
			calls:         []call{{ev: evAlarm}, {ev: evOK, fail: "chat.postMessage", wantErr: true}, {ev: evOK}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"スタンプの失敗のあとに流し直しても、OK の投稿は重ならない": {
			calls:         []call{{ev: evAlarm}, {ev: evOK, fail: "reactions.add", wantErr: true}, {ev: evOK}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"親の保存の失敗のあとに流し直しても、OK の投稿は重ならない": {
			calls:         []call{{ev: evAlarm}, {ev: evOK, putErr: true, wantErr: true}, {ev: evOK}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"リンクを引けなくても、OK を投稿する": {
			calls:         []call{{ev: evAlarm}, {ev: evOK, fail: "chat.getPermalink"}},
			wantPosts:     2,
			wantReactions: 1,
			wantResolved:  true,
		},
		"開いている親が無い OK は、投稿せずに終える": {
			calls: []call{{ev: evOK}},
		},
		"ほかの OK で解消した親には、OK を書かない": {
			setup: func(st *fakeStore) {
				st.alarms[testAlarmName] = alarm.Parent{Name: testAlarmName, TS: testParentTS, Channel: testAlertChannel, AlarmedAt: testTime, ResolvedAt: testTime, ResolvedBy: "ev-ok-old"}
			},
			calls:        []call{{ev: evOK}},
			wantResolved: true,
		},
		"ALARM → OK → ALARM で、2 つ目の親を作る": {
			calls:         []call{{ev: evAlarm}, {ev: evOK}, {ev: alarmEvent("ev-alarm-2", alarm.StateOK, alarm.StateAlarm)}},
			wantPosts:     3,
			wantReactions: 1,
		},
		"解消したあとに古い OK が届き直しても、新しい親は解消しない": {
			calls:         []call{{ev: evAlarm}, {ev: evOK}, {ev: alarmEvent("ev-alarm-2", alarm.StateOK, alarm.StateAlarm)}, {ev: evOK}},
			wantPosts:     3,
			wantReactions: 1,
		},
		"データ不足との行き来は、通知しない": {
			calls: []call{
				{ev: alarmEvent("ev-insufficient", alarm.StateOK, alarm.StateInsufficientData)},
				{ev: alarmEvent("ev-ok-from-insufficient", alarm.StateInsufficientData, alarm.StateOK)},
			},
		},
		"アラートのチャンネルが無ければ、通知しない": {
			noChannel: true,
			calls:     []call{{ev: evAlarm}, {ev: evOK}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fs := &fakeSlack{}
			st := newFakeStore()
			if tt.setup != nil {
				tt.setup(st)
			}
			n := newTestNotifier(fs, st, &fakeECS{})
			if tt.noChannel {
				n.AlertChannel = ""
			}

			for i, c := range tt.calls {
				if c.fail != "" {
					fs.failures = map[string]int{c.fail: 1}
				}
				if c.putErr {
					st.putErrs = 1
				}
				err := n.Handle(t.Context(), c.ev)
				if (err != nil) != c.wantErr {
					t.Fatalf("call %d (%s): err = %v, wantErr %v", i, c.ev.ID, err, c.wantErr)
				}
			}

			assertCounts(t, fs, tt.wantPosts, 0, 0, tt.wantReactions)
			p, ok := st.alarms[testAlarmName]
			if got := ok && p.Resolved(); got != tt.wantResolved {
				t.Errorf("resolved = %t, want %t (%+v)", got, tt.wantResolved, p)
			}
		})
	}
}

// TestHandleAlarmChannelAndReaction は、アラートのチャンネルに投稿し、スタンプが ALARM の投稿を指すことを確かめる
func TestHandleAlarmChannelAndReaction(t *testing.T) {
	fs := &fakeSlack{}
	st := newFakeStore()
	n := newTestNotifier(fs, st, &fakeECS{})

	for _, ev := range []events.CloudWatchEvent{evAlarm, evOK} {
		if err := n.Handle(t.Context(), ev); err != nil {
			t.Fatalf("handle %s: %v", ev.ID, err)
		}
	}

	parentTS := st.alarms[testAlarmName].TS
	for _, m := range fs.posts {
		if m.Channel != testAlertChannel {
			t.Errorf("channel = %q, want %q", m.Channel, testAlertChannel)
		}
	}
	want := []reaction{{channel: testAlertChannel, ts: parentTS, name: "white_check_mark"}}
	if !slices.Equal(fs.reactions, want) {
		t.Errorf("reactions = %+v, want %+v", fs.reactions, want)
	}
	if got := st.alarms[testAlarmName].ResolvedAt; !got.Equal(testTime.Truncate(time.Second)) {
		t.Errorf("resolved at = %v, want %v", got, testTime)
	}
}

// TestHandleAlarmMention は、ALARM と OK の両方の投稿で、対応表にいる全員にメンションすることを確かめる
func TestHandleAlarmMention(t *testing.T) {
	tests := map[string]struct {
		userIDs slack.UserIDs // 対応表
		want    []string      // 本文の先頭に並ぶメンション (空ならメンションしない)
	}{
		"対応表にいる全員にメンションする": {
			userIDs: slack.UserIDs{"tamaco489": "U0TEST", "someone": "U0OTHER"},
			want:    []string{"<@U0OTHER>", "<@U0TEST>"},
		},
		"対応表が無ければ、メンションしない": {},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fs := &fakeSlack{}
			n := newTestNotifier(fs, newFakeStore(), &fakeECS{})
			n.UserIDs = tt.userIDs

			for _, ev := range []events.CloudWatchEvent{evAlarm, evOK} {
				if err := n.Handle(t.Context(), ev); err != nil {
					t.Fatalf("handle %s: %v", ev.ID, err)
				}
			}

			msgs := fs.posts
			if len(msgs) != 2 {
				t.Fatalf("messages = %d, want 2", len(msgs))
			}
			prefix := strings.Join(tt.want, " ")
			for i, m := range msgs {
				if prefix == "" {
					if strings.Contains(m.Text, "<@") {
						t.Errorf("message %d mentioned: %q", i, m.Text)
					}
					continue
				}
				if !strings.HasPrefix(m.Text, prefix+"\n") {
					t.Errorf("message %d text = %q, want prefix %q", i, m.Text, prefix)
				}
			}
		})
	}
}
