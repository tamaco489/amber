package alarm

import (
	"encoding/json"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

// テストで使う値
const (
	testAlarmName = "prd-amber-api-target-5xx"
	testRegion    = "ap-northeast-1"
	testReason    = "Threshold Crossed: 1 out of the last 1 datapoints [12.5 (23/11/26 02:11:00)] was greater than or equal to the threshold (5.0)."
)

// testTime は、テストのイベントの時刻 (JST では 2026-11-23 11:12:30)
var testTime = time.Date(2026, 11, 23, 2, 12, 30, 0, time.UTC)

// rawEvent は、状態が previous から state に変わった、CloudWatch Alarm State Change のイベントを作る
func rawEvent(id string, previous, state State) events.CloudWatchEvent {
	return events.CloudWatchEvent{
		ID:         id,
		Source:     Source,
		DetailType: DetailType,
		Region:     testRegion,
		Time:       testTime,
		Detail: mustJSON(map[string]any{
			"alarmName":     testAlarmName,
			"state":         map[string]string{"value": string(state), "reason": testReason, "timestamp": "2026-11-23T02:12:30.123+0000"},
			"previousState": map[string]string{"value": string(previous), "reason": "previous", "timestamp": "2026-11-23T02:00:00.000+0000"},
		}),
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
