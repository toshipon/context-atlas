# Synthetic fixture. Not a deployable configuration.

variable "location" {
  type    = string
  default = "japaneast"
}

variable "address_space" {
  type = list(string)
}

variable "allowed_source_ranges" {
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

variable "container_apps_sizing" {
  type = map(object({
    image        = string
    cpu          = number
    memory       = string
    min_replicas = number
    max_replicas = number
  }))
}

variable "ops_contact" {
  description = "Who is called first when production alerts"
  type        = string
  sensitive   = true
}

variable "deploy_client_secret" {
  type = string
}
