package pipeline

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// A source that reaches the network is not asked in a run the caller did not allow the network
// (ADR 0005). That is the caller's word, not a failure: the run goes on and ends without one.
// What the last run made of the documents of that source stays, and its evidence says that it
// was not checked in this run (ADR 0016, section 9).

// withAvailability returns an index as text, with the evidence of some documents marked.
func withAvailability(t *testing.T, index *core.Index, availability string, paths ...string) string {
	t.Helper()
	marked := *index
	marked.Evidence = append([]core.Evidence(nil), index.Evidence...)
	for i := range marked.Evidence {
		for _, path := range paths {
			if marked.Evidence[i].Locator.Path == path {
				marked.Evidence[i].Availability = availability
			}
		}
	}
	return serialized(t, &marked)
}

// remote is the world as a source that reaches the network.
func (w *world) remote() *memory {
	source := w.source()
	source.network = true
	return source
}

// online runs the pipeline over the world with the network allowed, as an update.
func (w *world) online(now string) {
	w.t.Helper()
	input := w.input(w.remote(), now)
	input.Memory, input.AllowNetwork = w.memory, true
	ran := run(w.t, input)
	w.memory, w.index, w.last = input.Memory, ran.index, ran.report
}

func TestASourceThatIsNotAllowedTheNetworkKeepsWhatTheLastRunMadeOfIt(t *testing.T) {
	paths := []string{"a.notes", "docs/c.notes", "docs/uses.txt"}
	for _, full := range []bool{false, true} {
		w := newWorld(t, unreadFiles...)
		w.online("2026-06-01T00:00:00Z")
		first := w.index

		source := w.remote()
		index, report, failure, memory := w.again(source, "2026-07-01T00:00:00Z", full)
		if failure != nil {
			t.Fatalf("full: %v: %v", full, failure)
		}
		if got, want := serialized(t, index), withAvailability(t, first, "stale", paths...); got != want {
			t.Errorf("full: %v: the index is not the one before with the evidence of the source marked stale:\n%s\n-- want --\n%s", full, got, want)
		}
		if len(source.read()) != 0 {
			t.Errorf("full: %v: the source was asked for %v", full, source.read())
		}
		// The source is counted once, as before; what is kept of it is said apart from what
		// could not be read.
		same(t, "skipped", counted(&report.Sources[0].Skipped), []string{"network_not_authorized 1"})
		same(t, "documents", []int{report.Documents.Listed, report.Documents.NotAsked, report.Documents.Kept}, []int{0, 4, 0})
		if report.Sources[0].Failed != "" || len(report.Sources[0].Lost) != 0 || report.Sources[0].Discovered != 0 {
			t.Errorf("full: %v: %+v", full, report.Sources[0])
		}

		// As long as the network is not allowed, nothing changes.
		w.memory, w.index = memory, index
		second, report, failure, memory := w.again(w.remote(), "2026-07-02T00:00:00Z", false)
		if failure != nil || serialized(t, second) != serialized(t, index) || report.Documents.NotAsked != 4 {
			t.Errorf("full: %v: a second run: %v, not asked %d", full, failure, report.Documents.NotAsked)
		}

		// Allowed again, the source is asked, and the index is the one it was, but for when its
		// evidence was captured: checked again now.
		w.memory, w.index = memory, second
		w.online("2026-07-03T00:00:00Z")
		checked := *first
		checked.Evidence = append([]core.Evidence(nil), first.Evidence...)
		for i := range checked.Evidence {
			checked.Evidence[i].CapturedAt = "2026-07-03T00:00:00Z"
		}
		if got, want := serialized(t, w.index), serialized(t, &checked); got != want {
			t.Errorf("full: %v: once the network is allowed again:\n%s\n-- want --\n%s", full, got, want)
		}
		if w.last.Documents.NotAsked != 0 {
			t.Errorf("full: %v: %d not asked", full, w.last.Documents.NotAsked)
		}
	}
}

// What changed in the source while it was not asked is not known: what is kept is what was
// made of it the last time it was asked.
func TestWhatIsKeptOfASourceNotAskedIsWhatItWasWhenItWasLastAsked(t *testing.T) {
	w := newWorld(t, unreadFiles...)
	w.online("2026-06-01T00:00:00Z")
	first := w.index
	w.files["docs/c.notes"] += "\nentity component:new New"
	delete(w.files, "a.notes")
	index, _, failure, _ := w.again(w.remote(), "2026-07-01T00:00:00Z", false)
	if failure != nil {
		t.Fatal(failure)
	}
	same(t, "entities", idsOf(index).entities, idsOf(first).entities)
}

// Without anything remembered of the source, nothing can be kept of it. A run that would lose
// what the index holds of it ends, as for a document that can be neither read nor kept
// (ADR 0016, section 5), and names the source.
func TestASourceNotAskedWhoseRecordsCannotBeKeptEndsTheRun(t *testing.T) {
	w := newWorld(t, unreadFiles...)
	w.online("2026-06-01T00:00:00Z")
	before := w.memory.Serialize()
	for _, lastKnown := range []*Memory{nil, NewMemory()} {
		input := w.input(w.remote(), "2026-07-01T00:00:00Z")
		input.Memory, input.LastKnown = NewMemory(), lastKnown
		index, report, failure, err := Run(input)
		if err != nil || failure == nil || failure.Code != FailureSourceUnavailable || index != nil {
			t.Fatalf("%v %v, an index: %v", failure, err, index != nil)
		}
		same(t, "lost", report.Sources[0].Lost, []LostDocument{
			{"a.notes", core.ReasonNetworkNotAuthorized}, {"docs/c.notes", core.ReasonNetworkNotAuthorized}, {"docs/uses.txt", core.ReasonNetworkNotAuthorized},
		})
		if w.memory.Serialize() != before {
			t.Error("what was remembered changed")
		}
	}

	// A source the index holds nothing of is not asked, and that is no reason to end.
	fresh := newWorld(t, unreadFiles...)
	ran := run(t, fresh.input(fresh.remote(), "2026-07-01T00:00:00Z"))
	same(t, "entities", idsOf(ran.index).entities, []string{})
}
