package dynamodb

import (
	"errors"
	"testing"

	ddb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestStoreGetAlarm(t *testing.T) {
	tests := map[string]struct {
		db       *fakeAPI
		wantTS   string // 読めた親の ts
		wantErr  bool
		wantNone bool // nil を返すか
	}{
		"親があれば読む": {
			db: &fakeAPI{getOut: &ddb.GetItemOutput{Item: map[string]types.AttributeValue{
				keyAttr: &types.AttributeValueMemberS{Value: "alarm#" + testAlarmName},
				"ts":    &types.AttributeValueMemberS{Value: testParentTS},
			}}},
			wantTS: testParentTS,
		},
		"親が無ければ nil を返す": {
			db:       &fakeAPI{getOut: &ddb.GetItemOutput{}},
			wantNone: true,
		},
		"読めなければエラーを返す": {
			db:       &fakeAPI{err: errors.New("throttled")},
			wantErr:  true,
			wantNone: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := New(tt.db, "table").GetAlarm(t.Context(), testAlarmName)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if (got == nil) != tt.wantNone {
				t.Fatalf("alarm = %+v, want nil: %t", got, tt.wantNone)
			}
			if got != nil && (got.TS != tt.wantTS || got.Name != testAlarmName) {
				t.Errorf("alarm = %+v", got)
			}
		})
	}
}
