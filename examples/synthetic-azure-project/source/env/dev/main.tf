# Synthetic fixture. Not a deployable configuration.

provider "azurerm" {
  features {}
}

resource "azurerm_resource_group" "main" {
  name     = local.resource_group_name
  location = var.location
  tags     = local.tags
}

module "network" {
  source = "../../modules/network"

  prefix              = local.prefix
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
}

module "monitoring" {
  source = "../../modules/monitoring"

  prefix              = local.prefix
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  log_retention_days  = var.log_retention_days
  key_vault_id        = data.azurerm_key_vault.shared.id
  # 開発環境では監査ログを集めない。費用を抑えるため (WI #4311)。
  enable_vault_diagnostics = var.enable_vault_diagnostics
  alert_webhook_url        = data.azurerm_key_vault_secret.alert_webhook.value
}

module "app" {
  source = "../../modules/app"

  prefix                     = local.prefix
  location                   = var.location
  resource_group_name        = azurerm_resource_group.main.name
  subnet_id                  = module.network.subnet_ids["app"]
  log_analytics_workspace_id = module.monitoring.workspace_id
  key_vault_id               = data.azurerm_key_vault.shared.id
}
