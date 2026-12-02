variable "backup_retention_days" {
  description = "Days to keep automated database backups"
  type        = number
  default     = 14
}

variable "vpc_id" {
  type = string
}

variable "api_security_group_id" {
  type = string
}

variable "ecs_cluster_arn" {
  type = string
}

variable "api_task_definition_arn" {
  type = string
}
