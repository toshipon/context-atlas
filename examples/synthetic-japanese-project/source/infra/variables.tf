variable "backup_retention_days" {
  description = "自動バックアップの保持日数（REQ-001 により 14 日以上）"
  type        = number
  default     = 14
}

variable "vpc_id" {
  description = "受注サービスの VPC"
  type        = string
}

# ｱｸｾｽﾛｸﾞの保存日数。ADR-0006 が承認されたら 365 にする
variable "access_log_retention_days" {
  description = "アクセスログの保存日数"
  type        = number
  default     = 90
}
