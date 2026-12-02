# Synthetic fixture. Not a deployable configuration.

output "identity_principal_id" {
  description = "Principal of the identity the container apps run as"
  value       = azurerm_user_assigned_identity.app.principal_id
}

output "environment_id" {
  value = azurerm_container_app_environment.main.id
}
