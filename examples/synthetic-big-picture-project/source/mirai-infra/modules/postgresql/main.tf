# Synthetic fixture. Not a deployable configuration.

resource "azurerm_postgresql_flexible_server" "main" {
  name                = "${var.prefix}-psql"
  location            = var.location
  resource_group_name = var.resource_group_name
  version             = "16"
  sku_name            = var.sku_name
  delegated_subnet_id = var.subnet_id
  private_dns_zone_id = var.private_dns_zone_id
  storage_mb          = 65536
}

resource "azurerm_postgresql_flexible_server_database" "mirai" {
  name      = "mirai"
  server_id = azurerm_postgresql_flexible_server.main.id
}
