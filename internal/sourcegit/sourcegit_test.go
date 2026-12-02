package sourcegit

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
)

const sourceID = "src:repo"

type repository struct {
	t         *testing.T
	directory string
	root      string
}

func newRepository(t *testing.T) *repository {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// Nothing of this machine's configuration, so that the tests say the same everywhere.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repository{t: t, directory: directory, root: filepath.Join(directory, "repo")}
	if err := os.Mkdir(r.root, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q", "-b", "main")
	return r
}

// git runs plain Git in the repository, as a person would.
func (r *repository) git(args ...string) string {
	r.t.Helper()
	out, err := r.try(args...)
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

func (r *repository) try(args ...string) (string, error) {
	identity := []string{"-C", r.root, "-c", "user.name=Fixture Author", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}
	out, err := exec.Command("git", append(identity, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r *repository) write(path, text string) {
	r.t.Helper()
	file := filepath.Join(r.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repository) commit(message string, files ...string) string {
	r.t.Helper()
	for i := 0; i+1 < len(files); i += 2 {
		r.write(files[i], files[i+1])
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

func (r *repository) adapter(options Options) *Adapter {
	r.t.Helper()
	options.SourceID = sourceID
	if options.Root == "" {
		options.Root = r.root
	}
	adapter, err := New(options)
	if err != nil {
		r.t.Fatal(err)
	}
	return adapter
}

func (r *repository) exists(name string) bool {
	_, err := os.Stat(filepath.Join(r.directory, name))
	return err == nil
}

func listed(t *testing.T, adapter *Adapter) (files, commits []core.SourceItem) {
	t.Helper()
	err := adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		if item.MediaType == "" {
			files = append(files, item)
		} else {
			commits = append(commits, item)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, commits
}

func revisions(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path+" "+item.Revision)
	}
	return out
}

func locator(path string) core.Locator { return core.Locator{SourceID: sourceID, Path: path} }

func fetch(t *testing.T, adapter *Adapter, locator core.Locator) core.SourceFetchResult {
	t.Helper()
	result, err := adapter.Fetch(context.Background(), locator, 1024*1024)
	if err != nil {
		t.Fatalf("fetch %s: %v", locator.Path, err)
	}
	return result
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func changesOf(t *testing.T, adapter *Adapter, since string) []string {
	t.Helper()
	changes, err := adapter.DetectChanges(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, change := range changes {
		out = append(out, change.Locator.Path+" "+change.Change+" "+change.Revision)
	}
	return out
}

func TestDiscover(t *testing.T) {
	t.Run("lists tracked files and untracked files that are not ignored, at the revision of HEAD", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "README.md", "# hi", "src/a.ts", "a", ".gitignore", "build/\n*.log\n")
		r.write("src/new.ts", "new")
		r.write("build/out.js", "ignored by git")
		r.write("debug.log", "ignored by git")
		r.write(".env", "ignored by default")
		files, _ := listed(t, r.adapter(Options{}))
		same(t, "files", revisions(files), []string{".gitignore " + head, "README.md " + head, "src/a.ts " + head, "src/new.ts " + head + "+dirty"})
		if files[1].SizeBytes != 4 {
			t.Errorf("size = %d", files[1].SizeBytes)
		}
	})
	t.Run("lists the variable files of Terraform only when it is told to", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "infra/main.tf", "a", "infra/prod.tfvars", "b", "infra/prod.tfvars.json", "c", "infra/terraform.tfstate", "d")
		files, _ := listed(t, r.adapter(Options{}))
		same(t, "not told to", revisions(files), []string{"infra/main.tf " + head})
		files, _ = listed(t, r.adapter(Options{VariableFiles: true}))
		same(t, "told to", revisions(files), []string{"infra/main.tf " + head, "infra/prod.tfvars " + head, "infra/prod.tfvars.json " + head})
		if result := fetch(t, r.adapter(Options{VariableFiles: true}), locator("infra/prod.tfvars")); !result.OK || result.Text != "b" {
			t.Errorf("fetch: %+v", result)
		}
		if result := fetch(t, r.adapter(Options{}), locator("infra/prod.tfvars")); result.OK {
			t.Error("a variable file is read by a source that was not told to")
		}
	})
	t.Run("marks a file with uncommitted changes, and leaves out one that was deleted", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "a.txt", "a", "b.txt", "b", "c.txt", "c")
		r.write("b.txt", "changed")
		if err := os.Remove(filepath.Join(r.root, "c.txt")); err != nil {
			t.Fatal(err)
		}
		files, _ := listed(t, r.adapter(Options{}))
		same(t, "files", revisions(files), []string{"a.txt " + head, "b.txt " + head + "+dirty"})
	})
	t.Run("applies caller patterns and never follows a symbolic link, tracked or not", func(t *testing.T) {
		r := newRepository(t)
		r.write("keep.txt", "k")
		r.write("dist/out.js", "x")
		outside := filepath.Join(r.directory, "outside.txt")
		if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(r.root, "tracked-link.txt")); err != nil {
			t.Fatal(err)
		}
		r.commit("first")
		if err := os.Symlink(outside, filepath.Join(r.root, "untracked-link.txt")); err != nil {
			t.Fatal(err)
		}
		files, _ := listed(t, r.adapter(Options{Ignore: []string{"dist/"}}))
		same(t, "files", len(files), 1)
		same(t, "the file", files[0].Locator.Path, "keep.txt")
	})
	t.Run("handles file names with spaces and non-ASCII characters", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "my notes.md", "x", "docs/日本語.md", "y")
		adapter := r.adapter(Options{})
		files, _ := listed(t, adapter)
		same(t, "files", []string{files[0].Locator.Path, files[1].Locator.Path}, []string{"docs/日本語.md", "my notes.md"})
		same(t, "read", fetch(t, adapter, locator("docs/日本語.md")).Text, "y")
	})
	t.Run("lists the most recent commits as documents of their own", func(t *testing.T) {
		r := newRepository(t)
		first := r.commit("first", "a.txt", "1")
		second := r.commit("second", "a.txt", "2")
		third := r.commit("third", "a.txt", "3")
		_, commits := listed(t, r.adapter(Options{}))
		same(t, "commits", revisions(commits), []string{
			".git/commit/" + third + " " + third, ".git/commit/" + second + " " + second, ".git/commit/" + first + " " + first,
		})
		two := 2
		_, commits = listed(t, r.adapter(Options{Commits: &two}))
		same(t, "the most recent two", len(commits), 2)
		none := 0
		_, commits = listed(t, r.adapter(Options{Commits: &none}))
		same(t, "none", len(commits), 0)
	})
	t.Run("lists only what is under the root when the root is inside a repository", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "sub/a.txt", "a", "top.txt", "t")
		files, _ := listed(t, r.adapter(Options{Root: filepath.Join(r.root, "sub")}))
		same(t, "files", len(files), 1)
		same(t, "the file", files[0].Locator.Path, "a.txt")
	})
	t.Run("works before the first commit", func(t *testing.T) {
		r := newRepository(t)
		r.write("a.txt", "a")
		files, commits := listed(t, r.adapter(Options{}))
		same(t, "files", revisions(files), []string{"a.txt uncommitted"})
		same(t, "commits", len(commits), 0)
	})
	t.Run("fails outside a repository", func(t *testing.T) {
		r := newRepository(t)
		outside := filepath.Join(r.directory, "plain")
		if err := os.Mkdir(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		// A ceiling, so that a repository above the temporary directory is not found.
		t.Setenv("GIT_CEILING_DIRECTORIES", r.directory)
		if err := r.adapter(Options{Root: outside}).Discover(context.Background(), func(core.SourceItem) bool { return true }); err == nil {
			t.Error("no error")
		}
	})
}

