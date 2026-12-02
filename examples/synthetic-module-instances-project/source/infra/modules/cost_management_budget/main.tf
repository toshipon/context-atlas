# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_consumption_budget_subscription" "main" {
  name            = var.name
  subscription_id = var.subscription_id
  amount          = var.amount
  time_grain      = "Monthly"

  tags = merge(var.tags, {
    component   = "cost_management_budget"
    resource    = "azurerm_consumption_budget_subscription.main"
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

