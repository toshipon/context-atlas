package sourcefs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
)

const sourceID = "src:repo"

type project struct {
	t         *testing.T
	directory string
	root      string
}

func newProject(t *testing.T) *project {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(directory, "project")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return &project{t, directory, root}
}

func (p *project) write(path, text string) {
	p.t.Helper()
	file := filepath.Join(p.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) outside(path, text string) string {
	p.t.Helper()
	file := filepath.Join(p.directory, path)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
	return file
}

func (p *project) link(target, name string) {
	p.t.Helper()
	if err := os.Symlink(target, filepath.Join(p.root, name)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) adapter(options Options) *Adapter {
	p.t.Helper()
	options.SourceID = sourceID
	if options.Root == "" {
		options.Root = p.root
	}
	adapter, err := New(options)
	if err != nil {
		p.t.Fatal(err)
	}
	return adapter
}

func discovered(t *testing.T, adapter *Adapter) []string {
	t.Helper()
	paths := []string{}
	err := adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		paths = append(paths, fmt.Sprintf("%s %s %d", item.Locator.Path, item.Revision, item.SizeBytes))
		if item.Locator.SourceID != sourceID || item.Locator.Lines != nil || item.MediaType != "" {
			t.Errorf("item %+v", item)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func paths(t *testing.T, adapter *Adapter) []string {
	out := []string{}
	for _, line := range discovered(t, adapter) {
		out = append(out, strings.Fields(line)[0])
	}
	return out
}

func locator(path string) core.Locator { return core.Locator{SourceID: sourceID, Path: path} }

func lines(path string, start, end int) core.Locator {
	return core.Locator{SourceID: sourceID, Path: path, Lines: &core.Lines{Start: start, End: end}}
}

const fetchBytes = 1024 * 1024

func fetch(t *testing.T, adapter *Adapter, locator core.Locator) core.SourceFetchResult {
	t.Helper()
	result, err := adapter.Fetch(context.Background(), locator, fetchBytes)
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

func TestDiscover(t *testing.T) {
	t.Run("lists regular files as source-relative paths, in code-unit order, with their size", func(t *testing.T) {
		p := newProject(t)
		p.write("b.txt", "bb")
		p.write("a/z.md", "zzz")
		p.write("a/B.md", "b")
		p.write("README.md", "# hello")
		same(t, "items", discovered(t, p.adapter(Options{})), []string{
			"README.md unversioned 7", "a/B.md unversioned 1", "a/z.md unversioned 3", "b.txt unversioned 2",
		})
	})
	t.Run("never lists version control data, dependencies, local indexes or files that hold secrets", func(t *testing.T) {
		p := newProject(t)
		for _, path := range []string{
			".git/config", ".atlas/atlas-index.json", "node_modules/pkg/index.js", "sub/node_modules/pkg/index.js", ".env",
			"config/.env.production", "keys/server.pem", "infra/terraform.tfstate", "infra/prod.tfvars", "infra/main.tf",
		} {
			p.write(path, "x")
		}
		same(t, "paths", paths(t, p.adapter(Options{})), []string{"infra/main.tf"})
	})
	t.Run("lists the variable files of Terraform only for a source that was told to, and nothing else it never lists", func(t *testing.T) {
		p := newProject(t)
		for _, path := range []string{
			"infra/prod.tfvars", "infra/Terraform.TFVARS", "infra/prod.tfvars.json", "infra/prod.auto.tfvars", "infra/terraform.tfstate", ".env", "keys/server.pem",
			".terraform/x.tfvars", "infra/main.tf",
		} {
			p.write(path, "x")
		}
		same(t, "not told to", paths(t, p.adapter(Options{})), []string{"infra/main.tf"})
		told := p.adapter(Options{VariableFiles: true})
		same(t, "told to", paths(t, told), []string{"infra/Terraform.TFVARS", "infra/main.tf", "infra/prod.auto.tfvars", "infra/prod.tfvars", "infra/prod.tfvars.json"})
		// What is not listed is not read either, by the same rule.
		for path, readable := range map[string]bool{"infra/prod.tfvars": true, "infra/prod.tfvars.json": true, ".env": false} {
			result, err := told.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: path}, 100)
			if err != nil || result.OK != readable {
				t.Errorf("%s: read = %v, %v", path, result.OK, err)
			}
		}
		if result, _ := p.adapter(Options{}).Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "infra/prod.tfvars"}, 100); result.OK {
			t.Error("a variable file is read by a source that was not told to")
		}
	})
	t.Run("applies caller patterns: any depth, anchored, directory-only and wildcards", func(t *testing.T) {
		p := newProject(t)
		for _, path := range []string{
			"dist/out.js", "pkg/dist/out.js", "build/keep.txt", "pkg/build/keep.txt", "docs/a.snap", "docs/deep/b.snap",
			"docs/generated/api/x.md", "docs/guide.md", "tmp",
		} {
			p.write(path, "x")
		}
		adapter := p.adapter(Options{Ignore: []string{"dist/", "/build", "*.snap", "docs/**/api", "tmp/"}})
		same(t, "paths", paths(t, adapter), []string{"docs/guide.md", "pkg/build/keep.txt", "tmp"})
	})
	t.Run("does not follow symbolic links to files or directories", func(t *testing.T) {
		p := newProject(t)
		p.write("real.txt", "real")
		p.link(p.outside("outside.txt", "outside"), "link.txt")
		p.outside("outside-dir/secret.txt", "secret")
		p.link(filepath.Join(p.directory, "outside-dir"), "linked-dir")
		p.link(filepath.Join(p.root, "real.txt"), "inside-link.txt")
		same(t, "paths", paths(t, p.adapter(Options{})), []string{"real.txt"})
	})
	t.Run("does not list a name the index cannot hold", func(t *testing.T) {
		p := newProject(t)
		p.write("ok.txt", "x")
		p.write("tab\there.txt", "x")
		p.write(`back\slash.txt`, "x")
		// Not UTF-8. Some filesystems refuse such a name; then there is nothing to skip.
		_ = os.WriteFile(filepath.Join(p.root, "bad\xff.txt"), []byte("x"), 0o644)
		same(t, "paths", paths(t, p.adapter(Options{})), []string{"ok.txt"})
	})
	t.Run("stops when the caller cancels", func(t *testing.T) {
		p := newProject(t)
		p.write("a.txt", "a")
		p.write("b.txt", "b")
		ctx, cancel := context.WithCancel(context.Background())
		var seen []string
		err := p.adapter(Options{}).Discover(ctx, func(item core.SourceItem) bool {
			seen = append(seen, item.Locator.Path)
			cancel()
			return true
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
		same(t, "seen", seen, []string{"a.txt"})
	})
	t.Run("stops when the caller has seen enough", func(t *testing.T) {
		p := newProject(t)
		p.write("a.txt", "a")
		p.write("b/c.txt", "b")
		count := 0
		if err := p.adapter(Options{}).Discover(context.Background(), func(core.SourceItem) bool { count++; return false }); err != nil || count != 1 {
			t.Errorf("count = %d, err = %v", count, err)
		}
	})
	t.Run("fails when the root is not there", func(t *testing.T) {
		p := newProject(t)
		adapter := p.adapter(Options{Root: filepath.Join(p.directory, "missing")})
		err := adapter.Discover(context.Background(), func(core.SourceItem) bool { return true })
		if core.ReasonOf(err) != core.ReasonNotFound || strings.Contains(err.Error(), p.directory) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("fails when the root may not be read", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads everything")
		}
		p := newProject(t)
		p.write("a.txt", "a")
		if err := os.Chmod(p.root, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p.root, 0o755) })
		err := p.adapter(Options{}).Discover(context.Background(), func(core.SourceItem) bool { return true })
		if core.ReasonOf(err) != core.ReasonPermissionDenied || strings.Contains(err.Error(), p.directory) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("lists the rest of a tree with a directory it may not read, and says which that is", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads everything")
		}
		p := newProject(t)
		p.write("a.txt", "a")
		p.write("closed/b.txt", "b")
		p.write("closed/deeper/c.txt", "c")
		p.write("open/d.txt", "d")
		closed := filepath.Join(p.root, "closed")
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
		var listed []string
		err := p.adapter(Options{}).Discover(context.Background(), func(item core.SourceItem) bool {
			listed = append(listed, item.Locator.Path+" "+item.Unlisted)
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		same(t, "listed", listed, []string{"a.txt ", "closed permission_denied", "open/d.txt "})
	})
}

func TestFetch(t *testing.T) {
	ok := func(text, revision string) core.SourceFetchResult {
		return core.SourceFetchResult{OK: true, Text: text, Revision: revision}
	}
	t.Run("returns the whole text, or only the requested lines", func(t *testing.T) {
		p := newProject(t)
		p.write("notes.md", "one\ntwo\nthree\nfour\n")
		adapter := p.adapter(Options{})
		same(t, "whole", fetch(t, adapter, locator("notes.md")), ok("one\ntwo\nthree\nfour\n", "unversioned"))
		same(t, "lines", fetch(t, adapter, lines("notes.md", 2, 3)), ok("two\nthree", "unversioned"))
	})
	t.Run("reads text as a TextDecoder does", func(t *testing.T) {
		p := newProject(t)
		p.write("bom.md", "\xEF\xBB\xBFtitle\n")
		p.write("latin1.md", "caf\xE9\n")
		adapter := p.adapter(Options{})
		same(t, "byte order mark", fetch(t, adapter, locator("bom.md")).Text, "title\n")
		same(t, "ill-formed", fetch(t, adapter, locator("latin1.md")).Text, "caf\U0000fffd\n")
	})
	t.Run("reports a missing file", func(t *testing.T) {
		p := newProject(t)
		p.write("dir/a.md", "x")
		adapter := p.adapter(Options{})
		same(t, "missing", fetch(t, adapter, locator("missing.md")), notFound)
		same(t, "missing in a directory", fetch(t, adapter, locator("dir/missing.md")), notFound)
		same(t, "beneath a file", fetch(t, adapter, locator("dir/a.md/x")), notFound)
		same(t, "beneath nothing", fetch(t, adapter, locator("nowhere/x/y")), notFound)
	})
	t.Run("finds a file created after the directory was listed", func(t *testing.T) {
		p := newProject(t)
		p.write("a.md", "a")
		adapter := p.adapter(Options{})
		paths(t, adapter)
		p.write("b.md", "b")
		same(t, "new file", fetch(t, adapter, locator("b.md")).Text, "b")
	})
	t.Run("refuses a locator for another source", func(t *testing.T) {
		p := newProject(t)
		p.write("notes.md", "x")
		same(t, "other source", fetch(t, p.adapter(Options{}), core.Locator{SourceID: "src:other", Path: "notes.md"}), denied)
	})
	t.Run("refuses paths that leave the root, however they are written", func(t *testing.T) {
		p := newProject(t)
		outside := p.outside("outside.txt", "outside")
		adapter := p.adapter(Options{})
		for _, path := range []string{"../outside.txt", "a/../../outside.txt", outside, "./x", "a//b", "a/./b", `..\outside.txt`, ""} {
			same(t, path, fetch(t, adapter, locator(path)), denied)
		}
	})
	t.Run("refuses to read through a symbolic link, including a linked directory", func(t *testing.T) {
		p := newProject(t)
		p.write("real.txt", "real")
		p.write("sub/real.txt", "real")
		p.link(p.outside("outside.txt", "outside"), "link.txt")
		p.outside("outside-dir/secret.txt", "secret")
		p.link(filepath.Join(p.directory, "outside-dir"), "linked-dir")
		p.link(filepath.Join(p.root, "real.txt"), "inside-link.txt")
		p.link(filepath.Join(p.root, "sub"), "inside-dir-link")
		p.link("real.txt", "relative-link.txt")
		adapter := p.adapter(Options{})
		for _, path := range []string{"link.txt", "linked-dir/secret.txt", "inside-link.txt", "inside-dir-link/real.txt", "relative-link.txt"} {
			same(t, path, fetch(t, adapter, locator(path)), denied)
		}
	})
	t.Run("refuses a link that took the place of a directory or a file it has read before", func(t *testing.T) {
		p := newProject(t)
		p.write("docs/a.md", "a")
		p.write("docs/b.md", "b")
		p.write(".git/config", "secret")
		p.write("other/a.md", "other")
		adapter := p.adapter(Options{})
		paths(t, adapter)
		same(t, "before", fetch(t, adapter, locator("docs/a.md")).Text, "a")

		// The directory becomes a link to a directory that is ignored, and to one that is not.
		for _, target := range []string{".git", "other"} {
			if err := os.RemoveAll(filepath.Join(p.root, "docs")); err != nil {
				t.Fatal(err)
			}
			p.link(filepath.Join(p.root, target), "docs")
			same(t, "a directory replaced by a link to "+target, fetch(t, adapter, locator("docs/a.md")), denied)
			same(t, "what is behind it", fetch(t, adapter, locator("docs/config")), denied)
		}

		// The file becomes a link.
		if err := os.Remove(filepath.Join(p.root, "other", "a.md")); err != nil {
			t.Fatal(err)
		}
		same(t, "before", fetch(t, adapter, locator("other/a.md")), notFound)
		p.write("other/a.md", "other")
		same(t, "again a file", fetch(t, adapter, locator("other/a.md")).Text, "other")
		if err := os.Remove(filepath.Join(p.root, "other", "a.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(p.root, ".git", "config"), filepath.Join(p.root, "other", "a.md")); err != nil {
			t.Fatal(err)
		}
		same(t, "a file replaced by a link", fetch(t, adapter, locator("other/a.md")), denied)
	})
	t.Run("refuses ignored files even when a locator names them directly", func(t *testing.T) {
		p := newProject(t)
		p.write(".env", "TOKEN=x")
		p.write(".git/config", "x")
		p.write("dist/out.js", "x")
		adapter := p.adapter(Options{Ignore: []string{"dist/"}})
		for _, path := range []string{".env", ".git/config", "dist/out.js", ".ENV", ".Git/config", "DIST/out.js"} {
			same(t, path, fetch(t, adapter, locator(path)), denied)
		}
	})
	t.Run("does not read a file under another spelling of its name", func(t *testing.T) {
		p := newProject(t)
		p.write("Notes.md", "x")
		if _, err := os.Stat(filepath.Join(p.root, "notes.md")); err != nil {
			t.Skip("this filesystem tells the two names apart")
		}
		same(t, "other case", fetch(t, p.adapter(Options{}), locator("notes.md")), denied)
	})
	t.Run("refuses a directory and anything that is not a regular file", func(t *testing.T) {
		p := newProject(t)
		p.write("docs/a.md", "x")
		adapter := p.adapter(Options{})
		same(t, "directory", fetch(t, adapter, locator("docs")), denied)
	})
	t.Run("lists a file over the size limit but does not read it", func(t *testing.T) {
		p := newProject(t)
		p.write("big.txt", strings.Repeat("x", 2000))
		p.write("small.txt", "x")
		adapter := p.adapter(Options{MaxFileBytes: 1000})
		same(t, "listed", discovered(t, adapter), []string{"big.txt unversioned 2000", "small.txt unversioned 1"})
		for _, l := range []core.Locator{locator("big.txt"), lines("big.txt", 1, 1)} {
			if _, err := adapter.Fetch(context.Background(), l, fetchBytes); !errors.Is(err, ErrSizeLimit) {
				t.Errorf("err = %v", err)
			}
		}
	})
	t.Run("refuses a whole document larger than the caller asked for", func(t *testing.T) {
		p := newProject(t)
		p.write("doc.txt", "line one\nline two\n")
		adapter := p.adapter(Options{})
		if _, err := adapter.Fetch(context.Background(), locator("doc.txt"), 10); !errors.Is(err, ErrSizeLimit) {
			t.Errorf("err = %v", err)
		}
		result, err := adapter.Fetch(context.Background(), lines("doc.txt", 2, 2), 10)
		same(t, "a line range of it", result, ok("line two", "unversioned"))
		if err != nil {
			t.Error(err)
		}
	})
	t.Run("works when the root is reached through a symbolic link", func(t *testing.T) {
		p := newProject(t)
		p.write("notes.md", "hello")
		alias := filepath.Join(p.directory, "alias")
		if err := os.Symlink(p.root, alias); err != nil {
			t.Fatal(err)
		}
		adapter := p.adapter(Options{Root: alias})
		same(t, "listed", paths(t, adapter), []string{"notes.md"})
		same(t, "read", fetch(t, adapter, locator("notes.md")).Text, "hello")
	})
	t.Run("denies everything when the root is not there", func(t *testing.T) {
		p := newProject(t)
		same(t, "no root", fetch(t, p.adapter(Options{Root: filepath.Join(p.directory, "missing")}), locator("a")), denied)
	})
}

func TestAdapterContractAndOptions(t *testing.T) {
	p := newProject(t)
	adapter := p.adapter(Options{})
	if problems := core.CheckSourceAdapter(adapter); len(problems) != 0 {
		t.Errorf("contract: %v", problems)
	}
	if adapter.Capabilities() != (core.SourceCapabilities{}) || adapter.AdapterID() != "filesystem" {
		t.Error("claims a capability, or another name")
	}
	p.write("a.txt", "a")
	same(t, "the revision it is given", fetch(t, p.adapter(Options{Revision: "r7"}), locator("a.txt")).Revision, "r7")

	for name, options := range map[string]Options{
		"a source ID that is not one": {SourceID: "not valid", Root: p.root},
		"no root":                     {SourceID: sourceID},
		"negation":                    {SourceID: sourceID, Root: p.root, Ignore: []string{"!keep.txt"}},
		"an empty pattern":            {SourceID: sourceID, Root: p.root, Ignore: []string{""}},
		"a pattern that is too long":  {SourceID: sourceID, Root: p.root, Ignore: []string{strings.Repeat("x", 201)}},
		"too many patterns":           {SourceID: sourceID, Root: p.root, Ignore: make([]string, 501)},
		"a size limit below one":      {SourceID: sourceID, Root: p.root, MaxFileBytes: -1},
		"a size limit above the hard": {SourceID: sourceID, Root: p.root, MaxFileBytes: HardMaxFileBytes + 1},
		"a revision that is too long": {SourceID: sourceID, Root: p.root, Revision: strings.Repeat("r", 201)},
	} {
		if _, err := New(options); err == nil {
			t.Errorf("accepts %s", name)
		}
	}
	if _, err := New(Options{SourceID: sourceID, Root: p.root, Ignore: []string{"!keep.txt"}}); err == nil || !strings.Contains(err.Error(), "negation") {
		t.Errorf("negation: %v", err)
	}
}

func TestSelectLines(t *testing.T) {
	cases := []struct {
		text       string
		start, end int
		want       string
	}{
		{"a\nb\nc\n", 1, 2, "a\nb"},
		{"a\nb\nc", 3, 9, "c"},
		{"a\nb\nc\n", 3, 9, "c\n"},
		{"a\nb\nc\n", 4, 4, ""},
		{"a\nb\nc\n", 5, 6, ""},
		{"a\n\nb", 2, 2, ""},
		{"a\n\nb", 2, 3, "\nb"},
		{"a", 1, 1, "a"},
		{"", 1, 1, ""},
		{"a\r\nb", 1, 1, "a\r"},
	}
	for _, c := range cases {
		// What the reference did: split on line feed, take the range, join.
		parts := strings.Split(c.text, "\n")
		reference := strings.Join(parts[min(c.start-1, len(parts)):min(c.end, len(parts))], "\n")
		if reference != c.want {
			t.Fatalf("the case %q %d-%d is wrong: %q", c.text, c.start, c.end, reference)
		}
		if got := core.SelectLines(c.text, &core.Lines{Start: c.start, End: c.end}); got != c.want {
			t.Errorf("SelectLines(%q, %d-%d) = %q, want %q", c.text, c.start, c.end, got, c.want)
		}
	}
	if got := core.SelectLines("a\nb", nil); got != "a\nb" {
		t.Errorf("no range: %q", got)
	}
}

func TestContentTags(t *testing.T) {
	// A tag says what a file holds without the file being read: its size and when it was last
	// written. A file written too recently for that to be telling has none.
	p := newProject(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	written := func(path, text string, age time.Duration) {
		p.write(path, text)
		when := now.Add(-age)
		if err := os.Chtimes(filepath.Join(p.root, path), when, when); err != nil {
			t.Fatal(err)
		}
	}
	tags := func() map[string]string {
		adapter, err := New(Options{SourceID: sourceID, Root: p.root, Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		err = adapter.Discover(context.Background(), func(item core.SourceItem) bool {
			out[item.Locator.Path] = item.ContentTag
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	written("settled.md", "alpha", time.Hour)
	written("other.md", "alpha", 2*time.Hour)
	written("fresh.md", "alpha", time.Second)
	written("ahead.md", "alpha", -time.Minute)
	first := tags()
	if first["settled.md"] == "" || first["other.md"] == "" {
		t.Fatalf("a file that was written long ago has no tag: %v", first)
	}
	if first["fresh.md"] != "" || first["ahead.md"] != "" {
		t.Errorf("a file written just now, or after now, has a tag: %v", first)
	}
	same(t, "the same again", tags(), first)

	written("settled.md", "alphabet", 30*time.Minute)
	written("other.md", "omega", 2*time.Hour-time.Second)
	second := tags()
	if second["settled.md"] == first["settled.md"] || second["other.md"] == first["other.md"] {
		t.Errorf("a file that was written again kept its tag: %v, then %v", first, second)
	}
	for path, tag := range second {
		if strings.Contains(tag, p.directory) || len(tag) > 64 {
			t.Errorf("the tag of %s: %q", path, tag)
		}
	}
}
