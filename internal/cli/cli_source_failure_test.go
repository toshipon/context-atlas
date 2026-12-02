package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The owner's decision (ADR 0016): a run that cannot read a source to the end is an error,
// whatever the reason. It ends with an exit code that is not 0, says which source and why, and
// leaves the index and what was remembered as they were. A document, or a part of an item,
// that cannot be read is a gap as before, and what the last run made of it stays in the index,
// marked as not readable now.

// answerWith makes a stand-in answer a path with a status and a body, and headers.
func answerWith(suffix string, status int, body string, headers ...string) func(w http.ResponseWriter, r *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasSuffix(r.URL.Path, suffix) {
			return false
		}
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
		return true
	}
}

// The ways a remote source fails as a whole, without the credential being what is wrong.
var remoteFailures = map[string]struct {
	fail   func(p *remoteProject)
	source string
	reason string
	// Only a run that asks for everything meets it.
	full bool
}{
	"the code host fails when asked for the items": {func(p *remoteProject) {
		p.github.Intercept = answerWith("/issues", http.StatusInternalServerError, "")
	}, "src:github", "adapter_error", false},
	"the code host answers with something that is not a list": {func(p *remoteProject) {
		p.github.Intercept = answerWith("/issues", http.StatusOK, `{"message": "<html>`)
	}, "src:github", "adapter_error", false},
	"the code host says to wait longer than a run waits": {func(p *remoteProject) {
		p.github.Intercept = answerWith("/issues", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:github", "rate_limited", false},
	"the code host fails when asked for the comments": {func(p *remoteProject) {
		p.github.Intercept = answerWith("/issues/comments", http.StatusBadGateway, "")
	}, "src:github", "adapter_error", false},
	"the code host says to wait when asked for the commits of a pull request": {func(p *remoteProject) {
		p.github.Intercept = answerWith("/pulls/3/commits", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:github", "rate_limited", true},
	"the tracker fails when asked for the issues": {func(p *remoteProject) {
		p.jira.Intercept = answerWith("/search/jql", http.StatusInternalServerError, "")
	}, "src:jira", "adapter_error", false},
	"the tracker is not at the address": {func(p *remoteProject) {
		p.jira.Intercept = answerWith("/search/jql", http.StatusNotFound, "")
	}, "src:jira", "not_found", false},
	"the tracker answers with something that is not a list": {func(p *remoteProject) {
		p.jira.Intercept = answerWith("/search/jql", http.StatusOK, `<html>`)
	}, "src:jira", "adapter_error", false},
	"the tracker says to wait longer than a run waits": {func(p *remoteProject) {
		p.jira.Intercept = answerWith("/search/jql", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:jira", "rate_limited", false},
	"the tracker says to wait when asked for the comments of an issue": {func(p *remoteProject) {
		p.jira.EmbeddedComments = 0
		p.jira.Intercept = answerWith("/comment", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:jira", "rate_limited", false},
}

// stopped checks a run that must have ended with an error and written nothing.
func stopped(t *testing.T, name string, run func(argv ...string) (int, string, string), read func(string) string, arguments []string, source, reason, index, state string) {
	t.Helper()
	code, stdout, stderr := run(arguments...)
	if code == 0 || !strings.HasPrefix(stderr, "error: ") || stdout != "" {
		t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
	}
	for _, expected := range []string{source + " could not be read", "(" + reason + ")", "Nothing was written"} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("%s: the message lacks %q: %s", name, expected, stderr)
		}
	}
	if read(".atlas/atlas-index.json") != index {
		t.Errorf("%s: the index was written", name)
	}
	if read(".atlas/atlas-state.jsonl") != state {
		t.Errorf("%s: what was remembered was written", name)
	}
	// For a program: a code of its own.
	code, stdout, _ = run(append(append([]string{}, arguments...), "--json")...)
	if code != 1 || !strings.Contains(stdout, `"code": "source_unavailable"`) || !strings.Contains(stdout, source) {
		t.Errorf("%s: as JSON: %d %s", name, code, stdout)
	}
	if read(".atlas/atlas-index.json") != index || read(".atlas/atlas-state.jsonl") != state {
		t.Errorf("%s: the index or what was remembered was written", name)
	}
}

func TestARemoteSourceThatCannotBeReadToTheEndStopsTheRunAndLeavesTheIndexAsItWas(t *testing.T) {
	for name, check := range remoteFailures {
		for _, arguments := range [][]string{{"index", "--allow-network"}, {"index", "--allow-network", "--full"}} {
			if check.full && len(arguments) == 2 {
				continue
			}
			t.Run(name+", "+strings.Join(arguments, " "), func(t *testing.T) {
				project := newRemoteProject(t)
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				index, state := project.read2(".atlas/atlas-index.json"), project.read2(".atlas/atlas-state.jsonl")
				check.fail(project)
				project.now = "2026-07-01T00:00:00Z"
				stopped(t, name, project.atlas, project.read2, arguments, check.source, check.reason, index, state)
				_, _, stderr := project.atlas(arguments...)
				project.holdsNothingOfTheCaller("the message", stderr)
				// The configuration, .gitignore, the index, the state and the words (ADR 0102).
				if entries, _ := os.ReadDir(filepath.Join(project.directory, ".atlas")); len(entries) != 5 {
					t.Errorf("%d files in the index directory", len(entries))
				}
			})
		}
	}
}

func TestARemoteSourceThatFailsOnTheFirstRunLeavesNoIndex(t *testing.T) {
	for name, check := range remoteFailures {
		project := newRemoteProject(t)
		check.fail(project)
		code, stdout, stderr := project.atlas("index", "--allow-network")
		if code == 0 || stdout != "" || !strings.Contains(stderr, check.source+" could not be read") {
			t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
		}
		if entries, _ := os.ReadDir(filepath.Join(project.directory, ".atlas")); len(entries) != 1 {
			t.Errorf("%s: %d files in the index directory", name, len(entries))
		}
	}
}

const twoDirectories = `{"version":1,"sources":[
  {"id":"src:one","adapter":"filesystem","root":"one","description":"One"},
  {"id":"src:two","adapter":"filesystem","root":"two","description":"Two"}]}`

// unreadable takes away the right to read a file or a directory until the test ends. A test
// that needs it is skipped for a user no permission holds back.
func (p *testProject) unreadable(path string) {
	p.t.Helper()
	if os.Geteuid() == 0 {
		p.t.Skip("the user of this run may read everything")
	}
	file := filepath.Join(p.directory, filepath.FromSlash(path))
	info, err := os.Stat(file)
	if err != nil {
		p.t.Fatal(err)
	}
	if err := os.Chmod(file, 0); err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { _ = os.Chmod(file, info.Mode().Perm()) })
}

func (p *testProject) readable(path string, mode os.FileMode) {
	p.t.Helper()
	if err := os.Chmod(filepath.Join(p.directory, filepath.FromSlash(path)), mode); err != nil {
		p.t.Fatal(err)
	}
}

func TestADirectoryTreeThatCannotBeListedStopsTheRunAndLeavesTheIndexAsItWas(t *testing.T) {
	for name, fail := range map[string]func(p *testProject){
		"its root may not be read": func(p *testProject) { p.unreadable("two") },
		"its root is not there": func(p *testProject) {
			if err := os.Rename(filepath.Join(p.directory, "two"), filepath.Join(p.directory, "elsewhere")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		for _, arguments := range [][]string{{"index"}, {"index", "--full"}} {
			t.Run(name+", "+strings.Join(arguments, " "), func(t *testing.T) {
				p := newProject(t, twoDirectories, "one/a.notes", "entity component:a Alpha", "two/b.notes", "entity component:b Beta")
				p.settle()
				p.index()
				index, state := p.read(".atlas/atlas-index.json"), p.read(".atlas/atlas-state.jsonl")
				if !strings.Contains(index, `"id":"component:b"`) {
					t.Fatal("the index of the first run does not hold what the test needs")
				}
				fail(p)
				p.now = "2026-07-01T00:00:00Z"
				reason := "permission_denied"
				if strings.Contains(name, "not there") {
					reason = "not_found"
				}
				stopped(t, name, p.atlas, p.read, arguments, "src:two", reason, index, state)
				_, _, stderr := p.atlas(arguments...)
				if strings.Contains(stderr, p.directory) {
					t.Errorf("the message names a path of the machine: %s", stderr)
				}
			})
		}
	}
}

func TestARepositoryThatGitCannotReadStopsTheRunAndLeavesTheIndexAsItWas(t *testing.T) {
	needsGit(t)
	for _, arguments := range [][]string{{"index"}, {"index", "--full"}} {
		p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"git","description":"Repository"}]}`,
			"a.notes", "entity component:a Alpha", ".atlas/.gitignore", "*\n")
		gitIn(t, p.directory, "init", "-q", "-b", "main")
		gitIn(t, p.directory, "add", "a.notes")
		gitIn(t, p.directory, "commit", "-q", "-m", "First")
		p.settle()
		p.index()
		index, state := p.read(".atlas/atlas-index.json"), p.read(".atlas/atlas-state.jsonl")
		if !strings.Contains(index, `"id":"component:a"`) {
			t.Fatal("the index of the first run does not hold what the test needs")
		}
		// What Git keeps of the working tree is no longer something it can read.
		p.write(".git/index", "not what git wrote")
		p.now = "2026-07-01T00:00:00Z"
		stopped(t, strings.Join(arguments, " "), p.atlas, p.read, arguments, "src:repo", "adapter_error", index, state)
	}
}

// evidenceAt returns, by ID, how the index says the evidence of one document can be read.
func evidenceAt(t *testing.T, indexText, sourceID, path string) map[string]string {
	t.Helper()
	value, err := jsonx.Parse(indexText)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, entry := range at(value, "evidence").([]any) {
		locator := at(entry, "locator")
		if at(locator, "sourceId") == sourceID && at(locator, "path") == path {
			out[at(entry, "id").(string)] = at(entry, "availability").(string)
		}
	}
	return out
}

func keptOf(t *testing.T, data jsonx.Object) any {
	t.Helper()
	update, _ := data.Get("update")
	kept, _ := update.(jsonx.Object).Get("kept")
	return kept
}

// What the decision leaves a gap: a document that cannot be read. The run goes on. What the
// last run made of the document stays, with its evidence marked as not readable now, until a
// run reads the document again or its source no longer lists it.
func TestADocumentThatCannotBeReadKeepsWhatWasMadeOfIt(t *testing.T) {
	for name, check := range map[string]struct {
		// What may not be read: the file, or the directory it is in.
		hide string
		// Whether the file is written anew before it is hidden, so that an update asks for it.
		rewritten bool
		arguments []string
	}{
		"a full rebuild asks for the file":                    {"docs/b.notes", false, []string{"index", "--full"}},
		"an update asks for the file, which changed":          {"docs/b.notes", true, []string{"index"}},
		"a full rebuild cannot list the directory it is in":   {"docs", false, []string{"index", "--full"}},
		"an update cannot list the directory it is in":        {"docs", false, []string{"index"}},
		"an update cannot list the directory of what changed": {"docs", true, []string{"index"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha", "docs/b.notes", "entity component:b Beta\nedge component:b component:a")
			p.settle()
			p.index()
			first := p.read(".atlas/atlas-index.json")
			same(t, "evidence of the document", evidenceAt(t, first, "src:repo", "docs/b.notes"), map[string]string{"ev:docs/b.notes#L1": "available", "ev:docs/b.notes#L2": "available"})

			if check.rewritten {
				p.write("docs/b.notes", "entity component:b Something else entirely")
				p.settle()
			}
			p.unreadable(check.hide)
			p.now = "2026-07-01T00:00:00Z"
			code, data := p.json(check.arguments...)
			if code != 0 || keptOf(t, data) != float64(1) {
				t.Fatalf("exit %d, %s", code, jsonx.Stringify(data, 0))
			}
			index := p.read(".atlas/atlas-index.json")
			// What the last run made of it, not less and not what it holds now.
			for _, expected := range []string{`"id":"component:a"`, `"id":"component:b"`, `"name":"Beta"`, `"id":"rel:11/component:b/depends_on/component:a"`} {
				if !strings.Contains(index, expected) {
					t.Errorf("the index lost %s", expected)
				}
			}
			same(t, "evidence of the document", evidenceAt(t, index, "src:repo", "docs/b.notes"), map[string]string{"ev:docs/b.notes#L1": "inaccessible", "ev:docs/b.notes#L2": "inaccessible"})
			same(t, "evidence of the other", evidenceAt(t, index, "src:repo", "a.notes"), map[string]string{"ev:a.notes#L1": "available"})
			// The evidence says when it was captured, which was not in this run.
			if !strings.Contains(index, `"capturedAt":"`+testNow+`"`) || strings.Contains(index, `"capturedAt":"2026-07-01T00:00:00Z"`) {
				t.Error("the evidence of a document that was not read says it was captured in this run")
			}
			// In words too.
			_, stdout, _ := p.atlas(check.arguments...)
			if !strings.Contains(stdout, "1 document could not be read and is kept as it was") {
				t.Errorf("the output does not say what was kept: %s", stdout)
			}
			// It stays so for as long as it cannot be read, whichever way the index is built.
			for _, arguments := range [][]string{{"index"}, {"index", "--full"}} {
				p.now = "2026-07-02T00:00:00Z"
				if code, data := p.json(arguments...); code != 0 || keptOf(t, data) != float64(1) || p.read(".atlas/atlas-index.json") != index {
					t.Errorf("%v again: exit %d, %s", arguments, code, jsonx.Stringify(data, 0))
				}
			}

			// Readable again, it is read again, and the index is the one a full rebuild writes
			// of the project as it is now.
			mode := os.FileMode(0o644)
			if check.hide == "docs" {
				mode = 0o755
			}
			p.readable(check.hide, mode)
			p.now = "2026-07-03T00:00:00Z"
			code, data = p.json("index")
			after := p.read(".atlas/atlas-index.json")
			if code != 0 || keptOf(t, data) != nil {
				t.Fatalf("exit %d, %s", code, jsonx.Stringify(data, 0))
			}
			same(t, "evidence of the document that can be read again", evidenceAt(t, after, "src:repo", "docs/b.notes")["ev:docs/b.notes#L1"], "available")
			if check.rewritten == strings.Contains(after, `"name":"Beta"`) {
				t.Errorf("the index does not hold what the document holds now")
			}
			p.equalsFull()
		})
	}
}

// An update does not ask for a document its source says did not change, so it does not find
// out that the document cannot be read. Nothing is lost, and nothing is marked: the index says
// what the run that wrote it found. A full rebuild, which asks, marks it (above).
func TestAnUpdateDoesNotAskForADocumentThatDidNotChange(t *testing.T) {
	p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha", "docs/b.notes", "entity component:b Beta")
	p.settle()
	p.index()
	first := p.read(".atlas/atlas-index.json")
	p.unreadable("docs/b.notes")
	code, data := p.json("index")
	if code != 0 || keptOf(t, data) != nil || p.read(".atlas/atlas-index.json") != first {
		t.Errorf("exit %d, %s", code, jsonx.Stringify(data, 0))
	}
}

// A document that is no longer listed is gone, as before: only what could not be read is kept.
func TestADocumentThatIsNoLongerThereIsNotKept(t *testing.T) {
	p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha", "docs/b.notes", "entity component:b Beta")
	p.settle()
	p.index()
	if err := os.Remove(filepath.Join(p.directory, "docs", "b.notes")); err != nil {
		t.Fatal(err)
	}
	code, data := p.json("index")
	if code != 0 || keptOf(t, data) != nil || strings.Contains(p.read(".atlas/atlas-index.json"), "component:b") {
		t.Errorf("exit %d, %s", code, jsonx.Stringify(data, 0))
	}
}

// Without what the last run remembered there is nothing to keep the document from. The run
// does not write an index that lost it: it stops, and says so.
func TestADocumentThatCannotBeReadAndCannotBeKeptStopsTheRun(t *testing.T) {
	for name, forget := range map[string]func(p *testProject){
		"nothing was remembered": func(p *testProject) {
			if err := os.Remove(filepath.Join(p.directory, ".atlas", "atlas-state.jsonl")); err != nil {
				t.Fatal(err)
			}
		},
		"it was remembered by another build": func(p *testProject) { p.build = "another-build" },
	} {
		p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha", "docs/b.notes", "entity component:b Beta")
		p.settle()
		p.index()
		index := p.read(".atlas/atlas-index.json")
		forget(p)
		p.unreadable("docs/b.notes")
		code, stdout, stderr := p.atlas("index")
		if code == 0 || stdout != "" || p.read(".atlas/atlas-index.json") != index {
			t.Errorf("%s: exit %d\nstdout: %s", name, code, stdout)
		}
		for _, expected := range []string{"src:repo", "could not be read (permission_denied)", "docs/b.notes", "Nothing was written"} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("%s: the message lacks %q: %s", name, expected, stderr)
			}
		}
		if code, data := p.json("index"); code != 1 || !strings.Contains(jsonx.Stringify(data, 0), `"code":"source_unavailable"`) {
			t.Errorf("%s: as JSON: %d %s", name, code, jsonx.Stringify(data, 0))
		}
		// A document the index holds nothing of is no reason to stop.
		p.readable("docs/b.notes", 0o644)
		p.write("docs/c.notes", "entity component:c Gamma")
		p.unreadable("docs/c.notes")
		if code, _, stderr := p.atlas("index"); code != 0 || !strings.Contains(p.read(".atlas/atlas-index.json"), "component:b") {
			t.Errorf("%s: a document that was never indexed: exit %d %s", name, code, stderr)
		}
	}
}

// A part of an item that a tracker does not let the credential read is a gap of that item, as
// before. What the last run read of that part stays in the index, marked as not readable now,
// next to the claim that says the part could not be read.
func TestAPartThatCannotBeReadKeepsWhatWasReadOfItBefore(t *testing.T) {
	for name, check := range map[string]struct {
		refuse    func(p *remoteProject)
		arguments []string
		source    string
		path      string
		evidence  string
		gap       string
	}{
		"the comments of the conversations of the code host": {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusForbidden, "/issues/comments") },
			[]string{"index", "--allow-network"}, "src:github", "issues/1/comments/101.md", "ev:issues/1/comments/101.md", "The comments of acme/orders#1 could not be read"},
		"the commits of a pull request": {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusForbidden, "/pulls/3/commits") },
			[]string{"index", "--allow-network", "--full"}, "src:github", "pulls/3/commits/1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d.md", "ev:pulls/3/commits/1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d.md", "The commits of acme/orders#3 could not be read"},
		"the comments of an issue of the tracker": {func(p *remoteProject) {
			p.jira.EmbeddedComments = 0
			p.jira.Intercept = refuseWith(http.StatusForbidden, "/comment")
		}, []string{"index", "--allow-network"}, "src:jira", "issues/ORD-42/comments/10001.txt", "ev:issues/ORD-42/comments/10001.txt", "The comments of ORD-42 could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			project := newRemoteProject(t)
			if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
				t.Fatal(stderr)
			}
			first := project.read2(".atlas/atlas-index.json")
			if evidenceAt(t, first, check.source, check.path)[check.evidence] != "available" {
				t.Fatalf("the index of the first run does not hold what the test needs: %v", evidenceAt(t, first, check.source, check.path))
			}
			check.refuse(project)
			project.now = "2026-07-01T00:00:00Z"
			code, _, stderr := project.atlas(check.arguments...)
			index := project.read2(".atlas/atlas-index.json")
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if !strings.Contains(index, check.gap) {
				t.Errorf("the index does not say what could not be read: %q", check.gap)
			}
			same(t, "what was read of the part before", evidenceAt(t, index, check.source, check.path), map[string]string{check.evidence: "inaccessible"})

			// Read again, it is as it was.
			project.github.Intercept, project.jira.Intercept = nil, nil
			if code, _, stderr := project.atlas(check.arguments...); code != 0 {
				t.Fatal(stderr)
			}
			after := project.read2(".atlas/atlas-index.json")
			same(t, "what is read of the part again", evidenceAt(t, after, check.source, check.path), map[string]string{check.evidence: "available"})
			if strings.Contains(after, check.gap) {
				t.Errorf("the index still says %q", check.gap)
			}
		})
	}
}

// The same for a file of a Git working tree, and for one that changed since it was committed.
func TestAFileOfARepositoryThatCannotBeReadKeepsWhatWasMadeOfIt(t *testing.T) {
	needsGit(t)
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"git","description":"Repository"}]}`,
		"a.notes", "entity component:a Alpha", "docs/b.notes", "entity component:b Beta", ".atlas/.gitignore", "*\n")
	gitIn(t, p.directory, "init", "-q", "-b", "main")
	gitIn(t, p.directory, "add", "a.notes", "docs/b.notes")
	gitIn(t, p.directory, "commit", "-q", "-m", "First")
	p.settle()
	p.index()
	first := p.read(".atlas/atlas-index.json")
	if evidenceAt(t, first, "src:repo", "docs/b.notes")["ev:docs/b.notes#L1"] != "available" {
		t.Fatal("the index of the first run does not hold what the test needs")
	}
	p.unreadable("docs/b.notes")
	for _, arguments := range [][]string{{"index", "--full"}, {"index"}} {
		code, data := p.json(arguments...)
		index := p.read(".atlas/atlas-index.json")
		if code != 0 || keptOf(t, data) != float64(1) || !strings.Contains(index, `"id":"component:b"`) {
			t.Fatalf("%v: exit %d, %s", arguments, code, jsonx.Stringify(data, 0))
		}
		same(t, "evidence of the file", evidenceAt(t, index, "src:repo", "docs/b.notes"), map[string]string{"ev:docs/b.notes#L1": "inaccessible"})
	}
	p.readable("docs/b.notes", 0o644)
	if code, data := p.json("index"); code != 0 || keptOf(t, data) != nil {
		t.Fatalf("exit %d, %s", code, jsonx.Stringify(data, 0))
	}
	same(t, "evidence of the file that can be read again", evidenceAt(t, p.read(".atlas/atlas-index.json"), "src:repo", "docs/b.notes"), map[string]string{"ev:docs/b.notes#L1": "available"})
	p.equalsFull()
}
