package query

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A context says first whether it holds a direct answer, what is disputed about what was asked,
// what depends on it, and which records are only for reference (ADR 0075).
func TestSummarizeContext(t *testing.T) {
	relation := func(id, kind, from, to, status string) core.Relationship {
		return core.Relationship{ID: id, Type: kind, From: from, To: to, Assertion: assertion(status)}
	}
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:api/desired_count", "configuration", "desired_count", "How many tasks run."),
			entity("resource:api", "resource", "aws_ecs_service.api", "The API service."),
			entity("file:runbook.md", "requirement", "runbook.md", "The runbook."),
			entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "Days backups are kept."),
			entity("config:db/deletion_protection", "configuration", "deletion_protection", "Whether the database is protected."),
			entity("decision:adr-0003", "decision", "ADR 0003: Backup retention", "Keep backups 14 days."),
		},
		Relationships: []core.Relationship{
			relation("rel:part", "part_of", "config:api/desired_count", "resource:api", core.ConfirmedFact),
			relation("rel:ref", "references", "file:runbook.md", "config:api/desired_count", core.ConfirmedFact),
			relation("rel:contra", "contradicts", "file:runbook.md", "config:db/backup_retention_period", core.Conflict),
			relation("rel:decided", "references", "decision:adr-0003", "config:db/backup_retention_period", core.ConfirmedFact),
		},
		Claims: []core.Claim{
			claim("claim:count", core.ConfirmedFact, "desired_count is 2.", "config:api/desired_count"),
			claim("claim:retention", core.ConfirmedFact, "backup_retention_period is 14.", "config:db/backup_retention_period"),
			claim("claim:conflict", core.Conflict, "runbook.md says 7 days; the configuration sets 14.", "config:db/backup_retention_period"),
			claim("claim:decided", core.ConfirmedDecision, "ADR 0003 decided: keep backups 14 days.", "config:db/backup_retention_period"),
			claim("claim:protection", core.ConfirmedFact, "deletion_protection is false.", "config:db/deletion_protection"),
		},
	}
	graph := graphOf(t, index)
	summary := func(question string, seeds ...string) ContextSummary {
		t.Helper()
		found, failure := GroundContext(index, graph, ContextRequest{Question: question, SeedIDs: seeds})
		if failure != nil {
			t.Fatal(failure.Message)
		}
		return SummarizeContext(found, nil)
	}

	count := summary("What is the desired_count of the api?", "config:api/desired_count")
	same(t, "the answer", count.Answer, "found")
	same(t, "the claims that answer", count.AnswerClaimIDs, []string{"claim:count"})
	same(t, "what depends on it", count.Impact, []string{"file:runbook.md"})
	// The conflict about backups is two steps away: for reference, not about the question.
	same(t, "conflicts about it", count.Conflicts, []string{})
	same(t, "conflicts for reference", count.ReferenceConflicts, []string{"claim:conflict", "rel:contra"})
	same(t, "records for reference", count.Reference, []string{"config:db/backup_retention_period"})

	why := summary("Why is deletion protection off?", "config:db/deletion_protection")
	same(t, "a why with no reason recorded", []string{why.Answer, why.Reason}, []string{"not_found", "no_rationale_recorded"})
	same(t, "nothing answers why", why.AnswerClaimIDs, []string{})

	retention := summary("なぜバックアップは 14 日なのか", "config:db/backup_retention_period")
	same(t, "a why a decision answers", retention.Answer, "found")
	same(t, "the decision", retention.AnswerClaimIDs, []string{"claim:decided"})
	same(t, "the conflict is about it", retention.Conflicts, []string{"claim:conflict", "rel:contra"})
}

