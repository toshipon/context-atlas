# Synthetic fixture. Not a deployable configuration.

locals {
  environment         = "dev"
  prefix              = "tsumiki-${local.environment}"
  resource_group_name = "${local.prefix}-rg"

  tags = {
    environment = local.environment
    owner       = "platform-team"
    cost_center = var.cost_center
  }
}
