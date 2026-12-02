# Synthetic fixture. Not a deployable configuration.

output "workspace_id" {
  description = "ID of the Log Analytics workspace"
  value       = azurerm_log_analytics_workspace.main.id
}

output "logs_storage_account_id" {
  value = azurerm_storage_account.logs.id
}
