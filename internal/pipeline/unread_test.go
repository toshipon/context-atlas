package pipeline

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// A document that cannot be read in a run whose source could be listed is a gap, not the end
// of the run. What the last run made of it stays: the index is the one of the run before, but
// for the evidence of that document, which says that it cannot be read now. That holds for a
// run that takes the word of its sources (an update) and for one that asks for everything.

var unreadFiles = []string{
	"a.notes", "entity component:a Alpha\nentity component:b Beta\nedge component:a component:b",
	"docs/c.notes", "entity component:c Gamma\nclaim component:c Gamma is third.",
	"docs/uses.txt", "c uses a\nnothing here\nb uses c",
	"README.md", "# Not read by anything",
}

// withInaccessible returns an index as text, with the evidence of some documents marked as not
// readable.
func withInaccessible(t *testing.T, index *core.Index, paths ...string) string {
	t.Helper()
	marked := *index
	marked.Evidence = append([]core.Evidence(nil), index.Evidence...)
	for i := range marked.Evidence {
		for _, path := range paths {
			if marked.Evidence[i].Locator.Path == path {
				marked.Evidence[i].Availability = "inaccessible"
			}
		}
	}
	return serialized(t, &marked)
}

// again runs the pipeline over the world as it is now, as an update or as a run that asks for
// everything, with what the last run knew at hand.
func (w *world) again(source *memory, now string, full bool) (*core.Index, *Report, *core.Failure, *Memory) {
	w.t.Helper()
	input := w.input(source, now)
	input.Memory = w.memory
	if full {
		input.Memory, input.LastKnown = NewMemory(), w.memory
	}
	index, report, failure, err := Run(input)
	if err != nil {
		w.t.Fatal(err)
	}
	return index, report, failure, input.Memory
}

func TestADocumentThatCannotBeReadIsKeptAsTheLastRunLeftIt(t *testing.T) {
	refused := func(reason string) any { return core.SourceFetchResult{Reason: reason} }
	for name, check := range map[string]struct {
		path    string
		failure any
		reason  string
	}{
		"it may not be read":             {"docs/c.notes", refused(core.ReasonPermissionDenied), core.ReasonPermissionDenied},
		"the source says to wait":        {"docs/c.notes", refused(core.ReasonRateLimited), core.ReasonRateLimited},
		"the source does not answer":     {"docs/c.notes", refused(core.ReasonTimeout), core.ReasonTimeout},
		"the adapter fails":              {"docs/c.notes", "throw", "adapter_error"},
		"a document only a linker reads": {"docs/uses.txt", refused(core.ReasonPermissionDenied), core.ReasonPermissionDenied},
	} {
		for _, full := range []bool{false, true} {
			w := newWorld(t, unreadFiles...)
			w.run("2026-06-01T00:00:00Z")
			first := w.index

			// The document changed, so that an update asks for it too. What it holds now is
			// not known to anyone.
			w.files[check.path] += "\nentity component:new New\nnew uses a"
			source := w.source()
			source.failures = map[string]any{check.path: check.failure}
			index, report, failure, memory := w.again(source, "2026-07-01T00:00:00Z", full)
			if failure != nil {
				t.Fatalf("%s: %v", name, failure)
			}
			if got, want := serialized(t, index), withInaccessible(t, first, check.path); got != want {
				t.Errorf("%s (full: %v): the index is not the one before with the evidence of the document marked:\n%s\n-- want --\n%s", name, full, got, want)
			}
			same(t, name+": kept", report.Documents.Kept, 1)
			same(t, name+": skipped", report.Sources[0].Skipped.Of(check.reason), 1)
			if report.Sources[0].Failed != "" || len(report.Sources[0].Lost) != 0 {
				t.Errorf("%s: the report says the source failed: %+v", name, report.Sources[0])
			}

			// As long as it cannot be read, nothing changes, and it is asked for in every run.
			w.memory, w.index = memory, index
			source = w.source()
			source.failures = map[string]any{check.path: check.failure}
			second, report, failure, memory := w.again(source, "2026-07-02T00:00:00Z", false)
			if failure != nil || serialized(t, second) != serialized(t, index) || report.Documents.Kept != 1 || !contains(source.read(), check.path) {
				t.Errorf("%s (full: %v): a second run: %v, kept %d, read %v", name, full, failure, report.Documents.Kept, source.read())
			}

			// Readable again, the index is the one of a run that never knew otherwise.
			w.memory, w.index = memory, second
			third, report, failure, _ := w.again(w.source(), "2026-07-03T00:00:00Z", false)
			fresh := run(t, func() Input { input := w.input(w.source(), "2026-07-03T00:00:00Z"); input.Previous = nil; return input }())
			if failure != nil || report.Documents.Kept != 0 {
				t.Fatalf("%s: %v, kept %d", name, failure, report.Documents.Kept)
			}
			same(t, name+": records once it can be read again", idsOf(third), idsOf(fresh.index))
			for _, record := range third.Evidence {
				if record.Availability != "available" {
					t.Errorf("%s: %s is still %s", name, record.ID, record.Availability)
				}
			}
		}
	}
}

