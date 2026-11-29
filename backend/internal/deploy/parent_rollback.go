package deploy

import (
	"slices"
	"time"
)

// 戻しを親に反映するメソッド
//   - 失敗したデプロイの親と、戻し先のデプロイの親の両方に書く。どれも、同じ値で何度呼んでも同じ結果になる (再試行とイベントの順の入れ替わりで、見え方が変わらないようにする)

// ApplyRollbackStarted は、失敗したデプロイの親に、戻し始めたことを反映する。変わったかどうかを返す
//   - 戻し先の版 (to) を残し、状態をロールバック中に進める (失敗が先に届いていれば、失敗のまま)
func (p *Parent) ApplyRollbackStarted(to string) bool {
	changed := setString(&p.RollbackTo, to)
	return p.advance(StatusRollingBack) || changed
}

// ApplyRolledBack は、失敗したデプロイの親に、戻り終わったことを反映する。変わったかどうかを返す
//   - 戻り終わったなら、デプロイは失敗している。失敗のイベントより先に処理しても同じ見え方になるよう、状態を失敗に進める
//   - 戻り終わった時刻は、最初に反映したものを残す
func (p *Parent) ApplyRolledBack(to string, at time.Time) bool {
	changed := setString(&p.RollbackTo, to)
	changed = p.advance(StatusFailed) || changed
	if !p.RolledBackAt.IsZero() || at.IsZero() {
		return changed
	}
	p.RolledBackAt = at.UTC().Truncate(time.Second)
	return true
}

// ApplyRollbackArrived は、戻し先のデプロイの親に、失敗したデプロイ (from) から戻ってきたことを反映する。変わったかどうかを返す
//   - 戻ってきた回数は、失敗したデプロイの ID の重なりのない並びの長さで数える (同じ戻しを 2 回数えないようにする)
//   - 最後に戻ってきた時刻は、遅いほうを残す
//   - 状態は変えない (戻し先の親は、完了のまま)
func (p *Parent) ApplyRollbackArrived(from string, at time.Time) bool {
	changed := false
	if from != "" && !slices.Contains(p.RollbacksFrom, from) {
		// 読み出した親と並びを共有しないよう、複製してから足す
		p.RollbacksFrom = append(slices.Clone(p.RollbacksFrom), from)
		slices.Sort(p.RollbacksFrom)
		changed = true
	}
	at = at.UTC().Truncate(time.Second)
	if at.IsZero() || !at.After(p.LastRollbackAt) {
		return changed
	}
	p.LastRollbackAt = at
	return true
}
