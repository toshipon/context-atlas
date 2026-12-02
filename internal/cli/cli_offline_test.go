package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The owner's decision (ADR 0016, section 9): `atlas index` without `--allow-network` does not
// ask a source that reaches the network (GitHub, Jira, Confluence, Google Drive), and that is the caller's word, so it ends with 0. What
// was indexed from such a source before stays, and its evidence says that it was not checked in
// this run; the report and the status say so.

// networked is a project with sources that reach the network, and a way to tell whether a run
// asked anything of them: a request, a variable of the environment, a program.
type networked struct {
	*testProject
	atlas func(argv ...string) (int, string, string)
	json  func(argv ...string) (int, jsonx.Object)
	// The sources that reach the network, in the order of the configuration.
	remote []string
	// forget starts counting what is asked anew; asked says what was asked since.
	forget func()
	asked  func() string
}

// The two kinds of project whose sources reach the network: trackers (GitHub, Jira) and
// libraries (Confluence, Google Drive).
var networkedProjects = map[string]func(t *testing.T) *networked{
	"trackers": func(t *testing.T) *networked {
		p := newRemoteProject(t)
		requests := 0
		return &networked{
			testProject: p.testProject, atlas: p.atlas, json: p.json, remote: []string{"src:github", "src:jira"},
			forget: func() { requests, p.read, p.ghCalls = p.requests(), map[string]int{}, nil },
			asked: func() string {
				if p.requests() == requests && len(p.read) == 0 && len(p.ghCalls) == 0 {
					return ""
				}
				return fmt.Sprintf("%d requests, read %v, ran %v", p.requests()-requests, p.read, p.ghCalls)
			},
		}
	},
	"libraries": func(t *testing.T) *networked {
		p := newLibraryProject(t)
		requests := 0
		return &networked{
			testProject: p.testProject, atlas: p.atlas, json: p.json, remote: []string{"src:wiki", "src:drive"},
			forget: func() { requests, p.asked, p.ran = p.requests(), map[string]int{}, nil },
			asked: func() string {
				if p.requests() == requests && len(p.asked) == 0 && len(p.ran) == 0 {
					return ""
				}
				return fmt.Sprintf("%d requests, read %v, ran %v", p.requests()-requests, p.asked, p.ran)
			},
		}
	},
}

func (p *networked) isRemote(sourceID string) bool {
	for _, id := range p.remote {
		if id == sourceID {
			return true
		}
	}
	return false
}

func (p *networked) index() *core.Index {
	p.t.Helper()
	index, failure, err := storage.LoadIndex(filepath.Join(p.directory, ".atlas"))
	if err != nil || failure != nil || index == nil {
		p.t.Fatal(err, failure)
	}
	return index
}

