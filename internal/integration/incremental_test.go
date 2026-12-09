package integration

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/paritytest"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// M7, as a property: whatever is done to a project between two runs, the index an update
// writes is the index a full rebuild writes, to the byte, and so is the report.
//
// A project here is a set of documents in memory: files (Markdown, Terraform, manifests, code,
// with lines in the wrong places, from the fragments the reference vectors are built of) and
// the items of a tracker with their comments and commits. A sequence starts from one project
// and changes it step by step. At every step the project is indexed twice with every domain:
// once from nothing, once with what the run before remembered. The source says of some
// documents that they did not change and of others nothing, anew at every step.

type evolving struct {
	random *rand.Rand
	corpus []map[string]string
	files  map[string]string
	media  map[string]string
	// Counts items of the tracker, so that every new one has its own number.
	items int
}

var trackerStates = []string{"Open", "Done", "In Review", "Rejected", "merged"}

func (e *evolving) pick(from map[string]string) string {
	paths := make([]string, 0, len(from))
	for path := range from {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return ""
	}
	return paths[e.random.Intn(len(paths))]
}

// mention is something a document may name: an identifier of the kind the fragments hold, or
// an item of the tracker.
func (e *evolving) mention() string {
	names := []string{"aws_db_instance.orders", "REQ-001", "ADR 2", "ADR-0001", "infra/main.tf", "docs/requirements.md", "@inventory/shared", "var.days"}
	for n := 1; n <= e.items; n++ {
		names = append(names, fmt.Sprintf("ORD-%d", n), fmt.Sprintf("#%d", n))
	}
	return names[e.random.Intn(len(names))]
}

func (e *evolving) itemPath(number int) string { return fmt.Sprintf("issues/ORD-%d.txt", number) }

func (e *evolving) addItem() {
	e.items++
	number := e.items
	document := workitem.Document{
		Kind: workitem.KindIssue, Key: fmt.Sprintf("ORD-%d", number), Title: "Item " + e.mention(),
		State: trackerStates[e.random.Intn(len(trackerStates))], Body: "About " + e.mention() + ".\nSee " + e.mention() + ".\n",
	}
	if e.random.Intn(2) == 0 {
		document.Links = []workitem.Link{{Relation: "blocks", Key: fmt.Sprintf("ORD-%d", 1+e.random.Intn(e.items+2))}}
	}
	path := e.itemPath(number)
	if e.random.Intn(3) == 0 {
		// An item of the other kind of tracker, named by a number beside its siblings.
		document.Kind, document.Key = workitem.KindChange, fmt.Sprintf("acme/orders#%d", number)
		path = fmt.Sprintf("pulls/%d.md", number)
	}
	e.files[path], e.media[path] = workitem.Render(document), workitem.ItemMediaType
}

