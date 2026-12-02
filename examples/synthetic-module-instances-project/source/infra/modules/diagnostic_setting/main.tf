# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_monitor_diagnostic_setting" "main" {
  name                       = var.name
  target_resource_id         = var.target_resource_id
  log_analytics_workspace_id = var.workspace_id

  tags = merge(var.tags, {
    component   = "diagnostic_setting"
    resource    = "azurerm_monitor_diagnostic_setting.main"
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

