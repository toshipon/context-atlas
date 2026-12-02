# Synthetic fixture. Not a deployable configuration.

output "db_identifier" {
  value = aws_db_instance.orders.identifier
}

output "db_endpoint" {
  value = aws_db_instance.orders.address
}

output "receipts_bucket_name" {
  value = aws_s3_bucket.receipts.bucket
}

output "receipts_bucket_arn" {
  value = aws_s3_bucket.receipts.arn
}
