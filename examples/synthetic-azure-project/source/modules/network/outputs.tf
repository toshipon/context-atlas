# Synthetic fixture. Not a deployable configuration.

output "vnet_id" {
  description = "ID of the virtual network"
  value       = azurerm_virtual_network.main.id
}

output "subnet_ids" {
  description = "Subnet IDs by name"
  value       = { for subnet_key, subnet_item in azurerm_subnet.main : subnet_key => subnet_item.id }
}

output "vault_dns_zone_id" {
  value = azurerm_private_dns_zone.vault.id
}
