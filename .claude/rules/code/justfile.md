# justfile の書き方

直下と各領域 (`backend/`、`infra/`、`loadtest/`、`.github/`) の `justfile` に適用する。

## レシピは短く書く

- レシピの中身は、1 つのコマンドを呼ぶだけにする (長い引数を行を分けて書くのはよい。目安は数行)
- 次のものを含む処理は、その領域の `scripts/` のシェル (`<領域>/scripts/<名前>.sh`) に切り出し、レシピはそれを呼ぶだけにする
  - 条件分岐 (`if`、`case`)、ループ
  - シェルの変数や配列の組み立て
  - 引数の検査 (パスの形、値の範囲など)
- shebang のレシピ (`#!/usr/bin/env bash`) と `[script]` のレシピは使わない。シェルのファイルに切り出す
  - シェルのファイルは、エディターと shellcheck でそのまま検査できるため
- 例外: just の式 (`if` と `error()`) で、引数から値を 1 つ選ぶだけなら、レシピに書いてよい (例: `loadtest/justfile` の `target` から送り先の URL を選ぶ)。just がレシピを動かす前に評価し、シェルを通らないため

### 既存の例

| レシピ                    | 呼ぶシェル                       |
| ------------------------- | -------------------------------- |
| `just backend::push`      | `backend/scripts/push.sh`        |
| `just backend::gopls`     | `backend/scripts/gopls-check.sh` |
| `just infra::allow-my-ip` | `infra/scripts/allow-my-ip.sh`   |
| `just loadtest::purchase` | `loadtest/scripts/purchase.sh`   |

### 参考 (レシピは短く書く)

- DOC: <https://just.systems/man/en/shebang-recipes.html>
- DOC: <https://just.systems/man/en/script-recipes.html>
- DOC: <https://just.systems/man/en/conditional-expressions.html>

## シェルのファイルの書き方

- 置き場所は、レシピのある領域の `scripts/` にする。`scripts/` には、シェルのスクリプトだけを置く
  - ほかの言語のファイルは置かない。k6 の JS は `loadtest/k6/` に置く
  - ワークフローが呼ぶもの (`.github/workflows/scripts/`) と、スキルが使うもの (`.claude/skills/*/scripts/`) は、この規約の対象外
- 先頭に、何をするか、どのレシピから呼ぶか、使い方 (`# 使い方: scripts/<名前>.sh <引数> ...`) を書く (例: `backend/scripts/push.sh`)
- `set -euo pipefail` を付け、引数の数を確かめてから使う。足りなければ使い方を出して 1 で終わる
- 値はレシピから引数で渡す。just の値 (`justfile_directory()`、`invocation_directory()` など) が要るときも、引数で渡す
  - 空白を含みうる値は、レシピの側で `quote()` で囲む
- レシピの振る舞い (引数、終了コード) は、シェルに切り出しても変えない。中のコマンドの終了コード (k6 の 99 など) を、そのまま返す
- 実行の権限 (`chmod +x`) を付けてコミットする

### 参考 (シェルのファイルの書き方)

- DOC: <https://just.systems/man/en/functions.html>
- DOC: <https://www.shellcheck.net/wiki/>
