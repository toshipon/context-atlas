# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_storage_account" "main" {
  name                     = var.name
  location                 = var.location
  resource_group_name      = var.resource_group_name
  account_tier             = "Standard"
  account_replication_type = var.replication

  tags = merge(var.tags, {
    component   = "storage_account"
    resource    = "azurerm_storage_account.main"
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

resource "azurerm_storage_container" "main" {
  name               = var.container_name
  storage_account_id = azurerm_storage_account.main.id

  tags = merge(var.tags, {
    component   = "storage_account"
    resource    = "azurerm_storage_container.main"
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