// A question about the structure starts from what each directory is for (ADR 0081).
func TestAQuestionAboutTheStructureStartsFromTheRoles(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("dir:internal", "code:directory", "internal", "Directory internal."),
			entity("dir:internal/wiki", "code:directory", "internal/wiki", "Directory internal/wiki."),
			entity("dir:cmd/atlas", "code:directory", "cmd/atlas", "Directory cmd/atlas."),
			entity("dir:internal/plain", "code:directory", "internal/plain", "Directory internal/plain."),
			entity("dir:web", "code:directory", "web", "Directory web."),
			entity("decision:adr-0001", "decision", "ADR 0001: Packages of the project", "Which package does what."),
		},
		Claims: []core.Claim{
			claim("claim:dir:internal/wiki/role", core.ConfirmedFact, "Its package comment says: Package wiki plans a wiki.", "dir:internal/wiki"),
			claim("claim:dir:cmd/atlas/role", core.ConfirmedFact, "Its package comment says: Command atlas is the binary.", "dir:cmd/atlas"),
			claim("claim:dir:web/role", core.ConfirmedFact, "Its README says: The web page.", "dir:web"),
		},
	}
	graph := codeGraphOf(t, index)
	ground := func(question string) (*GroundedContext, ContextSummary) {
		t.Helper()
		found, failure := GroundContext(index, graph, ContextRequest{Question: question})
		if failure != nil {
			t.Fatal(failure.Message)
		}
		return found, SummarizeContext(found, nil)
	}
	for _, question := range []string{"どのパッケージが何をしているか", "What does each package do?", "このプロジェクトの構成は"} {
		found, summary := ground(question)
		var seeds []string
		for _, seed := range found.Seeds {
			if seed.Origin == "role" {
				seeds = append(seeds, seed.ID)
			}
		}
		same(t, question+": the roles first, the shallowest first", seeds, []string{"dir:web", "dir:cmd/atlas", "dir:internal/wiki"})
		same(t, question+": the roles of the summary", summary.Roles, []string{"claim:dir:web/role", "claim:dir:cmd/atlas/role", "claim:dir:internal/wiki/role"})
		same(t, question+": they answer it", summary.Answer, "found")
	}
	found, summary := ground("ADR 0001")
	for _, seed := range found.Seeds {
		if seed.Origin == "role" {
			t.Errorf("a question of anything else starts from what search finds: %v", found.Seeds)
		}
	}
	same(t, "no roles", summary.Roles, []string{})
}

// A document whose text holds every word of a question scores far above the records drawn
// from it. Those are no less what was asked: the decision about the setting answers why, the
// conflict about it is a conflict about it, and the setting is not for reference (ADR 0098).
func TestEverySeedIsWhatWasAsked(t *testing.T) {
	score := func(value float64) *float64 { return &value }
	setting := "config:db/backup_retention_period"
	decided := claim("claim:decided", core.ConfirmedDecision, "ADR 0003 decided 14 days for the RDS instance.", setting, "decision:adr-0003")
	conflict := claim("claim:conflict", core.Conflict, "The runbook says 7 days.", setting)
	found := &GroundedContext{
		Question: "RDS のバックアップ保持期間はなぜ決まった?",
		Seeds:    []Seed{{ID: "file:docs/adr/0003.md", Origin: "search", Score: score(12)}, {ID: setting, Origin: "search", Score: score(4.8)}},
		Entities: []*core.Entity{{ID: "file:docs/adr/0003.md"}, {ID: setting}},
		Claims:   []*core.Claim{&conflict, &decided},
		Gaps:     []core.Gap{{Kind: "conflict", RecordID: "claim:conflict"}},
	}
	summary := SummarizeContext(found, nil)
	same(t, "the answer", []string{summary.Answer, summary.Reason}, []string{"found", ""})
	same(t, "the decision answers", summary.AnswerClaimIDs, []string{"claim:decided"})
	same(t, "the conflict is about it", summary.Conflicts, []string{"claim:conflict"})
	same(t, "nothing for reference", summary.Reference, []string{})
}

