# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_servicebus_namespace" "main" {
  name                = var.name
  location            = var.location
  resource_group_name = var.resource_group_name
  sku                 = var.sku

  tags = merge(var.tags, {
    component   = "servicebus"
    resource    = "azurerm_servicebus_namespace.main"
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

resource "azurerm_servicebus_queue" "orders" {
  name         = "orders"
  namespace_id = azurerm_servicebus_namespace.main.id

  tags = merge(var.tags, {
    component   = "servicebus"
    resource    = "azurerm_servicebus_queue.orders"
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

resource "azurerm_servicebus_queue" "notices" {
  name         = "notices"
  namespace_id = azurerm_servicebus_namespace.main.id

  tags = merge(var.tags, {
    component   = "servicebus"
    resource    = "azurerm_servicebus_queue.notices"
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

