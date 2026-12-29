package main

import (
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/tamaco489/amber/backend/internal/checkout"
	"github.com/tamaco489/amber/backend/internal/failmode"
	"github.com/tamaco489/amber/backend/internal/health"
	"github.com/tamaco489/amber/backend/internal/purchase"
	"github.com/tamaco489/amber/backend/internal/server"
)

// partialFailEvery は、-fail-partial の版が 500 を返す間隔 (5 回に 1 回 = 20%)
const partialFailEvery = 5

// newHandlers は、ルートに並べるハンドラーを、版の名前と動きから組み立てる
//   - -fail-health の版は、/health だけを 500 を返すものに差し替える。ほかのパスは、ふつうに返す
//   - -fail-500 の版は、/ と注文の確定を 500 を返すものに差し替える。/health は、ふつうに 200 を返す
//   - -fail-partial の版は、/ と注文の確定を、一部だけ 500 を返すもので包む。/health は、ふつうに 200 を返す
func newHandlers(version string, mode failmode.Mode, logger *slog.Logger) *server.Handlers {
	h := &server.Handlers{
		Health:   health.Check,
		Version:  health.Version(version),
		Checkout: checkout.Handle(version),
		Purchase: purchase.Handle(version, time.Sleep),
	}
	switch mode {
	case failmode.Health:
		h.Health = health.FailingCheck(version, logger)
	case failmode.Fail500:
		h.Version = fail500(version, logger)
		h.Checkout = fail500(version, logger)
	case failmode.Partial:
		h.Version = failPartial(version, logger, h.Version)
		h.Checkout = failPartial(version, logger, h.Checkout)
	}
	return h
}

// fail500 は、どのリクエストにも 500 を返し続ける
//   - 版の名前が -fail-500 で終わるときに、/ と注文の確定の代わりに使う (internal/failmode)
//   - 起動もヘルスチェックも通るが、実際のリクエストで 5xx を返す版を作り、ターゲットの 5xx のアラームで元の版に戻すかを確かめるため
//   - アクセスログのミドルウェア (internal/server) の内側に置かれるため、アクセスログにも status 500 が出る
//   - アプリの不具合ではなく、わざと返したと分かるように、返すたびにアクセスログとは別に ERROR のログを 1 行出す
func fail500(version string, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logger.Error("returning 500 on purpose",
			"mode", failmode.Fail500,
			"method", r.Method,
			"path", r.URL.Path,
			"version", version,
		)
		http.Error(w, "fail-500: this version returns 500 on purpose", http.StatusInternalServerError)
	}
}

// failPartial は、partialFailEvery 回に 1 回だけ 500 を返し、残りは next に渡す
//   - 版の名前が -fail-partial で終わるときに、/ と注文の確定を包む (internal/failmode)
//   - 新しい版に流す割合が小さいうちは 5xx のアラームが鳴らない版を作り、どの割合で元の版に戻るかを確かめるため
//   - ランダムではなく回数で決める。割合が揺れて、しきい値より低いはずの段階でもアラームが鳴るのを避けるため
//   - 回数は、包んだハンドラーごと、プロセス (タスク) ごとに数える
func failPartial(version string, logger *slog.Logger, next http.HandlerFunc) http.HandlerFunc {
	var count atomic.Uint64
	return func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1)%partialFailEvery != 0 {
			next(w, r)
			return
		}
		logger.Error("returning 500 on purpose",
			"mode", failmode.Partial,
			"method", r.Method,
			"path", r.URL.Path,
			"version", version,
		)
		http.Error(w, "fail-partial: this version returns 500 on purpose for some requests", http.StatusInternalServerError)
	}
}
