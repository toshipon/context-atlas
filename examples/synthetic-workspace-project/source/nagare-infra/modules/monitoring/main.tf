# Synthetic fixture. Not a deployable configuration.

resource "azurerm_log_analytics_workspace" "main" {
  name                = "${var.prefix}-log"
  location            = var.location
  resource_group_name = var.resource_group_name
  retention_in_days   = var.log_retention_days
}

resource "azurerm_monitor_diagnostic_setting" "database" {
  name                       = "${var.prefix}-diag-psql"
  target_resource_id         = var.database_server_id
  log_analytics_workspace_id = azurerm_log_analytics_workspace.main.id

  enabled_log {
    category = "PostgreSQLLogs"
  }
}
