package ecs

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// RollbacksTo は、イベントのデプロイを戻し先にした戻し (戻している・戻し終わったもの) を返す。無ければ nil
//   - 戻しのイベント (進行中で reason が rolling back) と完了のイベントは、戻し先のデプロイ ID しか持たないため、
//     戻している・戻し終わったサービスデプロイを一覧し (ListServiceDeployments の status)、rollback.serviceRevisionArn が戻し先のものを探す
//   - 同じ版に何度も戻ったときは、前の戻しも返す (同じ戻しを 2 回通知しないのは、呼ぶ側の手順の印で防ぐ)
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ListServiceDeployments.html
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_DescribeServiceDeployments.html
func (c *Client) RollbacksTo(ctx context.Context, ev *deploy.Event) ([]*deploy.Rollback, error) {
	svc, _, err := parseEvent(ev)
	if err != nil {
		return nil, err
	}

	var arns []string
	err = c.listServiceDeployments(ctx, svc, rollbackStatuses, func(deployments []types.ServiceDeploymentBrief) bool {
		for _, d := range deployments {
			arns = append(arns, aws.ToString(d.ServiceDeploymentArn))
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	if len(arns) == 0 {
		return nil, nil
	}

	deployments, err := c.describeServiceDeployments(ctx, arns)
	if err != nil {
		return nil, err
	}
	var out []*deploy.Rollback
	for i := range deployments {
		rb := toRollback(&deployments[i])
		if rb == nil || rb.To != ev.DeploymentID {
			continue
		}
		out = append(out, rb)
	}
	return out, nil
}
