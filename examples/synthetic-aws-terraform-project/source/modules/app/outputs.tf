# Synthetic fixture. Not a deployable configuration.

output "api_service_name" {
  value = aws_ecs_service.api.name
}

output "receipt_writer_function_name" {
  value = aws_lambda_function.receipt_writer.function_name
}
