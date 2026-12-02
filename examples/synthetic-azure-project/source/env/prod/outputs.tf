# Synthetic fixture. Not a deployable configuration.

output "resource_group_name" {
  value = azurerm_resource_group.main.name
}

output "app_identity_principal_id" {
  description = "他のリポジトリがロールを割り当てるときに使う"
  value       = module.app.identity_principal_id
}
