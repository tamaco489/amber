variable "env" {
  description = "Environment identifier used as a prefix of resource names."
  type        = string
}

variable "vpc_id" {
  description = "ID of the VPC to run the tasks in."
  type        = string
}

variable "vpc_cidr" {
  description = "CIDR block of the VPC. The tasks reach the interface VPC endpoints within it."
  type        = string
}

variable "private_subnet_ids" {
  description = "IDs of the private subnets to run the tasks in (one per availability zone)."
  type        = list(string)
}

variable "alb_security_group_id" {
  description = "ID of the security group of the ALB. Only it may reach the container port."
  type        = string
}

variable "alb_arn_suffix" {
  description = "ARN suffix of the ALB, used as the dimension of the 5xx alarm."
  type        = string
}

variable "primary_target_group_arn" {
  description = "ARN of the target group (blue) that the service registers its tasks in at first. In blue/green deployments, ECS switches between it and the alternate target group."
  type        = string
}

variable "alternate_target_group_arn" {
  description = "ARN of the target group (green) that ECS registers the tasks of the new revision in during blue/green deployments."
  type        = string
}

variable "production_listener_rule_arn" {
  description = "ARN of the forwarding rule of the production listener (443). ECS rewrites its weights to shift the traffic in blue/green deployments."
  type        = string
}

variable "test_listener_rule_arn" {
  description = "ARN of the forwarding rule of the test listener (8443). ECS routes it to the new revision before the switch in blue/green deployments."
  type        = string
}

variable "image" {
  description = "Image of the api container for the first task definition, pinned by digest (<repository_url>@sha256:...)."
  type        = string
}

variable "container_port" {
  description = "Port that the application listens on."
  type        = number
  default     = 8080
}

variable "cpu" {
  description = "CPU units of a task (256 = 0.25 vCPU)."
  type        = number
  default     = 256
}

variable "memory" {
  description = "Memory of a task in MiB."
  type        = number
  default     = 512
}

variable "desired_count" {
  description = "Number of tasks to run initially. Auto scaling changes it afterwards."
  type        = number
  default     = 2
}

variable "max_count" {
  description = "Maximum number of tasks that auto scaling may run."
  type        = number
  default     = 4
}

variable "stop_timeout" {
  description = "Seconds to wait after SIGTERM before SIGKILL. Keep it longer than the shutdown timeout of the application."
  type        = number
  default     = 30
}

variable "health_check_grace_period" {
  description = "Seconds to ignore failing ALB health checks after a task starts."
  type        = number
  default     = 30
}

variable "log_retention_days" {
  description = "Days to keep the container logs."
  type        = number
  default     = 3
}

variable "target_5xx_rate_threshold" {
  description = "Rate (%) of 5xx responses from the targets within a minute that triggers a rollback."
  type        = number
  default     = 5

  # 割合は 0 より大きく 100 以下に限る
  validation {
    condition     = var.target_5xx_rate_threshold > 0 && var.target_5xx_rate_threshold <= 100
    error_message = "target_5xx_rate_threshold must be greater than 0 and at most 100."
  }
}

variable "target_5xx_min_requests" {
  description = "Minimum number of requests within a minute for the 5xx rate alarm to evaluate. Minutes with fewer requests are skipped."
  type        = number
  default     = 20

  # 要求の数の下限は 1 件以上に限る
  validation {
    condition     = var.target_5xx_min_requests >= 1
    error_message = "target_5xx_min_requests must be at least 1."
  }
}
