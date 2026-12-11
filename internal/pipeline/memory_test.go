package pipeline

import (
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// counting wraps an extractor and counts how often it is run.
type counting struct {
	extractor
	runs *int
}

// Documents are worked through side by side, so the count is kept by one at a time.
var countingRuns sync.Mutex

func (c counting) Extract(item core.SourceItem, content core.UntrustedText) (core.ExtractionResult, error) {
	countingRuns.Lock()
	*c.runs++
	countingRuns.Unlock()
	return c.extractor.Extract(item, content)
}

// mentions is a linker that works out which lines of a `.txt` document hold the word "uses",
// keeps that, and makes an edge of each: `a uses b`.
type mentions struct {
	scans *int
	// When set, it also reads every document it looks at, as a linker that keeps nothing does.
	reads *bool
}

func (mentions) LinkerID() string { return "mentions" }

func (m mentions) Link(input LinkInput) (core.ExtractionResult, error) {
	var out core.ExtractionResult
	for _, item := range input.Items {
		if !strings.HasSuffix(item.Locator.Path, ".txt") {
			continue
		}
		if *m.reads {
			input.Read(item.Locator)
		}
		facts, ok := input.Facts(item.Locator, func(text core.UntrustedText) any {
			*m.scans++
			lines := []any{}
			for position, line := range strings.Split(string(text), "\n") {
				if words := strings.Fields(line); len(words) == 3 && words[1] == "uses" {
					lines = append(lines, []any{position + 1, core.ContentHashOf(line), "component:" + words[0], "component:" + words[2]})
				}
			}
			return lines
		})
		if !ok {
			continue
		}
		builder := NewRecordBuilder("mentions", item, "")
		for _, entry := range facts.([]any) {
			fields := entry.([]any)
			line := int(fields[0].(float64))
			evidence := builder.EvidenceAt(&core.Lines{Start: line, End: line}, fields[1].(string), "")
			builder.Relationship("depends_on", fields[2].(string), fields[3].(string), Asserted{Evidence: []core.Evidence{evidence}})
		}
		result := builder.Result()
		out.Evidence = append(out.Evidence, result.Evidence...)
		out.Relationships = append(out.Relationships, result.Relationships...)
	}
	return out, nil
}

// world is a project in memory that is indexed again and again.
type world struct {
	t       *testing.T
	files   map[string]string
	tags    map[string]string
	memory  *Memory
	index   *core.Index
	extract int
	scans   int
	// Makes the linker read the documents it looks at.
	reads bool
	// Adds an extractor for the documents the linker looks at, so that they are read before the
	// linker asks for them.
	extractsToo bool
	// The paths read in the last run.
	read []string
	last *Report
}

func newWorld(t *testing.T, files ...string) *world {
	w := &world{t: t, files: map[string]string{}, tags: map[string]string{}, memory: NewMemory()}
	for i := 0; i+1 < len(files); i += 2 {
		w.files[files[i]] = files[i+1]
	}
	return w
}

func (w *world) source() *memory {
	var list []string
	for path, text := range w.files {
		list = append(list, path, text)
	}
	source := memorySource(list...)
	source.tags = w.tags
	return source
}

func (w *world) input(source *memory, now string) Input {
	extractors := []core.Extractor{counting{notes, &w.extract}}
	if w.extractsToo {
		extractors = append(extractors, extractor{id: "nothing", applies: suffix(".txt"), extract: func(core.SourceItem, string) (core.ExtractionResult, error) {
			return core.ExtractionResult{}, nil
		}})
	}
	return Input{
		Sources: sources(source), Now: now, Previous: w.index,
		Domains: []core.DomainAdapter{domainWith(extractors...)},
		Linkers: []Linker{mentions{&w.scans, &w.reads}},
	}
}

// run indexes the project with what was remembered, and checks that the index and the report
// are those of a run that remembers nothing.
func (w *world) run(now string) {
	w.t.Helper()
	extract, scans := w.extract, w.scans
	full := run(w.t, w.input(w.source(), now))
	w.extract, w.scans = extract, scans

	source := w.source()
	input := w.input(source, now)
	input.Memory = w.memory
	updated := run(w.t, input)
	if serialized(w.t, updated.index) != serialized(w.t, full.index) {
		w.t.Errorf("the index is not that of a full rebuild:\n%s\n-- full --\n%s", serialized(w.t, updated.index), serialized(w.t, full.index))
	}
	if got, want := jsonx.Stringify(updated.report, 0), jsonx.Stringify(full.report, 0); got != want {
		w.t.Errorf("the report is not that of a full rebuild:\n%s\n-- full --\n%s", got, want)
	}
	// What is remembered survives being written and read.
	restored, ok := ParseMemory(w.memory.Serialize())
	if !ok || restored.Serialize() != w.memory.Serialize() {
		w.t.Fatal("the memory does not survive being written and read")
	}
	w.memory, w.index, w.read, w.last = restored, updated.index, source.read(), updated.report
}

// tagAll gives every document the tag a source that knows its documents would give.
func (w *world) tagAll() {
	for path, text := range w.files {
		w.tags[path] = core.ContentHashOf(text)
	}
}

var worldFiles = []string{
	"a.notes", "entity component:a Alpha\nentity component:b Beta\nedge component:a component:b",
	"c.notes", "entity component:c Gamma\nclaim component:c Gamma is third.",
	"uses.txt", "c uses a\nnothing here\nb uses c",
	"README.md", "# Not read by anything",
}

func TestAnUnchangedProjectIsNotWorkedThroughAgain(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")
	same(t, "the first run reads what an extractor or a linker needs", w.read, []string{"a.notes", "c.notes", "uses.txt"})
	same(t, "the first run", []int{w.extract, w.scans, w.last.Documents.Listed, w.last.Documents.Read, w.last.Documents.Extracted, w.last.Documents.Reused}, []int{2, 1, 4, 3, 2, 0})
	same(t, "edges", idsOf(w.index).relationships, []string{"rel:11/component:a/depends_on/component:b", "rel:11/component:b/depends_on/component:c", "rel:11/component:c/depends_on/component:a"})

	w.run("2026-07-01T00:00:00Z")
	same(t, "the second run reads nothing", w.read, []string{})
	// The document nobody reads is settled again: its tag, a hash of a text that was never looked at
	// for secrets, is not kept (ADR 0189).
	same(t, "the second run", []int{w.extract, w.scans, w.last.Documents.Listed, w.last.Documents.Read, w.last.Documents.Extracted, w.last.Documents.Reused}, []int{2, 1, 4, 0, 0, 3})
}

func TestOnlyWhatChangedIsWorkedThrough(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")

	w.files["c.notes"] = "entity component:c Gamma Prime"
	w.tagAll()
	w.run("2026-07-01T00:00:00Z")
	same(t, "read", w.read, []string{"c.notes"})
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{3, 1})

	w.files["uses.txt"] = "c uses a"
	w.tagAll()
	w.run("2026-08-01T00:00:00Z")
	same(t, "read", w.read, []string{"uses.txt"})
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{3, 2})
	same(t, "edges", idsOf(w.index).relationships, []string{"rel:11/component:a/depends_on/component:b", "rel:11/component:c/depends_on/component:a"})

	// A document that goes takes what was made of it along, and what rested on it.
	delete(w.files, "a.notes")
	delete(w.tags, "a.notes")
	w.run("2026-09-01T00:00:00Z")
	same(t, "read", w.read, []string{})
	same(t, "entities", idsOf(w.index).entities, []string{"component:c"})
	same(t, "edges", idsOf(w.index).relationships, []string{})
	if w.memory.Documents() != 3 {
		t.Errorf("%d documents are remembered", w.memory.Documents())
	}

	// And one that comes back is worked through like a new one.
	w.files["a.notes"] = worldFiles[1]
	w.tagAll()
	w.run("2026-10-01T00:00:00Z")
	same(t, "read", w.read, []string{"a.notes"})
	same(t, "edges", idsOf(w.index).relationships, []string{"rel:11/component:a/depends_on/component:b", "rel:11/component:c/depends_on/component:a"})
}

