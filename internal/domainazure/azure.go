// Package domainazure is the Azure vocabulary: the entity and relationship types of the domain,
// and what they mean in Terraform written for the azurerm provider.
package domainazure

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/terraform"
)

func resource(name, description, group, shape, color string) core.EntityTypeDefinition {
	return core.EntityTypeDefinition{
		Name: "azure:" + name, Extends: "resource", Description: description,
		Visualization: &core.VisualizationHint{Group: group, Shape: shape, Color: color},
	}
}

// Definition is the Azure vocabulary. Like the AWS one it is deliberately small: a resource
// type that is not listed here is still extracted, with the core type `resource`. A type is
// here because one of the relationships below starts or ends at it, or because a view of a
// project is drawn around it.
func Definition() *core.DomainDefinition {
	return &core.DomainDefinition{
		ID:          "azure",
		Version:     "0.1.0",
		Description: "Microsoft Azure resources as declared in Terraform",
		EntityTypes: []core.EntityTypeDefinition{
			resource("resource_group", "A container that holds related resources", "Management", "rectangle", "#5c6b7a"),
			resource("virtual_network", "A private network", "Network", "round-rectangle", "#2f7d4f"),
			resource("subnet", "A range of addresses within a virtual network", "Network", "round-rectangle", "#3f8f5f"),
			resource("network_security_group", "A set of network access rules", "Network", "diamond", "#6a8f1f"),
			resource("private_dns_zone", "A DNS zone that is resolved inside linked networks", "Network", "ellipse", "#4f7f8f"),
			resource("private_endpoint", "A network interface through which a service is reached privately", "Network", "diamond", "#2f6f9f"),
			resource("key_vault", "A store of secrets, keys and certificates", "Security", "hexagon", "#8a5a1f"),
			resource("role_assignment", "A role granted to a principal on a scope", "Security", "diamond", "#9a4f3f"),
			resource("user_assigned_identity", "A managed identity that resources run as", "Security", "ellipse", "#8f4a6b"),
			resource("storage_account", "A storage account", "Data", "hexagon", "#3b58b0"),
			resource("container_app", "A containerized application", "Compute", "round-rectangle", "#c05a1a"),
			resource("container_app_environment", "The environment a group of container apps runs in", "Compute", "rectangle", "#a8641f"),
			resource("log_analytics_workspace", "A workspace that collects logs", "Monitoring", "hexagon", "#5a4fa3"),
			resource("monitor_diagnostic_setting", "A rule that sends the logs of a resource somewhere", "Monitoring", "diamond", "#6f5fb0"),
		},
		RelationshipTypes: []core.RelationshipTypeDefinition{
			{Name: "azure:attached_to", Description: "A network security group is attached to the subnet it filters"},
			{Name: "azure:linked_to", Description: "A private DNS zone is linked to the virtual network that resolves it"},
			{Name: "azure:connects_to", Description: "A private endpoint connects to the resource it gives private access to"},
			{Name: "azure:monitors", Description: "A diagnostic setting collects the logs of a resource"},
			{Name: "azure:sends_to", Description: "A diagnostic setting sends what it collects to a destination"},
			{Name: "azure:grants_on", Description: "A role assignment grants its role on a scope"},
			{Name: "azure:grants_to", Description: "A role assignment grants its role to a principal"},
			{Name: "azure:runs_in", Description: "A container app runs in an environment"},
		},
	}
}

const providerPrefix = "azurerm_"

