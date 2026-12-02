# Synthetic fixture. Not a deployable configuration.

provider "azurerm" {
  features {}
}

resource "azurerm_resource_group" "main" {
  name     = "nagare-prod-rg"
  location = var.location
}

module "network" {
  source = "../../modules/network"

  prefix              = "nagare-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
}

module "monitoring" {
  source = "../../modules/monitoring"

  prefix              = "nagare-prod"
  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  log_retention_days  = var.log_retention_days
  database_server_id  = module.database.server_id
}

module "database" {
  source = "../../modules/database"

  prefix                = "nagare-prod"
  location              = var.location
  resource_group_name   = azurerm_resource_group.main.name
  subnet_id             = module.network.data_subnet_id
  sku_name              = var.database_sku_name
  backup_retention_days = var.backup_retention_days
}

module "container_apps" {
  source = "../../modules/container_apps"

  prefix                     = "nagare-prod"
  location                   = var.location
  resource_group_name        = azurerm_resource_group.main.name
  subnet_id                  = module.network.app_subnet_id
  log_analytics_workspace_id = module.monitoring.workspace_id
  image                      = var.image
  min_replicas               = var.min_replicas
}
