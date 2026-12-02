# Synthetic fixture. Not a deployable configuration.

variable "prefix" {
  type        = string
  description = "Prefix of every name"
}

variable "vpc_cidr" {
  type = string
}

variable "private_subnets" {
  type        = map(string)
  description = "Address ranges of the private subnets, by the letter of their zone"
  default = {
    a = "10.30.1.0/24"
    c = "10.30.2.0/24"
  }
}

variable "office_cidr" {
  type        = string
  description = "Address range of the office, the only one that reaches the load balancer"
}
