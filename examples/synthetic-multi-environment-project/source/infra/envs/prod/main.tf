# Synthetic fixture. Not a deployable configuration. Every value is invented.

provider "azurerm" {
  features {}
}

locals {
  tags = { environment = "prod", owner = "platform" }
}

resource "azurerm_resource_group" "main" {
  name     = "rg-kumo-prod"
  location = var.location
  tags     = local.tags
}

module "network" {
  source = "../../modules/network"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = var.address_space
  tags                = local.tags
}

module "monitoring" {
  source = "../../modules/monitoring"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  tags                = local.tags
  enable_overseer     = var.enable_overseer
  log_retention_days  = var.log_retention_days
}

module "app" {
  source = "../../modules/app"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  replicas            = var.app_replicas
  workspace_id        = module.monitoring.workspace_id
  tags                = local.tags
}

module "dns" {
  source = "git::https://git.example.invalid/kumo/infra.git//infra/modules/dns?ref=v1.4.0"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  tags                = local.tags
}

module "keyvault" {
  source = "git::https://git.example.invalid/kumo/infra.git//infra/modules/keyvault?ref=v1.4.0"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  tags                = local.tags
}

module "waf" {
  source = "../../modules/waf"

  location            = var.location
  resource_group_name = azurerm_resource_group.main.name
  mode                = "Prevention"
  tags                = local.tags
}