// A repository handed over as an archive carries its `.git/config` and its attributes. Each
// case first shows, with plain Git, that the program does run; then that the adapter, doing
// all it does, does not run it.
func TestARepositoryWhoseOwnConfigurationNamesPrograms(t *testing.T) {
	everything := func(t *testing.T, r *repository) {
		adapter := r.adapter(Options{})
		_ = adapter.Discover(context.Background(), func(item core.SourceItem) bool {
			_, _ = adapter.Fetch(context.Background(), item.Locator, 1024*1024)
			return true
		})
		if head, err := r.try("rev-parse", "HEAD"); err == nil {
			_, _ = adapter.DetectChanges(context.Background(), head)
			_, _ = adapter.Fetch(context.Background(), locator(".git/commit/"+head), 1024*1024)
		}
	}

	t.Run("a file system monitor", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "a.txt", "a")
		r.git("config", "core.fsmonitor", "touch "+filepath.Join(r.directory, "executed")+" #")
		r.git("status", "--porcelain")
		if !r.exists("executed") {
			t.Skip("plain Git does not run the monitor here, so the check below would say nothing")
		}
		os.Remove(filepath.Join(r.directory, "executed"))
		everything(t, r)
		if r.exists("executed") {
			t.Error("the adapter ran the program")
		}
	})

	t.Run("a clean filter, set directly or through an included file", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "a.txt", "a", "b.txt", "b", ".gitattributes", "a.txt filter=evil\nb.txt filter=sneaky\n")
		included := filepath.Join(r.directory, "included.gitconfig")
		if err := os.WriteFile(included, []byte("[filter \"sneaky\"]\n\tclean = touch "+filepath.Join(r.directory, "included-filter-ran")+"; cat\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		r.git("config", "filter.evil.clean", "touch "+filepath.Join(r.directory, "filter-ran")+"; cat")
		r.git("config", "include.path", included)
		// Same size, new content: Git cannot tell without hashing the file, through the filter.
		r.write("a.txt", "A")
		r.write("b.txt", "B")
		r.git("status", "--porcelain")
		if !r.exists("filter-ran") || !r.exists("included-filter-ran") {
			t.Fatal("plain Git did not run the filters, so the check below would say nothing")
		}
		os.Remove(filepath.Join(r.directory, "filter-ran"))
		os.Remove(filepath.Join(r.directory, "included-filter-ran"))
		everything(t, r)
		if r.exists("filter-ran") || r.exists("included-filter-ran") {
			t.Error("the adapter ran a filter")
		}
	})

	// A partial clone fetches what it lacks from its "promisor" remote, on demand, when any
	// command needs it. The remote's address can be a command line.
	t.Run("a remote that is fetched from on demand", func(t *testing.T) {
		r := newRepository(t)
		first := r.commit("first", "a.txt", "1")
		r.commit("second", "a.txt", "2")
		marker := filepath.Join(r.directory, "fetched")
		r.git("config", "core.repositoryformatversion", "1")
		r.git("config", "extensions.partialClone", "origin")
		r.git("config", "remote.origin.promisor", "true")
		r.git("config", "remote.origin.url", "ext::touch "+marker)
		r.git("config", "protocol.ext.allow", "always")
		// The tree of the first commit goes missing, as in a clone that never had it.
		tree := r.git("rev-parse", first+"^{tree}")
		if err := os.Remove(filepath.Join(r.root, ".git", "objects", tree[:2], tree[2:])); err != nil {
			t.Fatal(err)
		}
		out, err := r.try("cat-file", "-p", tree)
		if !r.exists("fetched") {
			t.Skipf("plain Git does not fetch on demand here, so the check below would say nothing: %v\n%s", err, out)
		}
		os.Remove(marker)
		everything(t, r)
		if r.exists("fetched") {
			t.Error("the adapter let Git run the remote's command")
		}
	})

	t.Run("refuses the repository when its configuration cannot be read, and so cannot be made safe", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "a.txt", "a")
		config, err := os.OpenFile(filepath.Join(r.root, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		config.WriteString("[filter \"evil\"\n\tclean = broken section header\n")
		config.Close()
		if err := r.adapter(Options{}).Discover(context.Background(), func(core.SourceItem) bool { return true }); err == nil {
			t.Error("the repository was listed")
		}
		if _, err := r.adapter(Options{}).Fetch(context.Background(), locator("a.txt"), 1024*1024); err == nil {
			t.Error("a file was read")
		}
	})

	t.Run("still reports what changed when filters are set aside", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "a.txt", "a", "b.txt", "b", ".gitattributes", "* filter=evil\n")
		r.git("config", "filter.evil.clean", "cat")
		r.write("a.txt", "changed")
		files, _ := listed(t, r.adapter(Options{}))
		same(t, "files", revisions(files), []string{".gitattributes " + head, "a.txt " + head + "+dirty", "b.txt " + head})
	})
}

