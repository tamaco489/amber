package dynamodb

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	ddb "github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

// GetAlarm は、強い整合性で、アラームの名前 name の ALARM の親の投稿を読む。無ければ nil を返す
func (s *Store) GetAlarm(ctx context.Context, name string) (*alarm.Parent, error) {
	out, err := s.client.GetItem(ctx, &ddb.GetItemInput{
		TableName:      aws.String(s.table),
		Key:            alarmKey(name),
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, fmt.Errorf("get alarm %s: %w", name, err)
	}
	if len(out.Item) == 0 {
		return nil, nil
	}
	return alarmFromItem(name, out.Item)
}
