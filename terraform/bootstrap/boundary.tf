# 本体の実行時のロール 4 つの権限の上限 (権限境界)。デプロイ用ロールは、この境界を付けたロールしか作れない。

data "aws_iam_policy_document" "boundary" {
  statement {
    sid       = "EcsService"
    actions   = ["ecs:DescribeServices", "ecs:UpdateService"]
    resources = ["arn:aws:ecs:${var.region}:${local.account_id}:service/among-us-bot/*"]
  }

  statement {
    sid     = "Logs"
    actions = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = [
      "arn:aws:logs:${var.region}:${local.account_id}:log-group:/ecs/among-us-bot:*",
      "arn:aws:logs:${var.region}:${local.account_id}:log-group:/aws/lambda/among-us-bot-*:*",
    ]
  }

  statement {
    sid       = "AccessToken"
    actions   = ["ssm:GetParameters"]
    resources = ["arn:aws:ssm:${var.region}:${local.account_id}:parameter/among-us-bot/*"]
  }

  # SecureString の復号。境界は許可を与えないため、実際に使えるのは aws/ssm の鍵のポリシーが許す範囲だけ。
  # 境界にこの文が無いと、鍵のポリシーの Principal "*" による許可が境界で打ち消されるおそれがある。
  statement {
    sid       = "AccessTokenDecrypt"
    actions   = ["kms:Decrypt"]
    resources = ["arn:aws:kms:${var.region}:${local.account_id}:key/*"]

    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["ssm.${var.region}.amazonaws.com"]
    }
  }
}

resource "aws_iam_policy" "boundary" {
  name   = "among-us-bot-boundary"
  policy = data.aws_iam_policy_document.boundary.json
}
