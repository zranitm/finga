variable "aws_region" {
  description = "Singapore: the closest full-service region to players in Vietnam."
  type        = string
  default     = "ap-southeast-1"
}

variable "availability_zone" {
  type    = string
  default = "ap-southeast-1a"
}

variable "instance_type" {
  description = "2 GB holds the game and Postgres for a few players; t4g.medium with the obs profile on."
  type        = string
  default     = "t4g.small"
}

variable "allow_destroy" {
  description = "true lets terraform destroy remove everything (the instance, the images, the bucket with its backups) and takes no daily disk snapshots, which destroy would leave behind."
  type        = bool
  default     = false
}

variable "testers_password" {
  description = "The test accounts' password on production; leave unset for a random one, which a destroy and apply replaces."
  type        = string
  default     = null
  sensitive   = true

  validation {
    condition     = var.testers_password == null || length(var.testers_password) >= 12
    error_message = "testers_password: at least 12 characters, or unset for a random one."
  }
}

variable "hostname" {
  description = "Where players open the game, e.g. play.example.com, in a zone on Cloudflare."
  type        = string
}

variable "cloudflare_zone_id" {
  description = "The zone's ID, from its Overview page in the Cloudflare dashboard."
  type        = string
}

variable "cloudflare_zone_settings" {
  description = "Zone-wide settings. ssl = strict makes Cloudflare verify the origin's certificate; set {} if other sites on the zone can't take that."
  type        = map(string)
  default = {
    ssl              = "strict"
    always_use_https = "on"
    min_tls_version  = "1.2"
  }
}

variable "access_allowed_emails" {
  description = "When not empty, Cloudflare Access puts a sign-in in front of the game and only these addresses get through (a one-time PIN by email). Empty: the game is public."
  type        = list(string)
  default     = []
}

variable "access_session_duration" {
  description = "How long an Access sign-in lasts (a Go duration)."
  type        = string
  default     = "168h"
}

variable "create_access_one_time_pin" {
  description = "false when the Cloudflare account already has the one-time PIN login method."
  type        = bool
  default     = true
}

variable "cloudflare_account_id" {
  description = "Needed for Access only: the account ID, from the zone's Overview page in the Cloudflare dashboard."
  type        = string
  default     = null

  validation {
    condition     = length(var.access_allowed_emails) == 0 || var.cloudflare_account_id != null
    error_message = "access_allowed_emails needs cloudflare_account_id."
  }
}

variable "github_oidc_subject_prefix" {
  description = "GitHub's sub_claim_prefix for the repository, from `gh api repos/<owner>/<repo>/actions/oidc/customization/sub`. The IDs are immutable, so a renamed or re-created repo of the same name can't assume the roles."
  type        = string
  default     = "repo:zranitm@153793568/finga@1429210583"
}

variable "github_branch" {
  description = "The branch whose workflows may build and upload releases."
  type        = string
  default     = "main"
}

variable "github_environment" {
  description = "The GitHub environment whose jobs may deploy; add protection rules to it to gate deploys."
  type        = string
  default     = "production"
}

variable "create_github_oidc_provider" {
  description = "false when the account already has GitHub's OIDC provider (another project created it)."
  type        = bool
  default     = true
}

variable "alarm_email" {
  description = "Hears about failed status checks; null for none."
  type        = string
  default     = null
}
