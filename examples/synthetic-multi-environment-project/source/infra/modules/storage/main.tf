# Synthetic fixture. Not a deployable configuration. Every value is invented.

# Not called by any environment yet.
resource "azurerm_storage_account" "main" {
  name                     = "stkumoexample"
  location                 = var.location
  resource_group_name      = var.resource_group_name
  account_tier             = "Standard"
  account_replication_type = "LRS"
  tags                     = var.tags
}
