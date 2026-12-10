# infra の plan の承認

[English](./plan-approval.md) | [日本語](./plan-approval.ja.md)

[ドキュメント一覧](../README.ja.md)に戻る。

`ci-infra` の plan は、PR のブランチの Terraform を、AWS の読み取りの権限 (plan のロール) で動かし、結果を PR にコメントします。
Claude (`claude[bot]`) などリポジトリの持ち主のほかが書いたコードの plan は、承認者の要る environment (`infra-plan-claude`) で止め、人が中身を見てから流します。
リポジトリの持ち主の PR の plan は、承認なしで動きます。

## なぜ止めるか

- plan は、data source、output、`external` のデータソースなど、PR のコードを AWS の読み取りの権限つきで動かします
- プロンプトインジェクションで誘導されたコードが動くと、読める情報が公開の PR のコメントに出ます
- 秘密の値の読み取りは、plan のロールで拒否しています (`infra/modules/github_oidc/plan.tf` の `deny_secret_reads`)。それでも、リソースの設定などは読めるため、知らないコードは動かす前に人が見ます

## 判定

`infra-plan-gate` のジョブが、承認なしで流すかを決めます。次の**すべて**がリポジトリの持ち主のときだけ、承認なしの `infra-plan` が動きます。1 つでも違えば、承認ありの `infra-plan-approval` が動きます。

| 見るもの                      | 値                                                                | 拾う場面                                                 |
| ----------------------------- | ----------------------------------------------------------------- | -------------------------------------------------------- |
| PR の作者                     | `github.event.pull_request.user.login`                            | Claude が PR を作ったとき                                |
| 実行を起こした人              | `github.actor`                                                    | Claude が PR のブランチに push したとき (人の PR を含む) |
| この試行を起こした人          | `github.triggering_actor`                                         | ほかの人が re-run したとき                               |
| head のブランチに push した人 | リポジトリのアクティビティ (`GET /repos/{owner}/{repo}/activity`) | 下を参照                                                 |

- head のブランチに push した人で拾う場面
  - Claude が push したブランチから、人が PR を作ったとき
  - Claude が push したあとに、人が push したとき

- push した人は、push に使った token の持ち主として記録されます。Claude の GitHub App の token なら `claude[bot]` です
- コミットの作者 (author / committer) は、push する側が自由に書けるため、判定に使いません
- アクティビティが 1 件も無いときは、push した人を確かめられないため、承認を求めます。読み取りに失敗したときは、`infra-plan-gate` が失敗し、どちらの plan も動きません
- 判定は、PR のコードを checkout せずに、`ci-infra.yaml` の中で行います。claude-code-action の FAQ では、Claude の GitHub App は `.github/workflows/` を書き換えられないとされています。書き換えられたとしても、Claude が起こした実行は、plan のロールの `actor_id` の条件で、承認なしの形ではロールを引き受けられません

### 参考 (判定)

- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#github-context>
- DOC: <https://docs.github.com/en/rest/repos/repos#list-repository-activities>
- DOC: <https://github.com/anthropics/claude-code-action/blob/main/docs/faq.md>

## ジョブの分け方

- `infra-plan` (承認なし) と `infra-plan-approval` (承認あり) は、同じ手順を流します。手順は YAML のアンカーで 1 か所に書いています
- environment の名前を式で空にしたときに、environment なしとして扱われるかは、公式に書かれていません。そのため、1 つのジョブで environment を付け外しせず、ジョブを分けています
- `infra-plan-approval` は、承認されるまで runner に送られず、OIDC のトークンも発行されません。30 日承認されないと、失敗になります
- 同じ PR に push すると、承認待ちの古い実行は打ち切られます (`concurrency`)

### 参考 (ジョブの分け方)

- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idenvironment>
- DOC: <https://github.blog/changelog/2025-09-18-actions-yaml-anchors-and-non-public-workflow-templates/>
- DOC: <https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/control-deployments>

## plan のロールの信頼の条件

ジョブが environment を参照すると、OIDC のトークンの `sub` は `pull_request` の形ではなく、environment の形になります。plan のロール (`prd-amber-github-actions-plan`) は、次の 2 つの形を信頼します。

| ジョブ                | `sub`                                    | ほかの条件                                |
| --------------------- | ---------------------------------------- | ----------------------------------------- |
| `infra-plan`          | `<prefix>:pull_request`                  | `actor_id` (持ち主) と `job_workflow_ref` |
| `infra-plan-approval` | `<prefix>:environment:infra-plan-claude` | `job_workflow_ref`                        |

- `<prefix>` は、ID を含む immutable subject の形 (`repo:<owner>@<owner_id>/<repo>@<repo_id>`) で、`terraform.tfvars` の `github_oidc_sub_prefix` です
- `job_workflow_ref` は、どちらも `<owner>/<repo>/.github/workflows/ci-infra.yaml@refs/pull/*` です。environment を付けても ref は変わりません
- `actor_id` の条件で、Claude などが起こした実行は、ワークフローを書き換えても承認なしの形ではロールを引き受けられません。値は `terraform.tfvars` の `github_plan_actor_id` (`gh api users/<login> --jq .id`) です
- environment の名前は、`ci-infra.yaml` と `infra/modules/github_oidc/locals.tf` の `plan_approval_environment` で合わせます

### 参考 (plan のロールの信頼の条件)

- DOC: <https://docs.github.com/en/actions/reference/security/oidc>
- DOC: <https://docs.github.com/en/rest/actions/oidc#get-the-customization-template-for-an-oidc-subject-claim-for-a-repository>
- DOC: <https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_iam-condition-keys.html>

## environment の設定

`Settings` → `Environments` で、`infra-plan-claude` を作ります。

| 項目                                                       | 値                                                                   |
| ---------------------------------------------------------- | -------------------------------------------------------------------- |
| 名前                                                       | `infra-plan-claude`                                                  |
| Required reviewers                                         | リポジトリの持ち主                                                   |
| Prevent self-review                                        | 外す (持ち主が re-run したときにも、持ち主が承認できるようにする)    |
| Allow administrators to bypass configured protection rules | 外す (承認を飛ばして流せないようにする)                              |
| Deployment branches and tags                               | `No restriction` (`pull_request` の ref は `refs/pull/<番号>/merge`) |
| Wait timer、secrets、variables                             | 入れない                                                             |

> [!IMPORTANT]
> **`ci-infra.yaml` の変更をマージする前に、environment を作ります。** ワークフローが、存在しない environment を参照すると、その名前で保護の規則の無い environment が作られ、承認なしで流れます。

### 参考 (environment の設定)

- DOC: <https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments>
- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments>

## 承認のしかた

1. PR の `Files changed` で、Claude が書いた Terraform を読む。`data`、`output`、`external`、`provider` の追加と、モジュールの外から読むファイルを特に見る
2. PR の Checks、または Actions の実行の画面で、`Review deployments` から `infra-plan-claude` を選び、`Approve and deploy` を押す
3. 中身が怪しいときは `Reject` を押す。plan は動かず、AWS の認証情報も発行されません

## 入れる順番

1. GitHub で environment `infra-plan-claude` を作る (上の設定)
2. plan のロールの信頼の条件を apply する (`just infra::apply prd`)
3. ワークフローの変更をマージする

- 2 と 3 は、どちらが先でも、持ち主の PR の plan は落ちません。持ち主の PR は、これまでどおり `pull_request` の形の `sub` を使い、`actor_id` も持ち主のためです
- 2 より先に 3 をマージすると、その間の Claude の PR の plan は、承認しても AWS の認証で失敗します (environment の形の `sub` をまだ信頼していないため)
