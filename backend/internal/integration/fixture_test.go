package integration_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// テストで使う値
const (
	testChannel    = "C0TEST"
	testService    = "prd-amber-api"
	testDeployment = "ecs-svc/1234567890"
	testServiceARN = "arn:aws:ecs:ap-northeast-1:111122223333:service/prd-amber/prd-amber-api"
	testTaskDef    = "arn:aws:ecs:ap-northeast-1:111122223333:task-definition/prd-amber-api:7"
	testRunURL     = "https://github.com/tamaco489/amber/actions/runs/1"
	testParentTS   = "1700000000.000001"
	testECSURL     = "https://ap-northeast-1.console.aws.amazon.com/ecs/v2/clusters/prd-amber/services/prd-amber-api/deployments/abc?region=ap-northeast-1"
)

// testServiceDeployment は、testDeployment のサービスデプロイ (対象のサービスリビジョンの ID が、デプロイ ID の数字と同じ)
var testServiceDeployment = types.ServiceDeploymentBrief{
	ServiceDeploymentArn:     aws.String("arn:aws:ecs:ap-northeast-1:111122223333:service-deployment/prd-amber/prd-amber-api/abc"),
	TargetServiceRevisionArn: aws.String("arn:aws:ecs:ap-northeast-1:111122223333:service-revision/prd-amber/prd-amber-api/1234567890"),
}

// testTime は、テストのイベントの時刻 (JST では 2026-11-23 11:12:30)
var testTime = time.Date(2026, 11, 23, 2, 12, 30, 0, time.UTC)

// startedEvent は、cd-backend の Deployment Started のイベントを作る
func startedEvent(id string, pushed bool) events.CloudWatchEvent {
	return startedEventOf(id, testDeployment, "v3", pushed)
}

// startedEventOf は、デプロイ ID が deploymentID、バージョンが version の、cd-backend の Deployment Started のイベントを作る
func startedEventOf(id, deploymentID, version string, pushed bool) events.CloudWatchEvent {
	pushedText := "false"
	if pushed {
		pushedText = "true"
	}
	return events.CloudWatchEvent{
		ID:         id,
		Source:     deploy.StartedSource,
		DetailType: deploy.StartedDetailType,
		Time:       testTime,
		Detail: mustJSON(map[string]string{
			"version":        version,
			"deploymentId":   deploymentID,
			"taskDefinition": testTaskDef,
			"pushed":         pushedText,
			"actor":          "tamaco489",
			"runUrl":         testRunURL,
		}),
	}
}

// ecsEvent は、ECS の ECS Deployment State Change のイベントを作る
func ecsEvent(id, eventName, reason string) events.CloudWatchEvent {
	return ecsEventOf(id, testDeployment, eventName, reason)
}

// ecsEventOf は、デプロイ ID が deploymentID の、ECS の ECS Deployment State Change のイベントを作る
func ecsEventOf(id, deploymentID, eventName, reason string) events.CloudWatchEvent {
	return events.CloudWatchEvent{
		ID:         id,
		Source:     deploy.ECSSource,
		DetailType: deploy.ECSDetailType,
		Time:       testTime,
		Resources:  []string{testServiceARN},
		Detail: mustJSON(map[string]string{
			"eventType":    "INFO",
			"eventName":    eventName,
			"deploymentId": deploymentID,
			"updatedAt":    testTime.Format(time.RFC3339),
			"reason":       reason,
		}),
	}
}

// よく使うイベント
var (
	evStarted    = startedEvent("ev-started", true)
	evInProgress = ecsEvent("ev-in-progress", deploy.ECSInProgress, "ECS deployment ecs-svc/1234567890 in progress.")
	evRollback   = ecsEvent("ev-rollback", deploy.ECSInProgress, "ECS deployment circuit breaker: rolling back to deploymentId ecs-svc/111.")
	evCompleted  = ecsEvent("ev-completed", deploy.ECSCompleted, "ECS deployment ecs-svc/1234567890 completed.")
	evFailed     = ecsEvent("ev-failed", deploy.ECSFailed, "ECS deployment circuit breaker: task failed to start.")
)

// アラームのテストで使う値
const (
	testAlertChannel = "C0ALERT"
	testAlarmURL     = "https://ap-northeast-1.console.aws.amazon.com/cloudwatch/home?region=ap-northeast-1#alarmsV2:alarm/prd-amber-api-target-5xx"
	testAlarmReason  = "Threshold Crossed: 1 out of the last 1 datapoints [12.5 (23/11/26 02:11:00)] was greater than or equal to the threshold (5.0) (minimum 1 datapoint for OK -> ALARM transition)."
	testOKReason     = "Threshold Crossed: 1 out of the last 1 datapoints [0.0 (23/11/26 02:16:00)] was not greater than or equal to the threshold (5.0) (minimum 1 datapoint for ALARM -> OK transition)."
)

// alarmRawEvent は、AWS のドキュメントの例と同じ形の、CloudWatch Alarm State Change の生のイベント (JSON) を読む
//   - EventBridge から Lambda に届く形のまま、events.CloudWatchEvent に読み込む
//
// DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html
func alarmRawEvent(t *testing.T, id, at, previous, state, reason string) events.CloudWatchEvent {
	t.Helper()
	body := `{
  "version": "0",
  "id": "` + id + `",
  "detail-type": "CloudWatch Alarm State Change",
  "source": "aws.cloudwatch",
  "account": "111122223333",
  "time": "` + at + `",
  "region": "ap-northeast-1",
  "resources": ["arn:aws:cloudwatch:ap-northeast-1:111122223333:alarm:prd-amber-api-target-5xx"],
  "detail": {
    "alarmName": "prd-amber-api-target-5xx",
    "configuration": {"description": "Rate (%) of 5xx responses from the api targets. Used to roll back ECS deployments.", "metrics": []},
    "previousState": {"reason": "previous", "timestamp": "2026-11-23T02:00:00.000+0000", "value": "` + previous + `"},
    "state": {"reason": "` + reason + `", "timestamp": "2026-11-23T02:12:30.123+0000", "value": "` + state + `"}
  }
}`
	var ev events.CloudWatchEvent
	if err := json.Unmarshal([]byte(body), &ev); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return ev
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
