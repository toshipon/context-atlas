# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_key_vault" "main" {
  name                     = var.name
  location                 = var.location
  resource_group_name      = var.resource_group_name
  sku_name                 = "standard"
  tenant_id                = var.tenant_id
  purge_protection_enabled = var.purge_protection

  tags = merge(var.tags, {
    component   = "key_vault"
    resource    = "azurerm_key_vault.main"
    managed_by  = "terraform"
    cost_center = var.cost_center
    owner       = var.owner
    data_class  = var.data_class
  })

  lifecycle {
    # Set by the platform team's policy after creation.
    ignore_changes = [
      tags["created_at"],
      tags["created_by"],
      tags["updated_at"],
    ]
  }
}

