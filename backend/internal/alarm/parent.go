package alarm

import (
	"net/url"
	"time"
)

// Parent は、ALARM の親の投稿と、それを組み立て直すのに要る値
//   - アラームの名前ごとに 1 つだけ持つ。新しい ALARM が届くと、新しい親で置き換える
//   - chat.update は本文をまるごと置き換えるため、書き換えるたびに、ここから組み立て直す
type Parent struct {
	Name       string    // アラームの名前
	TS         string    // 親の投稿の ts
	Channel    string    // 投稿したチャンネルの ID
	Region     string    // アラームのリージョン
	Reason     string    // ALARM になった理由
	AlarmedAt  time.Time // ALARM になった時刻
	ResolvedAt time.Time // OK に戻った時刻 (戻るまではゼロ値)
	ResolvedBy string    // OK に戻ったことを書いた、OK のイベントの ID
}

// NewParent は、ALARM のイベントから、まだ投稿していない親を組み立てる
func NewParent(ev *Event, channel string) *Parent {
	return &Parent{
		Name:      ev.Name,
		Channel:   channel,
		Region:    ev.Region,
		Reason:    ev.Reason,
		AlarmedAt: ev.Time.UTC().Truncate(time.Second),
	}
}

// Resolved は、OK に戻ったか
func (p *Parent) Resolved() bool {
	return !p.ResolvedAt.IsZero()
}

// OpenFor は、OK のイベント ev で、この親を解消してよいか
//   - まだ解消していないか、ev 自身が解消したとき (再試行で、書き換えをやり直すとき) に true
func (p *Parent) OpenFor(ev *Event) bool {
	return !p.Resolved() || p.ResolvedBy == ev.ID
}

// Resolve は、OK のイベントで、親を解消した形にする
func (p *Parent) Resolve(ev *Event) {
	p.ResolvedAt = ev.Time.UTC().Truncate(time.Second)
	p.ResolvedBy = ev.ID
}

// ConsoleURL は、CloudWatch のコンソールの、アラームのページの URL を返す。リージョンが分からなければ空
func (p *Parent) ConsoleURL() string {
	if p.Region == "" {
		return ""
	}
	return "https://" + p.Region + ".console.aws.amazon.com/cloudwatch/home?region=" + url.QueryEscape(p.Region) +
		"#alarmsV2:alarm/" + url.PathEscape(p.Name)
}
