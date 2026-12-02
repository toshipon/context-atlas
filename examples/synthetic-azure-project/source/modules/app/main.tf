# Synthetic fixture. Not a deployable configuration.

resource "azurerm_user_assigned_identity" "app" {
  name                = "${var.prefix}-id-app"
  location            = var.location
  resource_group_name = var.resource_group_name
}

resource "azurerm_container_app_environment" "main" {
  name                       = "${var.prefix}-cae"
  location                   = var.location
  resource_group_name        = var.resource_group_name
  infrastructure_subnet_id   = var.subnet_id
  log_analytics_workspace_id = var.log_analytics_workspace_id
}

resource "azurerm_container_app" "main" {
  for_each = var.container_apps_sizing

  name                         = "${var.prefix}-ca-${each.key}"
  resource_group_name          = var.resource_group_name
  container_app_environment_id = azurerm_container_app_environment.main.id
  # WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。Multiple への変更は禁止。
  revision_mode = "Single"

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.app.id]
  }

  template {
    min_replicas = each.value.min_replicas
    max_replicas = each.value.max_replicas

    container {
      name   = each.key
      image  = each.value.image
      cpu    = each.value.cpu
      memory = each.value.memory
    }
  }
}

# Key Vault のシークレットを読むための権限。書き込み権限は付けない (WI #4188)。
resource "azurerm_role_assignment" "vault_reader" {
  scope                = var.key_vault_id
  role_definition_name = "Key Vault Secrets User"
  principal_id         = azurerm_user_assigned_identity.app.principal_id
}

resource "azurerm_private_endpoint" "vault" {
  count = var.enable_private_endpoint ? 1 : 0

  name                = "${var.prefix}-pe-vault"
  location            = var.location
  resource_group_name = var.resource_group_name
  subnet_id           = var.subnet_id

  private_service_connection {
    name                           = "${var.prefix}-psc-vault"
    private_connection_resource_id = var.key_vault_id
    is_manual_connection           = false
    subresource_names              = ["vault"]
  }

  private_dns_zone_group {
    name                 = "vault"
    private_dns_zone_ids = [var.private_dns_zone_id]
  }
}
