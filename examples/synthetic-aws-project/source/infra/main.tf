# Synthetic fixture. Not a deployable configuration.

resource "aws_security_group" "db" {
  name        = "orders-db"
  description = "Allow PostgreSQL from the orders API only"
  vpc_id      = var.vpc_id

  ingress {
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [var.api_security_group_id]
  }
}

resource "aws_db_instance" "orders" {
  identifier              = "orders"
  engine                  = "postgres"
  instance_class          = "db.t4g.medium"
  allocated_storage       = 50
  multi_az                = true
  backup_retention_period = var.backup_retention_days
  deletion_protection     = false
  storage_encrypted       = true
  vpc_security_group_ids  = [aws_security_group.db.id]
}

resource "aws_ecs_service" "api" {
  name            = "orders-api"
  cluster         = var.ecs_cluster_arn
  task_definition = var.api_task_definition_arn
  desired_count   = 2
}
