package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Decision records with rules in their front matter (ADR 0191), and what they are held to: a
// setting of Terraform with a value in production, a constant of Go and the imports of a package.
var ruleFiles = []string{
	"go.mod", "module example.com/shop\n\ngo 1.26\n",
	"infra/main.tf", "resource \"aws_db_instance\" \"orders\" {\n  backup_retention_period = var.backup_days\n  multi_az                = false\n}\n",
	"infra/variables.tf", "variable \"backup_days\" {\n  type    = number\n  default = 7\n}\n",
	"infra/env/prod.tfvars", "backup_days = 35\n",
	"src/queue/queue.go", "package queue\n\nimport \"example.com/shop/src/store\"\n\n// MaxBytes is the largest message.\nconst MaxBytes = 2 * 1024 * 1024\n\nvar _ = store.Name\n",
	"src/store/store.go", "package store\n\n// Name is the name of the store.\nconst Name = \"orders\"\n",
	"docs/adr/0001-orders-database.md", "---\nid: adr-0001\nstatus: accepted\nrules:\n" +
		"  - id: prod-backups\n    quote: Production keeps backups for 35 days\n    subject: aws_db_instance.orders\n    attribute: backup_retention_period\n    op: '='\n    value: 35\n    unit: days\n    when: { environment: prod }\n" +
		"  - id: default-backups\n    quote: elsewhere 7\n    subject: aws_db_instance.orders\n    attribute: backup_retention_period\n    op: '='\n    value: 7\n    unit: days\n" +
		"  - id: multi-az\n    quote: in two zones\n    subject: aws_db_instance.orders\n    attribute: multi_az\n    op: '='\n    value: true\n" +
		"  - id: cache\n    quote: A cache\n    subject: aws_elasticache_cluster.orders\n    attribute: num_cache_nodes\n    op: '>='\n    value: 2\n" +
		"  - id: broken\n    quote: Production keeps\n" +
		"---\n\n# ADR 0001: The orders database\n\n## Context\n\nOrders must survive.\n\n## Decision\n\nProduction keeps backups for 35 days, elsewhere 7, in two zones. A cache stands in front.\n",
	"docs/adr/0002-queue.md", "---\nid: adr-0002\nstatus: accepted\nrules:\n" +
		"  - id: message-size\n    quote: at most 1 MiB\n    subject: MaxBytes\n    attribute: value\n    op: '<='\n    value: 1\n    unit: MiB\n" +
		"  - id: queue-imports\n    quote: imports nothing of the project\n    subject: src/queue\n    attribute: imports\n    op: must-not\n" +
		"---\n\n# ADR 0002: The queue\n\n## Context\n\nSmall messages.\n\n## Decision\n\nA message is at most 1 MiB, and the queue imports nothing of the project.\n",
	"docs/adr/0003-more-zones.md", "---\nid: adr-0003\nstatus: accepted\nrules:\n" +
		"  - id: one-zone\n    quote: One zone\n    subject: aws_db_instance.orders\n    attribute: multi_az\n    op: '='\n    value: false\n" +
		"---\n\n# ADR 0003: One zone\n\n## Context\n\nCost.\n\n## Decision\n\nOne zone is enough.\n",
	// A proposal that replaces a rule: the rule it replaces is not held to the index.
	"docs/adr/0004-larger-messages.md", "---\nid: adr-0004\nstatus: proposed\nrules:\n" +
		"  - id: larger-messages\n    quote: up to 2 MiB\n    subject: MaxBytes\n    attribute: value\n    op: '<='\n    value: 2\n    unit: MiB\n    replaces: adr-0002/message-size\n" +
		"---\n\n# ADR 0004: Larger messages\n\n## Context\n\nSome are larger.\n\n## Decision\n\nA message may be up to 2 MiB.\n",
}

