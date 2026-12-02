# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_resource_group" "main" {
  name     = "rg-${local.name_prefix}"
  location = var.location
}

locals {
  name_prefix = "tsuru-prod"
}

module "action_group_critical" {
  source              = "../../modules/action_group"
  name                = "${local.name_prefix}-ag-critical"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "critical"
}

module "action_group_dev_team_warning" {
  source              = "../../modules/action_group"
  name                = "${local.name_prefix}-ag-dev-warning"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "devwarn"
}

module "action_group_ops_info" {
  source              = "../../modules/action_group"
  name                = "${local.name_prefix}-ag-ops-info"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "opsinfo"
}

module "metric_alert_app_5xx" {
  source              = "../../modules/metric_alert"
  name                = "${local.name_prefix}-app-5xx"
  resource_group_name = azurerm_resource_group.main.name
  scope_id            = module.container_app_api.id
  severity            = 1
  action_group_id     = module.action_group_critical.id
}

module "metric_alert_db_cpu" {
  source              = "../../modules/metric_alert"
  name                = "${local.name_prefix}-db-cpu"
  resource_group_name = azurerm_resource_group.main.name
  scope_id            = module.postgresql.id
  severity            = 2
  action_group_id     = module.action_group_dev_team_warning.id
}

module "log_analytics" {
  source              = "../../modules/log_analytics"
  name                = "${local.name_prefix}-law"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  retention_in_days   = var.log_retention_days
}

module "diagnostic_setting_key_vault" {
  source             = "../../modules/diagnostic_setting"
  name               = "diag-key-vault"
  target_resource_id = module.key_vault.id
  workspace_id       = module.log_analytics.workspace_id
}

module "diagnostic_setting_storage" {
  source             = "../../modules/diagnostic_setting"
  name               = "diag-storage"
  target_resource_id = module.storage_account.id
  workspace_id       = module.log_analytics.workspace_id
}

module "network" {
  source              = "../../modules/network"
  name                = "${local.name_prefix}-vnet"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
}

module "networking" {
  source              = "../../modules/networking"
  name                = local.name_prefix
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.apps_subnet_id
}

module "route_table_containers" {
  source              = "../../modules/route_table"
  name                = "${local.name_prefix}-rt-containers"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.apps_subnet_id
}

module "route_table_logic_app" {
  source              = "../../modules/route_table"
  name                = "${local.name_prefix}-rt-logic-app"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.data_subnet_id
}

module "private_endpoint_key_vault" {
  source              = "../../modules/private_endpoint"
  name                = "pe-key-vault"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.endpoints_subnet_id
  target_resource_id  = module.key_vault.id
  vnet_id             = module.network.vnet_id
}

module "private_endpoint_storage" {
  source              = "../../modules/private_endpoint"
  name                = "pe-storage"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.endpoints_subnet_id
  target_resource_id  = module.storage_account.id
  vnet_id             = module.network.vnet_id
}

module "private_endpoint_postgresql" {
  source              = "../../modules/private_endpoint"
  name                = "pe-postgresql"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = module.network.endpoints_subnet_id
  target_resource_id  = module.postgresql.id
  vnet_id             = module.network.vnet_id
}