func TestADocumentWithoutATagIsReadAndNotWorkedThroughWhenItsTextIsTheSame(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.run("2026-06-01T00:00:00Z")
	w.run("2026-07-01T00:00:00Z")
	same(t, "read", w.read, []string{"a.notes", "c.notes", "uses.txt"})
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{2, 1})
	same(t, "documents", []int{w.last.Documents.Read, w.last.Documents.Extracted, w.last.Documents.Reused}, []int{3, 0, 2})

	w.files["a.notes"] += "\nentity component:d Delta"
	w.run("2026-08-01T00:00:00Z")
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{3, 1})
}

func TestATagThatLiesIsFoundOutWhenTheDocumentIsRead(t *testing.T) {
	// A tag is the word of an adapter. When a document is read for another reason and is not
	// what was remembered, the run says so, and nothing is built on it.
	w := newWorld(t, worldFiles...)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")
	// Another text of the same size.
	w.files["uses.txt"] = "b uses a\nnothing here\nb uses c"
	// The tag stays, so the run takes the document for the one it knows. A linker that reads it
	// all the same makes the run see that it is not.
	w.reads = true
	input := w.input(w.source(), "2026-07-01T00:00:00Z")
	input.Memory = w.memory
	_, _, failure, err := Run(input)
	if err != nil || failure == nil || failure.Code != "stale_memory" {
		t.Fatalf("%v %v", failure, err)
	}
	// As long as nothing reads it, nothing can tell. That is what a tag is trusted for.
	w.reads = false
	input = w.input(w.source(), "2026-07-01T00:00:00Z")
	input.Memory = w.memory
	if _, _, failure, err := Run(input); err != nil || failure != nil {
		t.Fatalf("%v %v", failure, err)
	}
}

