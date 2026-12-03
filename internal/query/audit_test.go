package query

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A setting that a runbook disagrees with, an open ticket that proposes another value, a closed
// one, a decision about it, and two unknowns: one a person could fill, one about what the tool
// did not read.
func auditFixture() *core.Index {
	confirmed := func(id, entityType string, status string, evidenceIDs ...string) core.Entity {
		item := entity(id, entityType, id, "Entity "+id)
		item.Assertion = assertion(status, evidenceIDs...)
		return item
	}
	related := func(id, relationship, from, to, status string, evidenceIDs ...string) core.Relationship {
		item := edge(from, to)
		item.ID, item.Type, item.Assertion = id, relationship, assertion(status, evidenceIDs...)
		return item
	}
	stated := func(id, status, statement string, evidenceIDs []string, subjects ...string) core.Claim {
		item := claim(id, status, statement, subjects...)
		item.Assertion = assertion(status, evidenceIDs...)
		return item
	}
	return &core.Index{
		Sources: []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Test source", Availability: "available"}},
		Evidence: []core.Evidence{
			evidence("ev:runbook", "src:repo", "available"), evidence("ev:main", "src:repo", "available"),
			evidence("ev:adr", "src:repo", "available"), evidence("ev:open", "src:repo", "available"),
			evidence("ev:done", "src:repo", "available"),
		},
		Entities: []core.Entity{
			confirmed("config:retention", "configuration", core.ConfirmedFact, "ev:main"),
			confirmed("decision:adr-1", "decision", core.ConfirmedDecision, "ev:adr"),
			confirmed("decision:adr-2", "decision", core.Proposal, "ev:adr"),
			confirmed("issue:OPEN-1", "issue", core.ConfirmedFact, "ev:open"),
			confirmed("issue:DONE-1", "issue", core.ConfirmedFact, "ev:done"),
			confirmed("file:a.md", "toy:box", core.ConfirmedFact, "ev:runbook"),
		},
		Relationships: []core.Relationship{
			related("rel:decided", "decided_by", "config:retention", "decision:adr-1", core.Inference, "ev:adr"),
			related("rel:proposed", "decided_by", "config:retention", "decision:adr-2", core.Inference, "ev:adr"),
			related("rel:open", "affects", "issue:OPEN-1", "config:retention", core.Proposal, "ev:open"),
			related("rel:done", "affects", "issue:DONE-1", "config:retention", core.Inference, "ev:done"),
			related("rel:contradicts", "contradicts", "file:a.md", "config:retention", core.Conflict, "ev:runbook", "ev:main"),
		},
		Claims: []core.Claim{
			stated("claim:retention/conflict", core.Conflict, "The runbook says 7; the configuration sets 14.", []string{"ev:runbook", "ev:main"}, "config:retention"),
			stated("claim:retention/why", core.Unknown, "Why 14 is not recorded.", nil, "config:retention"),
			stated("claim:file:a.md/imports-not-analysed", core.Unknown, "The imports of a.md were not analysed.", nil, "file:a.md"),
		},
	}
}

var auditRules = AuditRules{
	IssueOpen:     func(_ *core.Graph, id string) bool { return id == "issue:OPEN-1" },
	AboutCoverage: func(claim *core.Claim) bool { return strings.HasSuffix(claim.ID, "/imports-not-analysed") },
}

