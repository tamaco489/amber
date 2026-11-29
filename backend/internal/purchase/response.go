package purchase

// response は、購入を受け付けたときの応答
type response struct {
	PurchaseID string `json:"purchase_id"` // 購入の ID (UUID)
	Version    string `json:"version"`     // 処理した版
}

// errorResponse は、購入を受け付けなかったときの応答
type errorResponse struct {
	Error   string `json:"error"`   // 受け付けなかった理由
	Version string `json:"version"` // 処理した版
}
