# 準備用 (bootstrap) の版と provider の設定。state は手元のファイルに置く (backend は書かない)。

terraform {
  required_version = "~> 1.17.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75.0"
    }
  }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project   = "among-us-bot"
      ManagedBy = "terraform"
    }
  }
}
