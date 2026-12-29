# ================================================================================
# Task Definition
# ================================================================================

# 最初のタスク定義
#   - イメージはタグではなくダイジェストで指定する (同じタグで中身が変わっても、動くイメージが変わらないようにする)
#   - 以降のリビジョンは CD が登録するため、サービスは task_definition の変更を Terraform で戻さない
#   - ARM64 (Graviton) で動かす
resource "aws_ecs_task_definition" "api" {
  family                   = "${local.name_prefix}-api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = var.cpu
  memory                   = var.memory
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  runtime_platform {
    operating_system_family = "LINUX"
    cpu_architecture        = "ARM64"
  }

  # コンテナの設定
  #   - 非 root (distroless の nonroot と同じ UID) で動かし、ルートファイルシステムは読み取り専用にする
  #   - stopTimeout: SIGTERM から SIGKILL までの猶予。アプリの終了待ち (20 秒) より長くする
  #   - コンテナのヘルスチェックは設定しない (distroless に curl がなく、ALB のヘルスチェックで見る)
  container_definitions = jsonencode([
    {
      name                   = "api"
      image                  = var.image
      essential              = true
      user                   = "65532:65532"
      readonlyRootFilesystem = true
      stopTimeout            = var.stop_timeout

      portMappings = [
        {
          containerPort = var.container_port
          protocol      = "tcp"
        },
      ]

      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.api.name
          awslogs-region        = data.aws_region.current.region
          awslogs-stream-prefix = "api"
        }
      }
    },
  ])
}

# ================================================================================
# Service
# ================================================================================

