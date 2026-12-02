# Synthetic fixture. Not a deployable configuration. Every value is invented.

provider "azurerm" {
  features {}
}

variable "location" {
  type    = string
  default = "japaneast"
}

resource "azurerm_resource_group" "tfstate" {
  name     = "rg-kumo-tfstate"
  location = var.location
}

resource "azurerm_storage_account" "tfstate" {
  name                     = "stkumotfstate"
  resource_group_name      = azurerm_resource_group.tfstate.name
  location                 = var.location
  account_tier             = "Standard"
  account_replication_type = "GRS"
}
