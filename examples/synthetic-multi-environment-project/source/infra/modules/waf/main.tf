# Synthetic fixture. Not a deployable configuration. Every value is invented.

resource "azurerm_web_application_firewall_policy" "main" {
  name                = "waf-kumo"
  location            = var.location
  resource_group_name = var.resource_group_name
  tags                = var.tags

  policy_settings {
    mode = var.mode
  }

  managed_rules {
    managed_rule_set {
      type    = "OWASP"
      version = "3.2"
    }
  }
}
