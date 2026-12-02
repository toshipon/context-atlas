package domainaws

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
	// A resource of a type the vocabulary knows is of a type the definition declares, in
	// Terraform and in a template alike, and one it does not know keeps the core type.
	terraform, templates := Vocabulary(), Templates()
	for written, want := range map[string]string{
		"aws_db_instance": "aws:db_instance", "aws_ecs_service": "aws:ecs_service", "aws_security_group": "aws:security_group",
		"aws_cloudwatch_metric_alarm": "aws:cloudwatch_alarm", "aws_vpc_security_group_ingress_rule": "aws:security_group_rule",
		"aws_iam_policy": "aws:iam_policy", "aws_kms_key": "resource", "google_sql_database": "resource",
		"AWS::RDS::DBInstance": "aws:db_instance", "AWS::ECS::Service": "aws:ecs_service", "AWS::EC2::SecurityGroup": "aws:security_group",
		"AWS::CloudWatch::Alarm": "aws:cloudwatch_alarm", "AWS::EC2::SecurityGroupIngress": "aws:security_group_rule",
		"AWS::IAM::ManagedPolicy": "aws:iam_policy", "AWS::Serverless::Function": "aws:lambda_function", "AWS::KMS::Key": "resource",
	} {
		got, known := terraform.EntityTypes[written]
		if strings.Contains(written, "::") {
			got, known = templates.EntityTypes[written]
		}
		if !known {
			got = "resource"
		}
		if got != want {
			t.Errorf("%s is read as %s, want %s", written, got, want)
		}
	}
	// The two ways of writing a resource down come to one vocabulary: every type the
	// definition declares is given by both, and neither gives one it does not declare.
	givenBy := func(types map[string]string) map[string]bool {
		out := map[string]bool{}
		for written, entityType := range types {
			if !declared[entityType] {
				t.Errorf("%s is read as %s, which the definition does not declare", written, entityType)
			}
			out[entityType] = true
		}
		return out
	}
	inTerraform, inTemplates := givenBy(terraform.EntityTypes), givenBy(templates.EntityTypes)
	for name := range declared {
		if !inTerraform[name] || !inTemplates[name] {
			t.Errorf("%s: given in Terraform %v, in a template %v", name, inTerraform[name], inTemplates[name])
		}
	}

	// Every relationship is given by a rule of each reading, and no rule gives another.
	relationships := map[string][2]bool{}
	for _, relationshipType := range definition.RelationshipTypes {
		relationships[relationshipType.Name] = [2]bool{}
	}
	given := func(relationship string, reading int) {
		used, known := relationships[relationship]
		if !known {
			t.Errorf("a rule gives %s, which the definition does not declare", relationship)
			return
		}
		used[reading] = true
		relationships[relationship] = used
	}
	for _, rule := range terraform.EdgeRules {
		given(rule.Relationship, 0)
	}
	for _, rule := range terraform.JoinRules {
		given(rule.Relationship, 0)
	}
	for _, rule := range templates.EdgeRules {
		given(rule.Relationship, 1)
	}
	for _, rule := range templates.JoinRules {
		given(rule.Relationship, 1)
	}
	var unused []string
	for name, used := range relationships {
		if !used[0] || !used[1] {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("not given by a rule of both readings: %v", unused)
	}
}

func TestEveryFamilyOfAWSIsOneTheDiagramKnows(t *testing.T) {
	known := map[string]bool{}
	for _, family := range components.Families {
		known[family] = true
	}
	for prefix, family := range Families() {
		if !known[family] || !(strings.HasPrefix(prefix, "aws_") || strings.HasPrefix(prefix, "AWS::")) {
			t.Errorf("%s: %s", prefix, family)
		}
	}
}
