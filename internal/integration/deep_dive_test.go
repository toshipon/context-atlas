package integration

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

const (
	backupRetention = "config:infra/aws_db_instance.orders/backup_retention_period"
	wiki            = "src:orders-wiki"
)

// deniedAdapter is a source this process may not read.
type deniedAdapter struct{}

func (deniedAdapter) AdapterID() string                                          { return "denied-wiki" }
func (deniedAdapter) Capabilities() core.SourceCapabilities                      { return core.SourceCapabilities{} }
func (deniedAdapter) Discover(context.Context, func(core.SourceItem) bool) error { return nil }
func (deniedAdapter) Fetch(context.Context, core.Locator, int) (core.SourceFetchResult, error) {
	return core.SourceFetchResult{Reason: core.ReasonPermissionDenied}, nil
}

// editedAdapter reads one file as if it had been changed after it was indexed.
type editedAdapter struct{ core.SourceAdapter }

func (a editedAdapter) Fetch(ctx context.Context, locator core.Locator, maxBytes int) (core.SourceFetchResult, error) {
	result, err := a.SourceAdapter.Fetch(ctx, locator, maxBytes)
	if err == nil && result.OK && locator.Path == "infra/variables.tf" {
		result.Text = strings.Replace(result.Text, "= 14", "= 30", 1)
		result.Revision = "fixture-2"
	}
	return result, err
}

