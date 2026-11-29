locals {
  name_prefix = "${var.env}-amber"

  # 通知の Lambda の関数名 (ロググループの名前にも使う)
  notifier_function_name = "${local.name_prefix}-notification"

  account_id = data.aws_caller_identity.current.account_id
  region     = data.aws_region.current.region

  # 通知する ECS のサービス
  #   - サービスは enable_runtime = false の間は存在しないため、modules/ecs の出力ではなく、同じ命名規則で組み立てた名前と ARN を使う
  #     (modules/ecs の名前を変えたら合わせる)
  ecs_service_name = "${local.name_prefix}-api"
  ecs_service_arn  = "arn:aws:ecs:${local.region}:${local.account_id}:service/${local.name_prefix}/${local.ecs_service_name}"

  # 通知する ECS のサービスの、サービスデプロイ (DescribeServiceDeployments のリソース)
  ecs_service_deployments_arn = "arn:aws:ecs:${local.region}:${local.account_id}:service-deployment/${local.name_prefix}/${local.ecs_service_name}/*"

  # cd-backend が送る、デプロイを始めたことのイベント
  #   - source は aws. で始められない (AWS のサービスのイベントと区別するため)
  #   - cd-backend の notify-deploy-started.sh と、deploy 用のロールの PutEvents の条件で、同じ値を使う
  deploy_event_source      = "amber.cd-backend"
  deploy_event_detail_type = "Deployment Started"

  # アラートのチャンネルに通知する、5xx の割合のアラームの名前
  #   - アラームも enable_runtime = false の間は存在しないため、modules/ecs と同じ命名規則で組み立てる (modules/ecs の名前を変えたら合わせる)
  target_5xx_alarm_name = "${local.ecs_service_name}-target-5xx"

  # 通知のルール (DLQ への送信の許可に使う)
  rule_arns = concat(
    [for rule in aws_cloudwatch_event_rule.ecs_deployment : rule.arn],
    [aws_cloudwatch_event_rule.deploy_started.arn],
    [aws_cloudwatch_event_rule.alarm.arn],
  )

  # 届けられなかったときの再試行 (ルールから Lambda へ。古さの上限は Lambda の非同期の呼び出しの設定でも使う)
  #   - 1 時間より古い通知は、届いても役に立たないため捨てる (DLQ に入る)
  max_event_age_seconds = 60 * 60 # 1 時間
  max_retry_attempts    = 10
}
