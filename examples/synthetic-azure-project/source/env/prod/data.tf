# Synthetic fixture. Not a deployable configuration.

data "azurerm_client_config" "current" {}

# 共有 Key Vault は基盤チームの別リポジトリで管理している。ここでは参照だけする。
data "azurerm_key_vault" "shared" {
  name                = var.shared_key_vault_name
  resource_group_name = var.shared_resource_group_name
}

data "azurerm_key_vault_secret" "alert_webhook" {
  name         = "alert-webhook-url"
  key_vault_id = data.azurerm_key_vault.shared.id
}
