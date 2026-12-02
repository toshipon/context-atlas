# Synthetic fixture. Not a deployable configuration.

locals {
  environment = "prod"
  prefix      = "tsumiki-${local.environment}"
  # リソースグループ名は命名規約 (WI #4099) に従う。
  resource_group_name = "${local.prefix}-rg"

  tags = {
    environment = local.environment
    owner       = "platform-team"
    cost_center = var.cost_center
  }
}
