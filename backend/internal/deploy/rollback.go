package deploy

import "time"

// Rollback は、失敗したデプロイから、前のデプロイへの戻し
//   - ECS は戻すときに新しいデプロイを作らず、戻し先のデプロイを進め直す。戻しのイベントは戻し先のデプロイ ID しか持たないため、
//     失敗したデプロイとの結び付けは、ECS のサービスデプロイ (rollback.serviceRevisionArn) から引く (internal/ecs)
type Rollback struct {
	From       string    // 失敗したデプロイの ID (ecs-svc/...)
	To         string    // 戻し先のデプロイの ID (ecs-svc/...)
	Done       bool      // 戻り終わったか (失敗したデプロイのサービスデプロイが ROLLBACK_SUCCESSFUL)
	StartedAt  time.Time // 戻し始めた時刻 (分からなければゼロ値)
	FinishedAt time.Time // 戻り終わった時刻 (分からなければゼロ値)
}
