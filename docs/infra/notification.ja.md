# デプロイの Slack への通知

[English](./notification.md) | [日本語](./notification.ja.md)

[ドキュメント一覧](../README.ja.md) に戻る。

デプロイの状態の変化を、Slack のチャンネル `#amber-prd-deploy` に投稿します。
5xx の割合のアラーム `prd-amber-api-target-5xx` の状態の変化は、アラート用のチャンネル `#amber-prd-alert` に投稿します (下の「アラームの通知」)。
EventBridge のルールがイベントを拾い、通知の Lambda (`backend/cmd/notifier`) を呼びます。Lambda は Slack の Web API を呼び、1 回のデプロイの通知を 1 つのスレッドにまとめます。
定義は `infra/modules/notification/` にあります。

1. ECS と `cd-backend` がデプロイのイベントを、CloudWatch がアラームのイベントを、default のイベントバスに送る
2. EventBridge のルール (デプロイの 4 本と、アラームの 1 本) が拾い、イベントをそのまま Lambda `prd-amber-notification` に渡す (非同期の呼び出し)
3. Lambda が、Slack の `chat.postMessage` (親と返信)、`chat.update` (親の書き換え)、`reactions.add` (スタンプ)、`chat.getPermalink` (投稿へのリンク) を呼ぶ
4. 失敗したものは、SQS の DLQ (デッドレターキュー) `prd-amber-notification-dlq` に入る (ルールが Lambda に届けられなかったときと、Lambda が再試行しても失敗したときの両方)

## 通知する内容

| 通知                         | 出どころ                                                        |
| ---------------------------- | --------------------------------------------------------------- |
| デプロイを始めた             | `cd-backend` が `update-service` のあとに送るイベント           |
| デプロイの進行中・完了・失敗 | ECS の `ECS Deployment State Change` (サービス `prd-amber-api`) |

- ECS が送るのは `SERVICE_DEPLOYMENT_IN_PROGRESS`、`SERVICE_DEPLOYMENT_COMPLETED`、`SERVICE_DEPLOYMENT_FAILED` の 3 つです
- **ロールバックは専用のイベントがありません。** ロールバックも `SERVICE_DEPLOYMENT_IN_PROGRESS` で届き、違いは `reason` だけです (例: `ECS deployment circuit breaker: rolling back to deploymentId ...`)。Lambda が `reason` を見て、ロールバックとして扱います
- `reason` は説明文で、文面が変わることがあります。そのため、ルールの絞り込みには使いません

仕様: [Amazon ECS service deployment state change events (AWS 公式)](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/ecs_service_deployment_events.html)

## スレッドのまとめ方

デプロイ ID (`ecs-svc/...`) ごとに、親の投稿を 1 つ作り、以降の通知はそのスレッドに返信します。

| 届いたイベント        | スレッドへの返信                                                              | 親の投稿                                                                    |
| --------------------- | ----------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| 最初のイベント        | (下の行と同じ)                                                                | 作る (黒、`Deploying`)                                                      |
| デプロイを始めた      | `Deploy started` (同じタグの流し直しなら `Redeploy`)                          | バージョン、起動した人、タスク定義、実行のリンクを埋める                    |
| 進行中                | `Deployment in progress` (黄)                                                 | 変えない                                                                    |
| 進行中 (ロールバック) | `Rollback started` (赤。下の「ロールバック」のとおり、出さないことがあります) | 変えない (イベントは戻し先のデプロイ ID を持ち、戻し先の親は完了済みのため) |
| 完了                  | `Deployment completed` (緑)                                                   | 緑、`Completed`。完了した時刻を足し、スタンプ `:white_check_mark:` を付ける |
| 失敗                  | `Deployment failed` (赤)                                                      | 赤、`Failed`。スタンプ `:x:` を付ける                                       |

