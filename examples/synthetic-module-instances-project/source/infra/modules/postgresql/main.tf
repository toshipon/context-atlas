# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_postgresql_flexible_server" "main" {
  name                = var.name
  location            = var.location
  resource_group_name = var.resource_group_name
  sku_name            = var.sku_name
  delegated_subnet_id = var.subnet_id

  tags = merge(var.tags, {
    component   = "postgresql"
    resource    = "azurerm_postgresql_flexible_server.main"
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

resource "azurerm_postgresql_flexible_server_database" "app" {
  name      = "app"
  server_id = azurerm_postgresql_flexible_server.main.id

  tags = merge(var.tags, {
    component   = "postgresql"
    resource    = "azurerm_postgresql_flexible_server_database.app"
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

resource "azurerm_postgresql_flexible_server_firewall_rule" "none" {
  name             = "deny-public"
  server_id        = azurerm_postgresql_flexible_server.main.id
  start_ip_address = "0.0.0.0"
  end_ip_address   = "0.0.0.0"

  tags = merge(var.tags, {
    component   = "postgresql"
    resource    = "azurerm_postgresql_flexible_server_firewall_rule.none"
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

