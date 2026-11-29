package dynamodb

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

func TestAlarmItemRoundTrip(t *testing.T) {
	tests := map[string]*alarm.Parent{
		"ALARM のままの親": {
			Name:      testAlarmName,
			TS:        testParentTS,
			Channel:   "C0ALERT",
			Region:    "ap-northeast-1",
			Reason:    "Threshold Crossed",
			AlarmedAt: testTime,
		},
		"OK に戻った親": {
			Name:       testAlarmName,
			TS:         testParentTS,
			Channel:    "C0ALERT",
			Region:     "ap-northeast-1",
			Reason:     "Threshold Crossed",
			AlarmedAt:  testTime,
			ResolvedAt: testTime.Add(5 * time.Minute),
			ResolvedBy: "ev-ok",
		},
	}

	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			item := alarmToItem(want, testTime)
			if got := keyOf(item); got != "alarm#"+testAlarmName {
				t.Errorf("pk = %q", got)
			}
			exp := item["expires_at"].(*types.AttributeValueMemberN).Value
			if wantExp := testTime.Add(3 * 24 * time.Hour).Unix(); exp != strconv.FormatInt(wantExp, 10) {
				t.Errorf("expires_at = %s, want %d", exp, wantExp)
			}

			got, err := alarmFromItem(testAlarmName, item)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("alarm = %+v, want %+v", got, want)
			}
		})
	}
}

func TestAlarmFromItemBadTime(t *testing.T) {
	item := alarmKey(testAlarmName)
	item["alarmed_at"] = &types.AttributeValueMemberS{Value: "yesterday"}

	got, err := alarmFromItem(testAlarmName, item)
	if err == nil {
		t.Fatal("want an error")
	}
	if got != nil {
		t.Errorf("alarm = %+v, want nil", got)
	}
}
