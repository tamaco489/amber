package alarm

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

// CloudWatch のアラームの状態の変化のイベント
//
// DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html
const (
	Source     = "aws.cloudwatch"
	DetailType = "CloudWatch Alarm State Change"
)

// ErrUnsupported は、通知の対象ではないイベント (通知しない状態の変化)
var ErrUnsupported = errors.New("unsupported alarm event")

// Event は、届いたイベントを、通知に使う形に直したもの
type Event struct {
	ID            string    // EventBridge のイベントの ID (再試行で同じイベントが届いたことを見分ける)
	Kind          Kind      // 通知の種類
	Name          string    // アラームの名前
	State         State     // 今の状態
	PreviousState State     // 前の状態
	Reason        string    // 今の状態になった理由 (detail.state.reason)
	Region        string    // アラームのリージョン (コンソールのリンクに使う)
	Time          time.Time // イベントの時刻
}

// stateDetail は、detail.state と detail.previousState
//   - timestamp は RFC 3339 でない形 (2019-10-02T17:04:40.989+0000) のため読まず、時刻はイベントの time を使う
type stateDetail struct {
	Value  State  `json:"value"`
	Reason string `json:"reason"`
}

// detail は、CloudWatch Alarm State Change の detail のうち、通知に使うもの
//
// DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html
type detail struct {
	AlarmName     string      `json:"alarmName"`
	State         stateDetail `json:"state"`
	PreviousState stateDetail `json:"previousState"`
}

// IsEvent は、CloudWatch のアラームの状態の変化のイベントか
func IsEvent(raw events.CloudWatchEvent) bool {
	return raw.Source == Source && raw.DetailType == DetailType
}

// ParseEvent は、EventBridge のイベントを Event に直す
//   - 通知しない状態の変化は ErrUnsupported を返す
func ParseEvent(raw events.CloudWatchEvent) (*Event, error) {
	if raw.ID == "" {
		return nil, errors.New("event has no id")
	}
	if !IsEvent(raw) {
		return nil, fmt.Errorf("%w: %s / %s", ErrUnsupported, raw.Source, raw.DetailType)
	}

	var d detail
	if err := json.Unmarshal(raw.Detail, &d); err != nil {
		return nil, fmt.Errorf("decode %s detail: %w", raw.DetailType, err)
	}
	if d.AlarmName == "" {
		return nil, fmt.Errorf("alarm event %s has no alarmName", raw.ID)
	}

	kind, ok := kindOf(d.State.Value, d.PreviousState.Value)
	if !ok {
		return nil, fmt.Errorf("%w: %s -> %s", ErrUnsupported, d.PreviousState.Value, d.State.Value)
	}

	return &Event{
		ID:            raw.ID,
		Kind:          kind,
		Name:          d.AlarmName,
		State:         d.State.Value,
		PreviousState: d.PreviousState.Value,
		Reason:        d.State.Reason,
		Region:        raw.Region,
		Time:          raw.Time,
	}, nil
}