// What a reference means beyond a dependency, where one resource names the other. Each edge
// starts at the resource that names: the endpoint connects to its target.
var edgeRules = []terraform.EdgeRule{
	{OwnerType: "azurerm_private_endpoint", Attribute: "private_service_connection.private_connection_resource_id", Relationship: "azure:connects_to", FromOwner: true},
	{OwnerType: "azurerm_monitor_diagnostic_setting", Attribute: "target_resource_id", Relationship: "azure:monitors", FromOwner: true},
	{OwnerType: "azurerm_monitor_diagnostic_setting", Attribute: "log_analytics_workspace_id", Relationship: "azure:sends_to", FromOwner: true},
	{OwnerType: "azurerm_monitor_diagnostic_setting", Attribute: "storage_account_id", Relationship: "azure:sends_to", FromOwner: true},
	{OwnerType: "azurerm_monitor_diagnostic_setting", Attribute: "eventhub_authorization_rule_id", Relationship: "azure:sends_to", FromOwner: true},
	{OwnerType: "azurerm_role_assignment", Attribute: "scope", Relationship: "azure:grants_on", FromOwner: true},
	{OwnerType: "azurerm_role_assignment", Attribute: "principal_id", Relationship: "azure:grants_to", FromOwner: true},
	{OwnerType: "azurerm_container_app", Attribute: "container_app_environment_id", Relationship: "azure:runs_in", FromOwner: true},
}

// Resources that exist to join two others.
var joinRules = []terraform.JoinRule{
	{OwnerType: "azurerm_subnet_network_security_group_association", FromAttribute: "network_security_group_id", ToAttribute: "subnet_id", Relationship: "azure:attached_to"},
	{OwnerType: "azurerm_private_dns_zone_virtual_network_link", FromAttribute: "private_dns_zone_name", ToAttribute: "virtual_network_id", Relationship: "azure:linked_to"},
}

// Vocabulary is what the Azure domain adds to the reading of Terraform: a resource of a type
// the definition declares is of that type, and the rules above.
func Vocabulary() terraform.Vocabulary {
	entityTypes := map[string]string{}
	for _, entityType := range Definition().EntityTypes {
		entityTypes[providerPrefix+strings.TrimPrefix(entityType.Name, "azure:")] = entityType.Name
	}
	return terraform.Vocabulary{EntityTypes: entityTypes, EdgeRules: edgeRules, JoinRules: joinRules}
}

// TerraformExtractor returns the Terraform extractor with the Azure vocabulary.
func TerraformExtractor() core.Extractor { return terraform.NewExtractor(Vocabulary()) }

// Domain is the Azure domain on its own. A project that uses several vocabularies reads
// Terraform once, with all of them (terraform.Merge).
func Domain() core.DomainAdapter {
	return core.DomainAdapter{Definition: Definition(), Extractors: []core.Extractor{TerraformExtractor()}}
}

// Families says what a resource is for, by a prefix of its type, for the diagram of components
// (ADR 0027). The longest prefix that matches wins; a type no prefix names is `other`.
func Families() map[string]string {
	return map[string]string{
		"azurerm_cdn_":                          "edge",
		"azurerm_frontdoor":                     "edge",
		"azurerm_application_gateway":           "edge",
		"azurerm_web_application_firewall":      "edge",
		"azurerm_dns_":                          "edge",
		"azurerm_api_management":                "edge",
		"azurerm_public_ip":                     "networking",
		"azurerm_virtual_network":               "networking",
		"azurerm_subnet":                        "networking",
		"azurerm_network_":                      "networking",
		"azurerm_nat_gateway":                   "networking",
		"azurerm_private_dns_":                  "networking",
		"azurerm_private_endpoint":              "networking",
		"azurerm_route_":                        "networking",
		"azurerm_firewall":                      "networking",
		"azurerm_lb":                            "networking",
		"azurerm_linux_virtual_machine":         "compute",
		"azurerm_windows_virtual_machine":       "compute",
		"azurerm_virtual_machine":               "compute",
		"azurerm_service_plan":                  "compute",
		"azurerm_app_service":                   "compute",
		"azurerm_linux_web_app":                 "compute",
		"azurerm_windows_web_app":               "compute",
		"azurerm_linux_function_app":            "compute",
		"azurerm_windows_function_app":          "compute",
		"azurerm_function_app":                  "compute",
		"azurerm_logic_app_":                    "compute",
		"azurerm_container_app":                 "containers",
		"azurerm_container_registry":            "containers",
		"azurerm_container_group":               "containers",
		"azurerm_kubernetes_":                   "containers",
		"azurerm_servicebus_":                   "messaging",
		"azurerm_eventhub":                      "messaging",
		"azurerm_eventgrid_":                    "messaging",
		"azurerm_notification_hub":              "messaging",
		"azurerm_postgresql_":                   "database",
		"azurerm_mysql_":                        "database",
		"azurerm_mssql_":                        "database",
		"azurerm_sql_":                          "database",
		"azurerm_cosmosdb_":                     "database",
		"azurerm_redis_":                        "database",
		"azurerm_storage_":                      "storage",
		"azurerm_key_vault":                     "secrets",
		"azurerm_user_assigned_identity":        "identity",
		"azurerm_role_":                         "identity",
		"azurerm_federated_identity_credential": "identity",
		"azuread_":                              "identity",
		"azurerm_log_analytics_":                "monitoring",
		"azurerm_monitor_":                      "monitoring",
		"azurerm_application_insights":          "monitoring",
		"azurerm_resource_group":                "management",
		"azurerm_management_":                   "management",
		"azurerm_policy_":                       "management",
		"azurerm_resource_group_policy_":        "management",
		"azurerm_consumption_budget_":           "cost",
		"azurerm_cost_":                         "cost",
		"azurerm_client_config":                 "identity",
	}
}

