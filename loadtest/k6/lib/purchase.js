// 購入 (POST /v1/purchases) を 1 件送り、応答を返す
//   - 本文は空のオブジェクト ({}) にする。購入の API は中身を見ず、JSON のオブジェクトかだけを確かめる
//   - JSON の本文は、文字列にしたうえで Content-Type も付ける (オブジェクトのまま渡すとフォームの形で送られる)
//   - 応答を待つ上限 (timeout) は、justfile から渡す TIMEOUT (lib/config.js)。理由は justfile の purchase に書く
// DOC: https://grafana.com/docs/k6/latest/javascript-api/k6-http/post/
// DOC: https://grafana.com/docs/k6/latest/javascript-api/k6-http/params/
import http from "k6/http";

import { baseUrl, timeout } from "./config.js";

export function postPurchase() {
  return http.post(`${baseUrl}/v1/purchases`, JSON.stringify({}), {
    headers: { "Content-Type": "application/json" },
    tags: { name: "purchase" },
    timeout: timeout,
  });
}
