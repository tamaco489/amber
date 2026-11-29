package ecs

import (
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// テストで使う値
const (
	testServiceARN = "arn:aws:ecs:ap-northeast-1:111122223333:service/prd-amber/prd-amber-api"
	testDeployment = "ecs-svc/1234567890"
)

// 戻し始めた時刻と、戻り終わった時刻
var (
	testStartedAt  = time.Date(2026, 11, 29, 17, 25, 18, 0, time.UTC)
	testFinishedAt = time.Date(2026, 11, 29, 17, 26, 0, 0, time.UTC)
)

// サービスデプロイとサービスリビジョンの ARN の先頭
const (
	serviceDeploymentARNPrefix = "arn:aws:ecs:ap-northeast-1:111122223333:service-deployment/prd-amber/prd-amber-api/"
	serviceRevisionARNPrefix   = "arn:aws:ecs:ap-northeast-1:111122223333:service-revision/prd-amber/prd-amber-api/"
)

// brief は、対象のサービスリビジョンの ID が revisionID、ID が id のサービスデプロイを作る
func brief(revisionID, id string) types.ServiceDeploymentBrief {
	return types.ServiceDeploymentBrief{
		ServiceDeploymentArn:     aws.String(serviceDeploymentARNPrefix + id),
		TargetServiceRevisionArn: aws.String(serviceRevisionARNPrefix + revisionID),
	}
}

// detail は、対象のサービスリビジョンの ID が revisionID、ID が id のサービスデプロイの詳細を作る
//   - rollbackTo が空でなければ、そのサービスリビジョンへの戻し (始めた時刻を含む) を付ける
//   - 戻し終わった (ROLLBACK_SUCCESSFUL) ときは、終わった時刻を付ける
func detail(revisionID, id, rollbackTo string, status types.ServiceDeploymentStatus) types.ServiceDeployment {
	d := types.ServiceDeployment{
		ServiceDeploymentArn:  aws.String(serviceDeploymentARNPrefix + id),
		TargetServiceRevision: &types.ServiceRevisionSummary{Arn: aws.String(serviceRevisionARNPrefix + revisionID)},
		Status:                status,
	}
	if rollbackTo != "" {
		d.Rollback = &types.Rollback{ServiceRevisionArn: aws.String(serviceRevisionARNPrefix + rollbackTo), StartedAt: aws.Time(testStartedAt)}
	}
	if status == types.ServiceDeploymentStatusRollbackSuccessful {
		d.FinishedAt = aws.Time(testFinishedAt)
	}
	return d
}

// details は、サービスデプロイの詳細を、ARN ごとの対応にする
func details(ds ...types.ServiceDeployment) map[string]types.ServiceDeployment {
	m := map[string]types.ServiceDeployment{}
	for _, d := range ds {
		m[aws.ToString(d.ServiceDeploymentArn)] = d
	}
	return m
}
