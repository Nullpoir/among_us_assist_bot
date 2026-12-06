# 準備用の出力。GitHub の Variables に登録する値と、state の写しの置き場を出す。

output "state_bucket" {
  description = "S3 bucket name for the Terraform state. Set it as the GitHub variable TF_STATE_BUCKET"
  value       = aws_s3_bucket.state.bucket
}

output "deploy_role_arn" {
  description = "ARN of the deploy role. Set it as the GitHub variable AWS_DEPLOY_ROLE_ARN"
  value       = aws_iam_role.deploy.arn
}

output "oidc_provider_arn" {
  description = "ARN of the GitHub Actions OIDC provider"
  value       = aws_iam_openid_connect_provider.github.arn
}

output "boundary_policy_arn" {
  description = "ARN of the permissions boundary that the runtime roles must carry"
  value       = aws_iam_policy.boundary.arn
}
