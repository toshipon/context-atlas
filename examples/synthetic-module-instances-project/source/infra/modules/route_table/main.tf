# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_route_table" "main" {
  name                = var.name
  location            = var.location
  resource_group_name = var.resource_group_name

  tags = merge(var.tags, {
    component   = "route_table"
    resource    = "azurerm_route_table.main"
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

resource "azurerm_route" "default" {
  name                = "default"
  resource_group_name = var.resource_group_name
  route_table_name    = azurerm_route_table.main.name
  address_prefix      = "0.0.0.0/0"
  next_hop_type       = "Internet"

  tags = merge(var.tags, {
    component   = "route_table"
    resource    = "azurerm_route.default"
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

resource "azurerm_subnet_route_table_association" "main" {
  subnet_id      = var.subnet_id
  route_table_id = azurerm_route_table.main.id

  tags = merge(var.tags, {
    component   = "route_table"
    resource    = "azurerm_subnet_route_table_association.main"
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