- 親を作るのは、最初に届いたイベントです。ECS は `update-service` の時点で進行中のイベントを出すため、多くの場合、開始より進行中が先に届きます。そのときの親の見出しには、開始が届くまでバージョンが入りません
- 親の状態は進む方向にだけ変わります (完了のあとに遅れて届いた進行中で、`Deploying` に戻りません)
- 親の `ts` と、手順 (親の作成、返信、書き換え、スタンプ) ごとの済んだ印を、DynamoDB のテーブルに残します。再試行で同じイベントが届いても、同じ返信は 2 回付きません
- 本文は Lambda が組み立てるため、`reason` などの値に `"` が入っても壊れません

## ロールバック

デプロイが失敗し、ECS が前の版に戻すとき (サーキットブレーカー)、ECS は新しいデプロイを作りません。戻し先 (前の版。例: `v8`) の元のデプロイを進め直します。戻しのイベント (`reason` に `rolling back` がある `SERVICE_DEPLOYMENT_IN_PROGRESS` と、そのあとの `SERVICE_DEPLOYMENT_COMPLETED`) が持つのは、失敗したデプロイではなく戻し先のデプロイ ID です。戻しを失敗したデプロイの側に書けるときは、戻し先のスレッドには返信しません (`Rollback started` と `Deployment completed` を出しません)。戻っただけなのに、新しくデプロイに成功したように読めるためです。

赤の `Failed to deploy` の投稿を見た人が、本番がいまどの版で動いているかをその場で分かるよう、Lambda は失敗したデプロイのスレッドと親にも書きます。イベントは 2 つのデプロイを結び付けないため、ECS のサービスデプロイから引きます。失敗したデプロイのサービスデプロイは、`rollback.serviceRevisionArn` (戻し先) を持ち、`ROLLBACK_IN_PROGRESS` から `ROLLBACK_SUCCESSFUL` に進みます。

| 書く場所                   | 書くとき         | 書くこと                                                                                                        |
| -------------------------- | ---------------- | --------------------------------------------------------------------------------------------------------------- |
| 失敗したデプロイのスレッド | 戻し始めたとき   | `Rolling back to v8` (赤)                                                                                       |
| 失敗したデプロイの親       | 戻し始めたとき   | `Failed to deploy v9: ... (rolling back to v8)`、Status は `Failed (rolling back to v8)`                        |
| 失敗したデプロイのスレッド | 戻り終わったとき | `Rolled back to v8` (緑)                                                                                        |
| 失敗したデプロイの親       | 戻り終わったとき | `Failed to deploy v9: ... (rolled back to v8)`、Status は `Failed (rolled back to v8)`。`Rolled back at` を足す |
| 戻し先のデプロイの親       | 戻り終わったとき | `Deployed v8` (緑) のまま。`Rollbacks to this version` に、戻ってきた回数と最後の時刻を足す                     |

- 次のときは失敗したデプロイの側に書けないため、通知がどこにも出なくならないよう、今までどおり戻し先のスレッドに返信します
  - 戻しを引けない
  - 失敗したデプロイの親が無い
  - 完了のイベントで引けた戻しが、前に戻り終わったものだけ (戻り終わった時刻が、イベントの時刻から 2 分より離れている)
- 投稿に出す版は、戻し先の親のバージョンです。戻し先の親が無いとき (TTL で消えたなど) は、デプロイ ID を出します
- 戻しは、次のイベントで引きます
  - 失敗: 失敗したデプロイのサービスデプロイ (`ListServiceDeployments` と `DescribeServiceDeployments`)。まだ `rollback` が無ければ何も書かず、次の 2 つに任せます
  - 進行中 (ロールバック): このデプロイに戻しているサービスデプロイ (`ListServiceDeployments` を状態で絞る)
  - 完了: このデプロイに戻している・戻し終わったサービスデプロイ。戻し先の完了は戻り終わったことを表すため、サービスデプロイがまだ `ROLLBACK_IN_PROGRESS` でも、戻り終わったとみなします
