# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_cost_anomaly_alert" "main" {
  name            = var.name
  display_name    = var.display_name
  email_subject   = var.email_subject
  email_addresses = var.email_addresses

  tags = merge(var.tags, {
    component   = "cost_anomaly_alert"
    resource    = "azurerm_cost_anomaly_alert.main"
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

