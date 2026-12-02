# Synthetic fixture. Not a deployable configuration.

variable "prefix" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "private_subnet_ids" {
  type = list(string)
}

variable "app_security_group_id" {
  type = string
}

variable "worker_security_group_id" {
  type = string
}

variable "receipts_bucket_name" {
  type = string
}

variable "receipts_bucket_arn" {
  type = string
}

variable "alarm_topic_arn" {
  type        = string
  description = "Topic the alarms of the application send to"
}

variable "desired_count" {
  type    = number
  default = 2
}

variable "admin_ami" {
  type = string
}