// A question that asks a value and why is answered in two parts: the value, as the line that sets
// it says, and the reason, which is not recorded (ADR 0105).
func TestAValueIsAnsweredApartFromItsReason(t *testing.T) {
	relation := func(kind, from, to string) core.Relationship {
		return core.Relationship{ID: "rel:" + from + "--" + to, Type: kind, From: from, To: to, Assertion: assertion(core.ConfirmedFact)}
	}
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:prod/module.monitoring/log_retention_days", "configuration", "log_retention_days", "An argument of a call."),
			entity("config:prod/var.log_retention_days", "configuration", "var.log_retention_days", "A variable."),
			entity("config:prod/terraform.tfvars/log_retention_days", "configuration", "log_retention_days", "A line of a file of values."),
		},
		Relationships: []core.Relationship{
			relation("references", "config:prod/module.monitoring/log_retention_days", "config:prod/var.log_retention_days"),
			relation("depends_on", "config:prod/var.log_retention_days", "config:prod/terraform.tfvars/log_retention_days"),
		},
		Claims: []core.Claim{
			claim("claim:argument", core.ConfirmedFact, "log_retention_days is var.log_retention_days.", "config:prod/module.monitoring/log_retention_days"),
			claim("claim:default", core.ConfirmedFact, "var.log_retention_days defaults to 30.", "config:prod/var.log_retention_days"),
			claim("claim:value", core.ConfirmedFact, "log_retention_days is 365 in prod/terraform.tfvars.", "config:prod/terraform.tfvars/log_retention_days"),
		},
	}
	graph := graphOf(t, index)
	found, failure := GroundContext(index, graph, ContextRequest{Question: "prod の log_retention_days は何日で、なぜですか",
		SeedIDs: []string{"config:prod/module.monitoring/log_retention_days", "config:prod/var.log_retention_days", "config:prod/terraform.tfvars/log_retention_days"}})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	summary := SummarizeContext(found, nil)
	same(t, "the reason", []string{summary.Answer, summary.Reason}, []string{"not_found", "no_rationale_recorded"})
	same(t, "the value", summary.Value, "found")
	same(t, "the line that sets it", summary.ValueClaimIDs, []string{"claim:value"})

	plain := func(question string) ContextSummary {
		found, _ := GroundContext(index, graph, ContextRequest{Question: question, SeedIDs: []string{"config:prod/var.log_retention_days"}})
		return SummarizeContext(found, nil)
	}
	same(t, "a question that does not ask why has no value part", plain("log_retention_days in prod").Value, "")
}

// A value that is withheld is said to be withheld, not to be the answer (ADR 0105).
func TestAWithheldValueIsSaidToBeWithheld(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{entity("config:prod/terraform.tfvars/db_admin_password", "configuration", "db_admin_password", "A line.")},
		Claims: []core.Claim{claim("claim:password", core.ConfirmedFact,
			"db_admin_password is set in prod/terraform.tfvars to a value that is withheld because a variable of that name is declared sensitive.",
			"config:prod/terraform.tfvars/db_admin_password")},
	}
	graph := graphOf(t, index)
	found, _ := GroundContext(index, graph, ContextRequest{Question: "prod の db_admin_password の値は何ですか", SeedIDs: []string{"config:prod/terraform.tfvars/db_admin_password"}})
	withholds := func(claim *core.Claim) bool { return claim.ID == "claim:password" }
	summary := SummarizeContext(found, withholds)
	same(t, "the answer", summary.Answer, "withheld")
	same(t, "the claim", summary.AnswerClaimIDs, []string{"claim:password"})
	same(t, "without the test", SummarizeContext(found, nil).Answer, "found")
}

// What the budget left out is not said to be unrecorded (ADR 0105).
func TestWhatTheBudgetLeftOutIsNotSaidToBeUnrecorded(t *testing.T) {
	long := strings.Repeat("A reason that takes many words. ", 40)
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "Days backups are kept."),
			entity("decision:adr-0003", "decision", "ADR 0003", long),
		},
		Claims: []core.Claim{claim("claim:decided", core.ConfirmedDecision, "ADR 0003 decided: 14 days. "+long, "config:db/backup_retention_period", "decision:adr-0003")},
	}
	graph := graphOf(t, index)
	found, failure := GroundContext(index, graph, ContextRequest{Question: "why 14 days", SeedIDs: []string{"config:db/backup_retention_period", "decision:adr-0003"},
		Limits: jsonx.Object{{Key: "maxTokens", Value: 60.0}}})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	summary := SummarizeContext(found, nil)
	same(t, "the answer", []string{summary.Answer, summary.Reason}, []string{"not_found", "over_budget"})
}
