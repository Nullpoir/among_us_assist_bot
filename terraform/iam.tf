# 実行時のロール 4 つ。マネージドポリシーは使わず、権限はすべて inline で付ける。
# 4 ロールには権限境界 among-us-bot-boundary を付ける。ここに Action を足すときは、
# terraform/bootstrap/boundary.tf にも同じ Action を足し、bootstrap を先に apply する。
# 足さないと apply は通り、実行時に AccessDenied になる。

# ---- ECS タスクの実行ロール (イメージの取得、ログの書き込み、SSM からのトークン取得) ----

data "aws_iam_policy_document" "ecs_tasks_trust" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

resource "aws_iam_role" "task_execution" {
  name                 = "among-us-bot-task-execution"
  assume_role_policy   = data.aws_iam_policy_document.ecs_tasks_trust.json
  permissions_boundary = local.boundary_policy_arn
}

data "aws_iam_policy_document" "task_execution" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["arn:aws:logs:${var.region}:${local.account_id}:log-group:${local.ecs_log_group_name}:*"]
  }

  statement {
    actions   = ["ssm:GetParameters"]
    resources = [local.access_token_parameter_arn]
  }
}

resource "aws_iam_role_policy" "task_execution" {
  name   = "task-execution"
  role   = aws_iam_role.task_execution.id
  policy = data.aws_iam_policy_document.task_execution.json
}

# ---- bot 本体のタスクロール (自動停止で desiredCount を 0 にする) ----

resource "aws_iam_role" "task" {
  name                 = "among-us-bot-task"
  assume_role_policy   = data.aws_iam_policy_document.ecs_tasks_trust.json
  permissions_boundary = local.boundary_policy_arn
}

data "aws_iam_policy_document" "task" {
  statement {
    actions   = ["ecs:UpdateService"]
    resources = [local.service_arn]
  }
}

resource "aws_iam_role_policy" "task" {
  name   = "task"
  role   = aws_iam_role.task.id
  policy = data.aws_iam_policy_document.task.json
}

# ---- 起動用 Lambda の実行ロール (ログの書き込み、サービスの取得と起動) ----

data "aws_iam_policy_document" "lambda_trust" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "boot_lambda" {
  name                 = "among-us-bot-boot-lambda"
  assume_role_policy   = data.aws_iam_policy_document.lambda_trust.json
  permissions_boundary = local.boundary_policy_arn
}

data "aws_iam_policy_document" "boot_lambda" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["arn:aws:logs:${var.region}:${local.account_id}:log-group:${local.lambda_log_group_name}:*"]
  }

  statement {
    actions   = ["ecs:DescribeServices", "ecs:UpdateService"]
    resources = [local.service_arn]
  }
}

resource "aws_iam_role_policy" "boot_lambda" {
  name   = "boot-lambda"
  role   = aws_iam_role.boot_lambda.id
  policy = data.aws_iam_policy_document.boot_lambda.json
}

# ---- EventBridge Scheduler のロール (毎日 5:00 に desiredCount を 0 にする) ----

data "aws_iam_policy_document" "scheduler_trust" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["scheduler.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

resource "aws_iam_role" "scheduler" {
  name                 = "among-us-bot-scheduler"
  assume_role_policy   = data.aws_iam_policy_document.scheduler_trust.json
  permissions_boundary = local.boundary_policy_arn
}

data "aws_iam_policy_document" "scheduler" {
  statement {
    actions   = ["ecs:UpdateService"]
    resources = [local.service_arn]
  }
}

resource "aws_iam_role_policy" "scheduler" {
  name   = "scheduler"
  role   = aws_iam_role.scheduler.id
  policy = data.aws_iam_policy_document.scheduler.json
}
