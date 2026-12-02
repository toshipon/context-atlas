output "namespace_id" {
  value = azurerm_servicebus_namespace.main.id
}

output "namespace_name" {
  value = azurerm_servicebus_namespace.main.name
}

output "price_queue_name" {
  value = azurerm_servicebus_queue.prices.name
}
