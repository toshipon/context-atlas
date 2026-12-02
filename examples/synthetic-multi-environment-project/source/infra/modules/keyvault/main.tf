# Synthetic fixture. Not a deployable configuration. Every value is invented.

# Called from the environments by a pinned reference to the repository, not by a path.
resource "azurerm_key_vault" "main" {
  name                = "kv-kumo-example"
  location            = var.location
  resource_group_name = var.resource_group_name
  sku_name            = "standard"
  tenant_id           = "00000000-0000-0000-0000-000000000000"
  tags                = var.tags
}
