package wiki

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const stamp = "2026-01-01T00:00:00Z"

func assert(status string, evidenceIDs ...string) core.Assertion {
	if evidenceIDs == nil {
		evidenceIDs = []string{}
	}
	return core.Assertion{Status: status, EvidenceIDs: evidenceIDs, Confidence: 0.9,
		AssertedBy: core.Asserter{Kind: "human", ID: "tester"}, CreatedAt: stamp, UpdatedAt: stamp}
}

func ev(id, source, path string) core.Evidence {
	sum := sha256.Sum256([]byte(id))
	return core.Evidence{ID: id, Locator: core.Locator{SourceID: source, Path: path, Lines: &core.Lines{Start: 1, End: 2}},
		Revision: "r1", ContentHash: "sha256:" + hex.EncodeToString(sum[:]), CapturedAt: stamp, Availability: "available"}
}

// A small index where a requirement justifies a decision that sets a configuration, and a
// runbook contradicts that setting: what wiki tasks must connect and distinguish.
func depthIndex() *core.Index {
	return &core.Index{
		Sources: []core.Source{
			{ID: "src:docs", Adapter: "filesystem", Description: "Docs", Availability: "available"},
			{ID: "src:infra", Adapter: "filesystem", Description: "Infra", Availability: "available"},
		},
		Evidence: []core.Evidence{
			ev("ev:readme", "src:docs", "README.md"),
			ev("ev:req", "src:docs", "requirements.md"),
			ev("ev:adr", "src:docs", "adr/0001-retention.md"),
			ev("ev:tf", "src:infra", "main.tf"),
			ev("ev:runbook", "src:docs", "runbook.md"),
		},
		Entities: []core.Entity{
			{ID: "project:orders", Type: "project", Name: "Orders", Description: "Orders service.", Assertion: assert(core.ConfirmedFact, "ev:readme")},
			{ID: "requirement:REQ-1", Type: "requirement", Name: "REQ-1", Description: "Keep backups two weeks.", Assertion: assert(core.ConfirmedFact, "ev:req")},
			{ID: "decision:adr-1", Type: "decision", Name: "ADR 1", Description: "Keep backups 14 days.", Assertion: assert(core.ConfirmedDecision, "ev:adr")},
			{ID: "config:db/backup_retention_period", Type: "configuration", Name: "backup_retention_period", Description: "14", Assertion: assert(core.ConfirmedFact, "ev:tf")},
			{ID: "file:runbook", Type: "component", Name: "runbook", Description: "Operations runbook.", Assertion: assert(core.ConfirmedFact, "ev:runbook")},
		},
		Relationships: []core.Relationship{
			{ID: "rel:justified", Type: "justified_by", From: "decision:adr-1", To: "requirement:REQ-1", Assertion: assert(core.ConfirmedFact, "ev:adr")},
			{ID: "rel:decided", Type: "decided_by", From: "config:db/backup_retention_period", To: "decision:adr-1", Assertion: assert(core.ConfirmedDecision, "ev:adr")},
			{ID: "rel:satisfies", Type: "satisfies", From: "config:db/backup_retention_period", To: "requirement:REQ-1", Assertion: assert(core.Inference, "ev:adr", "ev:tf")},
			{ID: "rel:conflict", Type: "contradicts", From: "file:runbook", To: "config:db/backup_retention_period", Assertion: assert(core.Conflict, "ev:runbook", "ev:tf")},
		},
		Claims: []core.Claim{
			{ID: "claim:decision:adr-1/decision", SubjectIDs: []string{"decision:adr-1"}, Statement: "Keep backups for 14 days.", Assertion: assert(core.ConfirmedDecision, "ev:adr")},
			{ID: "claim:decision:adr-1/context", SubjectIDs: []string{"decision:adr-1"}, Statement: "Context: REQ-1 requires two weeks.", Assertion: assert(core.ConfirmedFact, "ev:adr")},
			{ID: "claim:config:db/backup_retention_period/conflict", SubjectIDs: []string{"config:db/backup_retention_period"},
				Statement: "The runbook says 7; the configuration sets 14.", Assertion: assert(core.Conflict, "ev:runbook", "ev:tf")},
		},
	}
}

func depthGraph(t *testing.T) (*core.Index, *core.Graph) {
	t.Helper()
	index := depthIndex()
	registry, failure := core.NewTypeRegistry(nil)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return index, graph
}

func factString(facts jsonx.Object, key string) string {
	value, _ := facts.Get(key)
	return fmt.Sprint(value)
}