func (e *evolving) itemPaths() []string {
	var out []string
	for path, media := range e.media {
		if media == workitem.ItemMediaType {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// change does one thing to the project.
func (e *evolving) change() string {
	plain := map[string]string{}
	for path, text := range e.files {
		if e.media[path] == "" {
			plain[path] = text
		}
	}
	other := e.corpus[e.random.Intn(len(e.corpus))]
	switch choice := e.random.Intn(20); choice {
	case 0:
		return "nothing"
	case 1, 2:
		if path := e.pick(other); path != "" {
			e.files[path] = other[path]
			delete(e.media, path)
			return "a file as another project has it"
		}
	case 3:
		if path := e.pick(plain); path != "" {
			delete(e.files, path)
			return "a file removed"
		}
	case 4, 5:
		if path := e.pick(plain); path != "" {
			lines := strings.Split(e.files[path], "\n")
			at := e.random.Intn(len(lines) + 1)
			added := "See " + e.mention() + " and " + e.mention() + "."
			e.files[path] = strings.Join(append(append(append([]string{}, lines[:at]...), added), lines[at:]...), "\n")
			return "a line that names something added to a file"
		}
	case 6:
		if path := e.pick(plain); path != "" {
			lines := strings.Split(e.files[path], "\n")
			at := e.random.Intn(len(lines))
			e.files[path] = strings.Join(append(append([]string{}, lines[:at]...), lines[at+1:]...), "\n")
			return "a line removed from a file"
		}
	case 7:
		if from := e.pick(plain); from != "" {
			to := "moved/" + from
			if strings.HasPrefix(from, "moved/") {
				to = strings.TrimPrefix(from, "moved/")
			}
			e.files[to] = e.files[from]
			delete(e.files, from)
			return "a file moved"
		}
	case 8:
		if a, b := e.pick(plain), e.pick(plain); a != "" && a != b {
			e.files[a], e.files[b] = e.files[b], e.files[a]
			return "two files swapped"
		}
	case 9, 10:
		e.addItem()
		return "an item added to the tracker"
	case 11:
		if paths := e.itemPaths(); len(paths) > 0 {
			path := paths[e.random.Intn(len(paths))]
			if parsed, ok := workitem.Parse(e.files[path]); ok {
				document := parsed.Document
				document.State = trackerStates[e.random.Intn(len(trackerStates))]
				document.Body += "Now about " + e.mention() + ".\n"
				e.files[path] = workitem.Render(document)
				return "an item of the tracker edited"
			}
		}
	case 12, 13:
		if paths := e.itemPaths(); len(paths) > 0 {
			parent := strings.TrimSuffix(strings.TrimSuffix(paths[e.random.Intn(len(paths))], ".txt"), ".md")
			extension := ".txt"
			if strings.HasPrefix(parent, "pulls/") {
				extension = ".md"
			}
			path := fmt.Sprintf("%s/comments/%d%s", parent, 1000+e.random.Intn(5), extension)
			media := workitem.CommentMediaType
			if e.random.Intn(4) == 0 && strings.HasPrefix(parent, "pulls/") {
				path = fmt.Sprintf("%s/commits/%040x%s", parent, e.random.Int63(), extension)
				media = workitem.CommitMediaType
			}
			e.files[path], e.media[path] = "Agreed about "+e.mention()+".\nAnd "+e.mention()+".\n", media
			return "a comment or a commit added"
		}
	case 14:
		var below []string
		for path, media := range e.media {
			if media != workitem.ItemMediaType {
				below = append(below, path)
			}
		}
		sort.Strings(below)
		if len(below) > 0 {
			path := below[e.random.Intn(len(below))]
			delete(e.files, path)
			delete(e.media, path)
			return "a comment, a commit or a gap removed"
		}
	case 16, 17, 18:
		// The change a size does not show: one letter becomes another. Only the text, or a tag
		// that follows the text, can tell.
		if path := e.pick(e.files); path != "" {
			text := []byte(e.files[path])
			var letters []int
			for position, c := range text {
				if c >= 'a' && c <= 'y' {
					letters = append(letters, position)
				}
			}
			if len(letters) > 0 {
				text[letters[e.random.Intn(len(letters))]]++
				e.files[path] = string(text)
				return "a letter changed, the size the same"
			}
		}
	case 19:
		// A decision record whose front matter names others, some of them not there (ADR 0186).
		number := 1 + e.random.Intn(4)
		names := func() string {
			var out []string
			for n := e.random.Intn(3); n > 0; n-- {
				out = append(out, fmt.Sprintf("adr-%04d", 1+e.random.Intn(6)))
			}
			return "[" + strings.Join(out, ", ") + "]"
		}
		path := fmt.Sprintf("docs/adr/%04d-front.md", number)
		e.files[path] = fmt.Sprintf("---\nstatus: %s\ndate: 2026-0%d-01\ntags: [t%d]\nsupersedes: %s\nsuperseded_by: %s\nrelates: %s\n---\n\n# Record %d\n\nAbout %s.\n",
			[]string{"accepted", "proposed", "superseded"}[e.random.Intn(3)], 1+e.random.Intn(9), e.random.Intn(3), names(), names(), names(), number, e.mention())
		delete(e.media, path)
		return "a decision record with front matter written"
	case 15:
		if paths := e.itemPaths(); len(paths) > 0 {
			path := paths[e.random.Intn(len(paths))]
			if e.random.Intn(2) == 0 {
				if parsed, ok := workitem.Parse(e.files[path]); ok {
					gap := strings.TrimSuffix(strings.TrimSuffix(path, ".txt"), ".md") + "/unread-comments.txt"
					e.files[gap] = workitem.Render(workitem.Document{Kind: workitem.KindGap, Key: parsed.Key + "/unread/comments", On: parsed.Key, Part: "comments", Reason: core.ReasonRateLimited})
					e.media[gap] = workitem.GapMediaType
					return "a part of an item that could not be read"
				}
			}
			delete(e.files, path)
			delete(e.media, path)
			return "an item removed from the tracker"
		}
	}
	return "nothing"
}

// withoutHashesOnlyOneKnows returns what an update remembers without the one thing it may know
// more of than a full rebuild: the hash of a document that was read in an earlier run and that
// nothing needed to read in this one.
func withoutHashesOnlyOneKnows(t *testing.T, updated, full string) string {
	t.Helper()
	parse := func(text string) (jsonx.Object, []any) {
		value, err := jsonx.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		items, _ := value.(jsonx.Object).Get("items")
		return value.(jsonx.Object), items.([]any)
	}
	_, fullItems := parse(full)
	unread := map[string]bool{}
	for _, entry := range fullItems {
		item := entry.(jsonx.Object)
		path, _ := item.Get("path")
		hash, _ := item.Get("hash")
		unread[path.(string)] = hash == ""
	}
	whole, items := parse(updated)
	for _, entry := range items {
		item := entry.(jsonx.Object)
		path, _ := item.Get("path")
		for i := range item {
			if item[i].Key == "hash" && unread[path.(string)] {
				item[i].Value = ""
			}
		}
	}
	return jsonx.Stringify(whole, 0) + "\n"
}

func TestAnUpdateEqualsAFullRebuildWhateverChanged(t *testing.T) {
	const sequences, steps = 60, 14
	var corpus []map[string]string
	for _, input := range paritytest.Load(t, "domains.json", "projects").Inputs() {
		corpus = append(corpus, projectOf(input))
	}
	domains, linkers := withTracker()
	run := func(adapter *memsource.Adapter, now string, previous *core.Index, memory *pipeline.Memory) (string, string, *core.Index, *pipeline.Report) {
		index, report, failure, err := pipeline.Run(pipeline.Input{
			Sources: []pipeline.IndexSource{{Record: adapter.Record(), Adapter: adapter}},
			Domains: domains, Linkers: linkers, Now: now, Previous: previous, Memory: memory,
		})
		if err != nil || failure != nil {
			t.Fatal(err, failure)
		}
		return serializedIndex(t, index), jsonx.Stringify(report, 0), index, report
	}

	compared, different := 0, 0
	// What the runs did, over all sequences: an update must read and work through less.
	var fullRead, fullExtracted, updateRead, updateExtracted, reused, records int
	done := map[string]int{}
	for sequence := 0; sequence < sequences; sequence++ {
		random := rand.New(rand.NewSource(int64(sequence) + 1))
		project := &evolving{random: random, corpus: corpus, files: map[string]string{}, media: map[string]string{}}
		for path, text := range corpus[random.Intn(len(corpus))] {
			project.files[path] = text
		}
		project.addItem()
		memory := pipeline.NewMemory()
		var previous *core.Index
		for step := 0; step < steps; step++ {
			what := "the first index"
			if step > 0 {
				what = project.change()
			}
			done[what]++
			// The source vouches for some documents and says nothing of the others.
			tags := map[string]string{}
			vouching := random.Intn(4)
			// In the order of the paths, so that a sequence is the same every time it is run.
			paths := make([]string, 0, len(project.files))
			for path := range project.files {
				paths = append(paths, path)
			}
			sort.Strings(paths)
			for _, path := range paths {
				if vouching == 3 || (vouching > 0 && random.Intn(vouching+1) > 0) {
					tags[path] = core.ContentHashOf(project.files[path])
				}
			}
			source := func() *memsource.Adapter {
				files := map[string]string{}
				for path, text := range project.files {
					files[path] = text
				}
				return &memsource.Adapter{SourceID: "src:project", Files: files, MediaTypes: project.media, Tags: tags, Reads: map[string]int{}}
			}
			now := fmt.Sprintf("2026-06-%02dT%02d:00:00Z", 1+sequence%28, step)

			fullIndex, fullReport, _, fullCounts := run(source(), now, previous, nil)
			fromNothing := pipeline.NewMemory()
			run(source(), now, previous, fromNothing)
			updatedIndex, updatedReport, index, counts := run(source(), now, previous, memory)

			compared++
			if updatedIndex != fullIndex || updatedReport != fullReport {
				different++
				if different <= 3 {
					t.Errorf("sequence %d, step %d (%s): the update is not the full rebuild", sequence, step, what)
				}
			}
			// What an update remembers is what a full rebuild remembers: nothing older is kept.
			if withoutHashesOnlyOneKnows(t, memory.Serialize(), fromNothing.Serialize()) != fromNothing.Serialize() {
				different++
				if different <= 3 {
					t.Errorf("sequence %d, step %d (%s): the update remembers something else than a full rebuild", sequence, step, what)
				}
			}
			fullRead, fullExtracted = fullRead+fullCounts.Documents.Read, fullExtracted+fullCounts.Documents.Extracted
			updateRead, updateExtracted, reused = updateRead+counts.Documents.Read, updateExtracted+counts.Documents.Extracted, reused+counts.Documents.Reused
			records += len(index.Entities) + len(index.Relationships) + len(index.Claims)

			// What is remembered goes through a file between two runs.
			restored, ok := pipeline.ParseMemory(memory.Serialize())
			if !ok {
				t.Fatalf("sequence %d, step %d: what was remembered cannot be read back", sequence, step)
			}
			memory, previous = restored, index
		}
	}
	if different > 0 {
		t.Errorf("M7: %d of %d comparisons differ", different, compared)
	}
	// The property says nothing if the sequences change nothing, or if nothing is ever reused.
	if compared != sequences*steps || len(done) < 13 || done["a letter changed, the size the same"] < 50 || records < 20*compared {
		t.Errorf("%d comparisons over %d kinds of change and %d records", compared, len(done), records)
	}
	if reused == 0 || updateExtracted*2 > fullExtracted || updateRead >= fullRead {
		t.Errorf("updates read %d documents and worked %d through; full rebuilds read %d and worked %d through; %d were used again",
			updateRead, updateExtracted, fullRead, fullExtracted, reused)
	}
	t.Logf("M7: %d of %d updates equal a full rebuild (%d sequences of %d steps, %d kinds of change). Full rebuilds read %d documents and worked %d through; updates read %d and worked %d through.",
		compared-different, compared, sequences, steps, len(done), fullRead, fullExtracted, updateRead, updateExtracted)
}
