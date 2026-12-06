# 本体の入力変数。値は workflow が TF_VAR_* で渡す。手元で plan するときも同じ名前で渡す。

variable "region" {
  description = "AWS region"
  type        = string
  default     = "ap-northeast-1"
}

variable "image" {
  description = "Bot container image (example: ghcr.io/<owner>/<repo>:<tag>)"
  type        = string

  validation {
    condition     = startswith(var.image, "ghcr.io/")
    error_message = "image は ghcr.io/ で始まる必要があります。"
  }
}

variable "lambda_zip_path" {
  description = "Path to the boot Lambda zip. Created by app/build/build_boot_lambda.sh"
  type        = string
}

variable "control_text_ch" {
  description = "Name of the text channel that accepts m, y and n (CONTROL_TEXT_CH)"
  type        = string
  default     = "bot操作"

  validation {
    condition     = length(var.control_text_ch) > 0
    error_message = "control_text_ch は空にできません。"
  }
}

variable "lobby_vc" {
  description = "Name of the lobby VC (LOBBY_VC)"
  type        = string
  default     = "天国"

  validation {
    condition     = length(var.lobby_vc) > 0
    error_message = "lobby_vc は空にできません。"
  }
}

variable "meeting_vc" {
  description = "Name of the meeting VC (MEETING_VC)"
  type        = string
  default     = "game"

  validation {
    condition     = length(var.meeting_vc) > 0
    error_message = "meeting_vc は空にできません。"
  }
}

variable "mute_role" {
  description = "Name of the role to mute (MUTE_ROLE)"
  type        = string
  default     = "あもあす参加者"

  validation {
    condition     = length(var.mute_role) > 0
    error_message = "mute_role は空にできません。"
  }
}

variable "discord_public_key" {
  description = "Public key from the Discord Developer Portal (64 hex digits). Used by the boot Lambda to verify request signatures"
  type        = string

  validation {
    condition     = can(regex("^[0-9a-fA-F]{64}$", var.discord_public_key))
    error_message = "discord_public_key は 16 進 64 桁である必要があります。"
  }
}

variable "budget_email" {
  description = "Email address that receives budget alerts"
  type        = string
  sensitive   = true

  validation {
    condition     = strcontains(var.budget_email, "@")
    error_message = "budget_email は @ を含むメールアドレスである必要があります。"
  }
}

variable "budget_limit_usd" {
  description = "Monthly budget limit in USD. The default is 500 yen per month at 150 yen per dollar"
  type        = string
  default     = "3.33"
}

variable "access_token_parameter_name" {
  description = "SSM parameter name that holds the bot token. Must start with /among-us-bot/"
  type        = string
  default     = "/among-us-bot/access-token"

  # 権限境界 (terraform/bootstrap/boundary.tf) が /among-us-bot/ の下だけを許すため。
  validation {
    condition     = startswith(var.access_token_parameter_name, "/among-us-bot/")
    error_message = "access_token_parameter_name は /among-us-bot/ で始まる必要があります。"
  }
}

variable "availability_zones" {
  description = "Availability zones for the two public subnets"
  type        = list(string)
  default     = ["ap-northeast-1a", "ap-northeast-1c"]

  validation {
    condition     = length(var.availability_zones) == 2
    error_message = "availability_zones は 2 つ指定する必要があります。"
  }
}
