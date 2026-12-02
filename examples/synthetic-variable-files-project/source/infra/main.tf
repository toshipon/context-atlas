# Synthetic fixture. Not a deployable configuration.

resource "aws_db_instance" "ledger" {
  identifier              = "ledger"
  engine                  = "postgres"
  instance_class          = var.db_instance_class
  allocated_storage       = 20
  multi_az                = var.multi_az
  backup_retention_period = var.backup_retention_days
  storage_encrypted       = true
}

resource "aws_ecs_service" "api" {
  name          = "ledger-api"
  cluster       = "ledger"
  desired_count = var.api_replicas
}
