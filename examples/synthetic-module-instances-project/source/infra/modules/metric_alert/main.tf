# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_monitor_metric_alert" "main" {
  name                = var.name
  resource_group_name = var.resource_group_name
  scopes              = [var.scope_id]
  severity            = var.severity

  tags = merge(var.tags, {
    component   = "metric_alert"
    resource    = "azurerm_monitor_metric_alert.main"
    managed_by  = "terraform"
    cost_center = var.cost_center
    owner       = var.owner
    data_class  = var.data_class
  })

  lifecycle {
    # Set by the platform team's policy after creation.
    ignore_changes = [
      tags["created_at"],
      tags["created_by"],
      tags["updated_at"],
    ]
  }
}

resource "azurerm_monitor_metric_alert" "warning" {
  name                = "${var.name}-warning"
  resource_group_name = var.resource_group_name
  scopes              = [var.scope_id]
  severity            = 3

  tags = merge(var.tags, {
    component   = "metric_alert"
    resource    = "azurerm_monitor_metric_alert.warning"
    managed_by  = "terraform"
    cost_center = var.cost_center
    owner       = var.owner
    data_class  = var.data_class
  })

  lifecycle {
    # Set by the platform team's policy after creation.
    ignore_changes = [
      tags["created_at"],
      tags["created_by"],
      tags["updated_at"],
    ]
  }
}

