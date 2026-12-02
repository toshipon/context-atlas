package integration

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What the documents of the AWS fixture say about its settings, on the index a reader gets
// (ADR 0057): each record with its status, its confidence and the lines it cites.
func TestDecisionsRequirementsIssuesAndConflictsOfTheBuiltAwsIndex(t *testing.T) {
	fixture := builtFixture(t, awsFixture)
	cited := func(assertion core.Assertion) string {
		var out []string
		for _, id := range assertion.EvidenceIDs {
			record := fixture.graph.Evidence(id)
			if record == nil {
				t.Errorf("cites %s, which is not in the index", id)
				continue
			}
			where := record.Record.Locator.Path
			if lines := record.Record.Locator.Lines; lines != nil {
				where += ":" + number(lines.Start)
				if lines.End != lines.Start {
					where += "-" + number(lines.End)
				}
			}
			out = append(out, where)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	edges := map[string]string{}
	for _, edge := range fixture.index.Relationships {
		edges[edge.From+" "+edge.Type+" "+edge.To] = edge.Status + " " + jsonx.Number(edge.Confidence) + " " + cited(edge.Assertion)
	}
	for key, want := range map[string]string{
		backupRetention + " decided_by decision:adr-0003":                                             "inference 0.8 docs/adr/0003-rds-backup-retention.md:10-12",
		"config:infra/aws_db_instance.orders/multi_az decided_by decision:adr-0005":                   "inference 0.8 docs/adr/0005-multi-az.md:10-12",
		"decision:adr-0003 justified_by requirement:REQ-001":                                          "inference 0.8 docs/adr/0003-rds-backup-retention.md:6-8",
		"decision:adr-0005 justified_by requirement:REQ-002":                                          "inference 0.8 docs/adr/0005-multi-az.md:6-8",
		backupRetention + " satisfies requirement:REQ-001":                                            "inference 0.7 docs/adr/0003-rds-backup-retention.md:10-12 docs/adr/0003-rds-backup-retention.md:6-8",
		"file:docs/runbook.md contradicts " + backupRetention:                                         "conflict 1 docs/runbook.md:5 infra/main.tf:22 infra/variables.tf:1-5",
		"issue:ORD-42 affects " + backupRetention:                                                     "inference 0.7 issues/ORD-42.json:6",
		"issue:ORD-57 affects " + backupRetention:                                                     "proposal 0.7 issues/ORD-57.json:6",
		"issue:ORD-42 references decision:adr-0003":                                                   "inference 0.5 docs/adr/0003-rds-backup-retention.md:10-12 issues/ORD-42.json:6",
		"component:orders-service-synthetic/orders-api part_of project:orders-service-synthetic":      "confirmed_fact 1 README.md:12",
		"resource:infra/aws_ecs_service.api implements component:orders-service-synthetic/orders-api": "inference 0.7 README.md:12 infra/main.tf:28-33",
		// What a table of risks says, and only that (ADR 0059).
		"risk:accidental-deletion-of-the-orders-database affects resource:infra/aws_db_instance.orders": "confirmed_fact 1 docs/risks.md:7",
		"decision:adr-0003 mitigates risk:accidental-deletion-of-the-orders-database":                   "confirmed_fact 1 docs/risks.md:7",
		"resource:infra/aws_db_instance.orders implements component:orders-service-synthetic/orders-db": "inference 0.7 README.md:13 infra/main.tf:16-26",
	} {
		if got := edges[key]; got != want {
			t.Errorf("%s:\n got %q\nwant %q", key, got, want)
		}
	}
	claims := map[string]string{}
	for _, claim := range fixture.index.Claims {
		for _, subject := range claim.SubjectIDs {
			if subject == backupRetention {
				claims[claim.Status] += claim.Statement + " [" + cited(claim.Assertion) + "] "
			}
		}
	}
	for status, want := range map[string]string{
		core.Conflict:          "docs/runbook.md says 7 days at line 5; the configuration sets 14. [docs/runbook.md:5 infra/main.tf:22 infra/variables.tf:1-5] ",
		core.Proposal:          "ORD-57 asks for 35 days and is not closed; the configuration sets 14. [infra/main.tf:22 infra/variables.tf:1-5 issues/ORD-57.json:6] ",
		core.ConfirmedDecision: "ADR 0003: Database backup retention decided: Set the backup retention period to 14 days. [docs/adr/0003-rds-backup-retention.md:10-12] ",
	} {
		if got := claims[status]; got != want {
			t.Errorf("the %s claim about the backup retention:\n got %q\nwant %q", status, got, want)
		}
	}
}
