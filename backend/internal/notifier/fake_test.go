package notifier

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/tamaco489/amber/backend/internal/alarm"
	"github.com/tamaco489/amber/backend/internal/deploy"
	"github.com/tamaco489/amber/backend/internal/dynamodb"
	"github.com/tamaco489/amber/backend/internal/ecs"
	"github.com/tamaco489/amber/backend/internal/slack"
)

// ================================================================================
// Slack の差し替え
// ================================================================================

type reaction struct {
	channel string // チャンネルの ID
	ts      string // スタンプを付けた投稿の ts
	name    string // スタンプの名前
}

type fakeSlack struct {
	mu        sync.Mutex
	seq       int             // 投稿の ts の連番
	posts     []slack.Message // chat.postMessage で送ったもの
	updates   []slack.Message // chat.update で送ったもの
	reactions []reaction      // reactions.add で付けたもの
	failures  map[string]int  // メソッドの名前ごとに、次の n 回を失敗させる
	failWith  error           // 失敗させるときのエラー (nil なら決まった文言)
}

func (f *fakeSlack) fail(method string) error {
	if f.failures[method] == 0 {
		return nil
	}
	f.failures[method]--
	if f.failWith != nil {
		return f.failWith
	}
	return fmt.Errorf("fake %s failure", method)
}

func (f *fakeSlack) PostMessage(_ context.Context, msg slack.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail("chat.postMessage"); err != nil {
		return "", err
	}
	f.seq++
	f.posts = append(f.posts, msg)
	return fmt.Sprintf("1700000000.%06d", f.seq), nil
}

func (f *fakeSlack) UpdateMessage(_ context.Context, msg slack.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail("chat.update"); err != nil {
		return err
	}
	f.updates = append(f.updates, msg)
	return nil
}

func (f *fakeSlack) GetPermalink(_ context.Context, channel, ts string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail("chat.getPermalink"); err != nil {
		return "", err
	}
	return "https://example.slack.com/archives/" + channel + "/p" + ts, nil
}

func (f *fakeSlack) AddReaction(_ context.Context, channel, ts, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail("reactions.add"); err != nil {
		return err
	}
	f.reactions = append(f.reactions, reaction{channel: channel, ts: ts, name: name})
	return nil
}

// thread は、ts の投稿のスレッドへの返信
func (f *fakeSlack) thread(ts string) []slack.Message {
	var out []slack.Message
	for _, m := range f.posts {
		if m.ThreadTS == ts {
			out = append(out, m)
		}
	}
	return out
}

// parents は、スレッドの外への投稿 (親の投稿)
func (f *fakeSlack) parents() []slack.Message {
	return f.postsWhere(false)
}

// replies は、スレッドへの返信
func (f *fakeSlack) replies() []slack.Message {
	return f.postsWhere(true)
}

// postsWhere は、スレッドへの返信か (threaded) で、投稿を絞り込む
func (f *fakeSlack) postsWhere(threaded bool) []slack.Message {
	var out []slack.Message
	for _, m := range f.posts {
		if (m.ThreadTS != "") == threaded {
			out = append(out, m)
		}
	}
	return out
}

// ================================================================================
// DynamoDB の差し替え (dynamodb.Store と同じ条件で動く)
// ================================================================================

type fakeStep struct {
	leaseUntil time.Time // 処理中の印の期限
	done       bool      // 済んだ印
}

type fakeStore struct {
	mu      sync.Mutex
	lease   time.Duration            // 手順の印の期限
	steps   map[string]*fakeStep     // 手順のキーごとの記録
	parents map[string]deploy.Parent // デプロイ ID ごとの親の投稿
	alarms  map[string]alarm.Parent  // アラームの名前ごとの ALARM の親の投稿
	putErrs int                      // PutAlarm を、次の n 回だけ失敗させる
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		lease:   dynamodb.DefaultLeaseTime,
		steps:   map[string]*fakeStep{},
		parents: map[string]deploy.Parent{},
		alarms:  map[string]alarm.Parent{},
	}
}

func (s *fakeStore) GetAlarm(_ context.Context, name string) (*alarm.Parent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.alarms[name]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (s *fakeStore) PutAlarm(_ context.Context, p *alarm.Parent, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.putErrs > 0 {
		s.putErrs--
		return fmt.Errorf("fake %s failure", "PutAlarm")
	}
	s.alarms[p.Name] = *p
	return nil
}

func (s *fakeStore) Claim(_ context.Context, key string, now time.Time) (dynamodb.ClaimResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.steps[key]
	if !ok {
		st = &fakeStep{}
		s.steps[key] = st
	}
	if st.done {
		return dynamodb.ClaimDone, nil
	}
	if !st.leaseUntil.IsZero() && !st.leaseUntil.Before(now) {
		return dynamodb.ClaimBusy, nil
	}
	st.leaseUntil = now.Add(s.lease)
	return dynamodb.ClaimAcquired, nil
}

func (s *fakeStore) Done(_ context.Context, key string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps[key] = &fakeStep{done: true}
	return nil
}

func (s *fakeStore) Release(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.steps[key]; ok {
		st.leaseUntil = time.Time{}
	}
	return nil
}

func (s *fakeStore) GetParent(_ context.Context, deploymentID string) (*deploy.Parent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.parents[deploymentID]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (s *fakeStore) PutParent(_ context.Context, p *deploy.Parent, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.parents[p.DeploymentID]
	if p.Rev <= 1 && ok || p.Rev > 1 && (!ok || cur.Rev != p.Rev-1) {
		return dynamodb.ErrConflict
	}
	s.parents[p.DeploymentID] = *p
	return nil
}

// ================================================================================
// ECS の差し替え
// ================================================================================

type fakeECS struct {
	mu          sync.Mutex
	url         string             // DeploymentURL が返す URL
	err         error              // DeploymentURL が返すエラー
	notFound    int                // 先頭の n 回は ecs.ErrNotFound を返す (サービスデプロイがまだ出ていない)
	calls       int                // DeploymentURL を呼んだ回数
	from        *deploy.Rollback   // RollbackFrom が返す戻し
	to          []*deploy.Rollback // RollbacksTo が返す戻し
	rollbackErr error              // RollbackFrom と RollbacksTo が返すエラー
}

func (f *fakeECS) RollbackFrom(_ context.Context, _ *deploy.Event) (*deploy.Rollback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rollbackErr != nil {
		return nil, f.rollbackErr
	}
	return f.from, nil
}

func (f *fakeECS) RollbacksTo(_ context.Context, _ *deploy.Event) ([]*deploy.Rollback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rollbackErr != nil {
		return nil, f.rollbackErr
	}
	return f.to, nil
}

func (f *fakeECS) DeploymentURL(_ context.Context, _ *deploy.Event) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls <= f.notFound {
		return "", ecs.ErrNotFound
	}
	if f.err != nil {
		return "", f.err
	}
	return f.url, nil
}
