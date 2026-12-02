# Synthetic fixture. Not a deployable configuration.

provider "aws" {
  region = var.region
}

locals {
  prefix = "kumo-${var.environment}"
}

module "network" {
  source          = "../../modules/network"
  prefix          = local.prefix
  vpc_cidr        = var.vpc_cidr
  private_subnets = var.private_subnets
  office_cidr     = var.office_cidr
}

module "data" {
  source                = "../../modules/data"
  prefix                = local.prefix
  private_subnet_ids    = module.network.private_subnet_ids
  db_security_group_id  = module.network.db_security_group_id
  instance_class        = var.db_instance_class
  backup_retention_days = var.backup_retention_days
  db_password           = var.db_password
  # KUMO-251: a replica in production only.
  enable_replica = true
}

module "app" {
  source                   = "../../modules/app"
  prefix                   = local.prefix
  vpc_id                   = module.network.vpc_id
  private_subnet_ids       = module.network.private_subnet_ids
  app_security_group_id    = module.network.app_security_group_id
  worker_security_group_id = module.network.worker_security_group_id
  receipts_bucket_name     = module.data.receipts_bucket_name
  receipts_bucket_arn      = module.data.receipts_bucket_arn
  alarm_topic_arn          = aws_sns_topic.alerts.arn
  desired_count            = var.api_desired_count
  admin_ami                = var.admin_ami
}

resource "aws_sns_topic" "alerts" {
  name = "${local.prefix}-alerts"
}

resource "aws_sns_topic_subscription" "ops" {
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.ops_email
}

# 本番の DB の CPU が 80% を超えたら当番に知らせる (KUMO-260)。
resource "aws_cloudwatch_metric_alarm" "orders_db_cpu" {
  alarm_name          = "${local.prefix}-orders-db-cpu"
  namespace           = "AWS/RDS"
  metric_name         = "CPUUtilization"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  threshold           = 80
  comparison_operator = "GreaterThanThreshold"

  dimensions = {
    DBInstanceIdentifier = module.data.db_identifier
  }

  alarm_actions = [aws_sns_topic.alerts.arn]
  ok_actions    = [aws_sns_topic.alerts.arn]
}
