# 毎日 5:00 (日本時間) に ECS サービスの desiredCount を 0 にする。通知は送らない。

resource "aws_scheduler_schedule" "daily_stop" {
  name                         = "${local.name}-daily-stop"
  schedule_expression          = "cron(0 5 * * ? *)"
  schedule_expression_timezone = "Asia/Tokyo"

  flexible_time_window {
    mode = "OFF"
  }

  target {
    arn      = "arn:aws:scheduler:::aws-sdk:ecs:updateService"
    role_arn = aws_iam_role.scheduler.arn

    input = jsonencode({
      Cluster      = local.cluster_name
      Service      = local.service_name
      DesiredCount = 0
    })
  }
}
