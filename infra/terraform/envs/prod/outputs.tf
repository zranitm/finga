output "url" {
  value = "https://${var.hostname}"
}

output "access" {
  description = "Who can reach the game."
  value       = length(var.access_allowed_emails) > 0 ? "sign-in required: ${join(", ", var.access_allowed_emails)}" : "public"
}

output "instance_id" {
  value = module.host.instance_id
}

output "origin_ip" {
  description = "Behind Cloudflare: players never see it, and the security group answers only Cloudflare."
  value       = module.host.public_ip
}

output "shell" {
  description = "A root-capable shell on the host, through SSM (needs the Session Manager plugin)."
  value       = "aws ssm start-session --region ${var.aws_region} --target ${module.host.instance_id}"
}

output "grafana_tunnel" {
  description = "Grafana at http://localhost:3000 while this runs."
  value       = "aws ssm start-session --region ${var.aws_region} --target ${module.host.instance_id} --document-name AWS-StartPortForwardingSession --parameters portNumber=3000,localPortNumber=3000"
}

output "testers_command" {
  description = "Keeps the test accounts on production (infra/deploy/testers.sh): run it by hand after a deploy; safe to rerun."
  value       = "aws ssm send-command --region ${var.aws_region} --instance-ids ${module.host.instance_id} --document-name AWS-RunShellScript --parameters 'commands=[\"/opt/${local.app}/current/infra/deploy/testers.sh\"],executionTimeout=[\"1800\"]' --comment testers --query Command.CommandId --output text"
}

output "testers_password" {
  description = "Reads the test accounts' password on production."
  value       = "aws ssm get-parameter --region ${var.aws_region} --name ${local.ssm_prefix}/env/FINGA_TESTERS_PASSWORD --with-decryption --query Parameter.Value --output text"
}

# ../../gh-variables.sh copies these into the repository's Actions variables.
output "github_variables" {
  value = {
    AWS_REGION          = var.aws_region
    AWS_BUILD_ROLE_ARN  = module.ci_build.role_arn
    AWS_DEPLOY_ROLE_ARN = module.ci_deploy.role_arn
    ARTIFACT_BUCKET     = module.artifacts.name
    DEPLOY_INSTANCE_ID  = module.host.instance_id
    DEPLOY_URL          = "https://${var.hostname}"
  }
}
