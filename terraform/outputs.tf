# 本体の出力。起動用 Lambda の URL は公開リポジトリの Actions ログに出さないよう sensitive にする。

output "boot_function_url" {
  description = "Function URL of the Lambda that receives /boot-hiyori. Set it as the Discord Interactions Endpoint URL"
  value       = aws_lambda_function_url.boot.function_url
  sensitive   = true
}

output "ecs_cluster_name" {
  description = "ECS cluster name"
  value       = aws_ecs_cluster.main.name
}

output "ecs_service_name" {
  description = "ECS service name"
  value       = aws_ecs_service.bot.name
}

output "ecs_log_group_name" {
  description = "CloudWatch log group name for the bot"
  value       = aws_cloudwatch_log_group.ecs.name
}

output "lambda_log_group_name" {
  description = "CloudWatch log group name for the boot Lambda"
  value       = aws_cloudwatch_log_group.lambda.name
}
