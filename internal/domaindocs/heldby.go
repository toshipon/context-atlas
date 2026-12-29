package domaindocs

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// The tests a decision record names (ADR 0194): `held_by:` in its front matter, a list of
// `<path>#<name of a test>`. Whether a file of the index has a test of that name is looked up,
// and nothing more: that a test is there does not say what it checks, that it passes or that the
// decision is kept, and no sentence here says so.

const heldByLinkerID = "decision-tests"

var testStatement = regexp.MustCompile("^The record names the test `([^`]+)` of `([^`]+)`\\.$")

// heldByRecords writes one claim for each test a record names and one `unknown` claim for each
// entry that names none.
func heldByRecords(records *pipeline.RecordBuilder, id string, front frontMatter) {
	seen := map[string]bool{}
	number := 0
	for _, one := range front.heldBy {
		path, name, found := strings.Cut(one.value, "#")
		path, name = strings.TrimSpace(path), strings.TrimSpace(name)
		if !found || path == "" || name == "" || strings.Contains(one.value, "`") || pipeline.SafeText(path, 500) != path || pipeline.SafeText(name, 500) != name {
			records.Claim("claim:"+id+"/held-by-unread/"+strconv.Itoa(one.line), []string{id},
				"An entry of `held_by` in the front matter, on line "+strconv.Itoa(one.line)+", was not read: it is not a path, `#` and the name of a test.", pipeline.Asserted{Status: core.Unknown})
			continue
		}
		if seen[path+"#"+name] {
			continue
		}
		seen[path+"#"+name] = true
		number++
		lines := core.Lines{Start: one.line, End: one.line}
		records.Claim("claim:"+id+"/held-by/"+strconv.Itoa(number), []string{id}, "The record names the test `"+name+"` of `"+path+"`.",
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, "A test the record names")}})
	}
}

// TestName is a test a file declares, and on which line.
type TestName struct {
	Name string
	Line int
}

// TestReader reads the names of the tests of the files of one language. This package is handed
// them: it knows no language.
type TestReader struct {
	AppliesTo func(path string) bool
	Tests     func(content core.UntrustedText) []TestName
}

// HeldByLinker looks up the tests the decision records name (ADR 0194). Of each it writes one
// claim: `…/there`, a fact on the line of the record and that of the test, or `…/not-found`, an
// unknown that says why. A test that is taken away or gets another name turns the first into the
// second at the next run. It asks for a document only through what it keeps of it (the hashes of
// the names and of their lines), so an update writes what a full rebuild writes.
type HeldByLinker struct{ readers []TestReader }

// NewHeldByLinker returns the linker. It runs once every `supersedes` is made: what a superseded
// record names is not looked up.
func NewHeldByLinker(readers []TestReader) pipeline.Linker { return HeldByLinker{readers} }

// LinkerID returns "decision-tests".
func (HeldByLinker) LinkerID() string { return heldByLinkerID }

