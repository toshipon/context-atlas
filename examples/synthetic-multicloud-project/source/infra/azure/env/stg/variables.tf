variable "location" {
  type = string
}

variable "tenant_id" {
  type = string
}

variable "purge_protection" {
  type = bool
}

variable "address_space" {
  type = list(string)
}

variable "subnet_prefixes" {
  type = object({
    app       = string
    data      = string
    endpoints = string
  })
}

variable "log_retention_in_days" {
  type = number
}

variable "database_sku" {
  type = string
}

variable "database_storage_mb" {
  type = number
}

variable "database_high_availability" {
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

variable "waf_mode" {
  type = string
}