- 失敗と戻しのイベントは、届く順が入れ替わることがあります (戻しが失敗より 6 秒先に届いた例があります)。これらの手順の済んだ印は、イベント ID ではなく失敗したデプロイ ID で作ります。どのイベントが先に戻しを見つけても、返信は 1 件ずつで、親の見え方も同じになります
- 失敗のイベントを処理する前に戻り終わったときは、その時点で失敗したデプロイの親を `Failed` にします
- 戻しを引けないとき (権限が無い、サービスデプロイがまだ見つからないなど) は、ログに `failed to look up rollbacks` を出し、通知は続けます。そのための再試行はしません
- 戻しが失敗したとき (`ROLLBACK_FAILED`) は追いません。スレッドは `Rolling back to ...` のままです

## アラームの通知

5xx の割合のアラーム `prd-amber-api-target-5xx` (`modules/ecs`) の状態が変わったら、アラート用のチャンネル `#amber-prd-alert` に投稿します。デプロイの通知と同じ Lambda が受け、入口でイベントの `source` と `detail-type` を見て、アラームの流れに分けます。

| 届いた状態の変化                    | 書く場所     | 書くこと                                                                                                                                                                                  |
| ----------------------------------- | ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ALARM になった (前の状態は問わない) | 新しい投稿   | `:rotating_light: Alarm: prd-amber-api-target-5xx` (赤)。Status は `ALARM`、ALARM になった時刻、理由、アラームのページのリンク                                                            |
| ALARM から OK に戻った              | 新しい投稿   | `:white_check_mark: Back to OK: prd-amber-api-target-5xx` (緑)。`ALARM → OK`、鳴っていた時間 (`Duration`)、OK に戻った理由と時刻、ALARM の投稿へのリンク (`chat.getPermalink` で引きます) |
| ALARM から OK に戻った              | ALARM の投稿 | 書き換えず、赤のまま残します。解消したことを示すスタンプ `:white_check_mark:` を付けます                                                                                                  |

- 届けるのは、ALARM になったときと、ALARM から OK に戻ったときだけです。データ不足 (`INSUFFICIENT_DATA`) との行き来 (`enable_runtime = true` で作り直した直後など) は、ルールで落とします (Lambda も通知しません)
- オートスケーリングが作るアラーム (`TargetTracking-...`) は対象にしません。AlarmLow は、ふだんから ALARM のままのためです
- アラームには起動した人がいないため、ALARM と OK の両方の投稿で、対応表 (`/prd-amber/notification/slack-user-ids`) にいる全員にメンションします。対応表が空か読めなければ、メンションせずに通知します
- ALARM の投稿の `ts` は、デプロイと同じ DynamoDB のテーブルに、アラームの名前ごとに 1 つ残します (`pk = alarm#<アラームの名前>`)。新しい ALARM が届くと、新しい ALARM の投稿の `ts` に置き換えます
- 手順 (ALARM の投稿、OK の投稿、解消した印の保存、スタンプ) の済んだ印も、デプロイと同じ仕組みで残します。再試行で同じイベントが届いても、同じ投稿は 2 回付きません
- OK が届いたときに、解消していない ALARM の親が無ければ (ALARM の通知が落ちた、3 日の TTL で消えたなど)、投稿せずに、関数のログに `skip ok; no open alarm parent` を出して終えます
- 解消しないまま次の ALARM が届いたとき (ALARM → データ不足 → ALARM など) は、新しい投稿を出します。前の投稿にはスタンプが付きません
- ALARM の投稿へのリンクを引けないときは、リンクを `none` にして OK を投稿し、ログに `failed to get permalink` を出します
- 関数の環境変数 `SLACK_ALERT_CHANNEL_ID` が無いときは、アラームのイベントをログに残して飛ばします (デプロイの通知は止めません)

仕様: [Alarm events and EventBridge (AWS 公式)](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html)

## デプロイを始めた人へのメンション

デプロイを始めた人 (`Triggered by` の GitHub のユーザー) に、Slack でメンションします。メンションを付けて新しく送る投稿は、1 回のデプロイで 1 つだけです。

