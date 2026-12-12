# /boot-hiyori を受ける起動用 Lambda (arm64) と、その Function URL。認証は署名の検証で行う。

resource "aws_cloudwatch_log_group" "lambda" {
  name              = local.lambda_log_group_name
  retention_in_days = local.log_retention_days
}

resource "aws_lambda_function" "boot" {
  function_name = local.lambda_function_name
  role          = aws_iam_role.boot_lambda.arn
  runtime       = "provided.al2023"
  handler       = "bootstrap"
  architectures = ["arm64"]

  filename         = var.lambda_zip_path
  source_code_hash = filebase64sha256(var.lambda_zip_path)

  timeout     = 5
  memory_size = 128

  # 同時に動く数の上限。Function URL に大量の要求が来ても、実行とログの量をこの数で抑える。
  # 上限を超えた要求は Lambda が実行せずに拒否する。/boot-hiyori は同時に 2 件あれば足りる。
  reserved_concurrent_executions = 2

  # AWS_REGION は Lambda の予約変数で、Lambda が自動で入れる。ここには書かない。
  environment {
    variables = {
      DISCORD_PUBLIC_KEY = var.discord_public_key
      ECS_CLUSTER        = local.cluster_name
      ECS_SERVICE        = local.service_name
    }
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.lambda.name
  }
}

# authorization_type が NONE のとき、provider が lambda:InvokeFunctionUrl と lambda:InvokeFunction の許可を自動で付ける。
resource "aws_lambda_function_url" "boot" {
  function_name      = aws_lambda_function.boot.function_name
  authorization_type = "NONE"
}
