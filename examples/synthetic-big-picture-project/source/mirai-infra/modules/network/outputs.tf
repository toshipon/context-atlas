output "apps_subnet_id" {
  value = azurerm_subnet.apps.id
}

output "data_subnet_id" {
  value = azurerm_subnet.data.id
}

output "endpoints_subnet_id" {
  value = azurerm_subnet.endpoints.id
}

output "postgres_dns_zone_id" {
  value = azurerm_private_dns_zone.postgres.id
}
