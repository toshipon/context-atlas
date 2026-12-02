# Synthetic fixture. Not a deployable configuration.

output "vpc_id" {
  value = aws_vpc.main.id
}

output "private_subnet_ids" {
  value = [for subnet in aws_subnet.private : subnet.id]
}

output "app_security_group_id" {
  value = aws_security_group.app.id
}

output "worker_security_group_id" {
  value = aws_security_group.worker.id
}

output "db_security_group_id" {
  value = aws_security_group.db.id
}
