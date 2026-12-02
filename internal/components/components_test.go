package components

import "testing"

func TestTheLongestPrefixNamesTheFamily(t *testing.T) {
	families := map[string]string{"aws_cloudwatch_": "monitoring", "aws_cloudwatch_event_": "messaging", "aws_s3_": "storage"}
	for resourceType, want := range map[string]string{
		"aws_cloudwatch_metric_alarm": "monitoring",
		"aws_cloudwatch_event_rule":   "messaging",
		"aws_s3_bucket":               "storage",
		"aws_unknown_thing":           Other,
		"":                            Other,
	} {
		if got := FamilyOf(families, resourceType); got != want {
			t.Errorf("%s: %s, want %s", resourceType, got, want)
		}
	}
}

func TestEveryFamilyHasAPlaceInTheOrder(t *testing.T) {
	seen := map[string]bool{}
	for _, family := range Families {
		if seen[family] {
			t.Errorf("%s twice", family)
		}
		seen[family] = true
	}
	if !seen[Other] {
		t.Error("other has no place")
	}
}

// Names of module calls that a reader takes for one thing, and names that only share a word
// (ADR 0028).
func TestNamesThatAreOneThing(t *testing.T) {
	for _, pair := range [][2]string{
		{"network", "networking"},
		{"cost_budget", "cost_management_budget"},
		{"storage_account", "storage_account_flowlogs"},
		{"action_group_critical", "action_group_dev_team_warning"},
		{"route_table_containers", "route_table_logic_app"},
		{"key_vault", "key-vault-secret-app"},
		{"Alerts", "alert"},
	} {
		if !sameThing(pair[0], pair[1]) || !sameThing(pair[1], pair[0]) {
			t.Errorf("%s and %s are not one thing", pair[0], pair[1])
		}
	}
	for _, pair := range [][2]string{
		{"cost_budget", "cost_anomaly_alert"},
		{"container_app_api", "container_registry"},
		{"managed_identity_app", "role_assignment_app"},
		{"app", "api"},
		{"", "app"},
	} {
		if sameThing(pair[0], pair[1]) {
			t.Errorf("%s and %s are one thing", pair[0], pair[1])
		}
	}
}

func TestTheNameOfInstancesThatAreOneThing(t *testing.T) {
	module := map[place]bool{{"src:a", "infra/modules/service"}: true}
	for _, row := range []struct {
		names   []string
		modules map[place]bool
		want    string
	}{
		{[]string{"action_group_critical", "action_group_dev_team_warning"}, nil, "action_group"},
		{[]string{"managed_identity_app", "managed_identity_logic_app"}, nil, "managed_identity"},
		{[]string{"storage_account", "storage_account_admin_spa", "storage_account_flowlogs"}, nil, "storage_account"},
		{[]string{"frontdoor", "frontdoor_waf_policy"}, nil, "frontdoor"},
		{[]string{"cost_budget", "cost_management_budget"}, nil, "cost_budget"},
		{[]string{"network", "networking"}, nil, "network"},
		{[]string{"billing", "orders"}, module, "service"},
		{[]string{"billing", "orders"}, nil, "billing"},
		{[]string{"postgresql"}, nil, "postgresql"},
	} {
		if got := nameOf(row.names, row.modules); got != row.want {
			t.Errorf("%v: %s, want %s", row.names, got, row.want)
		}
	}
}
