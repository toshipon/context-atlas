# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_eventgrid_topic" "main" {
  name                = var.name
  location            = var.location
  resource_group_name = var.resource_group_name

  tags = merge(var.tags, {
    component   = "eventgrid_topic"
    resource    = "azurerm_eventgrid_topic.main"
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

resource "azurerm_eventgrid_event_subscription" "main" {
  name                    = "${var.name}-to-function"
  scope                   = azurerm_eventgrid_topic.main.id
  azure_function_endpoint = var.function_id

  tags = merge(var.tags, {
    component   = "eventgrid_topic"
    resource    = "azurerm_eventgrid_event_subscription.main"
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

