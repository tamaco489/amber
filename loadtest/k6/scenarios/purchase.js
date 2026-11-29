// 処理に時間のかかる購入の API に一定の RPS で送り続け、デプロイ中の失敗の種類と新旧の版ごとの件数を数える
//   - 処理中のリクエストが、いつも何件かある状態を作る。古いタスクが止められたとき、処理中のリクエストが切られるかを見るため
//   - 数え方は availability と同じ (失敗は種類ごと、成功は古い版か新しい版か。lib/count.js)。購入の応答も {"version": ...} を持つ
//   - 古い版は setup で GET / を 1 回送って読み、繰り返しに渡す。読めなければ試験を始めずに止める (lib/old-version.js)
//   - 1 件でも失敗すれば閾値を超え、k6 は 99 で終わる
//   - 渡す値 (BASE_URL、RATE、DURATION、TIMEOUT) は lib/config.js。TIMEOUT は justfile の purchase から 90s を渡す
import { duration, rate } from "../lib/config.js";
import { countResponse } from "../lib/count.js";
import { buildThresholds } from "../lib/metrics.js";
import { readOldVersion } from "../lib/old-version.js";
import { postPurchase } from "../lib/purchase.js";

// 購入の API が応答を返すまでの時間 (秒。サーバー側の処理の時間)
//   - backend の purchase の processingTime と合わせる
const processingSeconds = 45;

// 前もって作る VU の数は「1 回の繰り返しの時間 × RPS + ゆとり」を目安にする
//   - 1 回の繰り返しは POST 1 件で、45 秒ほどかかる。同時に処理中になる件数は 45 × RPS (2 RPS なら 90)
//   - ゆとりは、その 1 割 (最低 10)。回線の遅れなどで、45 秒を少し超える分を受ける
//   - 途中で VU を足すと結果がゆがむため、maxVUs は小さなゆとり (10) にとどめる
//   - それでも足りない分は dropped_iterations に出て、閾値で失敗になる
// DOC: https://grafana.com/docs/k6/latest/using-k6/scenarios/concepts/arrival-rate-vu-allocation/
const inFlight = Math.ceil(processingSeconds * rate);
const preAllocatedVUs = inFlight + Math.max(Math.ceil(inFlight * 0.1), 10);

// constant-arrival-rate は、応答の速さに関係なく、決めた RPS で送り続ける
//   - gracefulStop は、duration が過ぎたあと、処理中の繰り返しが終わるのを待つ時間 (既定は 30 秒)
//   - 既定のままだと、最後の 45 秒に送った分が応答の前に打ち切られる。TIMEOUT (90 秒) より長くし、応答を待ちきる
// DOC: https://grafana.com/docs/k6/latest/using-k6/scenarios/executors/constant-arrival-rate/
// DOC: https://grafana.com/docs/k6/latest/using-k6/scenarios/concepts/graceful-stop/
export const options = {
  scenarios: {
    purchase: {
      executor: "constant-arrival-rate",
      rate: rate,
      timeUnit: "1s",
      duration: duration,
      preAllocatedVUs: preAllocatedVUs,
      maxVUs: preAllocatedVUs + 10,
      gracefulStop: "120s",
    },
  },
  thresholds: buildThresholds(),
};

// setup の戻り値は JSON にできる値だけを渡せる。各 VU は写しを受け取る
// DOC: https://grafana.com/docs/k6/latest/using-k6/test-lifecycle/
export function setup() {
  return { oldVersion: readOldVersion() };
}

export default function (data) {
  countResponse(postPurchase(), data.oldVersion);
}
