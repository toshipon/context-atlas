# Synthetic fixture. Not a deployable configuration.

variable "prefix" {
  type = string
}

variable "private_subnet_ids" {
  type = list(string)
}

variable "db_security_group_id" {
  type        = string
  description = "Security group of the orders database"
}

variable "instance_class" {
  type    = string
  default = "db.t4g.medium"
}

variable "backup_retention_days" {
  type    = number
  default = 7
}

variable "db_password" {
  type      = string
  sensitive = true
}

variable "enable_replica" {
  type    = bool
  default = false
}
