# main のルールセット

[English](./main-ruleset.md) | [日本語](./main-ruleset.ja.md)

[ドキュメント一覧](../README.ja.md) に戻る。

`main` への push で動くワークフロー (`cd-notifier` など) があり、公開リポジトリのため、`main` に入る変更は必ず PR を通します。
GitHub のルールセットで、`main` への直接の push、force push、ブランチの削除を止めます。管理者も含め、バイパスできる人は置きません。

## 設定の内容

定義は [`.github/rulesets/main.json`](../../.github/rulesets/main.json) に置き、これを正とします。画面で変更したら、JSON にも反映します。

| 項目             | 値                                                              |
| ---------------- | --------------------------------------------------------------- |
| 名前             | `main`                                                          |
| 対象             | ブランチ (`target: branch`)、既定のブランチ (`~DEFAULT_BRANCH`) |
| ルール           | `pull_request` / `non_fast_forward` / `deletion`                |
| 承認の数         | `0` (`required_approving_review_count`)                         |
| 有効化           | `active`                                                        |
| バイパスできる人 | なし (`bypass_actors: []`)                                      |

- `pull_request`: `main` への変更は PR のマージだけで入れる。持ち主 1 人のリポジトリで、自分の PR は承認できないため、承認の数は `0` にする
- `non_fast_forward`: force push を禁止する
- `deletion`: ブランチの削除を禁止する
- 必須のステータスチェック (`required_status_checks`) は入れません。CI のワークフローは変えたパスで絞って動くため、PR によっては必須のチェックが動かず、マージできなくなります

API の仕様: [Rules for a repository (GitHub 公式)](https://docs.github.com/en/rest/repos/rules)

## 作る・更新する

リポジトリの管理者が手元で実行します。

```sh
# 作る
gh api -X POST repos/tamaco489/amber/rulesets --input .github/rulesets/main.json

# 更新する (JSON を変えたとき)
id=$(gh api repos/tamaco489/amber/rulesets --jq '.[] | select(.name == "main") | .id')
gh api -X PUT "repos/tamaco489/amber/rulesets/${id}" --input .github/rulesets/main.json
```

## 確かめる

### 1. ルールセットが有効になっている

```sh
id=$(gh api repos/tamaco489/amber/rulesets --jq '.[] | select(.name == "main") | .id')
gh api "repos/tamaco489/amber/rulesets/${id}" \
  --jq '{name, target, enforcement, conditions, rules, bypass_actors, current_user_can_bypass}'
```

`enforcement` が `active`、`bypass_actors` が `[]`、管理者で実行したときの `current_user_can_bypass` が `never` なら想定どおりです。

### 2. main への直接の push が止まる

```sh
gh api repos/tamaco489/amber/rules/branches/main --jq '.[].type'
```

`pull_request`、`non_fast_forward`、`deletion` が並べば、`main` に効いています。
`main` に直接 push すると、`GH013: Repository rule violations found` で拒否されます。

### 3. PR はこれまでどおりマージできる

次の PR を、いつもどおり画面か `gh pr merge` でマージします。承認なしでマージできれば想定どおりです。
