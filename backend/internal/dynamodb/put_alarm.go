package dynamodb

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ddb "github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

// PutAlarm は、ALARM の親の投稿を、条件を付けずに書く (同じアラームの前の親は置き換える)
//   - 書くのは、ALARM の親を作る手順と、OK で親を解消する手順だけで、どちらも手順の印で 1 回に絞るため、楽観ロックは使わない
func (s *Store) PutAlarm(ctx context.Context, p *alarm.Parent, now time.Time) error {
	_, err := s.client.PutItem(ctx, &ddb.PutItemInput{
		TableName: aws.String(s.table),
		Item:      alarmToItem(p, now),
	})
	if err != nil {
		return fmt.Errorf("put alarm %s: %w", p.Name, err)
	}
	return nil
}