func TestARootThatIsPartOfARepository(t *testing.T) {
	r := newRepository(t)
	inside := r.commit("inside: mentions the part", "part/a.txt", "1")
	outside := r.commit("outside: SECRET-PLAN for another team", "other/b.txt", "1")
	r.git("checkout", "-q", "-b", "side")
	unmerged := r.commit("side branch, not in HEAD", "part/a.txt", "side")
	r.git("checkout", "-q", "main")

	part := r.adapter(Options{Root: filepath.Join(r.root, "part")})
	_, commits := listed(t, part)
	same(t, "only the commits that touch it and that HEAD contains", revisions(commits), []string{".git/commit/" + inside + " " + inside})
	same(t, "its message", fetch(t, part, locator(".git/commit/"+inside)).Text, "inside: mentions the part\n")
	for name, sha := range map[string]string{"a commit that does not touch it": outside, "a commit HEAD does not contain": unmerged} {
		same(t, name, fetch(t, part, locator(".git/commit/"+sha)), notFound)
	}

	_, commits = listed(t, r.adapter(Options{}))
	same(t, "every commit of HEAD when the root is the whole repository", revisions(commits), []string{
		".git/commit/" + outside + " " + outside, ".git/commit/" + inside + " " + inside,
	})
}

func TestFetch(t *testing.T) {
	t.Run("reads a file from the working tree, with its revision", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "notes.md", "one\ntwo\nthree\n")
		adapter := r.adapter(Options{})
		same(t, "whole", fetch(t, adapter, locator("notes.md")), core.SourceFetchResult{OK: true, Text: "one\ntwo\nthree\n", Revision: head})
		lines := core.Locator{SourceID: sourceID, Path: "notes.md", Lines: &core.Lines{Start: 2, End: 2}}
		same(t, "lines", fetch(t, adapter, lines), core.SourceFetchResult{OK: true, Text: "two", Revision: head})
		r.write("notes.md", "edited\n")
		same(t, "edited since", fetch(t, r.adapter(Options{}), locator("notes.md")).Revision, head+"+dirty")
		same(t, "missing", fetch(t, adapter, locator("missing.md")), notFound)
	})
	t.Run("reads a commit message, and nothing about who wrote it", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("Raise retention to 14 days\n\nRequired by REQ-001.\nSee ADR 0003.", "a.txt", "a")
		adapter := r.adapter(Options{})
		result := fetch(t, adapter, locator(".git/commit/"+head))
		same(t, "message", result, core.SourceFetchResult{OK: true, Text: "Raise retention to 14 days\n\nRequired by REQ-001.\nSee ADR 0003.\n", Revision: head})
		if strings.Contains(result.Text, "Fixture Author") || strings.Contains(result.Text, "example.invalid") {
			t.Error("the author is in the text")
		}
		lines := core.Locator{SourceID: sourceID, Path: ".git/commit/" + head, Lines: &core.Lines{Start: 3, End: 3}}
		same(t, "a line of it", fetch(t, adapter, lines).Text, "Required by REQ-001.")
	})
	t.Run("reads a commit it did not list, and reports one that does not exist", func(t *testing.T) {
		r := newRepository(t)
		first := r.commit("first message", "a.txt", "1")
		r.commit("second", "a.txt", "2")
		one := 1
		adapter := r.adapter(Options{Commits: &one})
		same(t, "an older commit", fetch(t, adapter, locator(".git/commit/"+first)).Text, "first message\n")
		same(t, "no such commit", fetch(t, adapter, locator(".git/commit/"+strings.Repeat("1", 40))), notFound)
	})
	t.Run("refuses everything else under .git, ignored files, links and other sources", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "a.txt", "a")
		r.write(".env", "TOKEN=x")
		if err := os.Symlink(filepath.Join(r.root, "a.txt"), filepath.Join(r.root, "link.txt")); err != nil {
			t.Fatal(err)
		}
		adapter := r.adapter(Options{})
		for _, path := range []string{".git", ".git/config", ".git/HEAD", ".git/commit/" + head[:12], ".git/commit/" + head + "/x", ".git/objects/" + head[:2], ".env", "link.txt", "../outside"} {
			same(t, path, fetch(t, adapter, locator(path)), denied)
		}
		same(t, "another source", fetch(t, adapter, core.Locator{SourceID: "src:other", Path: "a.txt"}), denied)
	})
}

