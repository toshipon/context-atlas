output "subnet_ids" {
  value = [aws_subnet.private_a.id, aws_subnet.private_c.id]
}

output "security_group_id" {
  value = aws_security_group.lambda.id
}
