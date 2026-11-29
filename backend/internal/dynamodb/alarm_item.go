package dynamodb

import (
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/tamaco489/amber/backend/internal/alarm"
)

// alarmToItem は、ALARM の親の投稿をテーブルのアイテムにする
func alarmToItem(p *alarm.Parent, now time.Time) map[string]types.AttributeValue {
	item := alarmKey(p.Name)
	str := func(name, v string) {
		if v == "" {
			return
		}
		item[name] = &types.AttributeValueMemberS{Value: v}
	}
	str("ts", p.TS)
	str("channel", p.Channel)
	str("region", p.Region)
	str("reason", p.Reason)
	str("resolved_by", p.ResolvedBy)
	timeAttr := func(name string, t time.Time) {
		if t.IsZero() {
			return
		}
		str(name, t.UTC().Format(time.RFC3339))
	}
	timeAttr("alarmed_at", p.AlarmedAt)
	timeAttr("resolved_at", p.ResolvedAt)
	item["expires_at"] = unix(now.Add(itemTTL))
	return item
}

// alarmFromItem は、テーブルのアイテムから ALARM の親の投稿を組み立てる
func alarmFromItem(name string, item map[string]types.AttributeValue) (*alarm.Parent, error) {
	str := func(attr string) string {
		v, ok := item[attr].(*types.AttributeValueMemberS)
		if !ok {
			return ""
		}
		return v.Value
	}

	p := &alarm.Parent{
		Name:       name,
		TS:         str("ts"),
		Channel:    str("channel"),
		Region:     str("region"),
		Reason:     str("reason"),
		ResolvedBy: str("resolved_by"),
	}

	for attr, dst := range map[string]*time.Time{
		"alarmed_at":  &p.AlarmedAt,
		"resolved_at": &p.ResolvedAt,
	} {
		t, err := parseTime(str(attr))
		if err != nil {
			return nil, fmt.Errorf("alarm %s: %s: %w", name, attr, err)
		}
		*dst = t
	}
	return p, nil
}