func contains(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

// A place a source says it could not list: what the last run knew of the documents there
// stays, and none of them is asked for.
func TestWhatIsBeneathAPlaceThatCouldNotBeListedIsKept(t *testing.T) {
	for _, full := range []bool{false, true} {
		w := newWorld(t, unreadFiles...)
		w.run("2026-06-01T00:00:00Z")
		first := w.index

		source := w.source()
		source.unlisted = map[string]string{"docs": core.ReasonPermissionDenied}
		index, report, failure, memory := w.again(source, "2026-07-01T00:00:00Z", full)
		if failure != nil {
			t.Fatal(failure)
		}
		if got, want := serialized(t, index), withInaccessible(t, first, "docs/c.notes", "docs/uses.txt"); got != want {
			t.Errorf("full: %v: the index is not the one before with the evidence of the documents marked:\n%s\n-- want --\n%s", full, got, want)
		}
		same(t, "kept", report.Documents.Kept, 2)
		// The place is counted once; what is kept of it is not counted as listed.
		same(t, "skipped", report.Sources[0].Skipped.Of(core.ReasonPermissionDenied), 1)
		same(t, "listed", []int{report.Documents.Listed, report.Sources[0].Discovered}, []int{2, 2})
		for _, path := range source.read() {
			if strings.HasPrefix(path, "docs/") {
				t.Errorf("%s was asked for", path)
			}
		}

		// Listed again, a document that is no longer there is gone, as any is.
		w.memory, w.index = memory, index
		delete(w.files, "docs/uses.txt")
		after, report, failure, _ := w.again(w.source(), "2026-07-02T00:00:00Z", false)
		if failure != nil || report.Documents.Kept != 0 {
			t.Fatal(failure, report.Documents.Kept)
		}
		same(t, "entities", idsOf(after).entities, []string{"component:a", "component:b", "component:c"})
		same(t, "edges", idsOf(after).relationships, []string{"rel:11/component:a/depends_on/component:b"})
	}
}

// What is not kept: a document that is gone, and one that is what it is.
func TestOnlyADocumentThatCouldNotBeReadIsKept(t *testing.T) {
	for name, failure := range map[string]any{
		"it is not there any more": core.SourceFetchResult{Reason: core.ReasonNotFound},
	} {
		w := newWorld(t, unreadFiles...)
		w.run("2026-06-01T00:00:00Z")
		w.files["docs/c.notes"] += "\nentity component:new New"
		source := w.source()
		source.failures = map[string]any{"docs/c.notes": failure}
		index, report, failed, _ := w.again(source, "2026-07-01T00:00:00Z", false)
		if failed != nil || report.Documents.Kept != 0 {
			t.Fatalf("%s: %v, kept %d", name, failed, report.Documents.Kept)
		}
		same(t, name+": entities", idsOf(index).entities, []string{"component:a", "component:b"})
	}
}

// Without anything remembered of a document that cannot be read, a run cannot keep what the
// index holds of it. It does not give an index that lost it: it ends, and names the document.
func TestADocumentThatCanBeNeitherReadNorKeptEndsTheRun(t *testing.T) {
	denied := core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	for name, check := range map[string]struct {
		fail func(source *memory)
		lost []LostDocument
	}{
		"a document an extractor reads": {func(source *memory) { source.failures = map[string]any{"docs/c.notes": denied} },
			[]LostDocument{{"docs/c.notes", core.ReasonPermissionDenied}}},
		"a document only a linker reads": {func(source *memory) { source.failures = map[string]any{"docs/uses.txt": denied} },
			[]LostDocument{{"docs/uses.txt", core.ReasonPermissionDenied}}},
		"a place that could not be listed": {func(source *memory) { source.unlisted = map[string]string{"docs": core.ReasonTimeout} },
			[]LostDocument{{"docs/c.notes", core.ReasonTimeout}, {"docs/uses.txt", core.ReasonTimeout}}},
	} {
		w := newWorld(t, unreadFiles...)
		w.run("2026-06-01T00:00:00Z")
		before := w.memory.Serialize()

		// Nothing was remembered, or it was remembered under another configuration.
		for _, lastKnown := range []*Memory{nil, NewMemory()} {
			source := w.source()
			check.fail(source)
			input := w.input(source, "2026-07-01T00:00:00Z")
			input.Memory, input.LastKnown = NewMemory(), lastKnown
			index, report, failure, err := Run(input)
			if err != nil || failure == nil || failure.Code != FailureSourceUnavailable || index != nil {
				t.Fatalf("%s: %v %v, an index: %v", name, failure, err, index != nil)
			}
			same(t, name+": lost", report.Sources[0].Lost, check.lost)
			if input.Memory.Documents() != 0 || w.memory.Serialize() != before {
				t.Errorf("%s: what was remembered changed", name)
			}
		}

		// The index holds nothing of a document that was never read: that one is a gap, as it
		// always was, and no reason to end.
		w.files["docs/d.notes"] = "entity component:d Delta"
		source := w.source()
		source.failures = map[string]any{"docs/d.notes": denied}
		input := w.input(source, "2026-07-01T00:00:00Z")
		input.Memory = NewMemory()
		ran := run(t, input)
		same(t, name+": a document the index holds nothing of", []int{ran.report.Sources[0].Skipped.Of(core.ReasonPermissionDenied), ran.report.Documents.Kept}, []int{1, 0})
		same(t, name+": entities", idsOf(ran.index).entities, []string{"component:a", "component:b", "component:c"})
	}
}

// What an adapter gives as the reason a place could not be listed is repeated only when it
// looks like a reason code.
func TestAReasonThatIsNoReasonCodeIsNotRepeated(t *testing.T) {
	source := memorySource("a.notes", "entity component:a Alpha")
	source.unlisted = map[string]string{"docs": "/secret/path could not be opened"}
	ran := run(t, Input{Sources: sources(source)})
	same(t, "skipped", counted(&ran.report.Sources[0].Skipped), []string{"adapter_error 1"})
}

// A place may be one document: one the source knew and lists no more, which it cannot tell
// from one it may not see (ADR 0078). What the last run made of it is kept, inaccessible.
func TestADocumentThatIsAPlaceThatCouldNotBeListedIsKept(t *testing.T) {
	w := newWorld(t, unreadFiles...)
	w.run("2026-06-01T00:00:00Z")
	first := w.index

	source := w.source()
	source.unlisted = map[string]string{"docs/uses.txt": core.ReasonNotFound}
	index, report, failure, _ := w.again(source, "2026-07-01T00:00:00Z", false)
	if failure != nil {
		t.Fatal(failure)
	}
	if got, want := serialized(t, index), withInaccessible(t, first, "docs/uses.txt"); got != want {
		t.Errorf("the index is not the one before with the evidence of the document marked:\n%s\n-- want --\n%s", got, want)
	}
	same(t, "kept", report.Documents.Kept, 1)
}