| 届いた順                   | メンションする投稿                                |
| -------------------------- | ------------------------------------------------- |
| 開始が進行中より先に届いた | 親の投稿 (`chat.postMessage`) の先頭              |
| 進行中が開始より先に届いた | 開始の返信 (`Deploy started` / `Redeploy`) の先頭 |

- Slack のメンションは、Slack のユーザー ID (`<@U...>`) で書く必要があります。GitHub のユーザー名では届きません。そのため、GitHub のユーザー名から Slack のユーザー ID を引く対応表を、SSM のパラメータ `/prd-amber/notification/slack-user-ids` に置きます (手順は下の「対応表に人を足す」)
- 進行中が先に届いたときは、親を作る時点で起動した人が分かりません。あとから `chat.update` で親に起動した人を埋めても、メンションの通知は届きません。そのため、そのときだけ開始の返信でメンションします
- ほかの返信ではメンションしません
- メンションのあとで改行し、見出しを次の行に出します (1 行目が `@ユーザー`、2 行目が `:white_check_mark: Deployed v8: prd-amber-api` などの見出し)。同じ行に並べると、見出しが読みにくいためです。親の投稿、開始の返信、親の書き換えのどれでも同じ形です
- 親を書き換える (`chat.update`) ときは、親に起動した人が入っていれば、本文の先頭のメンションを付け直します。`chat.update` は本文をまるごと置き換えるため、付け直さないとメンションが消えます。あとから見て、誰のデプロイか分かるようにするためです
  - 進行中が先に届いたときは、開始のあとの書き換えで、親にもメンションが付きます
  - 書き換えで付け直したメンションで、通知がもう一度届かないことは、Slack の開発者向けのドキュメント (`chat.update`、メンションの書き方) には書かれていません
- 対応表に無い人と、起動した人が分からないデプロイ (`Triggered by` が `none`) では、メンションせず、今までどおり通知します
- 対応表を読めないとき (パラメータが無い、JSON でない、Slack のユーザー ID の形でない値がある) も、メンションせずに通知します。関数のログに `notify without mentions` が出ます

## 構成

| リソース                                                         | 役割                                                                                                                                                                                                      |
| ---------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| ルール `prd-amber-ecs-deployment-{in-progress,completed,failed}` | ECS のデプロイの状態の変化を、`eventName` ごとに拾う (default のイベントバス)                                                                                                                             |
| ルール `prd-amber-deploy-started`                                | `cd-backend` が送るイベント (`amber.cd-backend` / `Deployment Started`) を拾う                                                                                                                            |
| ルール `prd-amber-alarm-state-change`                            | アラーム `prd-amber-api-target-5xx` の `CloudWatch Alarm State Change` のうち、ALARM になったものと、ALARM から OK に戻ったものを拾う (`$or`)。アラームの名前は、`modules/ecs` と同じ命名規則で組み立てる |
| ルールのターゲット                                               | 関数 `prd-amber-notification`。入力変換はせず、イベントをそのまま渡す。届けられなければ 1 時間・10 回まで再試行し、 DLQ へ                                                                                |
| 関数のリソースベースのポリシー                                   | EventBridge (`events.amazonaws.com`) が、上の 5 本のルールからだけ関数を呼べる (`source_arn` で絞る)                                                                                                      |
| Lambda の関数 `prd-amber-notification`                           | `provided.al2023`、`arm64`、128 MB、タイムアウト 30 秒。コードは `cd-notifier` が置く ([通知の Lambda のデプロイ](../cd/notifier.ja.md))                                                                  |
| 関数の非同期の呼び出しの設定                                     | 関数がエラーを返したら 2 回まで再試行し、1 時間より古いものは捨てる。失敗したものは DLQ に送る                                                                                                            |
| DynamoDB のテーブル `prd-amber-notification`                     | デプロイごとの親の投稿、アラームごとの ALARM の親の投稿と、手順ごとの済んだ印 (キーは `pk`)。オンデマンドで、3 日後に TTL (`expires_at`) で消える                                                         |
| SSM のパラメータ `/prd-amber/notification/slack-bot-token`       | Slack のボットトークン (標準の `SecureString`)。ダミー値で作り、本物の値は CLI で入れる                                                                                                                   |
| SSM のパラメータ `/prd-amber/notification/slack-user-ids`        | GitHub のユーザー名から Slack のユーザー ID を引く対応表 (JSON、標準の `SecureString`)。空の対応表 (`{}`) で作り、本物の値は CLI で入れる                                                                 |
| IAM ロール `prd-amber-notification-lambda`                       | 実行ロール。テーブル、パラメータ (2 つ)、ロググループ、 DLQ への送信、通知するサービスのサービスデプロイの読み取り (`ecs:ListServiceDeployments`、`ecs:DescribeServiceDeployments`)                       |
| CloudWatch のロググループ `/aws/lambda/prd-amber-notification`   | 関数のログを 3 日残す                                                                                                                                                                                     |
| SQS キュー `prd-amber-notification-dlq`                          | 通知に失敗したイベントを 3 日残す (DLQ)。中身は下の「 DLQ 」の節                                                                                                                                          |
| deploy 用のロールの `events:PutEvents`                           | `cd-backend` から送れるのは、上の `source` と `detail-type` の組み合わせのイベントだけ                                                                                                                    |

