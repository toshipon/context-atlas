package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// settled counts the calls of settle, so that no two give a file the same time.
var settled int

// settle makes every file of a project that was written just now look as if it was written an
// hour ago, so that the source gives it a tag: a file written just now has none
// (sourcefs.TagOf). A file that was settled before is left alone, as a file nobody touched is.
func (p *testProject) settle() {
	p.t.Helper()
	settled++
	when := time.Now().Add(-time.Hour).Add(time.Duration(settled) * time.Millisecond)
	err := filepath.WalkDir(p.directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.Contains(path, string(filepath.Separator)+".atlas"+string(filepath.Separator)) {
			return err
		}
		if info, err := entry.Info(); err != nil || time.Since(info.ModTime()) > 30*time.Minute {
			return err
		}
		return os.Chtimes(path, when, when)
	})
	if err != nil {
		p.t.Fatal(err)
	}
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

// update is what `atlas index --json` says about how it worked.
type update struct {
	mode, reason                    string
	listed, read, extracted, reused int
}

func (p *testProject) index(argv ...string) update {
	p.t.Helper()
	code, data := p.json(append([]string{"index"}, argv...)...)
	if code != 0 {
		p.t.Fatalf("index: %s", jsonx.Stringify(data, 0))
	}
	found, _ := data.Get("update")
	object, _ := found.(jsonx.Object)
	text := func(key string) string {
		value, _ := object.Get(key)
		out, _ := value.(string)
		return out
	}
	documents, _ := object.Get("documents")
	count := func(key string) int {
		value, _ := documents.(jsonx.Object).Get(key)
		out, _ := value.(float64)
		return int(out)
	}
	return update{text("mode"), text("reason"), count("listed"), count("read"), count("extracted"), count("reused")}
}

// equalsFull checks that the index is, byte for byte, the one a full rebuild writes.
func (p *testProject) equalsFull() {
	p.t.Helper()
	updated := p.read(".atlas/atlas-index.json")
	state := p.read(".atlas/atlas-state.jsonl")
	if got := p.index("--full"); got.mode != "full" || got.reused != 0 {
		p.t.Errorf("a full rebuild: %+v", got)
	}
	if full := p.read(".atlas/atlas-index.json"); full != updated {
		p.t.Errorf("the updated index is not the one a full rebuild writes:\n%s\n-- full --\n%s", updated, full)
	}
	// What a full rebuild remembers is what the update remembered.
	if rebuilt := p.read(".atlas/atlas-state.jsonl"); memoryOf(rebuilt) != memoryOf(state) {
		p.t.Errorf("what was remembered differs from what a full rebuild remembers")
	}
}

func memoryOf(state string) string {
	_, memory, _ := strings.Cut(state, "\n")
	return memory
}

var incrementalFiles = []string{
	"a.notes", "entity component:a Alpha\nentity component:b Beta\nedge component:a component:b",
	"docs/c.notes", "entity component:c Gamma\nclaim component:c Gamma is third.",
	// No domain reads a file of this name; a Markdown file has its sections read (ADR 0095).
	"NOTICE", "Not read by anything",
}

