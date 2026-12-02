output "namespace_id" {
  value = azurerm_servicebus_namespace.main.id
}

output "queue_name" {
  value = azurerm_servicebus_queue.orders.name
}
