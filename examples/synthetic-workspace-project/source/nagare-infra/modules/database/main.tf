# Synthetic fixture. Not a deployable configuration.

resource "azurerm_private_dns_zone" "postgres" {
  name                = "nagare.postgres.database.azure.com"
  resource_group_name = var.resource_group_name
}

resource "azurerm_postgresql_flexible_server" "main" {
  name                   = "${var.prefix}-psql"
  location               = var.location
  resource_group_name    = var.resource_group_name
  version                = "16"
  delegated_subnet_id    = var.subnet_id
  private_dns_zone_id    = azurerm_private_dns_zone.postgres.id
  sku_name               = var.sku_name
  storage_mb             = 32768
  backup_retention_days  = var.backup_retention_days
  public_network_access_enabled = false
}

resource "azurerm_postgresql_flexible_server_database" "app" {
  name      = "nagare"
  server_id = azurerm_postgresql_flexible_server.main.id
}