func TestIndexWorksThroughOnlyWhatChanged(t *testing.T) {
	p := newProject(t, defaultConfig, incrementalFiles...)
	p.settle()
	same(t, "the first run", p.index(), update{"full", "nothing was remembered", 3, 2, 2, 0})

	p.now = "2026-07-01T00:00:00Z"
	same(t, "nothing changed", p.index(), update{"incremental", "", 3, 0, 0, 3})
	p.equalsFull()

	// M7, scripted: one change after another, each compared with a full rebuild.
	steps := []struct {
		name   string
		change func()
		want   update
	}{
		{"a document is edited", func() { p.write("a.notes", "entity component:a Alpha Prime\nentity component:b Beta") }, update{"incremental", "", 3, 1, 1, 2}},
		{"a document is added", func() { p.write("d.notes", "entity component:d Delta\nedge component:d component:a") }, update{"incremental", "", 4, 1, 1, 3}},
		{"a document is removed", func() { os.Remove(filepath.Join(p.directory, "docs", "c.notes")) }, update{"incremental", "", 3, 0, 0, 3}},
		// Nothing is made of it, before or now, so there is nothing to use again.
		{"a document nothing reads is edited", func() { p.write("NOTICE", "Still not read") }, update{"incremental", "", 3, 0, 0, 2}},
		{"a document is renamed", func() {
			os.Rename(filepath.Join(p.directory, "d.notes"), filepath.Join(p.directory, "e.notes"))
		}, update{"incremental", "", 3, 1, 1, 2}},
		{"a document is emptied", func() { p.write("a.notes", "") }, update{"incremental", "", 3, 1, 1, 2}},
		{"a document comes back", func() { p.write("docs/c.notes", incrementalFiles[3]) }, update{"incremental", "", 4, 1, 1, 3}},
		{"two documents change at once", func() {
			p.write("a.notes", "entity component:a Alpha\nedge component:a component:c")
			p.write("e.notes", "entity component:d Delta\nclaim component:d Delta is fourth.")
		}, update{"incremental", "", 4, 2, 2, 2}},
		{"a document that breaks a reference", func() { p.write("docs/c.notes", "claim component:nobody Nobody is here.") }, update{"incremental", "", 4, 1, 1, 3}},
		{"a directory is added", func() { p.write("more/deep/f.notes", "entity component:f Phi") }, update{"incremental", "", 5, 1, 1, 4}},
		{"a directory goes", func() { os.RemoveAll(filepath.Join(p.directory, "more")) }, update{"incremental", "", 4, 0, 0, 4}},
		{"nothing changes", func() {}, update{"incremental", "", 4, 0, 0, 4}},
	}
	for position, step := range steps {
		step.change()
		p.settle()
		p.now = "2026-08-" + number(position+10) + "T00:00:00Z"
		same(t, step.name, p.index(), step.want)
		p.equalsFull()
		// The full rebuild left its own state behind. The next step starts from it.
	}
}

func TestADocumentWrittenJustNowIsReadAgain(t *testing.T) {
	// Without a tag a document is read, and what was made of it is used again when its text
	// is the same. The index is right either way; only the reading is not saved.
	p := newProject(t, defaultConfig, incrementalFiles...)
	p.index()
	same(t, "the second run", p.index(), update{"incremental", "", 3, 2, 0, 2})
	p.equalsFull()
}

func TestWhatWasRememberedIsUsedOnlyWhenItBelongs(t *testing.T) {
	fresh := func() *testProject {
		p := newProject(t, defaultConfig, incrementalFiles...)
		p.settle()
		p.index()
		return p
	}
	for name, check := range map[string]struct {
		change func(p *testProject)
		reason string
	}{
		"a full rebuild is asked for": {func(p *testProject) {}, "a full rebuild was asked for"},
		"the index was replaced": {func(p *testProject) {
			p.write(".atlas/atlas-index.json", strings.Replace(p.read(".atlas/atlas-index.json"), "Alpha", "Aleph", 1))
		}, "the index is not the one that was remembered"},
		"the index is gone":           {func(p *testProject) { os.Remove(filepath.Join(p.directory, ".atlas", "atlas-index.json")) }, "the index is not the one that was remembered"},
		"the state is gone":           {func(p *testProject) { os.Remove(filepath.Join(p.directory, ".atlas", "atlas-state.jsonl")) }, "nothing was remembered"},
		"the state is cut short":      {func(p *testProject) { p.write(".atlas/atlas-state.jsonl", p.read(".atlas/atlas-state.jsonl")[:200]) }, "what was remembered cannot be read"},
		"the state is something else": {func(p *testProject) { p.write(".atlas/atlas-state.jsonl", "[]\n[]\n") }, "what was remembered cannot be read"},
		"another build of the tool":   {func(p *testProject) { p.build = "another-build" }, "it was remembered by another build of atlas"},
		"a build that cannot be told": {func(p *testProject) { p.build = "" }, "this build of atlas cannot be told from another"},
		"another set of domains": {func(p *testProject) {
			p.catalog = append(Catalog{}, notesCatalog[0], CatalogEntry{ID: "more", New: func() DomainUnit {
				return DomainUnit{Domain: core.DomainAdapter{Definition: &core.DomainDefinition{ID: "more", Version: "1", Description: "Another toy domain"}}}
			}})
		}, "the configuration changed"},
	} {
		t.Run(name, func(t *testing.T) {
			p := fresh()
			before := p.read(".atlas/atlas-index.json")
			check.change(p)
			var got update
			if name == "a full rebuild is asked for" {
				got = p.index("--full")
			} else {
				got = p.index()
			}
			if got.mode != "full" || got.reason != check.reason || got.reused != 0 || got.read != 2 {
				t.Errorf("%+v", got)
			}
			if name != "another set of domains" && p.read(".atlas/atlas-index.json") != before {
				t.Error("the index is not the one of the first run")
			}
			// And the run after it is an update again, unless the build still cannot be told.
			if got := p.index(); (got.mode != "incremental" || got.read != 0) && p.build != "" {
				t.Errorf("the next run: %+v", got)
			}
		})
	}
}