- アラームは `enable_runtime = false` で消える `modules/ecs` にありますが、ルールは置いておくだけでは料金がかからないため、`modules/notification` に常に置きます
- ECS のルールを `eventName` ごとに分けているのは、`eventName` が決まった値で、絞り込みに使えるためです
- Lambda のターゲットはロールを使いません。呼ぶ許可は、関数のリソースベースのポリシーで与えます
- Terraform は、パラメータを書き込み専用の `value_wo` で書くため、CLI で入れた本物のトークンと対応表は state に入りません
- Terraform は、関数を動かない仮のコードで作り、コードの変更は無視します。コードは `cd-notifier` が置きます
- 関数のタイムアウト (30 秒) は、手順の印の期限 (`backend/internal/dynamodb` の 60 秒) より短くしています。長く動くと、再試行の呼び出しが同じ手順を並べて進めるためです
- どれも、置いておくだけでは料金がかかりません (呼び出し、リクエスト、実行時間ごとの課金)。そのため `enable_runtime` で消さず、常に置きます

## Slack アプリの権限

ボットトークンには、次のスコープが要ります。足したら、Slack アプリをワークスペースに入れ直します (入れ直すまで、新しいスコープはトークンに付きません)。

| スコープ          | 使う API                                                    |
| ----------------- | ----------------------------------------------------------- |
| `chat:write`      | `chat.postMessage` (親と返信)、`chat.update` (親の書き換え) |
| `reactions:write` | `reactions.add` (完了と失敗のスタンプ)                      |

ボットは、チャンネル `#amber-prd-deploy` と `#amber-prd-alert` の両方に招待しておきます。

チャンネルの ID は、`infra/envs/prd/terraform.tfvars` の `slack_channel_id` (デプロイ) と `slack_alert_channel_id` (アラーム) に書きます。関数の環境変数 `SLACK_CHANNEL_ID` と `SLACK_ALERT_CHANNEL_ID` になります。

## ボットトークンを入れる

Terraform は、パラメータをダミーのトークンで作ります。本物のトークンを state に残さないためです。
Terraform でパラメータを作ったあと、ユーザーが AWS CLI で本物のトークンを入れます (AWS を変更する操作)。Terraform は、入れたトークンをダミーに戻しません (`value_wo_version` を上げない限り書き込まない)。

Slack アプリの作り方と、トークンの控え方は、Notion の実装タスク「Slack への通知を作る」にあります。トークンは `tmp/slack-app-settings/bot-user-oauth-token` (Git の対象外) に控えている前提です。

