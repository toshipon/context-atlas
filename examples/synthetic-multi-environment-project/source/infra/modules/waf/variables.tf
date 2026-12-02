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

variable "mode" {
  type    = string
  default = "Detection"
}
