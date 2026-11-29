package purchase

import (
	"encoding/json"
	"net/http"
	"time"
	"uuid"

	"github.com/tamaco489/amber/backend/internal/server"
)

// processingTime は、購入の処理にかかる時間の代わりに待つ時間 (サーバー側)
//   - ALB の登録解除の遅延 (30 秒) より長くし、古いタスクを止める途中で、処理中のリクエストが切られる場面を作る
//   - ALB のアイドルタイムアウト (60 秒) より短くし、デプロイしていないときは 200 を返せるようにする
const processingTime = 45 * time.Second

// 購入の本文の大きさの上限
const maxBody = 1 << 20

// Handle は、購入を受け付ける (POST /v1/purchases)
//   - 本文が JSON のオブジェクトでなければ、待たずに 400 を返す
//   - processingTime だけ待ってから、購入の ID と版を返す。待つ処理は sleep で受ける (テストで本当に待たないため)
//   - 応答には、成功でも失敗でも version を入れる (新旧が混ざったときに、どちらの版が返したかを数えるため)
//
// 待つ間に r.Context() を見ない。利用者との接続が切れても最後まで処理し、アクセスログに 200 を残す。
// 利用者には ALB の 502 が返ったのに、アプリは処理を終えた (200)、という食い違いが起きるかを確かめるため。
func Handle(version string, sleep func(time.Duration)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			server.WriteJSON(w, http.StatusBadRequest, &errorResponse{Error: "body must be a JSON object", Version: version})
			return
		}

		sleep(processingTime)

		server.WriteJSON(w, http.StatusOK, &response{
			PurchaseID: uuid.New().String(),
			Version:    version,
		})
	}
}
