# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_container_app_environment" "main" {
  name                       = "cae-kumo"
  location                   = var.location
  resource_group_name        = var.resource_group_name
  log_analytics_workspace_id = var.workspace_id
  tags                       = var.tags
}

resource "azurerm_container_app" "api" {
  name                         = "ca-kumo-api"
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = var.resource_group_name
  revision_mode                = "Single"

  template {
    min_replicas = var.replicas
    max_replicas = var.replicas
  }
}
