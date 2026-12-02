# Synthetic fixture. Not a deployable configuration.

variable "location" {
  type    = string
  default = "japaneast"
}

variable "address_space" {
  type = list(string)
}

variable "log_retention_days" {
  description = "ログの保持日数"
  type        = number
}

variable "cost_center" {
  type = string
}

variable "shared_key_vault_name" {
  type = string
}

variable "shared_resource_group_name" {
  type = string
}

variable "enable_vault_diagnostics" {
  type    = bool
  default = false
}