// Wiki summarize tasks carry topic coverage (purpose … rationale … implementation), mark
// missing rationale when no decision context can be sent, and list unresolved disputes.
func TestWikiTasksAskForTopicCoverageAndConnectTraces(t *testing.T) {
	index, graph := depthGraph(t)
	plan := Build(index, graph, components.Architecture{}, Options{})
	base := []agent.ExplanationTask{{
		Kind: agent.ExplainProject, Title: "Orders",
		Evidence: []agent.Wanted{{EvidenceID: "ev:readme", Label: "Orders"}},
	}}
	sources := map[string]bool{"src:docs": true, "src:infra": true}
	tasks := Tasks(plan, base, graph, sources)
	var overview *agent.ExplanationTask
	for i := range tasks {
		if tasks[i].Subject == KindOverview {
			overview = &tasks[i]
			break
		}
	}
	if overview == nil {
		t.Fatal("no overview task")
	}
	topics := factString(overview.Facts, "topics")
	for _, want := range []string{TopicPurpose, TopicUsers, TopicFeatures, TopicArchitecture, TopicRationale, TopicImplementation} {
		if !strings.Contains(topics, want) {
			t.Errorf("topics omit %s: %s", want, topics)
		}
	}
	if !strings.Contains(topics, `"status":"covered"`) && !strings.Contains(topics, "status:covered") {
		// jsonx may print as map form; accept either encoding of status covered for purpose.
		if !strings.Contains(topics, "covered") {
			t.Errorf("expected a covered topic: %s", topics)
		}
	}
	traces := factString(overview.Facts, "traces")
	for _, want := range []string{"REQ-1", "ADR 1", "backup_retention_period"} {
		if !strings.Contains(traces, want) {
			t.Errorf("traces omit %s: %s", want, traces)
		}
	}
	disputes := factString(overview.Facts, "disputes")
	if !strings.Contains(disputes, "7") && !strings.Contains(disputes, "14") && !strings.Contains(disputes, "runbook") {
		t.Errorf("disputes omit the conflict: %s", disputes)
	}
	ids := map[string]bool{}
	for _, item := range overview.Evidence {
		ids[item.EvidenceID] = true
	}
	for _, want := range []string{"ev:readme", "ev:req", "ev:adr", "ev:tf"} {
		if !ids[want] {
			t.Errorf("overview evidence omits %s: %v", want, ids)
		}
	}
	if !strings.Contains(focusOf[KindOverview], "topics") && !strings.Contains(focusOf[KindOverview], "purpose") {
		t.Errorf("overview focus should name the topics: %q", focusOf[KindOverview])
	}
}

// A decision with no context claim marks rationale missing: the model must not invent why.
func TestRationaleTopicIsMissingWhenNoContextEvidence(t *testing.T) {
	index, _ := depthGraph(t)
	// Drop the context claim so rationale has no evidence.
	kept := index.Claims[:0]
	for _, claim := range index.Claims {
		if claim.ID != "claim:decision:adr-1/context" {
			kept = append(kept, claim)
		}
	}
	index.Claims = kept
	registry, _ := core.NewTypeRegistry(nil)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	plan := Build(index, graph, components.Architecture{}, Options{})
	tasks := Tasks(plan, nil, graph, map[string]bool{"src:docs": true, "src:infra": true})
	for _, task := range tasks {
		if task.Subject != KindArchitecture && task.Subject != KindOverview {
			continue
		}
		topics := factString(task.Facts, "topics")
		if !strings.Contains(topics, TopicRationale) || !strings.Contains(topics, "missing") {
			t.Errorf("%s topics should mark rationale missing: %s", task.Subject, topics)
		}
	}
}

// Many low-value implementation records must not drown architecture coverage, traces or
// disputes: connected evidence and standing still surface the ADR→setting chain and the conflict.
func TestManyImplementationRecordsDoNotDrownTraces(t *testing.T) {
	index, _ := depthGraph(t)
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("file:impl-%02d", i)
		evID := fmt.Sprintf("ev:impl-%02d", i)
		index.Evidence = append(index.Evidence, ev(evID, "src:infra", fmt.Sprintf("impl/file_%02d.tf", i)))
		index.Entities = append(index.Entities,
			core.Entity{ID: id, Type: "component", Name: fmt.Sprintf("impl-%02d", i),
				Description: "Generated implementation detail.", Assertion: assert(core.ConfirmedFact, evID)})
	}
	registry, failure := core.NewTypeRegistry(nil)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	plan := Build(index, graph, components.Architecture{}, Options{})
	tasks := Tasks(plan, nil, graph, map[string]bool{"src:docs": true, "src:infra": true})
	var overview *agent.ExplanationTask
	for i := range tasks {
		if tasks[i].Subject == KindOverview {
			overview = &tasks[i]
			break
		}
	}
	if overview == nil {
		t.Fatal("no overview task")
	}
	traces := factString(overview.Facts, "traces")
	for _, want := range []string{"REQ-1", "ADR 1", "backup_retention_period"} {
		if !strings.Contains(traces, want) {
			t.Errorf("traces lost %s under implementation noise: %s", want, traces)
		}
	}
	disputes := factString(overview.Facts, "disputes")
	if !strings.Contains(disputes, "7") && !strings.Contains(disputes, "14") && !strings.Contains(disputes, "runbook") {
		t.Errorf("disputes lost under implementation noise: %s", disputes)
	}
	topics := factString(overview.Facts, "topics")
	if !strings.Contains(topics, TopicArchitecture) || !strings.Contains(topics, TopicRationale) {
		t.Errorf("architecture/rationale topics missing: %s", topics)
	}
	// Task evidence stays bounded; connected chain still fits.
	if len(overview.Evidence) > maxTaskEvidence {
		t.Errorf("overview evidence %d exceeds maxTaskEvidence %d", len(overview.Evidence), maxTaskEvidence)
	}
	ids := map[string]bool{}
	for _, item := range overview.Evidence {
		ids[item.EvidenceID] = true
	}
	for _, want := range []string{"ev:req", "ev:adr", "ev:tf"} {
		if !ids[want] {
			t.Errorf("connected evidence omitted %s among %d items", want, len(overview.Evidence))
		}
	}
	implCited := 0
	for id := range ids {
		if strings.HasPrefix(id, "ev:impl-") {
			implCited++
		}
	}
	if implCited > 10 {
		t.Errorf("%d implementation evidence pieces on overview; chain should stay preferred", implCited)
	}
}