// asIfAvailable returns an index as text with every evidence record available.
func asIfAvailable(t *testing.T, index *core.Index) string {
	t.Helper()
	marked := *index
	marked.Evidence = append([]core.Evidence(nil), index.Evidence...)
	for i := range marked.Evidence {
		marked.Evidence[i].Availability = "available"
	}
	text, err := core.SerializeIndex(&marked)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAnIndexWithoutTheNetworkKeepsWhatWasIndexedFromARemoteSource(t *testing.T) {
	for kind, newProject := range networkedProjects {
		for _, arguments := range [][]string{{"index"}, {"index", "--full"}} {
			name := kind + ", " + strings.Join(arguments, " ")
			t.Run(name, func(t *testing.T) {
				project := newProject(t)
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				online := project.index()
				project.forget()

				project.now = "2026-07-01T00:00:00Z"
				code, stdout, stderr := project.atlas(arguments...)
				if code != 0 || stderr != "" {
					t.Fatalf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
				}
				if asked := project.asked(); asked != "" {
					t.Errorf("%s: %s", name, asked)
				}

				// The index is the one before, but for the evidence of the remote sources, which
				// is stale: not checked in this run.
				offline := project.index()
				if got, want := asIfAvailable(t, offline), asIfAvailable(t, online); got != want {
					t.Errorf("%s: the index is not the one before:\n%s\n-- want --\n%s", name, got, want)
				}
				stale, bySource := 0, map[string]int{}
				for _, record := range offline.Evidence {
					want := "available"
					if project.isRemote(record.Locator.SourceID) {
						want, stale = "stale", stale+1
						bySource[record.Locator.SourceID]++
					}
					if record.Availability != want {
						t.Errorf("%s: %s is %s", name, record.ID, record.Availability)
					}
				}
				for _, id := range project.remote {
					if bySource[id] == 0 {
						t.Fatalf("%s: no evidence of %s", name, id)
					}
				}

				// What the run did says so.
				for _, expected := range []string{"Skipped: ", "network_not_authorized 2", " of " + strings.Join(project.remote, ", ") + " were not asked (no --allow-network) and are kept as they were; their evidence is marked stale"} {
					if !strings.Contains(stdout, expected) {
						t.Errorf("%s: the output lacks %q:\n%s", name, expected, stdout)
					}
				}
				_, data := project.json(arguments...)
				update, _ := data.Get("update")
				if notAsked, _ := update.(jsonx.Object).Get("notAsked"); notAsked == nil || notAsked.(float64) == 0 {
					t.Errorf("%s: update.notAsked: %s", name, jsonx.Stringify(update, 0))
				}

				// The status says what was not checked, and how to check it.
				code, status, _ := project.atlas("status")
				expected := []string{number(stale) + " stale_evidence", "Not checked in the last run: ", "atlas index --allow-network"}
				for _, id := range project.remote {
					expected = append(expected, id+" ("+number(bySource[id])+" evidence)")
				}
				for _, expected := range expected {
					if code != 0 || !strings.Contains(status, expected) {
						t.Errorf("%s: the status lacks %q:\n%s", name, expected, status)
					}
				}
				_, data = project.json("status")
				gaps, _ := data.Get("gaps")
				if got, _ := gaps.(jsonx.Object).Get("stale_evidence"); got != float64(stale) {
					t.Errorf("%s: gaps: %s", name, jsonx.Stringify(gaps, 0))
				}
				notChecked, _ := data.Get("notChecked")
				for _, id := range project.remote {
					if text := jsonx.Stringify(notChecked, 0); !strings.Contains(text, `"sourceId":"`+id+`"`) {
						t.Errorf("%s: notChecked: %s", name, text)
					}
				}

				// Allowed the network again, the sources are asked, and the index is what it was,
				// but for when the evidence of the remote sources was captured: checked again now.
				project.now = "2026-07-02T00:00:00Z"
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				checked := *online
				checked.Evidence = append([]core.Evidence(nil), online.Evidence...)
				for i := range checked.Evidence {
					if project.isRemote(checked.Evidence[i].Locator.SourceID) {
						checked.Evidence[i].CapturedAt = project.now
					}
				}
				if got, want := project.read(".atlas/atlas-index.json"), asIfAvailable(t, &checked); got != want {
					t.Errorf("%s: once the network is allowed again:\n%s\n-- want --\n%s", name, got, want)
				}
				if _, status, _ := project.atlas("status"); strings.Contains(status, "Not checked") {
					t.Errorf("%s: %s", name, status)
				}
			})
		}
	}
}

// Without what the last run remembered, nothing can be kept of a remote source that is not
// asked. The run does not drop it without a word: it ends and writes nothing.
func TestAnIndexWithoutTheNetworkThatCannotKeepWhatWasIndexedWritesNothing(t *testing.T) {
	for kind, newProject := range networkedProjects {
		for _, arguments := range [][]string{{"index"}, {"index", "--full"}} {
			name := kind + ", " + strings.Join(arguments, " ")
			t.Run(name, func(t *testing.T) {
				project := newProject(t)
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				if err := os.Remove(filepath.Join(project.directory, ".atlas", "atlas-state.jsonl")); err != nil {
					t.Fatal(err)
				}
				index := project.read(".atlas/atlas-index.json")
				project.forget()
				code, stdout, stderr := project.atlas(arguments...)
				if code != 1 || stdout != "" {
					t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
				}
				for _, expected := range []string{strings.Join(project.remote, ", ") + " were not asked (no --allow-network)", "atlas index --allow-network", "Nothing was written"} {
					if !strings.Contains(stderr, expected) {
						t.Errorf("%s: the message lacks %q: %s", name, expected, stderr)
					}
				}
				if asked := project.asked(); asked != "" {
					t.Errorf("%s: %s", name, asked)
				}
				if project.read(".atlas/atlas-index.json") != index {
					t.Errorf("%s: the index was written", name)
				}
				if _, err := os.Stat(filepath.Join(project.directory, ".atlas", "atlas-state.jsonl")); err == nil {
					t.Errorf("%s: what was remembered was written", name)
				}
			})
		}
	}
}
