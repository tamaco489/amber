// Package dynamodb は、デプロイとアラームの通知の、親の投稿と手順の記録を DynamoDB のテーブルに残す
//
// # アイテム
//
// テーブルのパーティションキーは、文字列の pk だけ (ソートキーはない)。expires_at は TTL の属性 (Unix 秒) で、3 日後に消える (デプロイは長くても数時間で終わるため、それより長く残さない)。
// ALARM の親も同じく 3 日で消える。3 日より長く ALARM のままだと、OK に戻ったときに親が見つからず、OK はログに残すだけになる。
//
// 親の投稿 (pk = "deployment#<デプロイ ID>")
//
//	ts                  S  親の投稿の ts
//	channel             S  投稿したチャンネルの ID
//	service             S  サービスの名前
//	status              S  deploying / rolling_back / completed / failed
//	version             S  バージョン (Git のタグ。開始が届くまでは無い)
//	actor               S  起動した人 (同上)
//	run_url             S  GitHub Actions の実行の URL (同上)
//	task_definition     S  タスク定義の ARN (同上)
//	ecs_deployment_url  S  ECS のデプロイのページの URL (ECS のイベントで引けるまでは無い)
//	completed_at        S  完了した時刻 (RFC 3339)
//	rollback_to         S  失敗したデプロイの親だけ: 戻し先の版 (戻し始めるまでは無い)
//	rolled_back_at      S  失敗したデプロイの親だけ: 戻り終わった時刻 (RFC 3339)
//	rollbacks_from      SS 戻し先のデプロイの親だけ: ここに戻ってきた、失敗したデプロイの ID (戻ってくるまでは無い)
//	last_rollback_at    S  戻し先のデプロイの親だけ: 最後に戻ってきた時刻 (RFC 3339)
//	rev                 N  書き換えるたびに 1 ずつ増やす (楽観ロック。同時に届いたイベントが、互いの書き換えを消さないようにする)
//	expires_at          N  TTL
//
// ALARM の親の投稿 (pk = "alarm#<アラームの名前>")。アラームごとに 1 つで、新しい ALARM が届くと置き換える
//
//	ts           S  親の投稿の ts
//	channel      S  投稿したチャンネルの ID
//	region       S  アラームのリージョン
//	reason       S  ALARM になった理由
//	alarmed_at   S  ALARM になった時刻 (RFC 3339)
//	resolved_at  S  OK に戻った時刻 (RFC 3339。戻るまでは無い)
//	resolved_by  S  OK に戻ったことを書いた、OK のイベントの ID (同上)
//	expires_at   N  TTL
//
// 手順の記録 (pk = "step#<手順のキー>")
//
//	lease_until  N     処理中の印 (Unix 秒)。この時刻までは、ほかの呼び出しは同じ手順を進めない
//	done         BOOL  済んだ印。あれば、その手順は飛ばす
//	expires_at   N     TTL
//
// 手順のキーは次のとおり。
//
//	parent#<デプロイ ID>       親の投稿 (デプロイごとに 1 つ。どのイベントが作ったかによらない)
//	<イベント ID>#reply        スレッドへの返信
//	<イベント ID>#parent       親の書き換え
//	<イベント ID>#reaction     スタンプ
//	rollback#<失敗したデプロイ ID>#<手順>  戻しの通知 (戻しごとに 1 つ。失敗・戻し・完了のどのイベントが進めたかによらない。手順は internal/notifier の rollback.go)
//	<イベント ID>#alarm-parent  ALARM の親の投稿 (ALARM のイベント) と、親の解消 (OK のイベント)
//	<イベント ID>#alarm-reply   OK に戻ったことの、ALARM の親のスレッドへの返信
package dynamodb
