# 準備用の変数。既定値のまま使う。

variable "region" {
  description = "AWS region"
  type        = string
  default     = "ap-northeast-1"
}

variable "github_repository" {
  description = "GitHub repository to deploy from (owner/name). Used to match the OIDC sub claim"
  type        = string
  default     = "Nullpoir/among_us_assist_bot"
}
