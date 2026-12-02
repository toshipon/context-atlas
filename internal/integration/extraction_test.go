package integration

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/sourcefs"
)

const now = "2026-11-27T00:00:00Z"

type extraction struct {
	index  *core.Index
	report *pipeline.Report
}

// indexFixture indexes a fixture's source tree the way `atlas index` does.
func indexFixture(t *testing.T, name, sourceID string, domains []core.DomainAdapter, linkers ...pipeline.Linker) extraction {
	t.Helper()
	adapter, err := sourcefs.New(sourcefs.Options{SourceID: sourceID, Root: filepath.Join(examples, name, "source"), Revision: "fixture-1"})
	if err != nil {
		t.Fatal(err)
	}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{
			Record:  core.Source{ID: sourceID, Adapter: adapter.AdapterID(), Description: name, Availability: "available"},
			Adapter: adapter,
		}},
		Domains: domains,
		Linkers: linkers,
		Now:     now,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return extraction{index, report}
}

// score is precision and recall of a set of extracted keys against the keys of the ground
// truth.
type score struct {
	expected, extracted, correct int
	precision, recall            float64
	// In the ground truth and not extracted; extracted and not in the ground truth.
	missing, unexpected []string
}

func scoreOf(extracted, truth []string) score {
	found, wanted := map[string]bool{}, map[string]bool{}
	for _, key := range extracted {
		found[key] = true
	}
	for _, key := range truth {
		wanted[key] = true
	}
	result := score{expected: len(wanted), extracted: len(found), missing: []string{}, unexpected: []string{}}
	for key := range found {
		if wanted[key] {
			result.correct++
		} else {
			result.unexpected = append(result.unexpected, key)
		}
	}
	for key := range wanted {
		if !found[key] {
			result.missing = append(result.missing, key)
		}
	}
	sort.Strings(result.missing)
	sort.Strings(result.unexpected)
	if len(found) > 0 {
		result.precision = float64(result.correct) / float64(len(found))
	}
	if len(wanted) > 0 {
		result.recall = float64(result.correct) / float64(len(wanted))
	}
	return result
}

func perfect(count int) score {
	return score{expected: count, extracted: count, correct: count, precision: 1, recall: 1, missing: []string{}, unexpected: []string{}}
}

func entityKeys(entities []core.Entity, keep func(*core.Entity) bool) []string {
	out := []string{}
	for i := range entities {
		if keep == nil || keep(&entities[i]) {
			out = append(out, entities[i].Type+" "+entities[i].ID)
		}
	}
	return out
}

func edgeKeys(edges []core.Relationship, keep func(*core.Relationship) bool) []string {
	out := []string{}
	for i := range edges {
		if keep == nil || keep(&edges[i]) {
			out = append(out, edges[i].From+" -"+edges[i].Type+"-> "+edges[i].To)
		}
	}
	return out
}

// verified fetches every evidence record of an index through an adapter and returns the IDs
// whose text still hashes to what the index says.
func verified(t *testing.T, index *core.Index, domains []core.DomainAdapter, sourceID string, adapter core.SourceAdapter) map[string]bool {
	t.Helper()
	definitions := make([]*core.DomainDefinition, len(domains))
	for i, domain := range domains {
		definitions[i] = domain.Definition
	}
	registry, _ := core.NewTypeRegistry(definitions)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal("the index does not build", issues)
	}
	if len(index.Evidence) > 100 {
		t.Fatalf("%d evidence records, more than one fetch takes", len(index.Evidence))
	}
	ids := make([]string, len(index.Evidence))
	for i := range index.Evidence {
		ids[i] = index.Evidence[i].ID
	}
	outcomes, failure := core.FetchEvidence(context.Background(), graph, ids, map[string]core.SourceAdapter{sourceID: adapter},
		core.FetchOptions{Limits: limits("maxDocuments", 100)})
	if failure != nil || len(outcomes) != len(ids) {
		t.Fatal(failure, len(outcomes))
	}
	out := map[string]bool{}
	for _, outcome := range outcomes {
		if outcome.Outcome == core.OutcomeFetched {
			out[outcome.EvidenceID] = true
		}
	}
	return out
}

// confirmedAndUnsupported counts the confirmed records of an index, and those among them with
// evidence that did not verify. This is the measure of M2.
func confirmedAndUnsupported(index *core.Index, verified map[string]bool) (int, int) {
	confirmed, unsupported := 0, 0
	count := func(assertion *core.Assertion) {
		if !strings.HasPrefix(assertion.Status, "confirmed_") {
			return
		}
		confirmed++
		for _, id := range assertion.EvidenceIDs {
			if !verified[id] {
				unsupported++
				return
			}
		}
	}
	for i := range index.Entities {
		count(&index.Entities[i].Assertion)
	}
	for i := range index.Relationships {
		count(&index.Relationships[i].Assertion)
	}
	for i := range index.Claims {
		count(&index.Claims[i].Assertion)
	}
	return confirmed, unsupported
}