// Roles says what part a resource plays in a system as a reader draws it (ADR 0039), by a prefix
// of its type: where requests enter (`edge`), the gateway of the APIs, an app or a job that
// runs code, messaging, a database, a cache, storage, or what supports the rest. The longest
// prefix that matches wins; a type no prefix names is drawn by its family. An empty role is not
// drawn: it is where the others run, or how they are managed.
func Roles() map[string]string {
	return map[string]string{
		"azurerm_cdn_":                      "edge",
		"azurerm_frontdoor":                 "edge",
		"azurerm_web_application_firewall":  "edge",
		"azurerm_dns_":                      "edge",
		"azurerm_api_management":            "gateway",
		"azurerm_application_gateway":       "gateway",
		"azurerm_container_app_environment": "",
		"azurerm_container_app_job":         "job",
		"azurerm_container_app":             "app",
		"azurerm_container_group":           "app",
		"azurerm_container_registry":        "",
		"azurerm_kubernetes_":               "app",
		"azurerm_linux_web_app":             "app",
		"azurerm_windows_web_app":           "app",
		"azurerm_app_service":               "app",
		"azurerm_service_plan":              "",
		"azurerm_linux_function_app":        "app",
		"azurerm_windows_function_app":      "app",
		"azurerm_function_app":              "app",
		"azurerm_logic_app_":                "job",
		"azurerm_linux_virtual_machine":     "app",
		"azurerm_windows_virtual_machine":   "app",
		"azurerm_servicebus_":               "messaging",
		"azurerm_eventhub":                  "messaging",
		"azurerm_eventgrid_":                "messaging",
		"azurerm_notification_hub":          "messaging",
		"azurerm_postgresql_":               "database",
		"azurerm_mysql_":                    "database",
		"azurerm_mssql_":                    "database",
		"azurerm_sql_":                      "database",
		"azurerm_cosmosdb_":                 "database",
		"azurerm_redis_":                    "cache",
		"azurerm_storage_":                  "storage",
		"azurerm_key_vault":                 "secrets",
		"azurerm_user_assigned_identity":    "identity",
		"azurerm_role_":                     "identity",
		"azuread_":                          "identity",
		"azurerm_log_analytics_":            "monitoring",
		"azurerm_monitor_":                  "monitoring",
		"azurerm_application_insights":      "monitoring",
		"azurerm_virtual_network":           "networking",
		"azurerm_subnet":                    "networking",
		"azurerm_network_":                  "networking",
		"azurerm_private_dns_":              "networking",
		"azurerm_private_endpoint":          "networking",
		"azurerm_resource_group":            "",
		"azurerm_client_config":             "",
	}
}
