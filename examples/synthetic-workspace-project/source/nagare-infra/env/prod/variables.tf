variable "location" {
  type    = string
  default = "japaneast"
}

variable "address_space" {
  type = list(string)
}

variable "log_retention_days" {
  type = number
}

variable "database_sku_name" {
  type = string
}

variable "backup_retention_days" {
  type = number
}

variable "image" {
  type = string
}

variable "min_replicas" {
  type = number
}
