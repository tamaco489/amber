package ecs

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsecs "github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// DescribeServiceDeployments に 1 回で渡せる ARN の数の上限
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_DescribeServiceDeployments.html
const describeBatchSize = 20

// 戻している・戻し終わったサービスデプロイの状態
//   - 戻しが失敗したもの (ROLLBACK_FAILED) は含めない
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ServiceDeployment.html
var rollbackStatuses = []types.ServiceDeploymentStatus{
	types.ServiceDeploymentStatusRollbackRequested,
	types.ServiceDeploymentStatusRollbackInProgress,
	types.ServiceDeploymentStatusRollbackSuccessful,
}

// describeServiceDeployments は、サービスデプロイの詳細を、上限の数ずつ分けて読む
//   - 読めなかったもの (応答の failures) は飛ばす
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_DescribeServiceDeployments.html
func (c *Client) describeServiceDeployments(ctx context.Context, arns []string) ([]types.ServiceDeployment, error) {
	var out []types.ServiceDeployment
	for len(arns) > 0 {
		n := min(len(arns), describeBatchSize)
		res, err := c.api.DescribeServiceDeployments(ctx, &awsecs.DescribeServiceDeploymentsInput{ServiceDeploymentArns: arns[:n]})
		if err != nil {
			return nil, fmt.Errorf("describe service deployments: %w", err)
		}
		out = append(out, res.ServiceDeployments...)
		arns = arns[n:]
	}
	return out, nil
}

// toRollback は、失敗したデプロイのサービスデプロイから、戻しを組む。戻していなければ nil
//   - 失敗したデプロイの ID は、サービスデプロイの対象のサービスリビジョン、戻し先の ID は rollback.serviceRevisionArn から組む
//     (サービスリビジョンの ID が、ECS のイベントの deploymentId の数字と同じため。DeploymentURL と同じ対応)
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_Rollback.html
func toRollback(d *types.ServiceDeployment) *deploy.Rollback {
	if d.Rollback == nil || d.TargetServiceRevision == nil {
		return nil
	}
	from := deploymentID(aws.ToString(d.TargetServiceRevision.Arn))
	to := deploymentID(aws.ToString(d.Rollback.ServiceRevisionArn))
	if from == "" || to == "" {
		return nil
	}

	rb := &deploy.Rollback{
		From:      from,
		To:        to,
		Done:      d.Status == types.ServiceDeploymentStatusRollbackSuccessful,
		StartedAt: aws.ToTime(d.Rollback.StartedAt),
	}
	if rb.Done {
		rb.FinishedAt = aws.ToTime(d.FinishedAt)
	}
	return rb
}
