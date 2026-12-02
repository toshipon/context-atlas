# Synthetic fixture. Not a deployable configuration.

data "azurerm_key_vault" "shared" {
  name                = var.shared_key_vault_name
  resource_group_name = var.shared_resource_group_name
}

data "azurerm_key_vault_secret" "alert_webhook" {
  name         = "alert-webhook-url"
  key_vault_id = data.azurerm_key_vault.shared.id
}
