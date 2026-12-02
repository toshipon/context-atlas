# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_resource_group_policy_assignment" "main" {
  name                 = var.name
  resource_group_id    = var.resource_group_id
  policy_definition_id = var.policy_definition_id

  tags = merge(var.tags, {
    component   = "policy_assignment"
    resource    = "azurerm_resource_group_policy_assignment.main"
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