func TestWhatIsRememberedCountsForOneConfigurationOnly(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")

	// Another extractor: everything is worked through again.
	input := w.input(w.source(), "2026-07-01T00:00:00Z")
	input.Memory = w.memory
	renamed := notes
	renamed.id = "notes-2"
	input.Domains = []core.DomainAdapter{domainWith(counting{renamed, &w.extract})}
	run(t, input)
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{4, 2})

	// Another limit on what is read: the same.
	input = w.input(w.source(), "2026-08-01T00:00:00Z")
	input.Memory = w.memory
	input.Limits = limits("maxBytesPerDocument", 4096)
	run(t, input)
	same(t, "extractions and scans", []int{w.extract, w.scans}, []int{6, 3})
}

func TestADocumentThatCouldNotBeReadIsNotRemembered(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.tagAll()
	source := w.source()
	source.failures = map[string]any{"c.notes": core.SourceFetchResult{Reason: core.ReasonPermissionDenied}}
	input := w.input(source, "2026-06-01T00:00:00Z")
	input.Memory = w.memory
	first := run(t, input)
	same(t, "entities", idsOf(first.index).entities, []string{"component:a", "component:b"})

	// The next run, in which it can be read, reads it, although its tag is the same.
	w.index = first.index
	w.run("2026-07-01T00:00:00Z")
	same(t, "read", w.read, []string{"c.notes"})
	same(t, "entities", idsOf(w.index).entities, []string{"component:a", "component:b", "component:c"})
}

// heldOfASecret is all the memory holds of a document with a detected secret: where it is, its
// size and when it was last written. No hash is among it, and no tag, which may be a hash.
func heldOfASecret(path string, size int) string {
	return `{"sourceId":"src:repo","path":"` + path + `","mediaType":"","size":` + strconv.Itoa(size) +
		`,"tag":"","hash":"","settled":false,"extractors":[],"skipped":"","results":[],"diagnostics":[],"lines":{},"facts":{},"withheld":"r1"}`
}

func TestNothingMadeOfADocumentWithADetectedSecretIsRemembered(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	w := newWorld(t,
		"a.notes", "entity component:a Alpha",
		"s.notes", "entity component:s token "+secret,
		"uses.txt", "a uses s",
	)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")
	if strings.Contains(w.memory.Serialize(), secret) || strings.Contains(w.memory.Serialize(), secret[:12]) {
		t.Fatal("the memory holds a detected secret")
	}
	if !strings.Contains(w.memory.Serialize(), `"path":"a.notes"`) || !strings.Contains(w.memory.Serialize(), heldOfASecret("s.notes", len(w.files["s.notes"]))) || w.memory.Documents() != 2 {
		t.Errorf("remembered: %s", w.memory.Serialize())
	}
	// It is worked through in every run, and the index is still that of a full rebuild.
	w.run("2026-07-01T00:00:00Z")
	same(t, "read", w.read, []string{"s.notes"})
}