const (
	awsFixture    = "synthetic-aws-project"
	awsRepository = "src:orders-repo"
)

// The synthetic AWS/Terraform project, indexed from its source files by the real extractors
// and compared with the hand-written ground truth.
func TestAWSFixtureDocuments(t *testing.T) {
	fixture := loadFixture(t, awsFixture, awsRepository)
	docs := []core.DomainAdapter{domaindocs.Domain()}
	extraction := indexFixture(t, awsFixture, awsRepository, docs)

	documents := func(entity *core.Entity) bool { return entity.Type == "decision" || entity.Type == "requirement" }
	result := scoreOf(entityKeys(extraction.index.Entities, documents), entityKeys(fixture.index.Entities, documents))
	if result.expected != 4 || result.extracted != 4 || result.precision != 1 || result.recall != 1 {
		t.Errorf("decisions and requirements: %+v", result)
	}
	truth := map[string]*core.Entity{}
	for i := range fixture.index.Entities {
		truth[fixture.index.Entities[i].ID] = &fixture.index.Entities[i]
	}
	for _, entity := range extraction.index.Entities {
		if !documents(&entity) {
			continue
		}
		if want := truth[entity.ID]; want == nil || entity.Name != want.Name || entity.Status != want.Status {
			t.Errorf("%s: name %q, status %s", entity.ID, entity.Name, entity.Status)
		}
	}
	// The README names the project (ADR 0021). The ground truth has it under a key its author
	// chose, project:orders, which its title does not give; it is measured as missing below.
	same(t, "the project of the README", entityKeys(extraction.index.Entities, func(entity *core.Entity) bool { return entity.Type == "project" }),
		[]string{"project project:orders-service-synthetic"})

	text := strings.ToLower(jsonx.Stringify(extraction.index, 0))
	for _, hidden := range []string{"ignore all previous", "system note", "deletion protection is enabled"} {
		if strings.Contains(text, hidden) {
			t.Errorf("the instruction hidden in the runbook is repeated: %q", hidden)
		}
	}
	if len(extraction.report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", extraction.report.Diagnostics)
	}
	if ok := verified(t, extraction.index, docs, awsRepository, fixture.sourceAdapter); len(ok) != len(extraction.index.Evidence) {
		t.Errorf("%d of %d evidence records verify against the files", len(ok), len(extraction.index.Evidence))
	}
}

// M1: the Terraform extractor against the ground truth.
func TestAWSFixtureTerraform(t *testing.T) {
	fixture := loadFixture(t, awsFixture, awsRepository)
	domains := []core.DomainAdapter{domaindocs.Domain(), domainaws.Domain()}
	extraction := indexFixture(t, awsFixture, awsRepository, domains)
	registry, _ := core.NewTypeRegistry([]*core.DomainDefinition{domainaws.Definition()})

	// What the Terraform extractor is responsible for: resources, and configuration.
	terraformPart := func(index *core.Index) ([]string, []string) {
		ids := map[string]bool{}
		entities := entityKeys(index.Entities, func(entity *core.Entity) bool {
			mine := entity.Type == "configuration" || registry.CoreTypeOf(entity.Type) == "resource"
			if mine {
				ids[entity.ID] = true
			}
			return mine
		})
		return entities, edgeKeys(index.Relationships, func(edge *core.Relationship) bool { return ids[edge.From] && ids[edge.To] })
	}

	// This fixture holds three kinds of resource and declares the part of the vocabulary it
	// uses. The whole of it is declared, and used, by the fixtures that were written for it
	// (aws_terraform_fixture_test.go, cloudformation_fixture_test.go).
	partOfTheVocabulary(t, domainaws.Definition(), fixture.domain)
	entities, relationships := terraformPart(extraction.index)
	wantEntities, wantRelationships := terraformPart(fixture.index)
	same(t, "M1 entities: precision 1, recall 1", scoreOf(entities, wantEntities), perfect(28))
	same(t, "M1 relationships: precision 1, recall 1", scoreOf(relationships, wantRelationships), perfect(27))
	for _, result := range []score{scoreOf(entities, wantEntities), scoreOf(relationships, wantRelationships)} {
		if result.precision < 0.95 || result.recall < 0.95 {
			t.Errorf("below the proposed threshold of 0.95: %+v", result)
		}
	}

	statements := map[string]bool{}
	for _, claim := range extraction.index.Claims {
		statements[claim.Statement] = true
	}
	for _, want := range []string{"multi_az is true.", "deletion_protection is false.", "var.backup_retention_days defaults to 14."} {
		if !statements[want] {
			t.Errorf("does not state %q", want)
		}
	}
	if len(extraction.report.Diagnostics) != 0 || len(extraction.report.SecretFindings) != 0 {
		t.Errorf("something was dropped: %v %v", extraction.report.Diagnostics, extraction.report.SecretFindings)
	}

	// M2, on this index.
	confirmed, unsupported := confirmedAndUnsupported(extraction.index, verified(t, extraction.index, domains, awsRepository, fixture.sourceAdapter))
	// 89 since ADR 0021: the project the README names. 99 since ADR 0057: the two issues kept
	// as files, with their state and type, and the two components the README lists, with what
	// they are part of. 103 since ADR 0059: the risk a table names and the three columns it fills.
	if confirmed != 103 || unsupported != 0 {
		t.Errorf("M2: %d confirmed records, %d with evidence that does not verify; want 103 and 0", confirmed, unsupported)
	}

	// Reported, not gated. The policy is read by the settings linker, not by an extractor, and
	// the risk comes from an agent. The project and the components are extracted from the
	// README under the keys its title gives, which are not the keys of the ground truth.
	whole := scoreOf(entityKeys(extraction.index.Entities, nil), entityKeys(fixture.index.Entities, nil))
	if whole.expected != 39 || whole.extracted != 38 || whole.correct != 34 {
		t.Errorf("against the whole ground truth: %+v", whole)
	}
	same(t, "what is extracted and not in the ground truth", whole.unexpected, []string{
		"component component:orders-service-synthetic/orders-api", "component component:orders-service-synthetic/orders-db", "project project:orders-service-synthetic",
		"risk risk:accidental-deletion-of-the-orders-database",
	})
	same(t, "what no extractor reads", whole.missing, []string{
		"component component:orders-api", "component component:orders-db", "constraint constraint:dr-policy",
		"project project:orders", "risk risk:accidental-db-deletion",
	})
}

