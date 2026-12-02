output "table_name" {
  value = aws_dynamodb_table.daily_sales.name
}

output "bucket_name" {
  value = aws_s3_bucket.reports.bucket
}
