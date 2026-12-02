# Synthetic fixture. Not a deployable configuration.

variable "prefix" {
  type = string
}

variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "log_retention_days" {
  description = "ログの保持日数"
  type        = number
  default     = 30
}

variable "key_vault_id" {
  type = string
}

variable "enable_vault_diagnostics" {
  description = "Key Vault の監査ログを収集するかどうか"
  type        = bool
  default     = false
}

variable "alert_webhook_url" {
  description = "Webhook the action group calls"
  type        = string
  sensitive   = true
}

variable "alert_receivers" {
  description = "People who are mailed when an alert fires"
  type = list(object({
    name  = string
    email = string
  }))
  default = []
}
