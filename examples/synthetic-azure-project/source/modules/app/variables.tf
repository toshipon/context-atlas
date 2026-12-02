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

variable "subnet_id" {
  description = "Subnet the container apps environment is injected into"
  type        = string
}

variable "log_analytics_workspace_id" {
  type = string
}

variable "key_vault_id" {
  description = "アプリが読み取る共有 Key Vault の ID"
  type        = string
}

variable "container_apps_sizing" {
  description = "コンテナアプリごとのサイズ設定"
  type = map(object({
    image        = string
    cpu          = number
    memory       = string
    min_replicas = number
    max_replicas = number
  }))
  default = {
    core_api = {
      image        = "registry.example.invalid/tsumiki/user-api:1.4.2"
      cpu          = 0.25
      memory       = "0.5Gi"
      min_replicas = 0
      max_replicas = 2
    }
  }
}

variable "enable_private_endpoint" {
  description = "Key Vault への Private Endpoint を作成するかどうか"
  type        = bool
  default     = false
}

variable "private_dns_zone_id" {
  type    = string
  default = null
}
