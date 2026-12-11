package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Whether a reason is recorded for a setting is said by one rule (core.ReasonsOfSetting, ADR
// 0171): by a context, the tool of the server, inspect and the wiki, which call it, and by the
// explorer, which works it out in the browser (`reasonsOfSetting` of
// `packages/explorer/src/compare.ts`). This writes what the rule says of every setting of every
// data document the explorer is tested with into `reasons.json` beside them (-update), and
// `packages/explorer/test/reasons.test.ts` holds the explorer to it.
func TestTheReasonsOfEverySetting(t *testing.T) {
	names, err := filepath.Glob(filepath.Join(explorerGolden, "*.data.json"))
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(names, jstext.Compare)
	out := jsonx.Object{}
	said := 0
	for _, name := range names {
		graph := graphOfDocument(t, name)
		reasons := jsonx.Object{}
		for _, entity := range graph.Entities() {
			if graph.CoreTypeOf(entity.Type) != "configuration" {
				continue
			}
			found := core.ReasonsOfSetting(graph, entity.ID)
			if len(found) == 0 {
				continue
			}
			reasons = append(reasons, jsonx.Member{Key: entity.ID, Value: core.ReasonsJSON(found)})
			said++
		}
		out = append(out, jsonx.Member{Key: strings.TrimSuffix(filepath.Base(name), ".data.json"), Value: reasons})
	}
	// The comments of the multi-environment fixture are among them (ADR 0060).
	if said < 2 {
		t.Fatalf("the rule says a reason of %d settings", said)
	}
	compareWithGolden(t, filepath.Join(explorerGolden, "reasons.json"), jsonx.Stringify(out, 2)+"\n")
}

// graphOfDocument is the graph of the index of a data document, with its domains.
func graphOfDocument(t *testing.T, file string) *core.Graph {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jsonx.Parse(jstext.DecodeUTF8(text))
	if err != nil {
		t.Fatal(err)
	}
	document := parsed.(jsonx.Object)
	indexValue, _ := document.Get("index")
	// A data document holds no hash of a text (docs/explorer-contract.md), and the graph needs none.
	// That the index held none of some lines either (ADR 0189) is no field of the index.
	evidence, _ := indexValue.(jsonx.Object).Get("evidence")
	for i, item := range evidence.([]any) {
		evidence.([]any)[i] = slices.DeleteFunc(item.(jsonx.Object), func(member jsonx.Member) bool { return member.Key == "unverifiable" })
	}
	index, failure := core.ParseIndex(jsonx.Stringify(indexValue, 0))
	if failure != nil {
		t.Fatalf("%s: %s", file, failure.Message)
	}
	var domains []*core.DomainDefinition
	listed, _ := document.Get("domains")
	for _, value := range listed.([]any) {
		domain, failure := core.ParseDomainDefinition(value)
		if failure != nil {
			t.Fatalf("%s: %s", file, failure.Message)
		}
		domains = append(domains, domain)
	}
	registry, failure := core.NewTypeRegistry(domains)
	if failure != nil {
		t.Fatalf("%s: %s", file, failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatalf("%s: %d issues", file, len(issues))
	}
	return graph
}
