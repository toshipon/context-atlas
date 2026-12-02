variable "environment" {
  type = string
}

variable "memory_size" {
  type = number
}

variable "subnet_ids" {
  type = list(string)
}

variable "security_group_id" {
  type = string
}

variable "table_name" {
  type = string
}

variable "bucket_name" {
  type = string
}

variable "assume_role_policy" {
  type = string
}

variable "access_policy" {
  type = string
}
