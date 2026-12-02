# Synthetic fixture. Not a deployable configuration. Every value is invented.

output "vnet_id" {
  value = azurerm_virtual_network.main.id
}

output "apps_subnet_id" {
  value = azurerm_subnet.apps.id
}

output "data_subnet_id" {
  value = azurerm_subnet.data.id
}

output "endpoints_subnet_id" {
  value = azurerm_subnet.endpoints.id
}

