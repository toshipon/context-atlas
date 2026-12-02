# Synthetic fixture. Not a deployable configuration. Every value is invented.

output "id" {
  value = azurerm_servicebus_namespace.main.id
}

output "orders_queue_id" {
  value = azurerm_servicebus_queue.orders.id
}

