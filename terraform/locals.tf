# 名前・ARN・保持期間などの共通値。ARN は文字列で組み立て、リソースの参照による依存の循環を避ける。

data "aws_caller_identity" "current" {}

locals {
  name       = "among-us-bot"
  account_id = data.aws_caller_identity.current.account_id

  cluster_name         = local.name
  service_name         = local.name
  lambda_function_name = "${local.name}-boot"

  ecs_log_group_name    = "/ecs/${local.name}"
  lambda_log_group_name = "/aws/lambda/${local.lambda_function_name}"
  log_retention_days    = 7

  vpc_cidr = "10.0.0.0/16"

  service_arn                = "arn:aws:ecs:${var.region}:${local.account_id}:service/${local.cluster_name}/${local.service_name}"
  access_token_parameter_arn = "arn:aws:ssm:${var.region}:${local.account_id}:parameter${var.access_token_parameter_name}"
  boundary_policy_arn        = "arn:aws:iam::${local.account_id}:policy/${local.name}-boundary"
}
