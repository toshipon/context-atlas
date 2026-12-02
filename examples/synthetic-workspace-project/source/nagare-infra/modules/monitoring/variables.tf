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
  type    = number
  default = 30
}

variable "database_server_id" {
  type = string
}
