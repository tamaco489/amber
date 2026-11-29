package dynamodb

import (
	"errors"
	"testing"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

func TestStorePutAlarm(t *testing.T) {
	tests := map[string]struct {
		err     error
		wantErr bool
	}{
		"条件を付けずに書く": {},
		"書けなければエラーを返す": {
			err:     errors.New("throttled"),
			wantErr: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			db := &fakeAPI{err: tt.err}
			err := New(db, "table").PutAlarm(t.Context(), &alarm.Parent{Name: testAlarmName, TS: testParentTS}, testTime)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if key := keyOf(db.lastPut.Item); key != "alarm#"+testAlarmName {
				t.Errorf("key = %q, want alarm#%s", key, testAlarmName)
			}
			if db.lastPut.ConditionExpression != nil {
				t.Errorf("condition = %q, want none", *db.lastPut.ConditionExpression)
			}
		})
	}
}
