package cli

import (
	"testing"
)

// The page says when its index was written and what changed in the sources since (ADR 0073),
// and so does the file of `atlas export`.
func TestTheExplorerSaysHowFreshItsIndexIs(t *testing.T) {
	p := explorable(t, "")
	p.settle()
	p.index()
	if code, _ := p.json("explore"); code != 0 {
		t.Fatalf("explore ended with %d", code)
	}
	_, data := p.embedded(".atlas/explorer.html")
	expect(t, "indexed at", at(data, "freshness.indexedAt"), p.now)
	expect(t, "source", at(data, "freshness.sources.0.id"), "src:repo")
	expect(t, "read at", at(data, "freshness.sources.0.capturedAt"), p.now)
	expect(t, "remote", at(data, "freshness.sources.0.remote"), false)
	expect(t, "changed", at(data, "freshness.changes.changed"), float64(0))

	p.write("a.notes", exploreFiles[1]+"\nnote another line")
	p.settle()
	if code, _ := p.json("export", "--out", "shared.html"); code != 0 {
		t.Fatalf("export ended with %d", code)
	}
	_, data = p.embedded("shared.html")
	expect(t, "changed since", at(data, "freshness.changes.changed"), float64(1))
	expect(t, "indexed at, in the file passed on", at(data, "freshness.indexedAt"), p.now)
}
