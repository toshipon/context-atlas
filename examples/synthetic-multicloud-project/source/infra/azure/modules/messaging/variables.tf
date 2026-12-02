variable "name_prefix" {
  type = string
}

variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "sku" {
  type    = string
  default = "Standard"
}

variable "subnet_id" {
  type = string
}

variable "dns_zone_id" {
  type = string
}