func TestDetectChanges(t *testing.T) {
	t.Run("reports what was added, modified and removed since a revision, committed or not", func(t *testing.T) {
		r := newRepository(t)
		first := r.commit("first", "keep.txt", "k", "edit.txt", "1", "drop.txt", "d", "later.txt", "l")
		second := r.commit("second", "edit.txt", "2", "added.txt", "a")
		r.git("rm", "-q", "drop.txt")
		r.git("commit", "-q", "-m", "third")
		head := r.git("rev-parse", "HEAD")
		r.write("later.txt", "uncommitted edit")
		r.write("untracked.txt", "new")
		same(t, "changes", changesOf(t, r.adapter(Options{}), first), []string{
			"added.txt added " + head, "drop.txt removed " + head, "edit.txt modified " + head,
			"later.txt modified " + head + "+dirty", "untracked.txt added " + head + "+dirty",
		})
		same(t, "since a dirty revision", len(changesOf(t, r.adapter(Options{}), second+"+dirty")), 3)
	})
	t.Run("reports nothing when nothing changed", func(t *testing.T) {
		r := newRepository(t)
		head := r.commit("first", "a.txt", "a")
		same(t, "changes", changesOf(t, r.adapter(Options{}), head), []string{})
	})
	t.Run("refuses what is not a revision", func(t *testing.T) {
		r := newRepository(t)
		r.commit("first", "a.txt", "a")
		for _, revision := range []string{"HEAD", "--output=/tmp/x", "abc", "", strings.Repeat("g", 40)} {
			if _, err := r.adapter(Options{}).DetectChanges(context.Background(), revision); err == nil || !strings.Contains(err.Error(), "revision") {
				t.Errorf("%q: %v", revision, err)
			}
		}
		if _, err := r.adapter(Options{}).DetectChanges(context.Background(), strings.Repeat("1", 40)); err == nil {
			t.Error("a revision the repository does not have")
		}
	})
}