func TestTheRulesOfTheDecisionRecords(t *testing.T) {
	p := builtProject(t, ruleFiles...)
	code, output := p.json("rules")
	expect(t, "exit code", code, 0)
	outcomes := map[string]string{}
	for _, rule := range at(output, "rules").([]any) {
		outcomes[at(rule, "id").(string)] = at(rule, "outcome").(string) + " " + stringOr(at(rule, "said"))
	}
	for id, want := range map[string]string{
		"prod-backups":    "holds Rule `prod-backups` of adr-0001 holds: the index states `35` for `prod`.",
		"default-backups": "holds Rule `default-backups` of adr-0001 holds: the index states `7`.",
		"multi-az":        "conflict Rule `multi-az` of adr-0001 does not hold: the index states `false`.",
		"cache":           "unchecked Rule `cache` of adr-0001 was not checked: nothing in the index is `aws_elasticache_cluster.orders`.",
		"message-size":    "replaced Rule `message-size` of adr-0002 is not held to the index: rule `adr-0004/larger-messages` replaces it.",
		"queue-imports":   "conflict Rule `queue-imports` of adr-0002 does not hold: the index states `[src/store]`.",
		"one-zone":        "holds Rule `one-zone` of adr-0003 holds: the index states `false`.",
	} {
		if outcomes[id] != want {
			t.Errorf("%s: %q, want %q", id, outcomes[id], want)
		}
	}
	expect(t, "rules", at(output, "counts.rules"), 8.0)
	expect(t, "replaced", at(output, "counts.replaced"), 1.0)
	expect(t, "the path of a rule", at(output, "rules.0.path"), "docs/adr/0001-orders-database.md")
	expect(t, "two records that cannot both hold", at(output, "cannotBothHold.0.said"), "Rule `multi-az` of adr-0001 and rule `one-zone` of adr-0003 cannot both hold.")
	expect(t, "a rule not read, with its line", at(output, "unread.0.said"), "A rule of the front matter, on line 32, was not read: it has no `subject`.")
	expect(t, "of the record", at(output, "unread.0.path"), "docs/adr/0001-orders-database.md")

	code, text, _ := p.atlas("rules")
	expect(t, "exit code", code, 0)
	for _, line := range []string{
		"[holds] docs/adr/0001-orders-database.md:44",
		"  Rule `prod-backups`: `backup_retention_period` of `aws_db_instance.orders` `=` `35` `days`, when `environment` is `prod`.",
		"  Rule `prod-backups` of adr-0001 holds: the index states `35` for `prod`.",
		"Rules that cannot both hold:",
		"  docs/adr/0001-orders-database.md: A rule of the front matter, on line 32, was not read: it has no `subject`.",
		"[replaced] docs/adr/0002-queue.md:27",
		"  Rule `message-size` of adr-0002 is not held to the index: rule `adr-0004/larger-messages` replaces it.",
		"8 rules: 4 hold, 2 do not hold, 0 of proposals differ, 1 not checked, 1 replaced; 1 pairs cannot both hold; 1 not read",
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("no %q in:\n%s", line, text)
		}
	}
	_, ja, _ := p.atlas("rules", "--lang", "ja")
	for _, line := range []string{
		"[満たす] docs/adr/0001-orders-database.md:44",
		"  決まり `prod-backups`：`aws_db_instance.orders` の `backup_retention_period` が `=` `35` `days`（`environment` が `prod` のとき）。",
		"  adr-0001 の決まり `prod-backups` は満たされています。インデックスの値は `35`（環境 `prod`）です。",
		"  adr-0001 の決まり `cache` は照合していません。インデックスに `aws_elasticache_cluster.orders` はありません。",
		"両立しない決まり：",
		"  docs/adr/0001-orders-database.md: front matter の 32 行目の決まりは読みませんでした。`subject` がありません。",
		"[置き換え済み] docs/adr/0002-queue.md:27",
		"  adr-0002 の決まり `message-size` は置き換え済みで、インデックスの値とは照らしません。決まり `adr-0004/larger-messages` に置き換えられています。",
		"決まり 8 件：満たす 4、満たさない 2、提案で違う値 0、照合していない 1、置き換え済み 1。両立しない組 1、読まなかった決まり 1",
	} {
		if !strings.Contains(ja, line+"\n") {
			t.Errorf("no %q in:\n%s", line, ja)
		}
	}
	// --check fails the run on a rule that does not hold.
	code, _, _ = p.atlas("rules", "--check")
	expect(t, "--check", code, 1)
	// The tool of the server returns what the command prints.
	result := p.mcp(BuiltInDomains).call("rules", jsonx.Object{})
	_, printed := p.printed("rules")
	if jsonx.Stringify(result.data, 0) != jsonx.Stringify(printed, 0) {
		t.Errorf("the tool differs from the command, %s", firstDifference(jsonx.Stringify(result.data, 1), jsonx.Stringify(printed, 1)))
	}
}

// --check does not fail on a rule that is replaced, nor on one of a superseded record: a value
// that moved on is no conflict.
func TestACheckDoesNotFailOnARuleThatWasReplaced(t *testing.T) {
	p := builtProject(t,
		"src/queue/queue.go", "package queue\n\n// MaxBytes is the largest message.\nconst MaxBytes = 2 * 1024 * 1024\n",
		"docs/adr/0001-small.md", "---\nid: adr-0001\nstatus: accepted\nrules:\n"+
			"  - id: message-size\n    quote: at most 1 MiB\n    subject: MaxBytes\n    attribute: value\n    op: '<='\n    value: 1\n    unit: MiB\n"+
			"---\n\n# ADR 0001: Small\n\n## Decision\n\nA message is at most 1 MiB.\n",
		"docs/adr/0002-old.md", "---\nid: adr-0002\nstatus: accepted\nsuperseded_by: [adr-0003]\nrules:\n"+
			"  - id: message-size\n    quote: at most 512 KiB\n    subject: MaxBytes\n    attribute: value\n    op: '<='\n    value: 512\n    unit: KiB\n"+
			"---\n\n# ADR 0002: Old\n\n## Decision\n\nA message is at most 512 KiB.\n",
		"docs/adr/0003-larger.md", "---\nid: adr-0003\nstatus: proposed\nrules:\n"+
			"  - id: message-size\n    quote: up to 2 MiB\n    subject: MaxBytes\n    attribute: value\n    op: '<='\n    value: 2\n    unit: MiB\n    replaces: adr-0001/message-size\n"+
			"---\n\n# ADR 0003: Larger\n\n## Decision\n\nA message may be up to 2 MiB.\n",
	)
	code, text, _ := p.atlas("rules", "--check")
	expect(t, "exit code", code, 0)
	if !strings.Contains(text, "3 rules: 1 hold, 0 do not hold, 0 of proposals differ, 0 not checked, 2 replaced;") {
		t.Errorf("text:\n%s", text)
	}
}

func TestAProjectWithoutRules(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	code, text, _ := p.atlas("rules", "--check")
	expect(t, "exit code", code, 0)
	expect(t, "text", text, "No decision record has rules.\n")
}

func stringOr(value any) string {
	text, _ := value.(string)
	return text
}