# api のサービス
#   - プライベートサブネットに置き、パブリック IP は付けない (イメージの pull とログは VPC エンドポイント経由)
#   - タスクは AZ に分散させ、偏ったときは ECS が配置し直す (AZ のリバランス)
#   - リニア: 新しい版のタスクを green に登録し、本番 (443) の要求を green に流す割合を、同じ幅で少しずつ増やして切り替える
#     最小ヘルシー率 100% / 最大 200% (古いタスクを止める前に、同じ数の新しいタスクを起動する)
#   - ロールバック: タスクが起動できないとき (サーキットブレーカー) と、5xx が増えたとき (アラーム)
#   - 最初のタスクは blue のターゲットグループに登録する (リスナーのルールは blue / green を 1 : 0 で転送している)
resource "aws_ecs_service" "api" {
  name                              = "${local.name_prefix}-api"
  cluster                           = aws_ecs_cluster.this.id
  task_definition                   = aws_ecs_task_definition.api.arn
  desired_count                     = var.desired_count
  health_check_grace_period_seconds = var.health_check_grace_period
  availability_zone_rebalancing     = "ENABLED"
  enable_ecs_managed_tags           = true
  propagate_tags                    = "SERVICE"

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  network_configuration {
    subnets          = var.private_subnet_ids
    security_groups  = [aws_security_group.task.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = var.primary_target_group_arn
    container_name   = "api"
    container_port   = var.container_port

    # リニアで、ECS がタスクを登録するターゲットグループと、重みを書き換えるルール
    advanced_configuration {
      alternate_target_group_arn = var.alternate_target_group_arn
      production_listener_rule   = var.production_listener_rule_arn
      test_listener_rule         = var.test_listener_rule_arn
      role_arn                   = aws_iam_role.infrastructure.arn
    }
  }

  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200

  # リニア: 新しい版 (green) に流す割合を 10% ずつ増やし、10 段階で切り替える
  #   - 1 段階の割合は 10%。5xx のアラームの閾値は ALB 全体の 5% のため、新しい版がすべて 500 を返せば最初の段階で鳴るよう、5% より大きくする
  #   - 段階の間隔は 6 分。アラームは、5xx の割合が閾値を超えた分から 3〜4 分遅れて鳴る (ALB のメトリクスの遅れと、1 分ごとの判定)。次の段階に進む前に戻せるよう、それより長くする
  #   - 100% にしたあとは、間隔の時間を待たずにベイクタイムに進む
  # ベイクタイム: すべてを切り替えたあと、古い版 (blue) を残す時間 (provider の型は文字列)
  #   - ECS がアラームを見るのは、デプロイの途中とベイクの間だけ。終わったあとに鳴っても戻さない
  #   - この間に戻すと、すぐ blue に切り戻せる
  # DOC: https://docs.aws.amazon.com/AmazonECS/latest/developerguide/deployment-type-linear.html
  deployment_configuration {
    strategy             = "LINEAR"
    bake_time_in_minutes = "5"

    linear_configuration {
      step_percent              = 10
      step_bake_time_in_minutes = "6"
    }
  }

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  alarms {
    alarm_names = [aws_cloudwatch_metric_alarm.target_5xx.alarm_name]
    enable      = true
    rollback    = true
  }

  # task_definition: CD が新しいリビジョンを登録してデプロイするため
  # desired_count: オートスケーリングが変えるため
  lifecycle {
    ignore_changes = [task_definition, desired_count]
  }

  depends_on = [aws_ecs_cluster_capacity_providers.this]
}

# ================================================================================
# Auto Scaling
# ================================================================================

# タスク数を CPU 使用率に合わせて増減させる (desired_count から max_count まで)
#   - 目標追跡は CloudWatch アラームを 2 つ自動で作る (サービスを消すと一緒に消える)
resource "aws_appautoscaling_target" "api" {
  service_namespace  = "ecs"
  resource_id        = "service/${aws_ecs_cluster.this.name}/${aws_ecs_service.api.name}"
  scalable_dimension = "ecs:service:DesiredCount"
  min_capacity       = var.desired_count
  max_capacity       = var.max_count
}

resource "aws_appautoscaling_policy" "api_cpu" {
  name               = "${local.name_prefix}-api-cpu"
  policy_type        = "TargetTrackingScaling"
  service_namespace  = aws_appautoscaling_target.api.service_namespace
  resource_id        = aws_appautoscaling_target.api.resource_id
  scalable_dimension = aws_appautoscaling_target.api.scalable_dimension

  target_tracking_scaling_policy_configuration {
    target_value = 70

    predefined_metric_specification {
      predefined_metric_type = "ECSServiceAverageCPUUtilization"
    }
  }
}

# ================================================================================
# Alarm
# ================================================================================

# デプロイ中のロールバックに使うアラーム (ターゲットが返した 5xx の割合)
#   - 件数ではなく割合で見る。件数の閾値は、流量が多いと少しの 5xx で正常な版を戻し、流量が少ないと多くの 5xx でも鳴らないため
#   - 1 分間の 5xx の割合 (100 * 5xx の数 / 要求の数) が target_5xx_rate_threshold % 以上で発火する
#   - ALB 全体のメトリクスのため、blue / green のどちらのターゲットグループの 5xx も数える
#   - ALB は 5xx が 0 件の分のデータを送らないため、FILL で 0 として埋める (割合を 0% にする)
#   - 1 分間の要求が target_5xx_min_requests 件より少ない分は、判定しない (IF の偽の値を書かず、データ点を捨てる)
#     要求が数件しかないと、1 件の 5xx で割合が大きくなり、正常な版を戻してしまうため。データが無い分は、正常として扱う
#   - 状態の変化は、modules/notification のルールが Slack のアラートのチャンネルに届ける。ルールは同じ命名規則で名前を組み立てるため、名前を変えたら合わせる
# DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/Create-alarm-on-metric-math-expression.html
# DOC: https://docs.aws.amazon.com/AmazonCloudWatch/latest/monitoring/using-metric-math.html
resource "aws_cloudwatch_metric_alarm" "target_5xx" {
  alarm_name          = "${local.name_prefix}-api-target-5xx"
  alarm_description   = "Rate (%) of 5xx responses from the api targets. Used to roll back ECS deployments."
  evaluation_periods  = 1
  threshold           = var.target_5xx_rate_threshold
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  # アラームが見る値: 1 分間の 5xx の割合 (%)。要求が少ない分は値を出さない
  metric_query {
    id          = "rate"
    expression  = "IF(requests >= ${var.target_5xx_min_requests}, 100 * FILL(errors, 0) / requests)"
    label       = "Target 5xx rate (%)"
    return_data = true
  }

  # 割合の分子: ターゲットが返した 5xx の数
  metric_query {
    id = "errors"

    # ALB 全体の 1 分ごとの合計
    metric {
      namespace   = "AWS/ApplicationELB"
      metric_name = "HTTPCode_Target_5XX_Count"
      dimensions  = { LoadBalancer = var.alb_arn_suffix }
      period      = 60
      stat        = "Sum"
    }
  }

  # 割合の分母: ALB が受けた要求の数
  metric_query {
    id = "requests"

    # ALB 全体の 1 分ごとの合計
    metric {
      namespace   = "AWS/ApplicationELB"
      metric_name = "RequestCount"
      dimensions  = { LoadBalancer = var.alb_arn_suffix }
      period      = 60
      stat        = "Sum"
    }
  }
}