func TestTheAuditListsWhatIsOpenWithWhatBearsOnIt(t *testing.T) {
	index := auditFixture()
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	audit := Audit(index, graph, auditRules, nil)
	items, _ := audit.Get("items")
	type row struct {
		recordID, kind string
		decisions      []string
		openIssues     []string
		evidence       []string
		fillable       any
	}
	strings := func(value any) []string {
		out := []string{}
		for _, item := range value.([]any) {
			out = append(out, item.(string))
		}
		return out
	}
	var got []row
	for _, value := range items.([]any) {
		item := value.(jsonx.Object)
		id, _ := item.Get("recordId")
		kind, _ := item.Get("kind")
		decisions, _ := item.Get("decisions")
		openIssues, _ := item.Get("openIssues")
		evidence, _ := item.Get("evidence")
		fillable, _ := item.Get("fillable")
		got = append(got, row{id.(string), kind.(string), strings(decisions), strings(openIssues), strings(evidence), fillable})
	}
	want := []row{
		// Conflicts first, then proposals, then unknowns; relationships before claims, by ID. The
		// disagreement a claim says and a relationship between the same records draws is one row,
		// the claim's (ADR 0084).
		{"claim:retention/conflict", "conflict", []string{"decision:adr-1"}, []string{"issue:OPEN-1"}, []string{"ev:runbook", "ev:main"}, nil},
		// A decision that is itself only proposed is open, not decided.
		{"decision:adr-2", "proposal", []string{}, []string{}, []string{"ev:adr"}, nil},
		{"rel:open", "proposal", []string{"decision:adr-1"}, []string{"issue:OPEN-1"}, []string{"ev:open"}, nil},
		{"claim:file:a.md/imports-not-analysed", "unknown", []string{}, []string{}, []string{}, false},
		{"claim:retention/why", "unknown", []string{"decision:adr-1"}, []string{"issue:OPEN-1"}, []string{}, true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("audit items:\n got %v\nwant %v", got, want)
	}
	if _, found := audit.Get("lastRun"); found {
		t.Fatal("no last run was given, and none should be said")
	}
}

func TestTheAuditSaysWhenTheLastRunWas(t *testing.T) {
	index := auditFixture()
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	audit := Audit(index, graph, auditRules, &LastRun{At: "2026-11-29T06:59:27.322Z", Mode: "update"})
	if got := at(t, audit, "lastRun", "at"); got != "2026-11-29T06:59:27.322Z" {
		t.Fatalf("lastRun.at = %v", got)
	}
	if got := at(t, audit, "lastRun", "mode"); got != "update" {
		t.Fatalf("lastRun.mode = %v", got)
	}
}

func TestTheExplorerDocumentCarriesTheAudit(t *testing.T) {
	document, _ := explorerDocumentOf(t, explorerFixture(), ExplorerDocumentOptions{Audit: jsonx.Object{{Key: "items", Value: []any{}}}})
	if _, found := document.Get("audit"); !found {
		t.Fatalf("no audit in %v", keysOf(document))
	}
}

func TestADisagreementSaidByAClaimAndARelationshipIsOneItemThatNamesBoth(t *testing.T) {
	index := auditFixture()
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	audit := Audit(index, graph, auditRules, nil)
	items, _ := audit.Get("items")
	first := items.([]any)[0].(jsonx.Object)
	if got, _ := first.Get("recordId"); got != "claim:retention/conflict" {
		t.Fatalf("first item %v", got)
	}
	if got, _ := first.Get("relationshipIds"); !reflect.DeepEqual(got, []any{"rel:contradicts"}) {
		t.Fatalf("relationshipIds = %v", got)
	}
	// A relationship whose lines the claim does not all cite is not the same disagreement.
	index.Relationships[4].EvidenceIDs = []string{"ev:runbook", "ev:adr"}
	if paired := SaidTwice(index); len(paired) != 0 {
		t.Fatalf("paired %v", paired)
	}
}

// A decision record that is a proposal and the claim of what it would decide were two items, so
// that the page counted 192 proposals for 96 records and said each twice, under the heading of
// its card and in it (the interviews of 2026-12-03). The claim is the record's row.
func TestAProposalAndTheClaimOfWhatItWouldDecideAreOneItem(t *testing.T) {
	index := auditFixture()
	said := claim("claim:decision:adr-2/decision", core.Proposal, "Keep 30 days.", "decision:adr-2")
	said.Assertion = assertion(core.Proposal, "ev:adr")
	index.Claims = append(index.Claims, said)
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	items, _ := Audit(index, graph, auditRules, nil).Get("items")
	proposals := []string{}
	for _, item := range items.([]any) {
		if kind, _ := item.(jsonx.Object).Get("kind"); kind == core.Proposal {
			id, _ := item.(jsonx.Object).Get("recordId")
			proposals = append(proposals, id.(string))
			if id == "decision:adr-2" {
				if got, _ := item.(jsonx.Object).Get("claimIds"); !reflect.DeepEqual(got, []any{"claim:decision:adr-2/decision"}) {
					t.Errorf("claimIds = %v", got)
				}
			}
		}
	}
	if !slices.Contains(proposals, "decision:adr-2") || slices.Contains(proposals, "claim:decision:adr-2/decision") {
		t.Errorf("the proposal is not one item: %v", proposals)
	}
	if cards := CardsOf(index, graph, auditRules, nil); cards.Proposals != len(proposals) {
		t.Errorf("the card counts %d proposals, the page lists %d", cards.Proposals, len(proposals))
	}
}

// On this repository each of 99 proposals was said with the same five decisions, the decisions
// whose records name every proposal (the eighth interviews). What bears on a proposed decision
// record is what it names: a decision that names the proposal does not bear on it.
func TestAProposedDecisionIsBorneOnOnlyByTheDecisionsItNames(t *testing.T) {
	index := auditFixture()
	proposed := func(id string) core.Entity {
		item := entity(id, "decision", id, "Entity "+id)
		item.Assertion = assertion(core.Proposal, "ev:adr")
		return item
	}
	index.Entities = append(index.Entities, proposed("decision:adr-3"), proposed("decision:adr-4"))
	index.Entities = append(index.Entities, func() core.Entity {
		item := entity("decision:adr-0", "decision", "decision:adr-0", "The list of decisions")
		item.Assertion = assertion(core.ConfirmedDecision, "ev:adr")
		return item
	}())
	mention := func(from, to string) core.Relationship {
		item := edge(from, to)
		item.ID, item.Type, item.Assertion = "rel:"+from+"->"+to, "references", assertion(core.ConfirmedFact, "ev:adr")
		return item
	}
	index.Relationships = append(index.Relationships,
		mention("decision:adr-0", "decision:adr-3"), mention("decision:adr-0", "decision:adr-4"),
		mention("decision:adr-3", "decision:adr-1"))
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	items, _ := Audit(index, graph, auditRules, nil).Get("items")
	got := map[string]any{}
	for _, item := range items.([]any) {
		id, _ := item.(jsonx.Object).Get("recordId")
		got[id.(string)], _ = item.(jsonx.Object).Get("decisions")
	}
	if !reflect.DeepEqual(got["decision:adr-3"], []any{"decision:adr-1"}) || !reflect.DeepEqual(got["decision:adr-4"], []any{}) {
		t.Errorf("adr-3 %v, adr-4 %v", got["decision:adr-3"], got["decision:adr-4"])
	}
	// What a setting is decided by bears on a disagreement about it, whichever way it points.
	if !reflect.DeepEqual(got["claim:retention/conflict"], []any{"decision:adr-1"}) {
		t.Errorf("the disagreement about the setting: %v", got["claim:retention/conflict"])
	}
}
