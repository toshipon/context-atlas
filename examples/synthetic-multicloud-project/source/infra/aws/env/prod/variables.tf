variable "cidr_block" {
  type = string
}

variable "lambda_memory_size" {
  type = number
}

variable "assume_role_policy" {
  type = string
}

variable "access_policy" {
  type = string
}
