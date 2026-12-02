package pipeline

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

const (
	testSourceID = "src:repo"
	testNow      = "2026-06-01T00:00:00Z"
)

type file struct{ path, text string }

// memory is a source held in memory, with switches for the failures a real source can have.
type memory struct {
	sourceID string
	files    []file
	network  bool
	// Paths whose fetch fails: a result, "throw" or "hang".
	failures map[string]any
	// Sizes to report instead of the real ones.
	reportedSizes map[string]int64
	discoverError bool
	// When set, listing stops with this error after the files were listed.
	discoverFails error
	// Media types for paths that are not files of the tree.
	mediaTypes map[string]string
	// What the source says a path holds, without it being read. A path without one has no tag.
	tags map[string]string
	// Places the source says it could not list, each with the reason. The files beneath one are
	// not listed.
	unlisted map[string]string

	mutex   sync.Mutex
	fetched []string
}

func memorySource(files ...string) *memory {
	source := &memory{sourceID: testSourceID}
	for i := 0; i+1 < len(files); i += 2 {
		source.files = append(source.files, file{files[i], files[i+1]})
	}
	return source
}

func (m *memory) AdapterID() string { return "memory" }

func (m *memory) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: m.network}
}

func (m *memory) Discover(_ context.Context, yield func(core.SourceItem) bool) error {
	if m.discoverError {
		return errors.New("/secret/path is not readable")
	}
	for place, reason := range m.unlisted {
		if !yield(core.SourceItem{Locator: core.Locator{SourceID: m.sourceID, Path: place}, Unlisted: reason}) {
			return m.discoverFails
		}
	}
	// Deliberately not sorted: the pipeline must not depend on discovery order.
files:
	for i := len(m.files) - 1; i >= 0; i-- {
		entry := m.files[i]
		for place := range m.unlisted {
			if entry.path == place || strings.HasPrefix(entry.path, place+"/") {
				continue files
			}
		}
		size, reported := m.reportedSizes[entry.path]
		if !reported {
			size = int64(len(entry.text))
		}
		item := core.SourceItem{Locator: core.Locator{SourceID: m.sourceID, Path: entry.path}, Revision: "r1", SizeBytes: size, MediaType: m.mediaTypes[entry.path], ContentTag: m.tags[entry.path]}
		if !yield(item) {
			break
		}
	}
	return m.discoverFails
}

func (m *memory) Fetch(ctx context.Context, locator core.Locator, _ int) (core.SourceFetchResult, error) {
	m.mutex.Lock()
	m.fetched = append(m.fetched, locator.Path)
	m.mutex.Unlock()
	switch failure := m.failures[locator.Path].(type) {
	case core.SourceFetchResult:
		return failure, nil
	case string:
		if failure == "throw" {
			panic("/secret/path exploded")
		}
		<-ctx.Done()
		return core.SourceFetchResult{}, ctx.Err()
	}
	for _, entry := range m.files {
		if entry.path == locator.Path {
			return core.SourceFetchResult{OK: true, Text: core.SelectLines(entry.text, locator.Lines), Revision: "r1"}, nil
		}
	}
	return core.SourceFetchResult{Reason: core.ReasonNotFound}, nil
}

func (m *memory) source() IndexSource {
	return IndexSource{Record: core.Source{ID: m.sourceID, Adapter: "memory", Description: "Test source", Availability: "available"}, Adapter: m}
}

func (m *memory) read() []string {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	out := append([]string{}, m.fetched...)
	sort.Strings(out)
	return out
}

// extractor is an extractor made of functions.
type extractor struct {
	id      string
	applies func(core.SourceItem) bool
	extract func(core.SourceItem, string) (core.ExtractionResult, error)
}

func (e extractor) ExtractorID() string                 { return e.id }
func (e extractor) AppliesTo(item core.SourceItem) bool { return e.applies(item) }
func (e extractor) Extract(item core.SourceItem, content core.UntrustedText) (core.ExtractionResult, error) {
	return e.extract(item, string(content))
}

