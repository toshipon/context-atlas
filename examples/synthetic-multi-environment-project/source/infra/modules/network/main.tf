# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_virtual_network" "main" {
  name                = "vnet-kumo"
  location            = var.location
  resource_group_name = var.resource_group_name
  address_space       = var.address_space
  tags                = var.tags
}
