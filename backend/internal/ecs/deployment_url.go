package ecs

import (
	"context"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// DeploymentURL は、ECS のイベントのデプロイの、ECS のコンソールのデプロイのページの URL を返す
//   - サービスの ARN (ECS のイベントの resources[0]) から、クラスターを取り出して ListServiceDeployments を呼ぶ
//   - 見つからなければ ErrNotFound を返す
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ListServiceDeployments.html
func (c *Client) DeploymentURL(ctx context.Context, ev *deploy.Event) (string, error) {
	svc, revisionID, err := parseEvent(ev)
	if err != nil {
		return "", err
	}
	arn, err := c.findServiceDeployment(ctx, svc, revisionID)
	if err != nil {
		return "", err
	}
	return consoleURL(svc, lastSegment(arn)), nil
}
