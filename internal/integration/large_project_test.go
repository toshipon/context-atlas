package integration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/largeproject"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The large synthetic project (internal/largeproject) stands in for a real project of several
// hundred resources in several environments. It is written into a directory and indexed by the
// command line, as its owner would; what is measured on it is pinned here and recorded in
// docs/measurements/large-project.md.

// writeLargeProject writes the project at a scale and indexes it.
func writeLargeProject(t *testing.T, scale int) (string, *core.Index) {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := largeproject.Files(scale)
	files[".atlas/config.json"] = largeproject.Config
	for _, path := range largeproject.Paths(files) {
		target := filepath.Join(directory, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(files[path]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if ok, _ := atlasIn(t, directory, "index").Get("ok"); ok != true {
		t.Fatalf("index failed")
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatalf("load: %v %v", err, failure)
	}
	return directory, index
}

func TestTheLargeProjectIsLargeAndHasEnvironments(t *testing.T) {
	first, second := largeproject.Files(2), largeproject.Files(2)
	if len(first) != len(second) {
		t.Fatalf("two runs wrote %d and %d files", len(first), len(second))
	}
	for path, text := range first {
		if second[path] != text {
			t.Fatalf("%s differs between two runs", path)
		}
	}

	_, index := writeLargeProject(t, 1)
	resources := map[string]int{}
	for _, entity := range index.Entities {
		if !strings.HasPrefix(entity.ID, "resource:") || strings.Contains(entity.ID, "/data.") {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(entity.ID, "resource:"), "/", 4)
		resources[strings.Join(parts[:3], "/")]++
	}
	total := 0
	for _, count := range resources {
		total += count
	}
	if total < 500 {
		t.Errorf("%d managed resources, want 500 or more: %v", total, resources)
	}
	for _, place := range []string{"azure/env/dev", "azure/env/stg", "azure/env/prod", "azure/env/dr", "aws/env/dev", "aws/env/stg", "aws/env/prod"} {
		if resources[place] == 0 {
			t.Errorf("no resource is declared in %s", place)
		}
	}
}

// environment matches the directory of an environment in the IDs of the large project.
var environment = regexp.MustCompile(`^([a-z]+:[a-z]+/env/)[a-z]+(/|$)`)

// hitsOf counts the queries whose answer is among the first n results. Grouped, the same
// declaration in several environments is one result, as the explorer shows a search: the key
// of an entity is its ID with its environment taken out, which is what the explorer's rule
// (packages/explorer/src/places.ts) comes to on this project.
func hitsOf(t *testing.T, index *core.Index, n int, grouped bool) (int, []string) {
	t.Helper()
	hits := 0
	var missed []string
	limit := float64(100)
	for _, q := range largeproject.Queries() {
		result, failure := query.SearchIndex(index, query.SearchRequest{Query: q.Text, Limit: &limit, ForReader: true})
		if failure != nil {
			t.Fatal(failure.Message)
		}
		answers := map[string]bool{}
		for _, id := range q.Answers {
			answers[id] = true
		}
		found := false
		seen := map[string]bool{}
		for _, hit := range result.Hits {
			key := hit.Entity.ID
			if grouped {
				key = environment.ReplaceAllString(key, "$1*$2")
			}
			if !seen[key] {
				if len(seen) == n {
					break
				}
				seen[key] = true
			}
			found = found || answers[hit.Entity.ID]
		}
		if found {
			hits++
		} else {
			missed = append(missed, q.Text)
		}
	}
	return hits, missed
}

func TestSearchOnTheLargeProject(t *testing.T) {
	_, index := writeLargeProject(t, 1)
	ids := map[string]bool{}
	for _, entity := range index.Entities {
		ids[entity.ID] = true
	}
	// A query whose answers the index does not hold measures nothing.
	for _, q := range largeproject.Queries() {
		for _, id := range q.Answers {
			if !ids[id] {
				t.Errorf("%q: the index holds no %s", q.Text, id)
			}
		}
	}
	top5, missed5 := hitsOf(t, index, 5, false)
	top1, _ := hitsOf(t, index, 1, false)
	grouped5, missedGrouped := hitsOf(t, index, 5, true)
	grouped1, _ := hitsOf(t, index, 1, true)
	t.Logf("hit@5 %d of %d, hit@1 %d; missed at 5: %q", top5, len(largeproject.Queries()), top1, missed5)
	t.Logf("grouped: hit@5 %d, hit@1 %d; missed at 5: %q", grouped5, grouped1, missedGrouped)
	// The same numbers as before ADR 0023 changed the ranking: of the four queries missed, two
	// name one answer where several answer as well (any role that reads the vault, the
	// replicas of the module as well as the variables), and one shares no word with its answer.
	// What changed is how well a switch answers: "disable" now finds "enable" in its name.
	// 17 and 18 at 5 before ADR 0074: "container app replicas" now finds its answer, a phrase of
	// the vocabulary counting once.
	// Grouped, 19 at 5 before ADR 0095 recorded the sections of documents by default: for "why is
	// Overseer only in production" the heading of ADR 0002 and its Context, Decision and
	// Consequences come before the decision and the values.
	// Grouped, 19 at 5 again since ADR 0152 ranked a part of a document below a decision, a
	// setting and a document for a reader: for "why is Overseer only in production" the headings
	// of ADR 0002 fall below the decision and the values.
	if top5 != 18 || top1 != 9 || grouped5 != 19 || grouped1 != 9 {
		t.Errorf("hit@5 %d, hit@1 %d, grouped hit@5 %d, grouped hit@1 %d; recorded 18, 9, 19 and 9 of 21", top5, top1, grouped5, grouped1)
	}
}

// The specifications stand in for the documents of a real project, read for their sections:
// at least as many headings as asked for, and the same text each time.
func TestTheSpecificationsOfTheLargeProjectHoldTheSectionsAskedFor(t *testing.T) {
	first, second := largeproject.Specifications(9000), largeproject.Specifications(9000)
	headings := 0
	for path, text := range first {
		if second[path] != text {
			t.Fatalf("%s differs between two runs", path)
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "#") {
				headings++
			}
		}
	}
	if headings < 9000 || headings >= 9000+largeproject.SectionsPerSpecification {
		t.Errorf("%d headings in %d files", headings, len(first))
	}
}
