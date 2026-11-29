package ecs

import (
	"context"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// RollbackFrom は、失敗したデプロイ (イベントのデプロイ) からの戻しを返す。まだ戻し始めていなければ nil
//   - イベントのデプロイのサービスデプロイを一覧から探し (ListServiceDeployments)、詳細の rollback を読む (DescribeServiceDeployments)
//   - サービスデプロイが見つからなければ ErrNotFound を返す
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_DescribeServiceDeployments.html
func (c *Client) RollbackFrom(ctx context.Context, ev *deploy.Event) (*deploy.Rollback, error) {
	svc, revisionID, err := parseEvent(ev)
	if err != nil {
		return nil, err
	}
	arn, err := c.findServiceDeployment(ctx, svc, revisionID)
	if err != nil {
		return nil, err
	}

	deployments, err := c.describeServiceDeployments(ctx, []string{arn})
	if err != nil {
		return nil, err
	}
	for i := range deployments {
		if rb := toRollback(&deployments[i]); rb != nil {
			return rb, nil
		}
	}
	return nil, nil
}
