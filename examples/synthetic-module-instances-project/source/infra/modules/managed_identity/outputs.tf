# Synthetic fixture. Not a deployable configuration. Every value is invented.

output "id" {
  value = azurerm_user_assigned_identity.main.id
}

output "principal_id" {
  value = azurerm_user_assigned_identity.main.principal_id
}

