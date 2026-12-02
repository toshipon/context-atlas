# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_dns_zone" "main" {
  name                = var.zone_name
  resource_group_name = var.resource_group_name

  tags = merge(var.tags, {
    component   = "dns_zone"
    resource    = "azurerm_dns_zone.main"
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

resource "azurerm_dns_cname_record" "portal" {
  name                = "portal"
  zone_name           = azurerm_dns_zone.main.name
  resource_group_name = var.resource_group_name
  ttl                 = 300
  record              = var.target

  tags = merge(var.tags, {
    component   = "dns_zone"
    resource    = "azurerm_dns_cname_record.portal"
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

