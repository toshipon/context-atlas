# Synthetic fixture. Not a deployable configuration.

provider "azurerm" {
  features {}
}

resource "azurerm_resource_group" "main" {
  name     = "mirai-prod-rg"
  location = var.location
}

module "network" {
  source = "../../modules/network"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
}

module "monitoring" {
  source = "../../modules/monitoring"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  retention_in_days   = var.log_retention_days
}

module "identity" {
  source = "../../modules/identity"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  key_vault_id        = module.key_vault.key_vault_id
  servicebus_id       = module.service_bus.namespace_id
}

module "key_vault" {
  source = "../../modules/key_vault"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.endpoints_subnet_id
}

module "postgresql" {
  source = "../../modules/postgresql"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.data_subnet_id
  private_dns_zone_id = module.network.postgres_dns_zone_id
  sku_name            = var.database_sku_name
}

module "redis" {
  source = "../../modules/redis"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = var.redis_sku_name
  capacity            = var.redis_capacity
  subnet_id           = module.network.endpoints_subnet_id
}

module "service_bus" {
  source = "../../modules/service_bus"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "container_apps" {
  source = "../../modules/container_apps"

  prefix                     = "mirai-prod"
  location                   = var.location
  resource_group_name        = azurerm_resource_group.main.name
  subnet_id                  = module.network.apps_subnet_id
  log_analytics_workspace_id = module.monitoring.workspace_id
  identity_id                = module.identity.identity_id
  database_host              = module.postgresql.fqdn
  redis_host                 = module.redis.hostname
  servicebus_namespace       = module.service_bus.namespace_name
  key_vault_uri              = module.key_vault.vault_uri
  image_tag                  = var.image_tag
}

module "api_management" {
  source = "../../modules/api_management"

  prefix              = "mirai-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = var.apim_sku_name
  backend_url         = module.container_apps.api_url
  app_insights_id     = module.monitoring.app_insights_id
}

module "front_door" {
  source = "../../modules/front_door"

  prefix              = "mirai-prod"
  resource_group_name = azurerm_resource_group.main.name
  api_host            = module.api_management.gateway_host
  web_host            = module.container_apps.web_fqdn
  waf_mode            = var.waf_mode
}

module "spot_fx_feed" {
  source = "../../modules/spot_fx_feed"

  prefix                       = "mirai-prod"
  location                     = var.location
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = module.container_apps.environment_id
  identity_id                  = module.identity.identity_id
  database_host                = module.postgresql.fqdn
  database_name                = module.postgresql.database_name
  servicebus_namespace         = module.service_bus.namespace_name
  price_queue_name             = module.service_bus.price_queue_name
  key_vault_uri                = module.key_vault.vault_uri
  log_analytics_workspace_id   = module.monitoring.workspace_id
  app_insights_id              = module.monitoring.app_insights_id
  schedule                     = var.import_schedule
}
