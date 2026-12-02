# Synthetic fixture. Not a deployable configuration. Every value is invented.

# The CDN in front of every environment. Applied on its own, not an environment.
provider "azurerm" {
  features {}
}

resource "azurerm_resource_group" "main" {
  name     = "rg-kumo-edge"
  location = var.location
}

resource "azurerm_cdn_frontdoor_profile" "main" {
  name                = "afd-kumo"
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = var.frontdoor_sku
}

resource "azurerm_cdn_frontdoor_endpoint" "web" {
  name                     = "kumo-web"
  cdn_frontdoor_profile_id = azurerm_cdn_frontdoor_profile.main.id
}

resource "azurerm_cdn_frontdoor_rule_set" "headers" {
  name                     = "headers"
  cdn_frontdoor_profile_id = azurerm_cdn_frontdoor_profile.main.id
}