func TestTextThatIsNotAMemoryIsNotOne(t *testing.T) {
	w := newWorld(t, worldFiles...)
	w.tagAll()
	w.run("2026-06-01T00:00:00Z")
	text := w.memory.Serialize()
	for name, broken := range map[string]string{
		"nothing":                "",
		"not JSON":               "{",
		"another version":        strings.Replace(text, `"version":1`, `"version":2`, 1),
		"cut short":              text[:len(text)/2],
		"a list":                 "[]",
		"an item that is text":   strings.Replace(text, `"items":[{`, `"items":["x",{`, 1),
		"a size that is text":    strings.Replace(text, `"size":`, `"size":"big","was":`, 1),
		"a path that climbs":     strings.Replace(text, `"path":"a.notes"`, `"path":"../a.notes"`, 1),
		"a document twice":       strings.Replace(text, `"path":"c.notes"`, `"path":"a.notes"`, 1),
		"a time that is no text": strings.Replace(text, `"facts":{}`, `"facts":{},"withheld":1`, 1),
		"results that are text":  strings.Replace(text, `"results":[`, `"results":["x",`, 1),
	} {
		if _, ok := ParseMemory(broken); ok {
			t.Errorf("%s is read as a memory", name)
		}
	}
	if strings.Contains(text, "Alpha is first") || strings.Contains(text, "nothing here") || strings.Contains(text, "Not read by anything") {
		t.Error("the memory holds text of a document that no record holds")
	}
}

// quoting is a linker that keeps the first line of every `.txt` document, as one does that
// quotes it in a statement.
type quoting struct{}

func (quoting) LinkerID() string { return "quoting" }
func (quoting) Link(input LinkInput) (core.ExtractionResult, error) {
	for _, item := range input.Items {
		if strings.HasSuffix(item.Locator.Path, ".txt") {
			input.Facts(item.Locator, func(text core.UntrustedText) any {
				first, _, _ := strings.Cut(string(text), "\n")
				return jsonx.Object{{Key: "first", Value: first}, {Key: "nested", Value: []any{jsonx.Object{{Key: first, Value: 1}}}}}
			})
		}
	}
	return core.ExtractionResult{}, nil
}

func TestWhatALinkerKeepsIsLookedAtForSecretsAsTextNotAsItIsWritten(t *testing.T) {
	// A secret between quotes is written with a backslash before each quote when it is kept as
	// JSON, and may then no longer look like one. It is the text that is looked at.
	for name, line := range map[string]string{
		"an assignment in quotes": `password = "correct-horse-battery-staple-42"`,
		"a token":                 "token " + "ghp_" + strings.Repeat("a1B2", 9),
		"a credential in a URL":   `see "https://user:hunter2hunter2@example.invalid/x"`,
	} {
		if redacted, _ := RedactText(line); redacted == line {
			t.Fatalf("%s: the line is not detected as holding a secret, so this test shows nothing", name)
		}
		memory := NewMemory()
		source := memorySource("plain.txt", "nothing to see\n", "secret.txt", line+"\nmore\n")
		run(t, Input{Sources: sources(source), Linkers: []Linker{quoting{}}, Memory: memory})
		text := memory.Serialize()
		if !strings.Contains(text, `"path":"plain.txt"`) || !strings.Contains(text, "nothing to see") {
			t.Fatalf("%s: the plain document is not remembered: %s", name, text)
		}
		if !strings.Contains(text, heldOfASecret("secret.txt", len(line+"\nmore\n"))) || strings.Contains(text, "hunter2") || strings.Contains(text, "battery-staple") || strings.Contains(text, "a1B2a1B2") {
			t.Errorf("%s: more than the place of the document with the secret is remembered: %s", name, text)
		}
	}
}

