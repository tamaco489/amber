package purchase

import (
	"time"
)

// fakeSleep は、待たずに、待つように頼まれた時間を覚える
type fakeSleep struct {
	calls []time.Duration // 頼まれた時間 (呼ばれた順)
}

func (f *fakeSleep) sleep(d time.Duration) {
	f.calls = append(f.calls, d)
}
