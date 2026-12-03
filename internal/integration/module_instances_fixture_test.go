package integration

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The synthetic module-instances project (ADR 0028): three environments that call 31 modules 25,
// 39 and 44 times, under names a real project gives its calls one at a time. Which box a
// reader draws for each call was written by hand (ground-truth/groups.json); this measures the
// components against it. The numbers are pinned here and explained in
// docs/measurements/module-instances.md.

const moduleInstancesFixture = "synthetic-module-instances-project"

const moduleInstancesConfig = `{"version":1,"sources":[{"id":"src:tsuru","adapter":"filesystem","root":".","description":"Tsuru delivery platform (synthetic)","sections":true,"agentExtraction":true}]}`

type groupingMeasured struct {
	// Module calls, and those the components name.
	Instances, InstancesFound int
	// Pairs of calls of one environment in one box: by the truth, by the components, both.
	PairsExpected, PairsFound, PairsCorrect int
	// Calls in a component of the family, and of the key, the truth gives.
	FamilyCorrect, KeyCorrect int
	// Components of each environment, and boxes of the first diagram of each.
	Components, Boxes []int
}

// instancesOf are the module calls a component was made of.
func instancesOf(component components.Component) []string {
	var out []string
	for _, instance := range component.Instances {
		out = append(out, instance.Name)
	}
	return out
}

func TestComponentsOfTheModuleInstancesFixture(t *testing.T) {
	architecture := architectureOf(t, moduleInstancesFixture, moduleInstancesConfig)
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, moduleInstancesFixture, "ground-truth", "groups.json")))
	if err != nil {
		t.Fatal(err)
	}
	groupOf, familyOf := map[string]string{}, map[string]string{}
	for _, group := range member(parsed.(jsonx.Object), "groups").(jsonx.Object) {
		for _, instance := range stringsOf(member(group.Value.(jsonx.Object), "instances")) {
			groupOf[instance] = group.Key
			familyOf[instance] = member(group.Value.(jsonx.Object), "family").(string)
		}
	}
	measured := groupingMeasured{}
	var names []string
	for _, environment := range architecture.Environments {
		names = append(names, environment.Path)
		calls := strings.Count(readText(t, filepath.Join(examples, moduleInstancesFixture, "source", environment.Path, "main.tf")), "\nmodule \"")
		measured.Instances += calls
		componentOf := map[string]components.Component{}
		for _, component := range environment.Components {
			for _, instance := range instancesOf(component) {
				componentOf[instance] = component
			}
		}
		measured.InstancesFound += len(componentOf)
		var instances []string
		for instance, component := range componentOf {
			instances = append(instances, instance)
			if _, known := groupOf[instance]; !known {
				t.Errorf("%s: %s is not in the truth", environment.Path, instance)
			}
			if component.Family == familyOf[instance] {
				measured.FamilyCorrect++
			} else {
				t.Logf("%s: %s is in %s of %s, the truth says %s", environment.Path, instance, component.Key, component.Family, familyOf[instance])
			}
			if component.Key == groupOf[instance] {
				measured.KeyCorrect++
			} else {
				t.Logf("%s: %s is in %s, the truth says %s", environment.Path, instance, component.Key, groupOf[instance])
			}
		}
		sort.Strings(instances)
		for i, first := range instances {
			for _, second := range instances[i+1:] {
				expected := groupOf[first] == groupOf[second]
				found := componentOf[first].ID == componentOf[second].ID
				if expected {
					measured.PairsExpected++
				}
				if found {
					measured.PairsFound++
				}
				if expected && found {
					measured.PairsCorrect++
				}
			}
		}
		boxes := len(environment.Components)
		if environment.ByFamily {
			boxes = len(environment.Groups)
		}
		measured.Components = append(measured.Components, len(environment.Components))
		measured.Boxes = append(measured.Boxes, boxes)
		t.Logf("%s: %s", environment.Path, keysOfComponents(environment))
	}
	same(t, "the environments", strings.Join(names, " "), "infra/env/dev infra/env/prod infra/env/stg")
	t.Logf("measured: %+v", measured)
	// Before ADR 0028 every call was a component: 26, 45 and 40, 0 of the 41 pairs in one box,
	// 100 calls in the right family and 45 under the right key, and the first diagram of stg and
	// prod drawn by family (12 boxes) for having more than 30.
	same(t, "the components of the module-instances fixture", measured, groupingMeasured{
		Instances: 108, InstancesFound: 108,
		PairsExpected: 41, PairsFound: 41, PairsCorrect: 41,
		FamilyCorrect: 108, KeyCorrect: 108,
		Components: []int{21, 28, 26}, Boxes: []int{21, 28, 26},
	})
}

type planMeasured struct {
	// Tasks by kind, and the tasks asked for.
	Tasks map[string]int
	Asked int
	// Estimated tokens of what is asked, and of the component prompts among them.
	Tokens, ComponentTokens int
	// Excerpts of a file's lines shown in full in more than one component prompt.
	Repeated int
	// Excerpts whose lines lie within another excerpt of the same prompt.
	Contained int
}

