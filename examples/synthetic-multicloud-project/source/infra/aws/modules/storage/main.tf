resource "aws_dynamodb_table" "daily_sales" {
  name         = "kumo-${var.environment}-daily-sales"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "shop_id"
  range_key    = "date"

  attribute {
    name = "shop_id"
    type = "S"
  }

  attribute {
    name = "date"
    type = "S"
  }
}

resource "aws_s3_bucket" "reports" {
  bucket = "kumo-${var.environment}-reports"
}

resource "aws_s3_bucket_versioning" "reports" {
  bucket = aws_s3_bucket.reports.id

  versioning_configuration {
    status = "Enabled"
  }
}
