# Synthetic fixture. Not a deployable configuration. Every value is invented.

# Called from the environments by a pinned reference to the repository, not by a path.
resource "azurerm_private_dns_zone" "vault" {
  name                = "privatelink.vaultcore.azure.net"
  resource_group_name = var.resource_group_name
  tags                = var.tags
}
