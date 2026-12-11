package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Two made-up secrets of one length, put together here so that no line of this file has the form.
var (
	withheldSecret = "ghp_" + strings.Repeat("a1B2", 9)
	otherSecret    = "ghp_" + strings.Repeat("c3D4", 9)
)

// changesOf is what `atlas status --changes` counts: changed, added, removed, and whether the
// index is up to date.
func changesOf(t *testing.T, data jsonx.Object) []any {
	t.Helper()
	return []any{at(data, "changes.documents.changed"), at(data, "changes.documents.added"), at(data, "changes.documents.removed"), at(data, "changes.upToDate")}
}

var nothingChanged = []any{0.0, 0.0, 0.0, true}

// holdsNothingWithheld fails when a file the run wrote holds a secret, or a file kept between runs
// holds the hash of a text it stands in: whoever knows the rest of the text could try values on
// it until one hashes to it.
func (p *testProject) holdsNothingWithheld(secrets []string, texts ...string) {
	p.t.Helper()
	err := filepath.WalkDir(filepath.Join(p.directory, ".atlas"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, secret := range secrets {
			if strings.Contains(string(content), secret) || strings.Contains(string(content), secret[4:20]) {
				p.t.Errorf("%s holds a secret", entry.Name())
			}
		}
		return nil
	})
	if err != nil {
		p.t.Fatal(err)
	}
	state := p.read(".atlas/atlas-state.jsonl")
	for _, text := range texts {
		for _, part := range append([]string{text}, strings.Split(text, "\n")...) {
			if hash := core.ContentHashOf(part); strings.Contains(part, "ghp_") && strings.Contains(state, strings.TrimPrefix(hash, "sha256:")) {
				p.t.Errorf("the state holds the hash of a text with a secret in it")
			}
		}
	}
}

