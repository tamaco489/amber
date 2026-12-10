variable "env" {
  description = "Environment identifier."
  type        = string

  validation {
    condition     = contains(["dev", "prd"], var.env)
    error_message = "env must be one of dev or prd."
  }
}

variable "region" {
  description = "AWS region to deploy the resources into."
  type        = string
}

variable "vpc_cidr" {
  description = "CIDR block of the VPC."
  type        = string

  validation {
    condition     = can(cidrhost(var.vpc_cidr, 0))
    error_message = "vpc_cidr must be a valid IPv4 CIDR block."
  }
}

# GitHub の OIDC トークンの sub の前半 (このリポジトリは、ID を含む immutable subject の形式)
# 値は gh api repos/<owner>/<repo>/actions/oidc/customization/sub の sub_claim_prefix で確かめられる
variable "github_oidc_sub_prefix" {
  description = "Prefix of the sub claim in GitHub OIDC tokens issued for this repository."
  type        = string
}

# GitHub のリポジトリ (<owner>/<repo>)。OIDC のロールを引き受けられるワークフローを、job_workflow_ref で絞るのに使う
variable "github_repository" {
  description = "GitHub repository in the owner/name form."
  type        = string
}

# ci-infra の plan を承認なしで流せる GitHub のアカウントの ID (リポジトリの持ち主)
# ほかの人 (claude[bot] など) が起こした実行は、承認者の要る environment を通さないと plan のロールを引き受けられない
# 値は gh api users/<login> --jq .id で確かめられる (名前を変えても変わらない)
variable "github_plan_actor_id" {
  description = "ID of the GitHub account whose pull_request runs of ci-infra may plan without approval."
  type        = string
}

# backend.tf の bucket と key は変数を使えないため、同じ値をここでも渡す
variable "tfstate_bucket" {
  description = "Name of the S3 bucket that stores the Terraform state. Must match backend.tf."
  type        = string
}

variable "tfstate_key" {
  description = "Object key of the Terraform state in the bucket. Must match backend.tf."
  type        = string
}

# 時間課金のリソース (ALB と DNS、インターフェース型エンドポイント、ECS) をまとめて作るかどうか
variable "enable_runtime" {
  description = "Whether to create the billed runtime resources: the ALB with its DNS record and certificate, the interface VPC endpoints, and the ECS cluster and service. Set to false while the environment is idle."
  type        = bool
}

variable "zone_name" {
  description = "Name of the existing public hosted zone to create the records in."
  type        = string
}

variable "domain_name" {
  description = "Fully qualified domain name of this project."
  type        = string
}

# 通知先の Slack のチャンネル (ID は秘密ではない。投稿にはボットトークンが要る)
variable "slack_channel_id" {
  description = "ID of the Slack channel to post the deployment notifications to."
  type        = string
}

variable "slack_alert_channel_id" {
  description = "ID of the Slack channel to post the alarm notifications to."
  type        = string
}