func suffix(ending string) func(core.SourceItem) bool {
	return func(item core.SourceItem) bool { return strings.HasSuffix(item.Locator.Path, ending) }
}

// notes reads a toy format for `.notes` files, one record per line:
// `entity <id> <name...>`, `edge <from> <to>`, `claim <subject> <statement...>`. Each record
// cites its own line.
var notes = extractor{
	id:      "notes",
	applies: suffix(".notes"),
	extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
		records := NewRecordBuilder("notes", item, content)
		for position, line := range strings.Split(content, "\n") {
			parts := strings.Split(line, " ")
			if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
				continue
			}
			kind, first, rest := parts[0], parts[1], parts[2:]
			evidence := []core.Evidence{records.Evidence(&core.Lines{Start: position + 1, End: position + 1}, "")}
			switch kind {
			case "entity":
				name := strings.Join(rest, " ")
				if name == "" {
					name = first
				}
				records.Entity(first, "component", name, "Declared in "+item.Locator.Path+".", "", Asserted{Evidence: evidence})
			case "edge":
				to := ""
				if len(rest) > 0 {
					to = rest[0]
				}
				records.Relationship("depends_on", first, to, Asserted{Evidence: evidence})
			case "claim":
				records.Claim("claim:"+first+"/"+strconv.Itoa(position+1), []string{first}, strings.Join(rest, " "), Asserted{Evidence: evidence})
			}
		}
		return records.Result(), nil
	},
}

func domainWith(extractors ...core.Extractor) core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{ID: "notes", Version: "1", Description: "Toy domain for pipeline tests"},
		Extractors: extractors,
	}
}

var notesDomain = domainWith(notes)

type ran struct {
	index  *core.Index
	report *Report
}

func run(t *testing.T, input Input) ran {
	t.Helper()
	if input.Domains == nil {
		input.Domains = []core.DomainAdapter{notesDomain}
	}
	if input.Now == "" {
		input.Now = testNow
	}
	index, report, failure, err := Run(input)
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return ran{index, report}
}

func sources(list ...*memory) []IndexSource {
	out := make([]IndexSource, len(list))
	for i, source := range list {
		out[i] = source.source()
	}
	return out
}

type recordIDs struct{ evidence, entities, relationships, claims []string }

func idsOf(index *core.Index) recordIDs {
	out := recordIDs{[]string{}, []string{}, []string{}, []string{}}
	for _, record := range index.Evidence {
		out.evidence = append(out.evidence, record.ID)
	}
	for _, record := range index.Entities {
		out.entities = append(out.entities, record.ID)
	}
	for _, record := range index.Relationships {
		out.relationships = append(out.relationships, record.ID)
	}
	for _, record := range index.Claims {
		out.claims = append(out.claims, record.ID)
	}
	for _, list := range [][]string{out.evidence, out.entities, out.relationships, out.claims} {
		sort.Strings(list)
	}
	return out
}

func mustBuild(t *testing.T, index *core.Index) *core.Graph {
	t.Helper()
	registry, _ := core.NewTypeRegistry([]*core.DomainDefinition{notesDomain.Definition})
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatalf("the index does not build: %v", issues)
	}
	return graph
}

// codes lists diagnostics as `code recordId`.
func codes(report *Report) []string {
	out := []string{}
	for _, diagnostic := range report.Diagnostics {
		line := diagnostic.Code
		if diagnostic.RecordID != nil {
			line += " " + *diagnostic.RecordID
		}
		out = append(out, line)
	}
	return out
}

// counted lists counts as `key count`, in the order of first appearance.
func counted(counts *Counts) []string {
	out := []string{}
	for _, key := range counts.Keys() {
		out = append(out, key+" "+strconv.Itoa(counts.Of(key)))
	}
	return out
}
