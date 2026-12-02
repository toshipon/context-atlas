# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_log_analytics_workspace" "main" {
  name                = "log-kumo"
  location            = var.location
  resource_group_name = var.resource_group_name
  retention_in_days   = var.log_retention_days
  tags                = var.tags
}

resource "azurerm_sentinel_log_analytics_workspace_onboarding" "main" {
  count        = var.enable_overseer ? 1 : 0
  workspace_id = azurerm_log_analytics_workspace.main.id
}