// planOf is what a dry run of `atlas summarize` would ask for.
func planOf(t *testing.T, directory string, argv ...string) (jsonx.Object, planMeasured) {
	t.Helper()
	data := atlasIn(t, directory, append([]string{"summarize", "--provider", "fake", "--dry-run"}, argv...)...)
	measured := planMeasured{Tasks: map[string]int{}}
	seen := map[string]bool{}
	for _, entry := range member(data, "plan").([]any) {
		item := entry.(jsonx.Object)
		kind := member(item, "kind").(string)
		measured.Tasks[kind]++
		if member(item, "state") != "ask" {
			continue
		}
		measured.Asked++
		tokens := int(member(item, "estimatedTokens").(float64))
		measured.Tokens += tokens
		type span struct {
			path       string
			start, end int
		}
		var spans []span
		for _, excerpt := range member(item, "excerpts").([]any) {
			lines := member(excerpt.(jsonx.Object), "lines").(jsonx.Object)
			s := span{member(excerpt.(jsonx.Object), "path").(string), int(member(lines, "start").(float64)), int(member(lines, "end").(float64))}
			for _, other := range spans {
				if other.path == s.path && other.start <= s.start && s.end <= other.end {
					measured.Contained++
				}
			}
			spans = append(spans, s)
			if kind == "component" && s.end > s.start {
				key := s.path + "#" + strconv.Itoa(s.start) + "-" + strconv.Itoa(s.end)
				if seen[key] {
					measured.Repeated++
				}
				seen[key] = true
			}
		}
		if kind == "component" {
			measured.ComponentTokens += tokens
		}
	}
	return data, measured
}

// What `atlas summarize` would send for the fixture (ADR 0028): the explanations of the
// project, the architecture and the environments are planned first, a component's prompt shows
// the lines of a module once, and a run with too small a budget leaves out components, not the
// environments.
func TestTheSummarizePlanOfTheModuleInstancesFixture(t *testing.T) {
	directory := copyFixture(t, moduleInstancesFixture, moduleInstancesConfig)
	atlasIn(t, directory, "index")
	data, measured := planOf(t, directory)
	var kinds []string
	for _, entry := range member(data, "plan").([]any) {
		if kind := member(entry.(jsonx.Object), "kind").(string); len(kinds) == 0 || kinds[len(kinds)-1] != kind {
			kinds = append(kinds, kind)
		}
	}
	same(t, "the order of the plan", strings.Join(kinds, " "), "project architecture environments pointers wiki-page wiki-section wiki-page component")
	t.Logf("measured: %+v", measured)
	// Before ADR 0028: 44 tasks (40 components, the most planned), 116,739 tokens, components
	// first after the architecture, and 22 excerpts of a module shown in full in two component
	// prompts or more. ADR 0029 moved the 47,629 tokens of ADR 0028 to 49,109: the architecture
	// shows the call of every component in place of one line at each end of a flow (2,666 to
	// 4,541), the project its overview document whole and the titles of the others (1,507 to
	// 1,302), the pointers a heading of each document (1,230 to 1,040). The rule that every
	// citation quotes its lines adds about 46 tokens to each of the 32 prompts (49,109 to 50,606).
	// ADR 0035 asks the summary of the project to name the service first and never to say how a
	// repository is kept: 48 tokens more in that one prompt (50,654). ADR 0039 adds the pages of
	// the wiki before the components: the overview, the architecture, the data, the operations
	// and the one flow of the documents, 11,351 tokens (62,005); the components are as before.
	// ADR 0040 tells the architecture each layer with what it receives and sends, and names the
	// flow as a reader reads it: 231 tokens more (62,236). ADR 0042 asks a model what each layer of
	// the drawing is: one prompt more, 4,362 tokens (66,598). ADR 0055 tells every prompt to follow
	// the later of two excerpts that disagree, and names the layers of a drawing of the code to the
	// prompt of the layers: 4,800 tokens more (71,398); the fixture records no
	// decision, so nothing more is asked. ADR 0079 tells every prompt when a path between two parts
	// may be written: 2,405 tokens more (73,803), 1,771 of them in the components (47,764). ADR
	// 0099, amended, sends no line that holds a word that suggests a secret: the module
	// key_vault_secret and its call, and the role assignment that names "Key Vault Secrets User",
	// are not sent, 839 tokens fewer, all in two components (72,964 and 46,925). Topic coverage
	// for wiki and component prompts (facts.topics, traces, disputes, and the longer focus) adds
	// 6,853 tokens (79,817), 5,195 of them in the components (52,120): each component lists its
	// topics, and wiki pages carry topic and standing facts. ADR 0099, decision 9, takes a word
	// that is a part of a name of code on a line that gives no value for no reason: the call of
	// key_vault_secret (`source = "../../modules/key_vault_secret"`, `api_key_reference =
	// var.api_key_reference`) is sent, 128 tokens more, all in the components (79,945 and 52,248).
	// The ninth interviews tell every prompt to say the family of a component and the kind of a
	// part in the language written in: about 57 tokens in each of the 38 prompts, 2,166 more
	// (82,111), 1,596 of them in the 28 components (53,844).
	same(t, "the plan of the module-instances fixture", measured, planMeasured{
		Tasks: map[string]int{"project": 1, "architecture": 1, "environments": 1, "pointers": 1, "component": 28, "wiki-page": 4, "wiki-section": 2},
		Asked: 38, Tokens: 82111, ComponentTokens: 53844,
	})

	// Too small a budget for everything.
	_, tight := planOf(t, directory, "--max-tokens", "8000")
	t.Logf("with 8,000 tokens: %+v", tight)
	left := map[string]int{}
	for _, entry := range member(atlasIn(t, directory, "summarize", "--provider", "fake", "--dry-run", "--max-tokens", "8000"), "plan").([]any) {
		if item := entry.(jsonx.Object); member(item, "state") != "ask" {
			left[member(item, "kind").(string)]++
		}
	}
	if left["environments"]+left["architecture"]+left["project"] > 0 || tight.Tokens > 8000 {
		t.Errorf("left out %v, %d tokens", left, tight.Tokens)
	}
}
