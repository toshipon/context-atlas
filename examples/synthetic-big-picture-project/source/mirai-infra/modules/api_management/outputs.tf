output "gateway_host" {
  value = trimprefix(azurerm_api_management.main.gateway_url, "https://")
}