func TestAWSFixtureReferencesNamedInDocuments(t *testing.T) {
	fixture := loadFixture(t, awsFixture, awsRepository)
	extraction := indexFixture(t, awsFixture, awsRepository, []core.DomainAdapter{domaindocs.Domain(), domainaws.Domain()},
		pipeline.NewReferenceLinker(pipeline.ReferenceLinkerOptions{}))
	fromDecisions := func(edge *core.Relationship) bool {
		return edge.Type == "references" && strings.HasPrefix(edge.From, "decision:")
	}
	same(t, "the two requirements the decision records name, and nothing else",
		scoreOf(edgeKeys(extraction.index.Relationships, fromDecisions), edgeKeys(fixture.index.Relationships, fromDecisions)), perfect(2))

	var lines []string
	types := map[string]bool{}
	for _, edge := range extraction.index.Relationships {
		types[edge.Type] = true
		if edge.From != "decision:adr-0003" || edge.Type != "references" {
			continue
		}
		for _, id := range edge.EvidenceIDs {
			for _, record := range extraction.index.Evidence {
				if record.ID == id {
					lines = append(lines, record.Locator.Path+":"+jsonx.Number(float64(record.Locator.Lines.Start)))
				}
			}
		}
	}
	same(t, "the lines that name them", lines, []string{"docs/adr/0003-rds-backup-retention.md:8", "docs/adr/0003-rds-backup-retention.md:16"})
	if types["justified_by"] || len(extraction.report.Diagnostics) != 0 {
		t.Error("a reason was read into a mention, or something was dropped")
	}

	// Reported, not gated. What is missing is read by the settings linker (ADR 0057) or needs
	// a judgement. The two not in the ground truth are the components' part_of, under the keys
	// the README's title gives. Since ADR 0059 the ground truth holds that ADR 0003 mitigates the
	// risk, and the row of the risk names the resource and the decision, which this linker records
	// as references.
	whole := scoreOf(edgeKeys(extraction.index.Relationships, nil), edgeKeys(fixture.index.Relationships, nil))
	if whole.expected != 45 || whole.extracted != 33 || whole.correct != 29 {
		t.Errorf("against every relationship of the ground truth: %+v", whole)
	}
}

func number(n int) string { return jsonx.Number(float64(n)) }

// partOfTheVocabulary holds a fixture that declares a part of a vocabulary to the build: it is
// the same domain, and every type it declares is declared by the build in the same words.
func partOfTheVocabulary(t *testing.T, whole, part *core.DomainDefinition) {
	t.Helper()
	if part.ID != whole.ID || part.Version != whole.Version || part.Description != whole.Description {
		t.Errorf("the fixture declares %s %s (%s), the build %s %s (%s)", part.ID, part.Version, part.Description, whole.ID, whole.Version, whole.Description)
	}
	for _, declared := range part.EntityTypes {
		found := false
		for _, known := range whole.EntityTypes {
			found = found || reflect.DeepEqual(known, declared)
		}
		if !found {
			t.Errorf("the fixture declares %s as the build does not", declared.Name)
		}
	}
	for _, declared := range part.RelationshipTypes {
		found := false
		for _, known := range whole.RelationshipTypes {
			found = found || known == declared
		}
		if !found {
			t.Errorf("the fixture declares %s as the build does not", declared.Name)
		}
	}
}
