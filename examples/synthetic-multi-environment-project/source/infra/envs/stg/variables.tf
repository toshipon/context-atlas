# Synthetic fixture. Not a deployable configuration. Every value is invented.

variable "location" {
  type    = string
  default = "japaneast"
}

variable "address_space" {
  type = list(string)
}

variable "app_replicas" {
  type    = number
  default = 1
}

variable "enable_overseer" {
  type    = bool
  default = false
}

variable "log_retention_days" {
  type    = number
  default = 30
}

