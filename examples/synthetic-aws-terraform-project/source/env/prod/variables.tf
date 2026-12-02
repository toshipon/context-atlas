# Synthetic fixture. Not a deployable configuration.

variable "region" {
  type = string
}

variable "environment" {
  type = string
}

variable "vpc_cidr" {
  type = string
}

variable "private_subnets" {
  type = map(string)
}

variable "office_cidr" {
  type = string
}

variable "db_instance_class" {
  type = string
}

variable "backup_retention_days" {
  type = number
}

variable "db_password" {
  type      = string
  sensitive = true
}

variable "api_desired_count" {
  type = number
}

variable "admin_ami" {
  type = string
}

variable "ops_email" {
  type        = string
  description = "Where the alarms of production are mailed"
  sensitive   = true
}
