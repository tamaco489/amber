variable "env" {
  description = "Environment identifier used as a prefix of resource names."
  type        = string
}

variable "github_oidc_sub_prefix" {
  description = "Prefix of the sub claim in GitHub OIDC tokens issued for the repository (e.g. repo:<owner>@<owner_id>/<repo>@<repo_id> when immutable subjects are enabled)."
  type        = string

  validation {
    condition     = startswith(var.github_oidc_sub_prefix, "repo:")
    error_message = "github_oidc_sub_prefix must start with repo:."
  }
}

variable "github_repository" {
  description = "Repository in the owner/name form, used to build the job_workflow_ref claim of GitHub OIDC tokens (e.g. <owner>/<repo>)."
  type        = string

  validation {
    condition     = can(regex("^[^/]+/[^/]+$", var.github_repository))
    error_message = "github_repository must be in the owner/name form."
  }
}

variable "github_plan_actor_id" {
  description = "ID of the GitHub account (actor_id claim) whose pull_request runs of ci-infra may assume the plan role without an approval environment."
  type        = string

  validation {
    condition     = can(regex("^[0-9]+$", var.github_plan_actor_id))
    error_message = "github_plan_actor_id must be a numeric GitHub account ID."
  }
}

variable "tfstate_bucket" {
  description = "Name of the S3 bucket that stores the Terraform state."
  type        = string
}

variable "tfstate_key" {
  description = "Object key of the Terraform state in the bucket."
  type        = string
}

variable "ecr_repository_arn" {
  description = "ARN of the ECR repository that the deploy role pushes the api image to."
  type        = string
}

variable "deploy_event_source" {
  description = "Source of the events that the deploy role may send to the default event bus when it starts a deployment."
  type        = string
}

variable "deploy_event_detail_type" {
  description = "Detail type of the events that the deploy role may send to the default event bus when it starts a deployment."
  type        = string
}

variable "notifier_function_arn" {
  description = "ARN of the notification Lambda function whose code the notifier deploy role may update."
  type        = string
}
