# Synthetic fixture. Not a deployable configuration.

resource "azurerm_log_analytics_workspace" "main" {
  name                = "${var.prefix}-log"
  location            = var.location
  resource_group_name = var.resource_group_name
  retention_in_days   = var.retention_in_days
}

resource "azurerm_application_insights" "main" {
  name                = "${var.prefix}-appi"
  location            = var.location
  resource_group_name = var.resource_group_name
  workspace_id        = azurerm_log_analytics_workspace.main.id
  application_type    = "web"
}

resource "azurerm_monitor_action_group" "oncall" {
  name                = "${var.prefix}-ag-oncall"
  resource_group_name = var.resource_group_name
  short_name          = "oncall"
}
