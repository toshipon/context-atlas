# Synthetic fixture. Not a deployable configuration.

resource "azurerm_user_assigned_identity" "apps" {
  name                = "${var.prefix}-id-apps"
  location            = var.location
  resource_group_name = var.resource_group_name
}

resource "azurerm_role_assignment" "key_vault_secrets" {
  scope                = var.key_vault_id
  role_definition_name = "Key Vault Secrets User"
  principal_id         = azurerm_user_assigned_identity.apps.principal_id
}

resource "azurerm_role_assignment" "servicebus_sender" {
  scope                = var.servicebus_id
  role_definition_name = "Azure Service Bus Data Sender"
  principal_id         = azurerm_user_assigned_identity.apps.principal_id
}