func TestTheStateIsPrivateAndHoldsNoDocument(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	p := newProject(t, defaultConfig,
		"a.notes", "entity component:a Alpha\nclaim component:a A long sentence that no record but this claim holds.",
		"s.notes", "entity component:s token "+secret,
		"NOTICE", "Words that nothing reads and nothing keeps",
	)
	p.settle()
	p.index()
	state := p.read(".atlas/atlas-state.jsonl")
	info, err := os.Lstat(filepath.Join(p.directory, ".atlas", "atlas-state.jsonl"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the state is readable by others: %v", info.Mode())
	}
	for _, banned := range []string{secret, secret[:12], "Words that nothing reads", p.directory} {
		if strings.Contains(state, banned) {
			t.Errorf("the state holds %q", banned)
		}
	}
	if strings.Contains(p.read(".atlas/atlas-index.json"), secret) {
		t.Error("the index holds the secret")
	}
	// The document with the secret is worked through in every run; the index stays right.
	same(t, "the second run", p.index(), update{"incremental", "", 3, 1, 1, 2})
	p.equalsFull()
}

func TestWhatATagCannotTell(t *testing.T) {
	// A file written again to the same size and given its old time keeps its tag, as it would
	// for `make` or for Git. An update does not see it; checking the evidence does, and a full
	// rebuild puts it right.
	p := newProject(t, defaultConfig, incrementalFiles...)
	p.settle()
	p.index()
	file := filepath.Join(p.directory, "a.notes")
	info, _ := os.Stat(file)
	p.write("a.notes", strings.Replace(incrementalFiles[1], "Alpha", "Aleph", 1))
	os.Chtimes(file, info.ModTime(), info.ModTime())

	same(t, "the update", p.index(), update{"incremental", "", 3, 0, 0, 3})
	if !strings.Contains(p.read(".atlas/atlas-index.json"), "Alpha") {
		t.Fatal("the update saw the change after all; this test no longer shows what it was written for")
	}
	_, data := p.json("status", "--verify")
	verification, _ := data.Get("verification")
	if text := jsonx.Stringify(verification, 0); !strings.Contains(text, `"stale":1`) {
		t.Errorf("verify: %s", text)
	}
	p.index("--full")
	if !strings.Contains(p.read(".atlas/atlas-index.json"), "Aleph") {
		t.Error("a full rebuild did not put it right")
	}
}

// peeking is a linker that reads every document, as one that keeps nothing does.
type peeking struct{}

func (peeking) LinkerID() string { return "peeking" }
func (peeking) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	for _, item := range input.Items {
		input.Read(item.Locator)
	}
	return core.ExtractionResult{}, nil
}

