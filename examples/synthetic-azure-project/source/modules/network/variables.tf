# Synthetic fixture. Not a deployable configuration.

variable "prefix" {
  description = "Name prefix shared by every resource of one environment"
  type        = string
}

variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "address_space" {
  description = "仮想ネットワークのアドレス空間"
  type        = list(string)
}

variable "subnets" {
  description = "サブネットごとのアドレス範囲"
  type = map(object({
    address_prefix = string
  }))
  default = {
    app = {
      address_prefix = "10.20.1.0/24"
    }
    data = {
      address_prefix = "10.20.2.0/24"
    }
  }
}

variable "allowed_source_ranges" {
  description = "Source ranges allowed to reach the app subnet over HTTPS"
  type        = list(string)
  default     = []
}
