resource "azurerm_resource_group" "main" {
  name     = "rg-kumo-prod"
  location = var.location
}

resource "azurerm_key_vault" "main" {
  name                      = "kv-kumo-prod"
  location                  = var.location
  resource_group_name       = azurerm_resource_group.main.name
  tenant_id                 = var.tenant_id
  sku_name                  = "standard"
  enable_rbac_authorization = true
  purge_protection_enabled  = var.purge_protection
}

module "network" {
  source              = "../../modules/network"
  name_prefix         = local.name_prefix
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
  subnet_prefixes     = var.subnet_prefixes
}

module "monitoring" {
  source                  = "../../modules/monitoring"
  name_prefix             = local.name_prefix
  location                = var.location
  resource_group_name     = azurerm_resource_group.main.name
  retention_in_days       = var.log_retention_in_days
  servicebus_namespace_id = module.messaging.namespace_id
}

module "messaging" {
  source              = "../../modules/messaging"
  name_prefix         = local.name_prefix
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.subnet_ids["endpoints"]
  dns_zone_id         = module.network.servicebus_dns_zone_id
}

module "database" {
  source                 = "../../modules/database"
  name_prefix            = local.name_prefix
  location               = var.location
  resource_group_name    = azurerm_resource_group.main.name
  sku_name               = var.database_sku
  storage_mb             = var.database_storage_mb
  high_availability_mode = var.database_high_availability
  subnet_id              = module.network.subnet_ids["data"]
  dns_zone_id            = module.network.postgres_dns_zone_id
}

module "app" {
  source                                 = "../../modules/app"
  name_prefix                            = local.name_prefix
  location                               = var.location
  resource_group_name                    = azurerm_resource_group.main.name
  subnet_id                              = module.network.subnet_ids["app"]
  log_analytics_workspace_id             = module.monitoring.workspace_id
  application_insights_connection_string = module.monitoring.connection_string
  servicebus_namespace_id                = module.messaging.namespace_id
  queue_name                             = module.messaging.queue_name
  database_host                          = module.database.fqdn
  key_vault_id                           = azurerm_key_vault.main.id
  api                                    = var.api
  worker                                 = var.worker
}

module "edge" {
  source              = "../../modules/edge"
  name_prefix         = local.name_prefix
  resource_group_name = azurerm_resource_group.main.name
  origin_host_name    = module.app.api_fqdn
  waf_mode            = var.waf_mode
}
