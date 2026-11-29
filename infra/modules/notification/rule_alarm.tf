# ================================================================================
# CloudWatch Alarm State Change
# ================================================================================

# api の 5xx の割合のアラームの状態の変化 (default のイベントバスに届く)
#   - アラームは modules/ecs にあり、enable_runtime = false の間は存在しない。ルールは置いておくだけでは料金がかからないため、ここに常に置く
#   - 対象は 5xx のアラームだけ。オートスケーリングが作るアラーム (TargetTracking-...) は含めない (AlarmLow は、ふだんから ALARM のままのため)
#   - 届けるのは、ALARM になったとき (前の状態は問わない) と、ALARM から OK に戻ったときだけ ($or で 2 つの条件を並べる)
#     データ不足 (INSUFFICIENT_DATA) との行き来 (enable_runtime = true で作り直した直後など) は届けない
#   - 状態の値は detail.state.value と detail.previousState.value にある
# DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/cloudwatch-and-eventbridge.html
# DOC: https://docs.aws.amazon.com/eventbridge/latest/userguide/eb-create-pattern-operators.html
resource "aws_cloudwatch_event_rule" "alarm" {
  name        = "${local.name_prefix}-alarm-state-change"
  description = "ALARM and ALARM to OK of the 5xx rate alarm of the api service."

  event_pattern = jsonencode({
    source      = ["aws.cloudwatch"]
    detail-type = ["CloudWatch Alarm State Change"]
    detail = {
      alarmName = [local.target_5xx_alarm_name]
      "$or" = [
        { state = { value = ["ALARM"] } },
        { state = { value = ["OK"] }, previousState = { value = ["ALARM"] } },
      ]
    }
  })
}

# ターゲット、再試行、呼ぶ許可の考え方は rule_ecs_deployment.tf と同じ
resource "aws_cloudwatch_event_target" "alarm" {
  rule      = aws_cloudwatch_event_rule.alarm.name
  target_id = "slack"
  arn       = aws_lambda_function.notifier.arn

  retry_policy {
    maximum_event_age_in_seconds = local.max_event_age_seconds
    maximum_retry_attempts       = local.max_retry_attempts
  }

  dead_letter_config {
    arn = aws_sqs_queue.dead_letter.arn
  }
}

resource "aws_lambda_permission" "alarm" {
  statement_id  = "AllowEventBridge-${aws_cloudwatch_event_rule.alarm.name}"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.notifier.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.alarm.arn
}
