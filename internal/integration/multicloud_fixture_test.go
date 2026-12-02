package integration

import (
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic multi-cloud project: an order service on Azure in three environments, a
// reporting pipeline on AWS in two, and a specification in Japanese (ADR 0027). What its
// components and flows are was written by hand (ground-truth/components.json); this measures
// what atlas works out against it. The numbers are pinned here and explained in
// docs/measurements/multicloud.md.

const multicloudFixture = "synthetic-multicloud-project"

const multicloudConfig = `{"version":1,"sources":[{"id":"src:kumo","adapter":"filesystem","root":".","description":"Kumo order platform","tfvars":true,"sections":true,"agentExtraction":true}]}`

type componentsMeasured struct {
	Environments, EnvironmentsFound int
	// Pairs of a component and a resource in it.
	MembersExpected, MembersFound, MembersCorrect int
	// Pairs of components, from and to.
	FlowsExpected, FlowsFound, FlowsCorrect int
	// Components drawn, at most, in one environment.
	MostBoxes int
}

func TestComponentsOfTheMultiCloudFixture(t *testing.T) {
	architecture := architectureOf(t, multicloudFixture, multicloudConfig)
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, multicloudFixture, "ground-truth", "components.json")))
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]components.Environment{}
	for _, environment := range architecture.Environments {
		byPath[environment.Path] = environment
	}
	measured := componentsMeasured{}
	for _, entry := range member(parsed.(jsonx.Object), "environments").([]any) {
		truth := entry.(jsonx.Object)
		path := member(truth, "path").(string)
		measured.Environments++
		environment, known := byPath[path]
		if !known {
			t.Errorf("no environment %s", path)
			continue
		}
		measured.EnvironmentsFound++
		measured.MostBoxes = max(measured.MostBoxes, len(environment.Components))

		wanted := map[string]bool{}
		for _, component := range member(truth, "components").(jsonx.Object) {
			for _, resource := range stringsOf(component.Value) {
				wanted[component.Key+" "+resource] = true
			}
		}
		got := map[string]bool{}
		for _, component := range environment.Components {
			for _, resource := range component.Resources {
				got[component.Key+" "+resource] = true
			}
		}
		measured.MembersExpected += len(wanted)
		measured.MembersFound += len(got)
		for pair := range got {
			if wanted[pair] {
				measured.MembersCorrect++
			} else {
				t.Logf("%s: not in the truth: %s", path, pair)
			}
		}
		for pair := range wanted {
			if !got[pair] {
				t.Logf("%s: missing: %s", path, pair)
			}
		}

		wantedFlows := map[string]bool{}
		for _, flow := range stringsOf(member(truth, "flows")) {
			wantedFlows[flow] = true
		}
		var found []string
		for flow := range flowsOf(environment) {
			found = append(found, flow)
		}
		sort.Strings(found)
		measured.FlowsExpected += len(wantedFlows)
		measured.FlowsFound += len(found)
		for _, flow := range found {
			if wantedFlows[flow] {
				measured.FlowsCorrect++
			} else {
				t.Logf("%s: a flow not in the truth: %s", path, flow)
			}
		}
		for flow := range wantedFlows {
			if !strings.Contains("\n"+strings.Join(found, "\n")+"\n", "\n"+flow+"\n") {
				t.Logf("%s: a flow not found: %s", path, flow)
			}
		}
	}
	t.Logf("measured: %+v", measured)
	same(t, "the components of the multi-cloud fixture", measured, componentsMeasured{
		Environments: 5, EnvironmentsFound: 5,
		MembersExpected: 131, MembersFound: 131, MembersCorrect: 131,
		FlowsExpected: 52, FlowsFound: 54, FlowsCorrect: 52,
		MostBoxes: 8,
	})
}

