package query

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a page says of how fresh it is (ADR 0073): per source, the revision most of its evidence
// was read at (for a source whose revisions are versions), whether a file differed from it, and
// when it was read last.
func TestFreshnessSaysWhatEachSourceWasReadAt(t *testing.T) {
	read := func(id, source, revision, at string) core.Evidence {
		return core.Evidence{ID: id, Locator: core.Locator{SourceID: source, Path: id}, Revision: revision, CapturedAt: at, Availability: "available"}
	}
	index := &core.Index{
		Sources: []core.Source{{ID: "src:repo", Adapter: "git"}, {ID: "src:docs", Adapter: "filesystem"}, {ID: "src:tickets", Adapter: "jira"}},
		Evidence: []core.Evidence{
			read("ev:a", "src:repo", "abc123", "2026-11-28T10:00:00Z"),
			read("ev:b", "src:repo", "abc123+dirty", "2026-11-29T09:00:00Z"),
			read("ev:c", "src:repo", "abc123", "2026-11-28T10:00:00Z"),
			// A commit that is a document has a revision of its own and is outnumbered.
			read("ev:commit", "src:repo", "fff999", "2026-11-28T10:00:00Z"),
			read("ev:d", "src:docs", "unversioned", "2026-11-29T08:00:00Z"),
			read("ev:t", "src:tickets", "2026-11-20T00:00:00Z", "2026-11-27T12:00:00Z"),
		},
	}
	got := Freshness(index, FreshnessOptions{
		IndexedAt: "2026-11-29T09:00:00Z",
		Remote:    map[string]bool{"src:tickets": true},
		Versioned: map[string]bool{"src:repo": true},
		Changes:   jsonx.Object{{Key: "changed", Value: 2}},
	})
	want := `{"indexedAt":"2026-11-29T09:00:00Z","sources":[` +
		`{"id":"src:docs","remote":false,"capturedAt":"2026-11-29T08:00:00Z"},` +
		`{"id":"src:repo","remote":false,"revision":"abc123","dirty":true,"capturedAt":"2026-11-29T09:00:00Z"},` +
		`{"id":"src:tickets","remote":true,"capturedAt":"2026-11-27T12:00:00Z"}],` +
		`"changes":{"changed":2}}`
	if text := jsonx.Stringify(got, 0); text != want {
		t.Errorf("got  %s\nwant %s", text, want)
	}
}

// A source without evidence, and an index without a time or changes, say only what is known.
func TestFreshnessLeavesOutWhatCannotBeTold(t *testing.T) {
	index := &core.Index{Sources: []core.Source{{ID: "src:empty", Adapter: "filesystem"}}}
	got := jsonx.Stringify(Freshness(index, FreshnessOptions{}), 0)
	if want := `{"sources":[{"id":"src:empty","remote":false}]}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
