#!/usr/bin/env bash
# 購入に一定の RPS で送り続け、失敗の種類と新旧の版ごとの件数を出す (just loadtest::purchase から呼ぶ)
#   - csv を渡したときだけ、1 件ごとの記録 (時刻、値、タグ) を --out csv でそのパスに書く
#     - パスは、just を実行したディレクトリーからの相対か絶対のパスで、tmp/k6/logs/ の下に限る (それ以外は k6 を動かす前に止める)
#     - k6 はコンテナで動くため、tmp/k6/logs/ をコンテナの /work/tmp/k6/logs にマウントし、/work からの同じ相対パスに書く
#     - 書き出し先のディレクトリーが無ければ作る
#   - 1 件でも失敗すれば、k6 は 99 で終わる。この終了コードをそのまま返す
# DOC: https://grafana.com/docs/k6/latest/results-output/real-time/csv/
#
# 使い方: scripts/purchase.sh <リポジトリのルート> <just を実行したディレクトリー> <k6 のイメージ> <送り先の URL> <RPS> <時間> <タイムアウト> <csv のパス (空なら書かない)>
set -euo pipefail

if [ "$#" -ne 8 ]; then
    echo "usage: $0 <root> <invocation_dir> <k6_image> <base_url> <rate> <duration> <timeout> <csv>" >&2
    exit 1
fi

root="$1"
invocation_dir="$2"
k6_image="$3"
base_url="$4"
rate="$5"
duration="$6"
timeout="$7"
csv="$8"

# k6 のスクリプトは、このファイルから見た ../k6 に置く
k6_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/../k6" && pwd)"

mounts=()
out=()
if [[ -n "$csv" ]]; then
    if [[ "$csv" != /* ]]; then
        csv="$invocation_dir/$csv"
    fi
    if [[ "/$csv/" == */../* || "/$csv/" == */./* ]]; then
        echo "csv のパスに . と .. は使えない: $csv" >&2
        exit 1
    fi
    if [[ "$csv" != "$root/tmp/k6/logs/"?* ]]; then
        echo "csv のパスは tmp/k6/logs/ の下にする: $csv" >&2
        exit 1
    fi
    mkdir -p "$(dirname "$csv")"
    mounts=(-v "$root/tmp/k6/logs:/work/tmp/k6/logs" -w /work)
    out=(--out "csv=${csv#"$root/"}")
fi

docker run --rm -i \
    --add-host=host.docker.internal:host-gateway \
    -v "$k6_dir:/k6:ro" \
    ${mounts[@]+"${mounts[@]}"} \
    "$k6_image" run \
    -e BASE_URL="$base_url" \
    -e RATE="$rate" \
    -e DURATION="$duration" \
    -e TIMEOUT="$timeout" \
    ${out[@]+"${out[@]}"} \
    /k6/scenarios/purchase.js
