# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_consumption_budget_resource_group" "main" {
  name              = var.name
  resource_group_id = var.resource_group_id
  amount            = var.amount
  time_grain        = "Monthly"

  tags = merge(var.tags, {
    component   = "cost_budget"
    resource    = "azurerm_consumption_budget_resource_group.main"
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

