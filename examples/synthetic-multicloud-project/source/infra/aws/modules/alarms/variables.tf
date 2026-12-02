variable "environment" {
  type = string
}

variable "queue_name" {
  type = string
}

variable "age_threshold_seconds" {
  type    = number
  default = 900
}
