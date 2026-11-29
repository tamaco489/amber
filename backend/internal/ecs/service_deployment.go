package ecs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsecs "github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/tamaco489/amber/backend/internal/deploy"
)

// ErrNotFound は、イベントのデプロイに当たるサービスデプロイが見つからないこと
var ErrNotFound = errors.New("service deployment not found")

// サービスデプロイの一覧の引き方
//   - 1 ページの件数は、上限の 100 件にする
//   - 並び順がドキュメントに書かれていないため、決めたページ数まで探す
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ListServiceDeployments.html
const (
	pageSize = 100
	maxPages = 5
)

// ECS のイベントの deploymentId の先頭
const deploymentIDPrefix = "ecs-svc/"

// parseEvent は、ECS のイベントから、サービスの ARN と、デプロイ ID の数字 (サービスリビジョンの ID と同じ) を取り出す
func parseEvent(ev *deploy.Event) (*serviceARN, string, error) {
	svc, err := parseServiceARN(ev.ServiceARN)
	if err != nil {
		return nil, "", err
	}
	revisionID, ok := strings.CutPrefix(ev.DeploymentID, deploymentIDPrefix)
	if !ok || revisionID == "" {
		return nil, "", fmt.Errorf("unexpected deployment id: %q", ev.DeploymentID)
	}
	return svc, revisionID, nil
}

// deploymentID は、サービスリビジョンの ARN から、ECS のイベントの deploymentId (ecs-svc/<ID>) を組む。ARN が空なら空
func deploymentID(revisionARN string) string {
	id := lastSegment(revisionARN)
	if id == "" {
		return ""
	}
	return deploymentIDPrefix + id
}

// findServiceDeployment は、対象のサービスリビジョンの ID が revisionID のサービスデプロイを一覧から探し、その ARN を返す
//   - 見つからなければ ErrNotFound を返す
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ListServiceDeployments.html
func (c *Client) findServiceDeployment(ctx context.Context, svc *serviceARN, revisionID string) (string, error) {
	var found string
	err := c.listServiceDeployments(ctx, svc, nil, func(deployments []types.ServiceDeploymentBrief) bool {
		found = matchServiceDeployment(deployments, revisionID)
		return found != ""
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("%s%s of %s: %w", deploymentIDPrefix, revisionID, svc.arn, ErrNotFound)
	}
	return found, nil
}

// listServiceDeployments は、サービスのサービスデプロイを、決めたページ数まで 1 ページずつ fn に渡す
//   - statuses が空でなければ、その状態のものだけを一覧する
//   - fn が true を返したら、そこで止める
func (c *Client) listServiceDeployments(ctx context.Context, svc *serviceARN, statuses []types.ServiceDeploymentStatus, fn func([]types.ServiceDeploymentBrief) bool) error {
	in := &awsecs.ListServiceDeploymentsInput{
		Cluster:    aws.String(svc.cluster),
		Service:    aws.String(svc.arn),
		Status:     statuses,
		MaxResults: aws.Int32(pageSize),
	}
	for range maxPages {
		out, err := c.api.ListServiceDeployments(ctx, in)
		if err != nil {
			return fmt.Errorf("list service deployments of %s: %w", svc.arn, err)
		}
		if fn(out.ServiceDeployments) || out.NextToken == nil {
			return nil
		}
		in.NextToken = out.NextToken
	}
	return nil
}

// matchServiceDeployment は、対象のサービスリビジョンの ID が revisionID のサービスデプロイを探し、その ARN を返す。無ければ空
//   - サービスリビジョンの ARN: arn:aws:ecs:<region>:<account>:service-revision/<cluster>/<service>/<ID>
//   - サービスデプロイの ARN: arn:aws:ecs:<region>:<account>:service-deployment/<cluster>/<service>/<ID>
//
// DOC: https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_ServiceDeploymentBrief.html
func matchServiceDeployment(deployments []types.ServiceDeploymentBrief, revisionID string) string {
	for _, d := range deployments {
		if lastSegment(aws.ToString(d.TargetServiceRevisionArn)) != revisionID {
			continue
		}
		return aws.ToString(d.ServiceDeploymentArn)
	}
	return ""
}

// lastSegment は、ARN の最後の / より後ろを返す
func lastSegment(arn string) string {
	i := strings.LastIndex(arn, "/")
	return arn[i+1:]
}
