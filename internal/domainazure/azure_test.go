package domainazure

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
)

func TestTheDomain(t *testing.T) {
	definition := Definition()
	if !core.Valid(core.DomainDefinitionSchema, definition.JSON()) {
		t.Error("the definition is not valid")
	}
	declared := map[string]bool{}
	for _, entityType := range definition.EntityTypes {
		if entityType.Extends != "resource" {
			t.Errorf("%s does not extend resource", entityType.Name)
		}
		declared[entityType.Name] = true
	}
	// Every type the vocabulary gives a resource is one the definition declares, and each
	// declared type is given to the resource type of its name.
	vocabulary := Vocabulary()
	for resourceType, entityType := range vocabulary.EntityTypes {
		if !declared[entityType] || "azure:"+resourceType[len("azurerm_"):] != entityType {
			t.Errorf("%s is read as %s", resourceType, entityType)
		}
	}
	if len(vocabulary.EntityTypes) != len(definition.EntityTypes) {
		t.Errorf("%d resource types for %d entity types", len(vocabulary.EntityTypes), len(definition.EntityTypes))
	}
	relationships := map[string]bool{}
	for _, relationshipType := range definition.RelationshipTypes {
		relationships[relationshipType.Name] = false
	}
	for _, rule := range vocabulary.EdgeRules {
		if _, known := relationships[rule.Relationship]; !known {
			t.Errorf("a rule gives %s, which the definition does not declare", rule.Relationship)
		}
		relationships[rule.Relationship] = true
	}
	for _, rule := range vocabulary.JoinRules {
		if _, known := relationships[rule.Relationship]; !known {
			t.Errorf("a rule gives %s, which the definition does not declare", rule.Relationship)
		}
		relationships[rule.Relationship] = true
	}
	var unused []string
	for name, used := range relationships {
		if !used {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("declared and given by no rule: %v", unused)
	}
}

func TestWhatAReferenceMeansInAzure(t *testing.T) {
	result, err := TerraformExtractor().Extract(core.SourceItem{Locator: core.Locator{SourceID: "src:repo", Path: "main.tf"}, Revision: "r1"}, core.UntrustedText(`resource "azurerm_private_endpoint" "vault" {
  subnet_id = azurerm_subnet.app.id
  private_service_connection {
    private_connection_resource_id = azurerm_key_vault.main.id
  }
}

resource "azurerm_monitor_diagnostic_setting" "vault" {
  target_resource_id             = azurerm_key_vault.main.id
  log_analytics_workspace_id     = azurerm_log_analytics_workspace.main.id
  storage_account_id             = azurerm_storage_account.logs.id
  eventhub_authorization_rule_id = azurerm_eventhub_namespace_authorization_rule.logs.id
}

resource "azurerm_role_assignment" "reader" {
  scope        = data.azurerm_key_vault.shared.id
  principal_id = azurerm_user_assigned_identity.app.principal_id
}

resource "azurerm_subnet_network_security_group_association" "app" {
  subnet_id                 = azurerm_subnet.app.id
  network_security_group_id = azurerm_network_security_group.app.id
}

resource "azurerm_private_dns_zone_virtual_network_link" "vault" {
  private_dns_zone_name = azurerm_private_dns_zone.vault.name
  virtual_network_id    = azurerm_virtual_network.main.id
}

resource "azurerm_container_app" "api" {
  container_app_environment_id = azurerm_container_app_environment.main.id
}
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	types := map[string]string{}
	for _, entity := range result.Entities {
		types[entity.ID] = entity.Type
	}
	for _, edge := range result.Relationships {
		if len(edge.Type) > 6 && edge.Type[:6] == "azure:" {
			got = append(got, edge.From+" -"+edge.Type+"-> "+edge.To)
		}
	}
	sort.Strings(got)
	want := []string{
		"resource:azurerm_container_app.api -azure:runs_in-> resource:azurerm_container_app_environment.main",
		"resource:azurerm_monitor_diagnostic_setting.vault -azure:monitors-> resource:azurerm_key_vault.main",
		"resource:azurerm_monitor_diagnostic_setting.vault -azure:sends_to-> resource:azurerm_eventhub_namespace_authorization_rule.logs",
		"resource:azurerm_monitor_diagnostic_setting.vault -azure:sends_to-> resource:azurerm_log_analytics_workspace.main",
		"resource:azurerm_monitor_diagnostic_setting.vault -azure:sends_to-> resource:azurerm_storage_account.logs",
		"resource:azurerm_network_security_group.app -azure:attached_to-> resource:azurerm_subnet.app",
		"resource:azurerm_private_dns_zone.vault -azure:linked_to-> resource:azurerm_virtual_network.main",
		"resource:azurerm_private_endpoint.vault -azure:connects_to-> resource:azurerm_key_vault.main",
		"resource:azurerm_role_assignment.reader -azure:grants_on-> resource:data.azurerm_key_vault.shared",
		"resource:azurerm_role_assignment.reader -azure:grants_to-> resource:azurerm_user_assigned_identity.app",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %s, want %s", got[i], want[i])
		}
	}
	for id, want := range map[string]string{
		"resource:azurerm_private_endpoint.vault": "azure:private_endpoint", "resource:azurerm_role_assignment.reader": "azure:role_assignment",
		"resource:azurerm_subnet_network_security_group_association.app": "resource",
	} {
		if types[id] != want {
			t.Errorf("%s is a %s", id, types[id])
		}
	}
}

func TestEveryFamilyOfAzureIsOneTheDiagramKnows(t *testing.T) {
	known := map[string]bool{}
	for _, family := range components.Families {
		known[family] = true
	}
	for prefix, family := range Families() {
		if !known[family] || !strings.HasPrefix(prefix, "azure") {
			t.Errorf("%s: %s", prefix, family)
		}
	}
}