func TestADocumentThatChangesWithoutChangingItsSizeTakesAlongWhatWasKeptOfIt(t *testing.T) {
	// The size of a document says nothing of its text. What a linker kept of the text that was
	// there must not outlive it, with a tag or without one.
	for name, tagged := range map[string]bool{"without tags": false, "with tags": true} {
		w := newWorld(t, worldFiles...)
		// Read by an extractor before the linker asks: the way that once kept the old facts.
		w.extractsToo = true
		if tagged {
			w.tagAll()
		}
		w.run("2026-06-01T00:00:00Z")
		w.files["uses.txt"] = "c uses b\nnothing here\nb uses c"
		w.files["a.notes"] = strings.Replace(w.files["a.notes"], "Alpha", "Aleph", 1)
		if tagged {
			w.tagAll()
		}
		w.run("2026-07-01T00:00:00Z")
		same(t, name+": edges", idsOf(w.index).relationships, []string{"rel:11/component:a/depends_on/component:b", "rel:11/component:b/depends_on/component:c", "rel:11/component:c/depends_on/component:b"})
		same(t, name+": scans", w.scans, 2)
	}
}

// A source that refuses the credential it is read with ends the run. It gives no index: one
// without what that source held would be taken for the state of the project. The report says
// which source it was, once, and what was remembered is as it was before the run.
func TestASourceThatRefusesTheCredentialEndsTheRun(t *testing.T) {
	refusal := core.SourceFetchResult{Reason: core.ReasonCredentialRefused}
	for name, refuse := range map[string]func(source *memory){
		"when it is listed": func(source *memory) {
			source.discoverFails = &core.SourceError{Reason: core.ReasonCredentialRefused}
		},
		"when a document is read for an extractor": func(source *memory) {
			source.failures = map[string]any{"c.notes": refusal}
		},
		"when a document is read for a linker": func(source *memory) {
			source.failures = map[string]any{"uses.txt": refusal}
		},
		"when every document is refused": func(source *memory) {
			source.failures = map[string]any{"a.notes": refusal, "c.notes": refusal, "uses.txt": refusal}
		},
	} {
		for _, remembers := range []bool{true, false} {
			w := newWorld(t, worldFiles...)
			w.tagAll()
			w.run("2026-06-01T00:00:00Z")
			before := w.memory.Serialize()

			// Every document changed, so that each is asked for.
			for path := range w.files {
				w.files[path] += "\nentity component:new New"
			}
			w.tagAll()
			source := w.source()
			refuse(source)
			input := w.input(source, "2026-07-01T00:00:00Z")
			if remembers {
				input.Memory = w.memory
			}
			index, report, failure, err := Run(input)
			if err != nil || failure == nil || failure.Code != core.ReasonCredentialRefused || index != nil {
				t.Fatalf("%s: %v %v, an index: %v", name, failure, err, index != nil)
			}
			if report == nil || len(report.Sources) != 1 || report.Sources[0].Skipped.Of(core.ReasonCredentialRefused) == 0 {
				t.Fatalf("%s: the report does not say which source: %+v", name, report)
			}
			if name != "when every document is refused" && report.Sources[0].Skipped.Of(core.ReasonCredentialRefused) != 1 {
				t.Errorf("%s: counted %d times", name, report.Sources[0].Skipped.Of(core.ReasonCredentialRefused))
			}
			if w.memory.Serialize() != before {
				t.Errorf("%s: what was remembered changed", name)
			}
		}
	}

	// A source that is listed after the one that refused is not asked for a document.
	refusing, other := memorySource("a.notes", "entity component:a Alpha"), memorySource("b.notes", "entity component:b Beta")
	refusing.sourceID, other.sourceID = "src:first", "src:second"
	refusing.discoverFails = &core.SourceError{Reason: core.ReasonCredentialRefused}
	_, _, failure, err := Run(Input{Sources: sources(refusing, other), Domains: []core.DomainAdapter{notesDomain}, Now: testNow})
	if err != nil || failure == nil || failure.Code != core.ReasonCredentialRefused || len(refusing.read())+len(other.read()) != 0 {
		t.Errorf("%v %v, read %v %v", failure, err, refusing.read(), other.read())
	}
}
