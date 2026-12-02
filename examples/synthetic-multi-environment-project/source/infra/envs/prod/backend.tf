# Synthetic fixture. Not a deployable configuration. Every value is invented.

terraform {
  backend "azurerm" {
    resource_group_name  = "rg-kumo-tfstate"
    storage_account_name = "stkumotfstate"
    container_name       = "tfstate"
    key                  = "prod.tfstate"
  }
}