// The draw.io file draws the same components as the explorer, environment by environment; each of
// the 54 flows is a line for each type of relationship in it, 65 lines (ADR 0125).
func TestTheDrawioFileOfTheMultiCloudFixtureDrawsItsComponents(t *testing.T) {
	directory := copyFixture(t, multicloudFixture, multicloudConfig)
	atlasIn(t, directory, "index")
	report := atlasIn(t, directory, "export", "--format", "drawio", "--out", "components.drawio")
	text := readText(t, filepath.Join(directory, "components.drawio"))
	got := []any{member(report, "environments"), member(report, "vertices"), member(report, "edges"), float64(strings.Count(text, `atlasComponent="`))}
	if want := []any{float64(5), float64(31), float64(65), float64(31)}; !reflect.DeepEqual(got, want) {
		t.Errorf("environments, components, flows, drawn: %v, want %v", got, want)
	}
}

type explanationsMeasured struct {
	// Explanations asked for and written, in Japanese.
	Asked, Written int
	// Sentences the fake proposed, kept, and dropped by the check.
	Proposed, Kept, Dropped int
	// Citations of kept sentences, and those that hold when read again from the files: the
	// evidence is in the index, the lines are inside it, and every quoted term is in them.
	Citations, CitationsValid int
}

// The explanations of the multi-cloud fixture, written by the fake provider, which proposes
// for every excerpt a sentence that quotes a term of its lines and two that the check must
// drop. Every kept citation is checked again here against the files themselves, by a reading
// that shares nothing with the check.
func TestExplanationsOfTheMultiCloudFixture(t *testing.T) {
	directory := copyFixture(t, multicloudFixture, multicloudConfig)
	atlasIn(t, directory, "index")
	before := readText(t, filepath.Join(directory, ".atlas", "atlas-index.json"))
	report := atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	if readText(t, filepath.Join(directory, ".atlas", "atlas-index.json")) != before {
		t.Error("summarize changed the index")
	}
	explanations := agent.ParseExplanations(readText(t, filepath.Join(directory, ".atlas", "atlas-explanations.json")))
	index, _, _ := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	evidence := map[string]core.Evidence{}
	for _, record := range index.Evidence {
		evidence[record.ID] = record
	}
	measured := explanationsMeasured{Asked: int(member(report, "asked").(float64)), Written: len(explanations)}
	quoted := regexp.MustCompile("`([^`]+)`")
	for _, explanation := range explanations {
		measured.Proposed += explanation.Proposed
		measured.Kept += len(explanation.Sentences)
		for _, sentence := range explanation.Sentences {
			for _, citation := range sentence.Citations {
				measured.Citations++
				record, found := evidence[citation.EvidenceID]
				if !found || record.Locator.Lines == nil || citation.Start < record.Locator.Lines.Start || citation.End > record.Locator.Lines.End || record.Locator.Path != citation.Path {
					t.Errorf("a citation outside its evidence: %+v", citation)
					continue
				}
				lines := strings.Split(readText(t, filepath.Join(directory, filepath.FromSlash(citation.Path))), "\n")
				cited := strings.Join(lines[citation.Start-1:citation.End], "\n")
				holds := true
				for _, term := range quoted.FindAllStringSubmatch(sentence.Text, -1) {
					holds = holds && strings.Contains(cited, term[1])
				}
				if holds {
					measured.CitationsValid++
				} else {
					t.Errorf("%q is not in %s:%d-%d", sentence.Text, citation.Path, citation.Start, citation.End)
				}
			}
		}
	}
	measured.Dropped = measured.Proposed - measured.Kept
	t.Logf("measured: %+v, dropped by why: %v", measured, member(report, "dropped"))
	same(t, "the explanations of the multi-cloud fixture", measured, explanationsMeasured{
		// ADR 0039: five pages of the wiki more (the overview, the architecture, the flow, the data,
		// the operations), of 60 sentences, of which the check drops the three of each page the
		// fake plants and the copy of a line that says what a document is. ADR 0042 asks what each
		// layer of the drawing is: 12 sentences more, all kept. ADR 0055 asks for the main
		// decisions: one prompt more, of 7 sentences, of which the fake's planted three are dropped.
		// ADR 0099, amended: the lines of the role assignment that names "Key Vault Secrets User"
		// hold a word that suggests a secret and are not sent; the sentence about it in each
		// language goes (199 proposed and 150 kept before).
		Asked: 22, Written: 22, Proposed: 198, Kept: 149, Dropped: 49, Citations: 149, CitationsValid: 149,
	})
}
