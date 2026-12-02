output "subnet_ids" {
  value = {
    app       = azurerm_subnet.app.id
    data      = azurerm_subnet.data.id
    endpoints = azurerm_subnet.endpoints.id
  }
}

output "postgres_dns_zone_id" {
  value = azurerm_private_dns_zone.postgres.id
}

output "servicebus_dns_zone_id" {
  value = azurerm_private_dns_zone.servicebus.id
}
