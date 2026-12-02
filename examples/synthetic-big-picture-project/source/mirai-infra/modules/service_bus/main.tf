# Synthetic fixture. Not a deployable configuration.

resource "azurerm_servicebus_namespace" "main" {
  name                = "${var.prefix}-sb"
  location            = var.location
  resource_group_name = var.resource_group_name
  sku                 = "Standard"
}

resource "azurerm_servicebus_queue" "alerts" {
  name         = "price-alerts"
  namespace_id = azurerm_servicebus_namespace.main.id
}

resource "azurerm_servicebus_queue" "prices" {
  name         = "prices-imported"
  namespace_id = azurerm_servicebus_namespace.main.id
}
