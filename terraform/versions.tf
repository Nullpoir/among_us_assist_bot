# 本体の Terraform の版、state の backend、provider の設定。
# バケット名は書かない。workflow が -backend-config で渡す。

terraform {
  required_version = "~> 1.17.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75.0"
    }
  }

  backend "s3" {
    key          = "among-us-bot/terraform.tfstate"
    region       = "ap-northeast-1"
    use_lockfile = true
    encrypt      = true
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
