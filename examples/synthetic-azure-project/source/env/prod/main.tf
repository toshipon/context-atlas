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
  # WI #4127: 本番は社内プロキシの出口アドレスだけを許可する。
  allowed_source_ranges = var.allowed_source_ranges
}

module "monitoring" {
  source = "../../modules/monitoring"

  prefix                   = local.prefix
  location                 = var.location
  resource_group_name      = azurerm_resource_group.main.name
  log_retention_days       = var.log_retention_days
  key_vault_id             = data.azurerm_key_vault.shared.id
  enable_vault_diagnostics = true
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
  container_apps_sizing      = var.container_apps_sizing
  enable_private_endpoint    = true
  private_dns_zone_id        = module.network.vault_dns_zone_id
}

# 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
resource "azurerm_role_assignment" "deployer" {
  scope                = azurerm_resource_group.main.id
  role_definition_name = "Contributor"
  principal_id         = data.azurerm_client_config.current.object_id
}

# WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。
removed {
  from = azurerm_storage_account.legacy_logs

  lifecycle {
    destroy = false
  }
}

moved {
  from = azurerm_resource_group.rg
  to   = azurerm_resource_group.main
}

import {
  to = azurerm_role_assignment.deployer
  id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/tsumiki-prod-rg/providers/Microsoft.Authorization/roleAssignments/11111111-1111-1111-1111-111111111111"
}
