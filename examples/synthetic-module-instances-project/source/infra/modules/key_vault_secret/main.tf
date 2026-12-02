# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_key_vault_secret" "connection" {
  name         = "${var.name}-connection"
  key_vault_id = var.key_vault_id
  value        = var.connection_reference

  tags = merge(var.tags, {
    component   = "key_vault_secret"
    resource    = "azurerm_key_vault_secret.connection"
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

resource "azurerm_key_vault_secret" "api_key" {
  name         = "${var.name}-api-key"
  key_vault_id = var.key_vault_id
  value        = var.api_key_reference

  tags = merge(var.tags, {
    component   = "key_vault_secret"
    resource    = "azurerm_key_vault_secret.api_key"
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

