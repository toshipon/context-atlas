# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_cdn_frontdoor_firewall_policy" "main" {
  name                = var.name
  resource_group_name = var.resource_group_name
  sku_name            = "Premium_AzureFrontDoor"
  mode                = var.mode

  tags = merge(var.tags, {
    component   = "frontdoor_waf_policy"
    resource    = "azurerm_cdn_frontdoor_firewall_policy.main"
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

resource "azurerm_cdn_frontdoor_security_policy" "main" {
  name                     = "${var.name}-security"
  cdn_frontdoor_profile_id = var.profile_id

  tags = merge(var.tags, {
    component   = "frontdoor_waf_policy"
    resource    = "azurerm_cdn_frontdoor_security_policy.main"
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

