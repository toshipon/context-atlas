variable "location" {
  type    = string
  default = "japaneast"
}

variable "address_space" {
  type = string
}

variable "log_retention_days" {
  type = number
}

variable "database_sku_name" {
  type = string
}

variable "redis_sku_name" {
  type = string
}

variable "redis_capacity" {
  type = number
}

variable "apim_sku_name" {
  type = string
}

variable "waf_mode" {
  type = string
}

variable "image_tag" {
  type = string
}

variable "import_schedule" {
  type        = string
  description = "為替取込ジョブを起動する cron 式"
}
