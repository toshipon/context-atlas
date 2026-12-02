# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_network_security_group" "apps" {
  name                = "${var.name}-nsg"
  location            = var.location
  resource_group_name = var.resource_group_name

  tags = merge(var.tags, {
    component   = "networking"
    resource    = "azurerm_network_security_group.apps"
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

resource "azurerm_network_security_rule" "https" {
  name                        = "allow-https"
  priority                    = 100
  direction                   = "Inbound"
  access                      = "Allow"
  protocol                    = "Tcp"
  network_security_group_name = azurerm_network_security_group.apps.name
  resource_group_name         = var.resource_group_name

  tags = merge(var.tags, {
    component   = "networking"
    resource    = "azurerm_network_security_rule.https"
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

resource "azurerm_subnet_network_security_group_association" "apps" {
  subnet_id                 = var.subnet_id
  network_security_group_id = azurerm_network_security_group.apps.id

  tags = merge(var.tags, {
    component   = "networking"
    resource    = "azurerm_subnet_network_security_group_association.apps"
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

