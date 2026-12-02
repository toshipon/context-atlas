variable "backup_retention_days" {
  description = "Days to keep automated database backups"
  type        = number
  default     = 7
}

variable "db_instance_class" {
  description = "Size of the database instance"
  type        = string
  default     = "db.t4g.small"
}

variable "multi_az" {
  description = "Whether the database runs in two availability zones"
  type        = bool
  default     = false
}

variable "api_replicas" {
  description = "Number of API tasks"
  type        = number
  default     = 1
}

variable "alarm_email" {
  description = "Where alarms are sent"
  type        = string
  default     = "alarms@example.invalid"
}
