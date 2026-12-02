# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_role_assignment" "reader" {
  scope                = var.scope_id
  role_definition_name = var.reader_role
  principal_id         = var.principal_id

  tags = merge(var.tags, {
    component   = "role_assignment"
    resource    = "azurerm_role_assignment.reader"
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

resource "azurerm_role_assignment" "writer" {
  scope                = var.scope_id
  role_definition_name = var.writer_role
  principal_id         = var.principal_id

  tags = merge(var.tags, {
    component   = "role_assignment"
    resource    = "azurerm_role_assignment.writer"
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

