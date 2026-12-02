# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_private_endpoint" "main" {
  name                = var.name
  location            = var.location
  resource_group_name = var.resource_group_name
  subnet_id           = var.subnet_id
  target_resource_id  = var.target_resource_id

  tags = merge(var.tags, {
    component   = "private_endpoint"
    resource    = "azurerm_private_endpoint.main"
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

resource "azurerm_private_dns_zone_virtual_network_link" "main" {
  name                = "${var.name}-link"
  resource_group_name = var.resource_group_name
  virtual_network_id  = var.vnet_id

  tags = merge(var.tags, {
    component   = "private_endpoint"
    resource    = "azurerm_private_dns_zone_virtual_network_link.main"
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

