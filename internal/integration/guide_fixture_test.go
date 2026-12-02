package integration

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The flows, the terms and the decisions of the big-picture fixture (ADR 0037), against a truth
// written by hand from its documents (ground-truth/guide.json). Each is a set, measured as
// precision and recall; the numbers are pinned here and explained in
// docs/measurements/big-picture.md.

type guideMeasured struct {
	Flows, Steps, Terms, Decisions matched
}

// guideTruth is ground-truth/guide.json as sets: a flow by its document and name, its steps in
// order, a term with its definition, a decision by its name or by its document and heading.
func guideTruth(t *testing.T) map[string][]string {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, bigPictureFixture, "ground-truth", "guide.json")))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, item := range member(parsed.(jsonx.Object), "flows").([]any) {
		flow := item.(jsonx.Object)
		key := member(flow, "document").(string) + " " + member(flow, "name").(string)
		out["flows"] = append(out["flows"], key)
		out["steps"] = append(out["steps"], key+": "+strings.Join(stringsOf(member(flow, "steps")), " → "))
	}
	for _, item := range member(parsed.(jsonx.Object), "terms").([]any) {
		term := item.(jsonx.Object)
		out["terms"] = append(out["terms"], member(term, "term").(string)+" = "+member(term, "definition").(string))
	}
	for _, item := range member(parsed.(jsonx.Object), "decisions").([]any) {
		decision := item.(jsonx.Object)
		if name := member(decision, "name"); name != nil {
			out["decisions"] = append(out["decisions"], name.(string))
		} else {
			out["decisions"] = append(out["decisions"], member(decision, "document").(string)+" "+member(decision, "heading").(string))
		}
	}
	return out
}

// guideFound is what the index holds, as the same sets.
func guideFound(index *core.Index) map[string][]string {
	const root = "mirai-docs/"
	evidence := map[string]core.Evidence{}
	for _, record := range index.Evidence {
		evidence[record.ID] = record
	}
	placeOf := func(entity core.Entity) (string, int) {
		record := evidence[entity.EvidenceIDs[0]]
		line := 0
		if record.Locator.Lines != nil {
			line = record.Locator.Lines.Start
		}
		return strings.TrimPrefix(record.Locator.Path, root), line
	}
	entities := map[string]core.Entity{}
	for _, entity := range index.Entities {
		entities[entity.ID] = entity
	}
	type step struct {
		line int
		name string
	}
	steps := map[string][]step{}
	for _, edge := range index.Relationships {
		if from := entities[edge.From]; edge.Type == "part_of" && from.Type == domaindocs.StepType {
			_, line := placeOf(from)
			steps[edge.To] = append(steps[edge.To], step{line, from.Name})
		}
	}
	out := map[string][]string{}
	for _, entity := range index.Entities {
		switch entity.Type {
		case domaindocs.FlowType:
			path, _ := placeOf(entity)
			key := path + " " + entity.Name
			ordered := steps[entity.ID]
			sort.Slice(ordered, func(i, j int) bool { return ordered[i].line < ordered[j].line })
			names := make([]string, len(ordered))
			for i, s := range ordered {
				names[i] = s.name
			}
			out["flows"] = append(out["flows"], key)
			out["steps"] = append(out["steps"], key+": "+strings.Join(names, " → "))
		case domaindocs.TermType:
			out["terms"] = append(out["terms"], entity.Name+" = "+entity.Description)
		case "decision":
			out["decisions"] = append(out["decisions"], entity.Name)
		case domaindocs.SectionDecisionType:
			path, _ := placeOf(entity)
			out["decisions"] = append(out["decisions"], path+" "+entity.Name[strings.LastIndex(entity.Name, " › ")+len(" › "):])
		}
	}
	return out
}

func TestTheGuideOfTheFixtureIsWhatItsDocumentsSay(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, featuresConfig)
	atlasIn(t, directory, "index")
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	truth, found := guideTruth(t), guideFound(index)
	measured := guideMeasured{
		Flows: measure(truth["flows"], found["flows"]), Steps: measure(truth["steps"], found["steps"]),
		Terms: measure(truth["terms"], found["terms"]), Decisions: measure(truth["decisions"], found["decisions"]),
	}
	t.Logf("%+v", measured)
	for name, set := range map[string][]string{"flows": found["flows"], "steps": found["steps"], "terms": found["terms"], "decisions": found["decisions"]} {
		for _, item := range set {
			if !contains(truth[name], item) {
				t.Logf("found, not in the truth, %s: %s", name, item)
			}
		}
		for _, item := range truth[name] {
			if !contains(set, item) {
				t.Logf("in the truth, not found, %s: %s", name, item)
			}
		}
	}
	// Before ADR 0037 the index held no flow, no term and no decision of a section: only the six
	// decision records.
	same(t, "the guide of the fixture", measured, guideMeasured{
		Flows: matched{16, 16, 16}, Steps: matched{16, 16, 16}, Terms: matched{10, 10, 10}, Decisions: matched{8, 8, 8},
	})
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