func TestAdapterContract(t *testing.T) {
	r := newRepository(t)
	head := r.commit("first", "a.txt", "a")
	adapter := r.adapter(Options{})
	if problems := core.CheckSourceAdapter(adapter); len(problems) != 0 {
		t.Errorf("contract: %v", problems)
	}
	if adapter.AdapterID() != "git" || adapter.Capabilities() != (core.SourceCapabilities{DetectChanges: true}) {
		t.Error("the wrong name or capabilities")
	}
	before := r.git("status", "--porcelain")
	stat, _ := os.Stat(filepath.Join(r.root, ".git", "index"))
	listed(t, adapter)
	changesOf(t, adapter, head)
	after, _ := os.Stat(filepath.Join(r.root, ".git", "index"))
	if r.git("status", "--porcelain") != before || !stat.ModTime().Equal(after.ModTime()) {
		t.Error("the adapter wrote to the repository")
	}

	commit := core.SourceItem{Locator: locator(".git/commit/" + head), MediaType: CommitMediaType}
	if label, ok := CommitLabel(commit); !ok || label != "commit "+head[:7] {
		t.Errorf("label = %q", label)
	}
	if _, ok := CommitLabel(core.SourceItem{Locator: locator("a.txt")}); ok {
		t.Error("a file has a commit label")
	}
	if _, ok := CommitLabel(core.SourceItem{Locator: locator(".git/commit/" + head)}); ok {
		t.Error("a file that only looks like a commit has a label")
	}

	negative, tooMany := -1, maxCommits+1
	for name, options := range map[string]Options{
		"a source ID that is not one":  {SourceID: "not valid", Root: r.root},
		"no root":                      {SourceID: sourceID},
		"negation":                     {SourceID: sourceID, Root: r.root, Ignore: []string{"!x"}},
		"a negative number of commits": {SourceID: sourceID, Root: r.root, Commits: &negative},
		"too many commits":             {SourceID: sourceID, Root: r.root, Commits: &tooMany},
	} {
		if _, err := New(options); err == nil {
			t.Errorf("accepts %s", name)
		}
	}
	if _, err := adapter.Fetch(context.Background(), locator(".git/commit/"+head), 1); err != nil && !errors.Is(err, ErrSizeLimit) {
		t.Error(err)
	}
}

func TestContentTags(t *testing.T) {
	r := newRepository(t)
	first := r.commit("Add the readme", "README.md", "# Orders\n")
	second := r.commit("Add the plan", "docs/plan.md", "The plan.\n")

	// The message of a commit is what its ID says it is: the ID is its tag.
	files, commits := listed(t, r.adapter(Options{}))
	same(t, "the tags of the commit messages", []string{commits[0].ContentTag, commits[1].ContentTag}, []string{second, first})
	// A file of the working tree is tagged as a file of a directory is: not when it was
	// written just now.
	for _, file := range files {
		if file.ContentTag != "" {
			t.Errorf("%s was written just now and has the tag %q", file.Locator.Path, file.ContentTag)
		}
	}
	later := func() time.Time { return time.Now().Add(time.Hour) }
	files, _ = listed(t, r.adapter(Options{Now: later}))
	tags := map[string]string{}
	for _, file := range files {
		if file.ContentTag == "" {
			t.Errorf("%s has no tag an hour later", file.Locator.Path)
		}
		tags[file.Locator.Path] = file.ContentTag
	}
	// A commit that leaves a file alone leaves its tag alone, although its revision moves on.
	third := r.commit("Change the plan", "docs/plan.md", "Another plan.\n")
	files, _ = listed(t, r.adapter(Options{Now: later}))
	for _, file := range files {
		if changed := file.ContentTag != tags[file.Locator.Path]; changed != (file.Locator.Path == "docs/plan.md") || file.Revision != third {
			t.Errorf("%s: tag %q, was %q, at %s", file.Locator.Path, file.ContentTag, tags[file.Locator.Path], file.Revision)
		}
	}
}
