# 受注データベース（ADR-0001）
resource "aws_db_instance" "orders" {
  identifier              = "hoshizora-orders"
  engine                  = "postgres"
  instance_class          = "db.t4g.medium"
  allocated_storage       = 50
  multi_az                = true # ADR-0001 でマルチ AZ にすると決めた
  backup_retention_period = var.backup_retention_days
  # 誤削除を防ぐため（ADR-0003）
  deletion_protection    = true
  storage_encrypted      = true
  vpc_security_group_ids = [aws_security_group.db.id]
}

# データベース用のセキュリティグループ
resource "aws_security_group" "db" {
  name        = "hoshizora-orders-db"
  description = "受注データベースへの接続"
  vpc_id      = var.vpc_id
}

# ALB のアクセスログの保存先（ADR-0005）
resource "aws_s3_bucket" "access_logs" {
  bucket = "hoshizora-access-logs"
}
