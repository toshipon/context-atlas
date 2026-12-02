# Synthetic fixture. Not a deployable configuration.

resource "aws_db_subnet_group" "orders" {
  name       = "${var.prefix}-orders"
  subnet_ids = var.private_subnet_ids
}

resource "aws_db_parameter_group" "orders" {
  name   = "${var.prefix}-orders-pg16"
  family = "postgres16"

  parameter {
    name  = "log_min_duration_statement"
    value = "500"
  }

  # ORD-311: the auditors read every connection.
  parameter {
    name  = "log_connections"
    value = "1"
  }
}

# ADR 0001: the orders database outlives the stack, and a final snapshot is always taken.
resource "aws_db_instance" "orders" {
  identifier             = "${var.prefix}-orders"
  engine                 = "postgres"
  engine_version         = "16.4"
  instance_class         = var.instance_class
  allocated_storage      = 100
  username               = "orders_admin"
  password               = var.db_password
  db_subnet_group_name   = aws_db_subnet_group.orders.name
  parameter_group_name   = aws_db_parameter_group.orders.name
  vpc_security_group_ids = [var.db_security_group_id]
  # KUMO-198: seven days unless an environment says otherwise.
  backup_retention_period = var.backup_retention_days
  deletion_protection     = true
  skip_final_snapshot     = false

  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_db_instance" "replica" {
  count = var.enable_replica ? 1 : 0

  identifier             = "${var.prefix}-orders-replica"
  replicate_source_db    = aws_db_instance.orders.identifier
  instance_class         = var.instance_class
  parameter_group_name   = aws_db_parameter_group.orders.name
  vpc_security_group_ids = [var.db_security_group_id]
}

resource "aws_s3_bucket" "receipts" {
  bucket = "${var.prefix}-receipts"
}

resource "aws_s3_bucket_versioning" "receipts" {
  bucket = aws_s3_bucket.receipts.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "receipts" {
  bucket = aws_s3_bucket.receipts.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "aws:kms"
    }
  }
}

resource "aws_s3_bucket_public_access_block" "receipts" {
  bucket                  = aws_s3_bucket.receipts.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

data "aws_iam_policy_document" "receipts" {
  statement {
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.receipts.arn, "${aws_s3_bucket.receipts.arn}/*"]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

# 暗号化されていない通信は拒否する (KUMO-205)。
resource "aws_s3_bucket_policy" "receipts" {
  bucket = aws_s3_bucket.receipts.id
  policy = data.aws_iam_policy_document.receipts.json
}