module "nat_gateway" {
  source              = "../../modules/nat_gateway"
  name                = "${local.name_prefix}-nat"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "storage_account" {
  source              = "../../modules/storage_account"
  name                = "st${var.short_prefix}main"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  replication         = var.storage_replication
  container_name      = "uploads"
}

module "storage_account_admin_spa" {
  source              = "../../modules/storage_account"
  name                = "st${var.short_prefix}adminspa"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  replication         = "LRS"
  container_name      = "$web"
}

module "storage_account_flowlogs" {
  source              = "../../modules/storage_account"
  name                = "st${var.short_prefix}flowlogs"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  replication         = "LRS"
  container_name      = "flowlogs"
}

module "key_vault" {
  source              = "../../modules/key_vault"
  name                = "kv-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  tenant_id           = var.tenant_id
  purge_protection    = var.purge_protection
}

module "key_vault_secret_app" {
  source               = "../../modules/key_vault_secret"
  name                 = "app"
  key_vault_id         = module.key_vault.id
  connection_reference = var.connection_reference
  api_key_reference    = var.api_key_reference
}

module "managed_identity_app" {
  source              = "../../modules/managed_identity"
  name                = "id-${local.name_prefix}-app"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "managed_identity_logic_app" {
  source              = "../../modules/managed_identity"
  name                = "id-${local.name_prefix}-logic-app"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "role_assignment_app" {
  source       = "../../modules/role_assignment"
  scope_id     = module.key_vault.id
  reader_role  = "Key Vault Secrets User"
  writer_role  = "Storage Blob Data Contributor"
  principal_id = module.managed_identity_app.principal_id
}

module "role_assignment_admin" {
  source       = "../../modules/role_assignment"
  scope_id     = module.storage_account_admin_spa.id
  reader_role  = "Reader"
  writer_role  = "Storage Blob Data Contributor"
  principal_id = var.admin_group_object_id
}

module "postgresql" {
  source              = "../../modules/postgresql"
  name                = "psql-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = var.db_sku
  subnet_id           = module.network.data_subnet_id
}

module "redis_cache" {
  source              = "../../modules/redis_cache"
  name                = "redis-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = var.redis_capacity
}

module "cosmosdb" {
  source              = "../../modules/cosmosdb"
  name                = "cosmos-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "container_app_api" {
  source              = "../../modules/container_app"
  name                = "ca-${local.name_prefix}-api"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  workspace_id        = module.log_analytics.workspace_id
  subnet_id           = module.network.apps_subnet_id
  identity_id         = module.managed_identity_app.id
  registry_id         = module.container_registry.id
}

module "container_app_worker" {
  source              = "../../modules/container_app"
  name                = "ca-${local.name_prefix}-worker"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  workspace_id        = module.log_analytics.workspace_id
  subnet_id           = module.network.apps_subnet_id
  identity_id         = module.managed_identity_app.id
  registry_id         = module.container_registry.id
}

module "container_registry" {
  source              = "../../modules/container_registry"
  name                = "cr${var.short_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
}

module "app_service_admin_spa" {
  source              = "../../modules/app_service"
  name                = "app-${local.name_prefix}-admin"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = "B1"
  subnet_id           = module.network.apps_subnet_id
  identity_id         = module.managed_identity_app.id
}

module "app_service_portal" {
  source              = "../../modules/app_service"
  name                = "app-${local.name_prefix}-portal"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = var.portal_sku
  subnet_id           = module.network.apps_subnet_id
  identity_id         = module.managed_identity_app.id
}

module "function_app_batch" {
  source               = "../../modules/function_app"
  name                 = "func-${local.name_prefix}-batch"
  location             = var.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_name = "st${var.short_prefix}main"
  queue_id             = module.servicebus.orders_queue_id
}

module "logic_app_notify" {
  source              = "../../modules/logic_app"
  name                = "logic-${local.name_prefix}-notify"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  identity_id         = module.managed_identity_app.id
}

module "servicebus" {
  source              = "../../modules/servicebus"
  name                = "sb-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = var.servicebus_sku
}

module "eventgrid_topic" {
  source              = "../../modules/eventgrid_topic"
  name                = "evgt-${local.name_prefix}"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  function_id         = module.function_app_batch.id
}

module "frontdoor" {
  source              = "../../modules/frontdoor"
  name                = "afd-${local.name_prefix}"
  resource_group_name = azurerm_resource_group.main.name
  origin_host_name    = "app-${local.name_prefix}-portal.example.invalid"
}

module "frontdoor_waf_policy" {
  source              = "../../modules/frontdoor_waf_policy"
  name                = "waf${var.short_prefix}"
  resource_group_name = azurerm_resource_group.main.name
  mode                = "Prevention"
  profile_id          = module.frontdoor.profile_id
}

module "dns_zone" {
  source              = "../../modules/dns_zone"
  zone_name           = var.dns_zone_name
  resource_group_name = azurerm_resource_group.main.name
  target              = "afd-${local.name_prefix}.example.invalid"
}

module "cost_budget" {
  source            = "../../modules/cost_budget"
  name              = "budget-${local.name_prefix}-rg"
  resource_group_id = azurerm_resource_group.main.id
  amount            = var.monthly_budget
  action_group_id   = module.action_group_critical.id
}

module "cost_management_budget" {
  source          = "../../modules/cost_management_budget"
  name            = "budget-${local.name_prefix}-subscription"
  subscription_id = var.subscription_id
  amount          = var.subscription_budget
  action_group_id = module.action_group_critical.id
}

module "cost_anomaly_alert" {
  source          = "../../modules/cost_anomaly_alert"
  name            = "anomaly-${local.name_prefix}"
  display_name    = "Cost anomaly ${local.name_prefix}"
  email_subject   = "Cost anomaly"
  email_addresses = var.cost_contacts
}

module "policy_assignment" {
  source               = "../../modules/policy_assignment"
  name                 = "allowed-locations"
  resource_group_id    = azurerm_resource_group.main.id
  policy_definition_id = var.allowed_locations_policy_id
}