func TestAnUpdateThatFindsATagWrongIsMadeAgainInFull(t *testing.T) {
	p := newProject(t, defaultConfig, incrementalFiles...)
	unit := notesCatalog[0].New()
	unit.Linkers = []pipeline.Linker{peeking{}}
	p.catalog = Catalog{{ID: "notes", New: func() DomainUnit { return unit }}}
	p.settle()
	p.index()
	file := filepath.Join(p.directory, "a.notes")
	info, _ := os.Stat(file)
	p.write("a.notes", strings.Replace(incrementalFiles[1], "Alpha", "Aleph", 1))
	os.Chtimes(file, info.ModTime(), info.ModTime())

	got := p.index()
	if got.mode != "full" || got.reason != "a document changed without its source saying so" {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(p.read(".atlas/atlas-index.json"), "Aleph") {
		t.Error("the index holds what the document held before")
	}
}

func TestASourceThatIsNoLongerConfiguredIsPurged(t *testing.T) {
	two := `{"version":1,"sources":[
	  {"id":"src:one","adapter":"filesystem","root":"one","description":"One"},
	  {"id":"src:two","adapter":"filesystem","root":"two","description":"Two"}
	]}`
	p := newProject(t, two, "one/a.notes", "entity component:a Alpha", "two/b.notes", "entity component:b Beta\nclaim component:b Beta is private.")
	p.settle()
	p.index()
	if !strings.Contains(p.read(".atlas/atlas-index.json"), "component:b") || !strings.Contains(p.read(".atlas/atlas-state.jsonl"), "src:two") {
		t.Fatal("the second source was not indexed")
	}
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:one","adapter":"filesystem","root":"one","description":"One"}]}`)
	same(t, "the run after", p.index(), update{"incremental", "", 1, 0, 0, 1})
	for _, file := range []string{".atlas/atlas-index.json", ".atlas/atlas-state.jsonl"} {
		for _, gone := range []string{"src:two", "component:b", "Beta", "b.notes"} {
			if strings.Contains(p.read(file), gone) {
				t.Errorf("%s still holds %q", file, gone)
			}
		}
	}
	p.equalsFull()
}

func TestStatusSaysHowTheIndexWasBuiltAndWhatChangedSince(t *testing.T) {
	p := newProject(t, defaultConfig, incrementalFiles...)
	p.settle()
	_, data := p.json("status")
	if _, present := data.Get("indexing"); present {
		// No index yet is a failure of status; nothing to say.
		t.Errorf("status before an index: %s", jsonx.Stringify(data, 0))
	}
	p.index()
	p.now = "2026-07-01T00:00:00Z"
	p.index()

	code, data := p.json("status")
	indexing, _ := data.Get("indexing")
	same(t, "indexing", jsonx.Stringify(indexing, 0),
		`{"indexedAt":"2026-07-01T00:00:00Z","mode":"incremental","documents":{"listed":3,"read":0,"extracted":0,"reused":3},"remembered":3,"usable":true}`)
	_, text, _ := p.atlas("status")
	if code != 0 || !strings.Contains(text, "Indexed at 2026-07-01T00:00:00Z: 3 documents listed, 0 read, 3 as they were before (incremental)") {
		t.Errorf("status: %s", text)
	}

	// Nothing changed.
	_, data = p.json("status", "--changes")
	changes, _ := data.Get("changes")
	same(t, "no changes", jsonx.Stringify(changes, 0),
		`{"documents":{"listed":3,"unchanged":3,"changed":0,"added":0,"removed":0,"notAsked":0},"changed":[],"added":[],"removed":[],"evidence":{"inChangedDocuments":0,"stale":0,"gone":0},"records":{"onStaleEvidence":0,"ids":[]},"upToDate":true}`)

	p.write("a.notes", "entity component:a Alpha Prime\nentity component:b Beta\nedge component:a component:b")
	p.write("new.notes", "entity component:n New")
	os.Remove(filepath.Join(p.directory, "docs", "c.notes"))
	p.settle()
	code, data = p.json("status", "--changes")
	changes, _ = data.Get("changes")
	same(t, "changes", jsonx.Stringify(changes, 0),
		`{"documents":{"listed":3,"unchanged":1,"changed":1,"added":1,"removed":1,"notAsked":0},`+
			// Each document says how much evidence points into it, and how much of it is stale (Y4).
			`"changed":[{"sourceId":"src:repo","path":"a.notes","evidence":3,"stale":1}],"added":[{"sourceId":"src:repo","path":"new.notes"}],"removed":[{"sourceId":"src:repo","path":"docs/c.notes","evidence":2,"stale":2}],`+
			// Of the three lines of a.notes that are cited, one reads otherwise now. Both lines of
			// the document that is gone are gone.
			`"evidence":{"inChangedDocuments":5,"stale":1,"gone":2},`+
			`"records":{"onStaleEvidence":3,"ids":["component:a","component:c","claim:component:c/2"]},"upToDate":false}`)
	_, text, _ = p.atlas("status", "--changes")
	for _, expected := range []string{
		"Since the index was built: 1 document changed, 1 added, 1 removed",
		"  changed  src:repo a.notes  (evidence: 1 of 3 stale)",
		"  added    src:repo new.notes",
		"  removed  src:repo docs/c.notes  (evidence: 2 gone)",
		"Evidence, by the documents above: 1 stale, 2 gone. 3 records rest on it",
		`Run "atlas index" to bring the index up to date.`,
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("status --changes lacks %q:\n%s", expected, text)
		}
	}
	_, text, _ = p.atlas("status", "--changes", "--lang", "ja")
	for _, expected := range []string{
		"  変更     src:repo a.notes（根拠 3 件のうち 1 件が変わった）",
		"  削除     src:repo docs/c.notes（根拠 2 件が消えた）",
		"根拠（上の文書ごとの合計）：変更あり 1 件、消えたもの 2 件。これに拠るレコードが 3 件あります",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("status --changes in Japanese lacks %q:\n%s", expected, text)
		}
	}
	if code != 0 {
		t.Errorf("exit code %d", code)
	}
	// It read, and wrote nothing.
	if !strings.Contains(p.read(".atlas/atlas-index.json"), `"name":"Alpha"`) {
		t.Error("status changed the index")
	}
}