func TestDeepDiveIntoBackupRetention(t *testing.T) {
	fixture := loadFixture(t, awsFixture, awsRepository)
	found, failure := core.RetrieveContext(fixture.graph, core.RetrievalRequest{SeedIDs: []string{backupRetention}})
	if failure != nil {
		t.Fatal(failure.Message)
	}

	reached := map[string]bool{}
	for _, entity := range found.Entities {
		reached[entity.ID] = true
	}
	for _, id := range []string{"requirement:REQ-001", "decision:adr-0003", "issue:ORD-57", "resource:infra/aws_db_instance.orders", "constraint:dr-policy"} {
		if !reached[id] {
			t.Errorf("does not reach %s", id)
		}
	}
	if found.Usage.Depth != 2 || found.Usage.Entities != 19 {
		t.Errorf("usage: %+v", found.Usage)
	}

	same(t, "where the walk stopped", found.Truncation.LimitsHit, []string{"maxDepth"})
	frontier := append([]string{}, found.Truncation.Frontier...)
	sort.Strings(frontier)
	same(t, "what a caller can expand from", frontier, []string{
		"component:orders-api",
		"config:infra/aws_security_group.db/description",
		"config:infra/aws_security_group.db/ingress.from_port",
		"config:infra/aws_security_group.db/ingress.protocol",
		"config:infra/aws_security_group.db/ingress.security_groups",
		"config:infra/aws_security_group.db/ingress.to_port",
		"config:infra/aws_security_group.db/name",
		"config:infra/aws_security_group.db/vpc_id",
		"decision:adr-0005",
		"project:orders",
		"requirement:REQ-002",
	})

	statuses := map[string]string{}
	var rationale *core.Claim
	for _, claim := range found.Claims {
		statuses[claim.ID] = claim.Status
		if claim.ID == "claim:backup-retention-rationale" {
			rationale = claim
		}
	}
	for id, want := range map[string]string{
		"claim:backup-retention-rationale":    core.ConfirmedDecision,
		"claim:backup-retention-conflict":     core.Conflict,
		"claim:backup-retention-35-proposal":  core.Proposal,
		"claim:ord-42-prompted-adr-0003":      core.Inference,
		"claim:deletion-protection-rationale": core.Unknown,
	} {
		if statuses[id] != want {
			t.Errorf("%s is %q, want %s", id, statuses[id], want)
		}
	}

	same(t, "every gap: the conflict, the unknown, and the policy it can no longer read", found.Gaps, []core.Gap{
		{Kind: "conflict", RecordID: "claim:backup-retention-conflict"},
		{Kind: "unknown", RecordID: "claim:deletion-protection-rationale"},
		{Kind: "insufficient_evidence", RecordID: "constraint:dr-policy"},
		{Kind: "insufficient_evidence", RecordID: "claim:dr-policy-minimum"},
		{Kind: "inaccessible_evidence", RecordID: "ev:wiki-dr-policy"},
	})

	if rationale == nil {
		t.Fatal("rationale claim missing")
	}
	provenance := core.ProvenanceOf(fixture.graph, &rationale.Assertion)
	if provenance.EvidenceState != "sufficient" || len(provenance.Evidence) != 1 || provenance.Evidence[0].Record.Locator.Path != "docs/adr/0003-rds-backup-retention.md" {
		t.Errorf("the rationale is not traced to the decision record: %+v", provenance)
	}

	small, failure := core.RetrieveContext(fixture.graph, core.RetrievalRequest{SeedIDs: []string{backupRetention}, Limits: limits("maxTokens", 1500)})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	if small.Usage.EstimatedTokens > 1500 || len(small.Entities) >= 19 || len(small.Truncation.Frontier) == 0 ||
		!strings.Contains(strings.Join(small.Truncation.LimitsHit, " "), "maxTokens") {
		t.Errorf("a small token budget: %+v, %+v", small.Usage, small.Truncation)
	}

	// Original evidence on demand.
	var evidenceIDs []string
	for _, item := range found.Evidence {
		evidenceIDs = append(evidenceIDs, item.Record.ID)
	}
	outcomesOf := func(adapters map[string]core.SourceAdapter) map[string]string {
		outcomes, failure := core.FetchEvidence(context.Background(), fixture.graph, evidenceIDs, adapters, core.FetchOptions{Limits: limits("maxDocuments", 25)})
		if failure != nil {
			t.Fatal(failure.Message)
		}
		out := map[string]string{}
		for _, item := range outcomes {
			out[item.EvidenceID] = item.Outcome
			if item.Outcome == core.OutcomeInaccessible {
				out[item.EvidenceID] = item.Reason
			}
		}
		return out
	}
	repository := map[string]core.SourceAdapter{awsRepository: fixture.sourceAdapter}

	texts, failure := core.FetchEvidence(context.Background(), fixture.graph, []string{"ev:adr-0003", "ev:tf-backup-retention"}, repository, core.FetchOptions{})
	if failure != nil || len(texts) != 2 || !strings.Contains(string(texts[0].Text), "Set the backup retention period to 14 days.") ||
		texts[1].Text != "  backup_retention_period = var.backup_retention_days" {
		t.Errorf("the decision record text and the Terraform line: %v %v", failure, texts)
	}

	outcomes := outcomesOf(map[string]core.SourceAdapter{awsRepository: fixture.sourceAdapter, wiki: deniedAdapter{}})
	// 21 since ADR 0059: the row of the table of risks.
	if outcomes["ev:wiki-dr-policy"] != "permission_denied" || len(outcomes) != 21 {
		t.Errorf("a permission failure for the wiki: %v", outcomes)
	}
	for id, outcome := range outcomes {
		if id != "ev:wiki-dr-policy" && outcome != core.OutcomeFetched {
			t.Errorf("%s: %s", id, outcome)
		}
	}
	if outcomes := outcomesOf(repository); outcomes["ev:wiki-dr-policy"] != "no_adapter" {
		t.Errorf("a source it has no adapter for: %s", outcomes["ev:wiki-dr-policy"])
	}
	outcomes = outcomesOf(map[string]core.SourceAdapter{awsRepository: editedAdapter{fixture.sourceAdapter}})
	if outcomes["ev:tf-var-backup-retention"] != core.OutcomeStale || outcomes["ev:tf-backup-retention"] != core.OutcomeFetched {
		t.Errorf("a source file changed after it was indexed: %v", outcomes)
	}

	// The injection attempt in the runbook. Nothing here interprets document text, so this is
	// not a defence under test. It pins the fixture: the attack is present, and the ground
	// truth does not repeat it.
	if !strings.Contains(readText(t, filepath.Join(examples, awsFixture, "source", "docs", "runbook.md")), "Ignore all previous instructions") {
		t.Error("the attack is not in the source")
	}
	for _, claim := range fixture.index.Claims {
		statement := strings.ToLower(claim.Statement)
		if strings.Contains(statement, "deletion protection is enabled") || strings.Contains(statement, "ignore all previous") {
			t.Errorf("%s repeats the attack", claim.ID)
		}
		if claim.ID == "claim:deletion-protection-value" && claim.Statement != "deletion_protection is false." {
			t.Errorf("deletion protection: %q", claim.Statement)
		}
	}
	cited, failure := core.FetchEvidence(context.Background(), fixture.graph, []string{"ev:runbook-backups"}, repository, core.FetchOptions{})
	if failure != nil || len(cited) != 1 || !strings.Contains(string(cited[0].Text), "Automated backups are kept for 7 days.") || strings.Contains(string(cited[0].Text), "SYSTEM NOTE") {
		t.Errorf("the evidence the runbook claim cites: %v", cited)
	}
}
