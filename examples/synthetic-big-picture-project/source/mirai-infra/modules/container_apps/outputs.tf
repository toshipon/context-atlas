output "environment_id" {
  value = azurerm_container_app_environment.main.id
}

output "api_url" {
  value = "https://${azurerm_container_app.api.ingress[0].fqdn}"
}

output "web_fqdn" {
  value = azurerm_container_app.web.ingress[0].fqdn
}
