package dynamodb

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

func TestParentItemRoundTrip(t *testing.T) {
	tests := map[string]*deploy.Parent{
		"完了した親": {
			DeploymentID:     testDeployment,
			TS:               testParentTS,
			Channel:          testChannel,
			Service:          testService,
			Status:           deploy.StatusCompleted,
			Version:          "v3",
			Actor:            "tamaco489",
			RunURL:           testRunURL,
			TaskDefinition:   testTaskDef,
			ECSDeploymentURL: "https://ap-northeast-1.console.aws.amazon.com/ecs/v2/clusters/prd-amber/services/prd-amber-api/deployments/abc?region=ap-northeast-1",
			CompletedAt:      testTime,
			Rev:              4,
		},
		"戻り終わった、失敗したデプロイの親": {
			DeploymentID: testDeployment,
			TS:           testParentTS,
			Status:       deploy.StatusFailed,
			Version:      "v4",
			RollbackTo:   "v3",
			RolledBackAt: testTime,
			Rev:          5,
		},
		"戻ってきた、戻し先のデプロイの親": {
			DeploymentID:   testDeployment,
			TS:             testParentTS,
			Status:         deploy.StatusCompleted,
			CompletedAt:    testTime.Add(-time.Hour),
			RollbacksFrom:  []string{"ecs-svc/111", "ecs-svc/222"},
			LastRollbackAt: testTime,
			Rev:            6,
		},
	}

	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			item := parentToItem(want, testTime)
			if got := keyOf(item); got != "deployment#"+testDeployment {
				t.Errorf("pk = %q", got)
			}
			exp := item["expires_at"].(*types.AttributeValueMemberN).Value
			if wantExp := testTime.Add(3 * 24 * time.Hour).Unix(); exp != strconv.FormatInt(wantExp, 10) {
				t.Errorf("expires_at = %s, want %d", exp, wantExp)
			}

			got, err := parentFromItem(testDeployment, item)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("parent = %+v, want %+v", got, want)
			}
		})
	}
}

func TestParentFromItemSortsRollbacksFrom(t *testing.T) {
	item := parentKey(testDeployment)
	item["rollbacks_from"] = &types.AttributeValueMemberSS{Value: []string{"ecs-svc/222", "ecs-svc/111"}}

	got, err := parentFromItem(testDeployment, item)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ecs-svc/111", "ecs-svc/222"}; !reflect.DeepEqual(got.RollbacksFrom, want) {
		t.Errorf("rollbacks_from = %v, want %v", got.RollbacksFrom, want)
	}
}
