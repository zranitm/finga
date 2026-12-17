# The monthly budget is account-wide and made by bootstrap, so it outlives a destroy of this root. At 100% it stops
# the instance, the one cost that grows; AWS Budgets can't destroy things, and deleting them behind Terraform would
# break its state.
variable "budget_name" {
  description = "The monthly cost budget bootstrap created."
  type        = string
  default     = "finga-monthly"
}

data "aws_budgets_budget" "monthly" {
  name = var.budget_name
}

data "aws_iam_policy_document" "budgets_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["budgets.amazonaws.com"]
    }
    # AWS's confused-deputy guard for Budgets: only this account's budgets can have the role assumed.
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account]
    }
    condition {
      test     = "ArnLike"
      variable = "aws:SourceArn"
      values   = ["arn:${local.partition}:budgets::${local.account}:budget/*"]
    }
  }
}

resource "aws_iam_role" "budget_action" {
  name               = "${local.name}-budget-action"
  assume_role_policy = data.aws_iam_policy_document.budgets_assume.json
}

# AWS's policy for budget actions that run SSM automation: it can stop and start EC2 and RDS instances through SSM.
resource "aws_iam_role_policy_attachment" "budget_action" {
  role       = aws_iam_role.budget_action.name
  policy_arn = "arn:${local.partition}:iam::aws:policy/AWSBudgetsActions_RolePolicyForResourceAdministrationWithSSM"
}

locals {
  budget_emails = flatten([
    for n in data.aws_budgets_budget.monthly.notification : tolist(n.subscriber_email_addresses)
  ])
  # The action needs a subscriber: the alarm address, else the one the budget's own notifications mail.
  budget_subscriber = coalesce(var.alarm_email, one(distinct(local.budget_emails)))
}

resource "aws_budgets_budget_action" "stop_instance" {
  budget_name        = data.aws_budgets_budget.monthly.name
  action_type        = "RUN_SSM_DOCUMENTS"
  approval_model     = "AUTOMATIC"
  notification_type  = "ACTUAL"
  execution_role_arn = aws_iam_role.budget_action.arn

  action_threshold {
    action_threshold_type  = "PERCENTAGE"
    action_threshold_value = 100
  }

  definition {
    ssm_action_definition {
      action_sub_type = "STOP_EC2_INSTANCES"
      region          = local.region
      instance_ids    = [module.host.instance_id]
    }
  }

  subscriber {
    subscription_type = "EMAIL"
    address           = local.budget_subscriber
  }

  depends_on = [aws_iam_role_policy_attachment.budget_action]
}
