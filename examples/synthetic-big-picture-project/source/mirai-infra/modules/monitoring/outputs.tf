output "workspace_id" {
  value = azurerm_log_analytics_workspace.main.id
}

output "app_insights_id" {
  value = azurerm_application_insights.main.id
}