// Link looks up the tests.
func (l HeldByLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	records := input.Records
	var named []*core.Claim
	for i := range records.Claims {
		claim := &records.Claims[i]
		if len(claim.SubjectIDs) == 1 && strings.HasPrefix(claim.SubjectIDs[0], "decision:") &&
			strings.HasPrefix(claim.ID, "claim:"+claim.SubjectIDs[0]+"/held-by/") && testStatement.MatchString(claim.Statement) {
			named = append(named, claim)
		}
	}
	if len(named) == 0 {
		return core.ExtractionResult{}, nil
	}
	sort.Slice(named, func(i, j int) bool { return named[i].ID < named[j].ID })
	replaced := supersededRecords(records)
	sources := map[string]string{}
	for i := range records.Evidence {
		sources[records.Evidence[i].ID] = records.Evidence[i].Locator.SourceID
	}
	items := map[string]core.SourceItem{}
	for _, item := range input.Items {
		items[item.Locator.SourceID+"\n"+item.Locator.Path] = item
	}
	var out core.ExtractionResult
	add := func(from core.ExtractionResult) {
		out.Evidence = append(out.Evidence, from.Evidence...)
		out.Claims = append(out.Claims, from.Claims...)
	}
	// One builder for each document, so that two records that name one test cite one evidence.
	builders := map[string]*pipeline.RecordBuilder{}
	var order []string
	builder := func(key string, item core.SourceItem) *pipeline.RecordBuilder {
		if builders[key] == nil {
			builders[key] = pipeline.NewRecordBuilder(heldByLinkerID, item, "")
			order = append(order, key)
		}
		return builders[key]
	}
	for _, claim := range named {
		record := claim.SubjectIDs[0]
		if replaced[record] || len(claim.EvidenceIDs) == 0 {
			continue
		}
		said := testStatement.FindStringSubmatch(claim.Statement)
		name, path := said[1], said[2]
		source := sources[claim.EvidenceIDs[0]] + "\n"
		// A path is from the root of the source, else from where the set of records lies.
		key := source + path
		item, listed := items[key]
		if !listed {
			decision := recordKey(record)
			key = source + decision[:strings.LastIndexByte(decision, '/')+1] + path
			item, listed = items[key]
		}
		notFound := func(reason string) {
			builder("", core.SourceItem{}).Claim(claim.ID+"/not-found", []string{record},
				"The test `"+name+"` the record names was not found: "+reason+".", pipeline.Asserted{Status: core.Unknown})
		}
		if !listed {
			notFound("`" + path + "` is not in the index")
			continue
		}
		reader := l.readerOf(path)
		if reader == nil {
			notFound("the names of the tests of `" + path + "` are not read")
			continue
		}
		kept, readable := input.Facts(item.Locator, scanTests(reader))
		if !readable {
			notFound("`" + path + "` could not be read")
			continue
		}
		at, there := testIn(kept, name)
		if !there {
			notFound("`" + path + "` has no test of that name")
			continue
		}
		into := builder(key, item)
		lines := core.Lines{Start: at.line, End: at.line}
		into.Claim(claim.ID+"/there", []string{record},
			"The test `"+name+"` the record names is in `"+path+"`; what it checks and whether it passes were not read.",
			pipeline.Asserted{Evidence: []core.Evidence{{ID: claim.EvidenceIDs[0]}, into.EvidenceAt(&lines, at.hash, "Test")}})
	}
	for _, key := range order {
		add(builders[key].Result())
	}
	return out, nil
}

func (l HeldByLinker) readerOf(path string) *TestReader {
	for i := range l.readers {
		if l.readers[i].AppliesTo(path) {
			return &l.readers[i]
		}
	}
	return nil
}

// scanTests is what is kept of a file: of each test the hash of its name, its line and the hash
// of that line, and no word of it. A name declared twice is its first.
func scanTests(reader *TestReader) func(core.UntrustedText) any {
	return func(text core.UntrustedText) any {
		lines := strings.Split(string(text), "\n")
		tests := []any{}
		for _, one := range reader.Tests(text) {
			if one.Line < 1 || one.Line > len(lines) {
				continue
			}
			tests = append(tests, jsonx.Object{{Key: "name", Value: core.ContentHashOf(one.Name)}, {Key: "line", Value: float64(one.Line)}, {Key: "hash", Value: core.ContentHashOf(lines[one.Line-1])}})
		}
		return tests
	}
}

type testLine struct {
	line int
	hash string
}

func testIn(kept any, name string) (testLine, bool) {
	tests, _ := kept.([]any)
	wanted := core.ContentHashOf(name)
	for _, one := range tests {
		object, _ := one.(jsonx.Object)
		if found, _ := object.Get("name"); found != wanted {
			continue
		}
		line, _ := object.Get("line")
		hash, _ := object.Get("hash")
		number, _ := line.(float64)
		said, _ := hash.(string)
		return testLine{int(number), said}, true
	}
	return testLine{}, false
}

// supersededRecords are the decision records another supersedes, or whose own status says so.
func supersededRecords(records core.ExtractionResult) map[string]bool {
	out := map[string]bool{}
	for i := range records.Relationships {
		if records.Relationships[i].Type == "supersedes" {
			out[records.Relationships[i].To] = true
		}
	}
	for i := range records.Claims {
		claim := &records.Claims[i]
		if len(claim.SubjectIDs) == 1 && claim.ID == "claim:"+claim.SubjectIDs[0]+"/status" && replacedStatus.MatchString(strings.TrimPrefix(claim.Statement, "Recorded status: ")) {
			out[claim.SubjectIDs[0]] = true
		}
	}
	return out
}
