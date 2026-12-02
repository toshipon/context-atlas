resource "azurerm_user_assigned_identity" "api" {
  name                = "id-api-${var.name_prefix}"
  location            = var.location
  resource_group_name = var.resource_group_name
}

resource "azurerm_user_assigned_identity" "worker" {
  name                = "id-worker-${var.name_prefix}"
  location            = var.location
  resource_group_name = var.resource_group_name
}

resource "azurerm_container_app_environment" "main" {
  name                       = "cae-${var.name_prefix}"
  location                   = var.location
  resource_group_name        = var.resource_group_name
  log_analytics_workspace_id = var.log_analytics_workspace_id
  infrastructure_subnet_id   = var.subnet_id
}

# 注文を受け付ける API。キュー orders に送信する。
resource "azurerm_container_app" "api" {
  name                         = "ca-api-${var.name_prefix}"
  resource_group_name          = var.resource_group_name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.api.id]
  }

  ingress {
    external_enabled = true
    target_port      = 8080
  }

  template {
    min_replicas = var.api.min_replicas
    max_replicas = var.api.max_replicas

    container {
      name   = "api"
      image  = var.api.image
      cpu    = var.api.cpu
      memory = var.api.memory

      env {
        name  = "SERVICEBUS_QUEUE"
        value = var.queue_name
      }

      env {
        name  = "APPLICATIONINSIGHTS_CONNECTION_STRING"
        value = var.application_insights_connection_string
      }
    }
  }
}

# キュー orders から受信し、注文をデータベースに書き込むワーカー。
resource "azurerm_container_app" "worker" {
  name                         = "ca-worker-${var.name_prefix}"
  resource_group_name          = var.resource_group_name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.worker.id]
  }

  template {
    min_replicas = var.worker.min_replicas
    max_replicas = var.worker.max_replicas

    container {
      name   = "worker"
      image  = var.worker.image
      cpu    = var.worker.cpu
      memory = var.worker.memory

      env {
        name  = "SERVICEBUS_QUEUE"
        value = var.queue_name
      }

      env {
        name  = "DATABASE_HOST"
        value = var.database_host
      }
    }
  }
}

resource "azurerm_role_assignment" "api_sender" {
  scope                = var.servicebus_namespace_id
  role_definition_name = "Azure Service Bus Data Sender"
  principal_id         = azurerm_user_assigned_identity.api.principal_id
}

resource "azurerm_role_assignment" "worker_receiver" {
  scope                = var.servicebus_namespace_id
  role_definition_name = "Azure Service Bus Data Receiver"
  principal_id         = azurerm_user_assigned_identity.worker.principal_id
}

resource "azurerm_role_assignment" "worker_secrets" {
  scope                = var.key_vault_id
  role_definition_name = "Key Vault Secrets User"
  principal_id         = azurerm_user_assigned_identity.worker.principal_id
}
