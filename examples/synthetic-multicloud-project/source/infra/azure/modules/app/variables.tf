variable "name_prefix" {
  type = string
}

variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "subnet_id" {
  type = string
}

variable "log_analytics_workspace_id" {
  type = string
}

variable "application_insights_connection_string" {
  type      = string
  sensitive = true
}

variable "servicebus_namespace_id" {
  type = string
}

variable "queue_name" {
  type = string
}

variable "database_host" {
  type = string
}

variable "key_vault_id" {
  type = string
}

variable "api" {
  type = object({
    image        = string
    cpu          = number
    memory       = string
    min_replicas = number
    max_replicas = number
  })
}

variable "worker" {
  type = object({
    image        = string
    cpu          = number
    memory       = string
    min_replicas = number
    max_replicas = number
  })
}
