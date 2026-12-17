# Run once per account, with local state: the bucket the other roots keep their state in (versioned, so an
# overwritten state can be recovered). Its own state file is small and can be re-imported if lost.
# It also holds the account's monthly cost budget, which outlives a destroy of prod (budget_email is required).
#
#   terraform -chdir=infra/terraform/bootstrap init
#   terraform -chdir=infra/terraform/bootstrap apply
#   terraform -chdir=infra/terraform/bootstrap output -raw state_bucket

terraform {
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

variable "aws_region" {
  type    = string
  default = "ap-southeast-1"
}

variable "name" {
  description = "Prefix of the bucket name; the account ID is appended, as bucket names are global."
  type        = string
  default     = "finga"
}

variable "budget_email" {
  description = "Hears about the monthly budget: at 80% and 100% of the spend, and when the forecast passes 100%."
  type        = string
}

variable "budget_limit_usd" {
  description = "Monthly cost budget; prod's budget action stops the instance at 100%."
  type        = number
  default     = 30
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = { App = var.name, ManagedBy = "terraform" }
  }
}

data "aws_caller_identity" "current" {}

module "state" {
  source = "../modules/private-bucket"

  name       = "${var.name}-tfstate-${data.aws_caller_identity.current.account_id}"
  versioning = true
  # Old state versions are cheap and are the undo button; keep them a month.
  noncurrent_days = 30
}

output "state_bucket" {
  value = module.state.name
}

# Account-wide, so it outlives a prod destroy; envs/prod attaches the action that stops the instance.
resource "aws_budgets_budget" "monthly" {
  name         = "${var.name}-monthly"
  budget_type  = "COST"
  time_unit    = "MONTHLY"
  limit_amount = var.budget_limit_usd
  limit_unit   = "USD"

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 80
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.budget_email]
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.budget_email]
  }

  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 100
    threshold_type             = "PERCENTAGE"
    notification_type          = "FORECASTED"
    subscriber_email_addresses = [var.budget_email]
  }
}

output "budget_name" {
  value = aws_budgets_budget.monthly.name
}
