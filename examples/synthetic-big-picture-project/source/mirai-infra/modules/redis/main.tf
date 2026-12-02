# Synthetic fixture. Not a deployable configuration.

resource "azurerm_redis_cache" "main" {
  name                          = "${var.prefix}-redis"
  location                      = var.location
  resource_group_name           = var.resource_group_name
  capacity                      = var.capacity
  family                        = "C"
  sku_name                      = var.sku_name
  public_network_access_enabled = false
}

resource "azurerm_private_endpoint" "redis" {
  name                = "${var.prefix}-pe-redis"
  location            = var.location
  resource_group_name = var.resource_group_name
  subnet_id           = var.subnet_id

  private_service_connection {
    name                           = "redis"
    private_connection_resource_id = azurerm_redis_cache.main.id
    subresource_names              = ["redisCache"]
    is_manual_connection           = false
  }
}
