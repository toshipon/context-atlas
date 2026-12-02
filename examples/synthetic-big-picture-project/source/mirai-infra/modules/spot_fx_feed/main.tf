# Synthetic fixture. Not a deployable configuration.

resource "azurerm_storage_account" "prices" {
  name                     = "${replace(var.prefix, "-", "")}prices"
  location                 = var.location
  resource_group_name      = var.resource_group_name
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_storage_container" "raw" {
  name                 = "raw"
  storage_account_name = azurerm_storage_account.prices.name
}

resource "azurerm_storage_container" "archive" {
  name                 = "archive"
  storage_account_name = azurerm_storage_account.prices.name
}

resource "azurerm_storage_container" "rejected" {
  name                 = "rejected"
  storage_account_name = azurerm_storage_account.prices.name
}

resource "azurerm_container_app_job" "import" {
  name                         = "${var.prefix}-job-spot-fx-feed"
  location                     = var.location
  resource_group_name          = var.resource_group_name
  container_app_environment_id = var.container_app_environment_id
  replica_timeout_in_seconds   = 1800

  schedule_trigger_config {
    cron_expression = var.schedule
  }

  identity {
    type         = "UserAssigned"
    identity_ids = [var.identity_id]
  }

  template {
    container {
      name   = "spot-fx-feed"
      image  = "mirai/spot-fx-feed:1.4.0"
      cpu    = 1
      memory = "2Gi"

      env {
        name  = "PRICES_ACCOUNT"
        value = azurerm_storage_account.prices.name
      }

      env {
        name  = "DATABASE_HOST"
        value = var.database_host
      }

      env {
        name  = "DATABASE_NAME"
        value = var.database_name
      }

      env {
        name  = "SERVICEBUS_NAMESPACE"
        value = var.servicebus_namespace
      }

      env {
        name  = "PRICE_QUEUE"
        value = var.price_queue_name
      }

      env {
        name  = "KEY_VAULT_URI"
        value = var.key_vault_uri
      }
    }
  }
}

resource "azurerm_monitor_diagnostic_setting" "import" {
  name                       = "spot-fx-feed"
  target_resource_id         = azurerm_storage_account.prices.id
  log_analytics_workspace_id = var.log_analytics_workspace_id
}