```sh
SLACK_BOT_TOKEN=$(cat tmp/slack-app-settings/bot-user-oauth-token)

aws ssm put-parameter \
  --name /prd-amber/notification/slack-bot-token \
  --type SecureString \
  --value "${SLACK_BOT_TOKEN}" \
  --overwrite \
  --profile tamaco489 --region ap-northeast-1 \
  | jq .

unset SLACK_BOT_TOKEN
```

- 出力の `Version` が 1 つ増えていれば入っています
- 関数は、トークンをコールドスタートのときに 1 回だけ読みます。入れ替えた直後は、動いている実行環境が古いトークンを使い続けます。すぐに切り替えたいときは、`cd-notifier` を流し直します (コードを置き直すと、実行環境が作り直されます)
- アプリを入れ直してもトークンの値が変わらなければ、入れ直す必要はありません。値が変わったら、上の手順で入れ直します

## 対応表に人を足す

Terraform は、パラメータ `/prd-amber/notification/slack-user-ids` を空の対応表 (`{}`) で作ります。公開リポジトリのため、Slack のユーザー ID をコードと tfvars に書かないためです。
人を足すときは、ユーザーが AWS CLI で対応表を書き換えます (AWS を変更する操作)。Terraform は、入れた対応表を空に戻しません (`value_wo_version` を上げない限り書き込まない)。

値は、GitHub のユーザー名をキー、Slack のユーザー ID を値にした JSON です。GitHub のユーザー名の大文字と小文字は区別しません。

```json
{ "octocat": "U0123456789" }
```

Slack のユーザー ID は、Slack でその人のプロフィールを開き、`⋮` (その他) の「メンバー ID をコピー」で控えます (`U` か `W` で始まります)。

今の対応表を、Git の対象外の `tmp/` に書き出します。

```sh
mkdir -p tmp/slack-app-settings

aws ssm get-parameter \
  --name /prd-amber/notification/slack-user-ids \
  --with-decryption \
  --query Parameter.Value --output text \
  --profile tamaco489 --region ap-northeast-1 \
  > tmp/slack-app-settings/slack-user-ids.json
```

人を足して、書き戻します。`GITHUB_LOGIN` と `SLACK_USER_ID` は、足す人の値にします。

```sh
GITHUB_LOGIN=octocat
SLACK_USER_ID=U0123456789

jq -c --arg login "${GITHUB_LOGIN}" --arg id "${SLACK_USER_ID}" '. + {($login): $id}' \
  tmp/slack-app-settings/slack-user-ids.json \
  > tmp/slack-app-settings/slack-user-ids.next.json

aws ssm put-parameter \
  --name /prd-amber/notification/slack-user-ids \
  --type SecureString \
  --value "$(cat tmp/slack-app-settings/slack-user-ids.next.json)" \
  --overwrite \
  --profile tamaco489 --region ap-northeast-1 \
  | jq .

rm -f tmp/slack-app-settings/slack-user-ids.json tmp/slack-app-settings/slack-user-ids.next.json
```

- 出力の `Version` が 1 つ増えていれば入っています
- 人を外すときは、`jq` の式を `'del(.[$login])'` にします (`--arg id` は要りません)
- 関数は、対応表をコールドスタートのときに 1 回だけ読みます。すぐに反映したいときは、ボットトークンと同じく `cd-notifier` を流し直します

## DLQ

通知に失敗したイベントは、キュー `prd-amber-notification-dlq` に 3 日残ります。入る経路は 2 つあり、メッセージの形が違います。

| 経路                           | 入るとき                                                                                        | メッセージ                                                                                                                              |
| ------------------------------ | ----------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| ルール → キュー                | EventBridge が、再試行しても Lambda に届けられなかったとき (スロットリング、呼ぶ許可の不足など) | 本文は元のイベント。属性 `RULE_ARN`、`TARGET_ARN`、`ERROR_CODE`、`ERROR_MESSAGE` に理由が付く                                           |
| Lambda の失敗の送り先 → キュー | 関数がエラーを返し、2 回の再試行でも失敗したとき (Slack が `ok: false` や 5xx を返した、など)   | 本文は呼び出しの記録。`requestContext.condition` (`RetriesExhausted` など)、`requestPayload` (元のイベント)、`responsePayload` (エラー) |