// A document in which a secret was detected is worked through in every run, and is not new in
// every run: an index of a tree nobody touched is up to date, also right after the files were
// written, and the page of the explorer says so.
func TestADocumentWithASecretIsNotNewWhenNothingChanged(t *testing.T) {
	text := func(secret string) string {
		return "entity component:s token " + secret + "\nnote nothing that is cited\n"
	}
	for _, adapter := range []string{"filesystem", "git"} {
		for _, when := range []string{"written just now", "written long ago"} {
			t.Run(adapter+", "+when, func(t *testing.T) {
				p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"`+adapter+`","description":"Test project"}]}`,
					"a.notes", "entity component:a Alpha", "s.notes", text(withheldSecret))
				if adapter == "git" {
					if output, err := exec.Command("git", "-C", p.directory, "init", "--quiet").CombinedOutput(); err != nil {
						t.Fatalf("%v: %s", err, output)
					}
					p.write(".gitignore", ".atlas/\n")
				}
				settle := func() {
					if when == "written long ago" {
						p.settle()
					}
				}
				settle()
				for run := range 2 {
					if got := p.index(); got.extracted == 0 {
						t.Errorf("run %d: the document with the secret was not worked through: %+v", run, got)
					}
					code, data := p.json("status", "--changes")
					expect(t, "exit code", code, 0)
					same(t, "nothing changed", changesOf(t, data), nothingChanged)
					p.holdsNothingWithheld([]string{withheldSecret}, text(withheldSecret))
				}
				if code, _ := p.json("explore"); code != 0 {
					t.Fatalf("explore ended with %d", code)
				}
				_, data := p.embedded(".atlas/explorer.html")
				for _, key := range []string{"changed", "added", "removed"} {
					expect(t, "the page: "+key, at(data, "freshness.changes."+key), 0.0)
				}

				// Another secret of the same length: the size says nothing, the document changed.
				p.write("s.notes", text(otherSecret))
				settle()
				_, data = p.json("status", "--changes")
				same(t, "an edit of the secret", changesOf(t, data), []any{1.0, 0.0, 0.0, false})
				expect(t, "which", at(data, "changes.changed.0.path"), "s.notes")
				// No hash of its line was kept, so it is not said to be stale, nor to be as it was.
				expect(t, "its stale evidence", at(data, "changes.changed.0.stale"), 0.0)
				expect(t, "its evidence that cannot be verified", at(data, "changes.changed.0.unverifiable"), 1.0)
				p.index()
				_, data = p.json("status", "--changes")
				same(t, "after it was indexed", changesOf(t, data), nothingChanged)
				p.holdsNothingWithheld([]string{withheldSecret, otherSecret}, text(withheldSecret), text(otherSecret))

				// A line nothing cites, with the same length.
				p.write("s.notes", strings.Replace(text(otherSecret), "nothing that is cited", "nothing that is CITED", 1))
				settle()
				_, data = p.json("status", "--changes")
				same(t, "an edit beside the secret", changesOf(t, data), []any{1.0, 0.0, 0.0, false})

				// And one that is gone is gone, not forgotten.
				if err := os.Remove(filepath.Join(p.directory, "s.notes")); err != nil {
					t.Fatal(err)
				}
				_, data = p.json("status", "--changes")
				same(t, "the document is gone", changesOf(t, data), []any{0.0, 0.0, 1.0, false})
			})
		}
	}
}

// The name of a document may hold a secret too. Nothing of such a document is in the index, and its
// name is kept nowhere, so it is not compared, and it is not named.
func TestADocumentWithASecretInItsNameIsNotNewAndNotNamed(t *testing.T) {
	p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha", withheldSecret+".notes", "entity component:s Named")
	p.settle()
	p.index()
	p.holdsNothingWithheld([]string{withheldSecret})
	if strings.Contains(p.read(".atlas/atlas-index.json"), "component:s") {
		t.Fatal("the index holds what was made of a document that cannot be named")
	}
	_, data := p.json("status", "--changes")
	same(t, "nothing changed", changesOf(t, data), nothingChanged)
	if strings.Contains(jsonx.Stringify(data, 0), withheldSecret) {
		t.Error("status says the secret")
	}
}

// A tracker tags a document by the hash of its text. Of one with a secret that tag is not kept
// either: the time the tracker says it was last changed at is.
func TestADocumentOfATrackerWithASecretIsNotNewWhenNothingChanged(t *testing.T) {
	p := newRemoteProject(t)
	pull := &p.github.Issues[1]
	pull.Title = "Rotate " + withheldSecret
	pull.Commits = append(pull.Commits, fakeapi.Commit{SHA: "2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d1a", Message: "Replace " + withheldSecret})
	for _, run := range []string{"the first run", "an update"} {
		if code, _, stderr := p.atlas("index", "--allow-network"); code != 0 {
			t.Fatal(stderr)
		}
		index := p.read2(".atlas/atlas-index.json")
		if !strings.Contains(index, "pulls/3/commits/2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d1a.md") || !strings.Contains(index, "pulls/3/commits/1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d.md") {
			t.Errorf("%s: a commit is not in the index", run)
		}
		p.holdsNothingWithheld([]string{withheldSecret})
		_, data := p.json("status", "--changes", "--allow-network")
		same(t, run, changesOf(t, data), nothingChanged)
	}
	pull.Title, pull.Updated = "Rotate "+otherSecret, "2026-02-11T09:30:00Z"
	_, data := p.json("status", "--changes", "--allow-network")
	same(t, "an edit of the secret", changesOf(t, data), []any{1.0, 0.0, 0.0, false})
}

// The commits of a merged pull request are listed from what the last run remembered (ADR 0014),
// as long as the pull request reads as it did: one whose message holds a secret is among them.
func TestAnUpdateKeepsTheCommitOfAMergedPullRequestWhoseMessageHoldsASecret(t *testing.T) {
	p := newRemoteProject(t)
	pull := &p.github.Issues[1]
	pull.Commits = append(pull.Commits, fakeapi.Commit{SHA: "2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d1a", Message: "Replace " + withheldSecret})
	if code, _, stderr := p.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	first := p.read2(".atlas/atlas-index.json")
	if !strings.Contains(first, "pulls/3/commits/2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d1a.md") {
		t.Fatal("the commit is not in the index: the test sees nothing")
	}
	_, data := p.json("status", "--changes", "--allow-network")
	same(t, "nothing changed", changesOf(t, data), nothingChanged)
	if code, _, stderr := p.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	if p.read2(".atlas/atlas-index.json") != first {
		t.Error("an update lost what the first run made of the commit")
	}
}

// A document with a secret that is gone at its source goes with what was made of it: it cannot be
// kept as it was, for nothing of it was remembered, and a run does not end for it. While its source
// is asked only for what changed, it is listed as it was and cannot be read: its tag, the hash of
// its text, is not kept then either.
func TestASyncDoesNotEndForADocumentWithASecretThatIsGone(t *testing.T) {
	p := newRemoteProject(t)
	issues := p.github.Issues
	p.github.Issues = append(issues[:len(issues):len(issues)], fakeapi.Issue{Number: 5, Title: "Rotate " + withheldSecret, State: "open", Updated: "2026-02-12T09:00:00Z", Body: "See ADR 1.\n"})
	sync := func(listed string, taken ...string) {
		t.Helper()
		code, data := p.json("sync", "--allow-network")
		if code != 0 {
			t.Fatal(data)
		}
		same(t, "listed", listedAs(t, data)[0], "src:github "+listed)
		same(t, "taken in", takenIn(t, data), append([]string{}, taken...))
	}
	entry := func() string {
		_, rest, _ := strings.Cut(p.read2(".atlas/atlas-state.jsonl"), `"path":"issues/5.md"`)
		kept, _, _ := strings.Cut(rest, "}]}")
		kept, _, _ = strings.Cut(kept, `"path":`)
		return kept
	}
	sync("whole", "src:repo 1 0 0", "src:github 5 0 0", "src:jira 2 0 0")
	if !strings.Contains(p.read2(".atlas/atlas-index.json"), "issues/5.md") || !strings.Contains(entry(), `"withheld":"2026-02-12T09:00:00Z"`) {
		t.Fatalf("the issue is not in the index, or not withheld: the test sees nothing: %s", entry())
	}

	p.github.Issues = issues
	sync("changes")
	if strings.Contains(p.read2(".atlas/atlas-index.json"), "issues/5.md") {
		t.Error("what was made of the issue is still there")
	}
	if strings.Contains(entry(), "sha256:") {
		t.Errorf("the state holds the hash of a text with a secret: %s", entry())
	}
	_, data := p.json("status", "--changes", "--allow-network")
	same(t, "the issue is gone", changesOf(t, data), []any{0.0, 0.0, 1.0, false})

	// Listed whole, it is seen to be gone.
	if err := os.Remove(filepath.Join(p.directory, ".atlas", "atlas-sync.json")); err != nil {
		t.Fatal(err)
	}
	sync("whole", "src:github 0 0 1")
}

// Listed whole while the index still holds what was made of it, it goes at once.
func TestASyncThatListsAllDoesNotEndForADocumentWithASecretThatIsGone(t *testing.T) {
	p := newRemoteProject(t)
	issues := p.github.Issues
	p.github.Issues = append(issues[:len(issues):len(issues)], fakeapi.Issue{Number: 5, Title: "Rotate " + withheldSecret, State: "open", Updated: "2026-02-12T09:00:00Z", Body: "See ADR 1.\n"})
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	p.github.Issues = issues
	if err := os.Remove(filepath.Join(p.directory, ".atlas", "atlas-sync.json")); err != nil {
		t.Fatal(err)
	}
	code, data := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatal(data)
	}
	same(t, "taken in", takenIn(t, data), []string{"src:github 0 0 1"})
	if strings.Contains(p.read2(".atlas/atlas-index.json"), "issues/5.md") {
		t.Error("what was made of the issue is still there")
	}
}

// No extractor reads a comment, only a linker does. One that is gone is listed as it was and nothing
// of it is read, and it stays withheld: what decides is whether its text was read in this run.
func TestACommentWithASecretThatIsGoneStaysWithheld(t *testing.T) {
	p := newRemoteProject(t)
	issue := &p.github.Issues[0]
	comments := issue.Comments
	issue.Comments = append(comments[:len(comments):len(comments)], fakeapi.Comment{ID: 102, Body: "Use " + withheldSecret + " as ADR 1 says", Updated: "2026-02-12T09:00:00Z"})
	entry := func() string {
		_, rest, _ := strings.Cut(p.read2(".atlas/atlas-state.jsonl"), `"path":"issues/1/comments/102.md"`)
		kept, _, _ := strings.Cut(rest, `"path":`)
		return kept
	}
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	if !strings.Contains(entry(), `"withheld":"2026-02-12T09:00:00Z"`) {
		t.Fatalf("the comment is not withheld: the test sees nothing: %s", entry())
	}
	issue.Comments = comments
	for range 2 {
		code, data := p.json("sync", "--allow-network")
		if code != 0 {
			t.Fatal(data)
		}
		same(t, "listed", listedAs(t, data)[0], "src:github changes")
		if !strings.Contains(entry(), `"withheld":"2026-02-12T09:00:00Z"`) || strings.Contains(entry(), "sha256:") {
			t.Errorf("the state holds more than that the comment was there: %s", entry())
		}
	}
}
