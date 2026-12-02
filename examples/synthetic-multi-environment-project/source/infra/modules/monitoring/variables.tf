# Synthetic fixture. Not a deployable configuration. Every value is invented.

variable "location" {
  type        = string
  description = "Azure region."
}

variable "resource_group_name" {
  type = string
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "enable_overseer" {
  type        = bool
  description = "Whether Overseer is switched on for the workspace."
  default     = false
}

variable "log_retention_days" {
  type    = number
  default = 30
}