- EventBridge は、Lambda が非同期の呼び出しを受け付けた時点で成功とみなします。そのため、関数のエラーは EventBridge の再試行に乗らず、Lambda の側の再試行と失敗の送り先で扱います
- Slack は、多くのエラー (`invalid_auth`、`not_in_channel`、`missing_scope` など) を HTTP 200 と `ok: false` で返します。Lambda は `ok: false` をエラーとして返すため、再試行のあとにキューに入ります
- キューのポリシーは、通知のルールからの送信だけを許しています。Lambda からの送信は、実行ロールの許可で届きます (同じアカウントのため)

### 中を見る

件数を見ます。

```sh
aws sqs get-queue-attributes \
  --queue-url "$(terraform -chdir=infra/envs/prd output -raw notification_dead_letter_queue_url)" \
  --attribute-names ApproximateNumberOfMessages \
  --profile tamaco489 --region ap-northeast-1 \
  | jq .Attributes
```

メッセージを見ます。受け取ったメッセージは、可視性タイムアウトの間だけ見えなくなります (消えません)。

```sh
aws sqs receive-message \
  --queue-url "$(terraform -chdir=infra/envs/prd output -raw notification_dead_letter_queue_url)" \
  --message-attribute-names All \
  --max-number-of-messages 10 \
  --profile tamaco489 --region ap-northeast-1 \
  | jq '.Messages[] | {attributes: .MessageAttributes, body: (.Body | fromjson)}'
```

## 届かないときに確かめること

- **関数のログ:** 1 つのイベントごとに `handle event` と `handled event` (親の `ts`、親を作ったか) が出ます。失敗すると、エラーが出ます

  ```sh
  aws logs tail /aws/lambda/prd-amber-notification \
    --since 1h \
    --profile tamaco489 --region ap-northeast-1
  ```

- **DLQ:** 上の「中を見る」のとおりです
- **ルールのメトリクス:** CloudWatch の `AWS/Events` の `Invocations`、`FailedInvocations` (ディメンション `RuleName`) で、ルールが動いたかと、Lambda に届けられたかが分かります
- **関数のメトリクス:** CloudWatch の `AWS/Lambda` の `Errors`、`AsyncEventsDropped`、`DestinationDeliveryFailures` (ディメンション `FunctionName`) で、関数のエラーと、失敗の送り先に送れたかが分かります

## 参考

- [Using resource-based policies for Amazon EventBridge (AWS 公式)](https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-use-resource-based.html)
- [Configuring a dead-letter queue for an EventBridge rule (AWS 公式)](https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-rule-dlq.html)
- [Handling errors for asynchronous invocations (AWS 公式)](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async-error-handling.html)
- [Capturing records of Lambda asynchronous invocations (AWS 公式)](https://docs.aws.amazon.com/lambda/latest/dg/invocation-async-retain-records.html)
- [chat.postMessage (Slack 公式)](https://docs.slack.dev/reference/methods/chat.postMessage)
- [chat.update (Slack 公式)](https://docs.slack.dev/reference/methods/chat.update)
- [reactions.add (Slack 公式)](https://docs.slack.dev/reference/methods/reactions.add)
- [DescribeServiceDeployments (AWS 公式)](https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_DescribeServiceDeployments.html)
- [Rollback (AWS 公式)](https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_Rollback.html)
- [Formatting text for app surfaces: mentioning users (Slack 公式)](https://docs.slack.dev/messaging/formatting-message-text#mentioning-users)
- [Formatting text for app surfaces: line breaks (Slack 公式)](https://docs.slack.dev/messaging/formatting-message-text#line-breaks)
- [Alarm events and EventBridge (AWS 公式)](https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html)
- [Content filtering in Amazon EventBridge event patterns (AWS 公式)](https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-create-pattern-operators.html)
