# Synthetic fixture. Not a deployable configuration.

resource "azurerm_api_management" "main" {
  name                = "${var.prefix}-apim"
  location            = var.location
  resource_group_name = var.resource_group_name
  publisher_name      = "Mirai"
  publisher_email     = "platform@example.invalid"
  sku_name            = var.sku_name
}

resource "azurerm_api_management_api" "mirai" {
  name                = "mirai-api"
  resource_group_name = var.resource_group_name
  api_management_name = azurerm_api_management.main.name
  revision            = "1"
  path                = "v1"
  protocols           = ["https"]
}

resource "azurerm_api_management_backend" "api" {
  name                = "container-app-api"
  resource_group_name = var.resource_group_name
  api_management_name = azurerm_api_management.main.name
  protocol            = "http"
  url                 = var.backend_url
}

resource "azurerm_api_management_logger" "insights" {
  name                = "app-insights"
  api_management_name = azurerm_api_management.main.name
  resource_group_name = var.resource_group_name
  resource_id         = var.app_insights_id
}
