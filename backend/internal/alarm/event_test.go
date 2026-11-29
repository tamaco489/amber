package alarm

import (
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestParseEvent(t *testing.T) {
	tests := map[string]struct {
		raw     events.CloudWatchEvent
		want    *Event
		wantErr error // errors.Is で比べるエラー (nil で、エラーにならないことを確かめる)
		anyErr  bool  // 種類を問わず、エラーになるか
	}{
		"OK から ALARM になった": {
			raw: rawEvent("ev-alarm", StateOK, StateAlarm),
			want: &Event{
				ID: "ev-alarm", Kind: KindAlarm, Name: testAlarmName, State: StateAlarm, PreviousState: StateOK,
				Reason: testReason, Region: testRegion, Time: testTime,
			},
		},
		"データ不足から ALARM になった": {
			raw: rawEvent("ev-alarm", StateInsufficientData, StateAlarm),
			want: &Event{
				ID: "ev-alarm", Kind: KindAlarm, Name: testAlarmName, State: StateAlarm, PreviousState: StateInsufficientData,
				Reason: testReason, Region: testRegion, Time: testTime,
			},
		},
		"ALARM から OK に戻った": {
			raw: rawEvent("ev-ok", StateAlarm, StateOK),
			want: &Event{
				ID: "ev-ok", Kind: KindOK, Name: testAlarmName, State: StateOK, PreviousState: StateAlarm,
				Reason: testReason, Region: testRegion, Time: testTime,
			},
		},
		"データ不足から OK になったのは、通知しない": {
			raw:     rawEvent("ev-ok", StateInsufficientData, StateOK),
			wantErr: ErrUnsupported,
		},
		"OK からデータ不足になったのは、通知しない": {
			raw:     rawEvent("ev-insufficient", StateOK, StateInsufficientData),
			wantErr: ErrUnsupported,
		},
		"アラームのイベントでなければ、通知しない": {
			raw:     events.CloudWatchEvent{ID: "x", Source: "aws.ecs", DetailType: "ECS Deployment State Change", Detail: []byte(`{}`)},
			wantErr: ErrUnsupported,
		},
		"イベントの ID が無ければエラーを返す": {
			raw:    events.CloudWatchEvent{Source: Source, DetailType: DetailType, Detail: []byte(`{}`)},
			anyErr: true,
		},
		"アラームの名前が無ければエラーを返す": {
			raw:    events.CloudWatchEvent{ID: "x", Source: Source, DetailType: DetailType, Detail: []byte(`{"state":{"value":"ALARM"}}`)},
			anyErr: true,
		},
		"detail が JSON でなければエラーを返す": {
			raw:    events.CloudWatchEvent{ID: "x", Source: Source, DetailType: DetailType, Detail: []byte(`"x"`)},
			anyErr: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := ParseEvent(tt.raw)
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.anyErr && err == nil {
				t.Fatal("want an error")
			}
			if tt.wantErr == nil && !tt.anyErr && err != nil {
				t.Fatalf("err = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("event = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestIsEvent(t *testing.T) {
	tests := map[string]struct {
		raw  events.CloudWatchEvent
		want bool
	}{
		"アラームの状態の変化": {
			raw:  events.CloudWatchEvent{Source: Source, DetailType: DetailType},
			want: true,
		},
		"ECS のデプロイの状態の変化": {
			raw: events.CloudWatchEvent{Source: "aws.ecs", DetailType: "ECS Deployment State Change"},
		},
		"アラームの設定の変化": {
			raw: events.CloudWatchEvent{Source: Source, DetailType: "CloudWatch Alarm Configuration Change"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := IsEvent(tt.raw); got != tt.want {
				t.Errorf("IsEvent = %t, want %t", got, tt.want)
			}
		})
	}
}
