package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A configuration is a file in the project, and a project can come from someone else. A source
// whose root is not the project directory or a directory in it would let that file point atlas
// at anything its user can read, so every command that reads the configuration refuses it.

const leaked = "Leaked"

// roots makes a project and a directory next to it that is not part of it. The directory holds
// a file an extractor would read.
func roots(t *testing.T) (project *testProject, elsewhere string) {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	elsewhere = filepath.Join(parent, "elsewhere")
	for path, text := range map[string]string{
		"a.notes":       "entity component:leak " + leaked,
		"inner/b.notes": "entity component:inner " + leaked,
	} {
		file := filepath.Join(elsewhere, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project = &testProject{t: t, directory: filepath.Join(parent, "project"), now: testNow}
	project.write("sub/a.notes", "entity component:a Alpha")
	project.write("..dots/d.notes", "entity component:d Delta")
	return project, elsewhere
}

func (p *testProject) link(target, name string) {
	p.t.Helper()
	if err := os.Symlink(target, filepath.Join(p.directory, name)); err != nil {
		p.t.Fatal(err)
	}
}

func sourceAt(root, more string) string {
	return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"x","root":` + jsonx.Stringify(root, 0) + more + `}]}`
}

func TestASourceOutsideTheProjectIsRefused(t *testing.T) {
	cases := []struct {
		name string
		// Returns the root to configure, after putting any links in place.
		root func(p *testProject, elsewhere string) string
	}{
		{"an absolute path", func(_ *testProject, elsewhere string) string { return elsewhere }},
		{"the directory above", func(*testProject, string) string { return ".." }},
		{"a path that climbs", func(*testProject, string) string { return "../elsewhere" }},
		{"a path that goes in and climbs out", func(*testProject, string) string { return "sub/../../elsewhere" }},
		{"a path that climbs far above the root of the file system", func(*testProject, string) string {
			return strings.Repeat("../", 64) + "etc"
		}},
		{"a link in the project to a directory outside", func(p *testProject, elsewhere string) string {
			p.link(elsewhere, "link")
			return "link"
		}},
		{"a relative link in the project to a directory outside", func(p *testProject, _ string) string {
			p.link(filepath.Join("..", "elsewhere"), "link")
			return "link"
		}},
		{"a directory beneath such a link", func(p *testProject, elsewhere string) string {
			p.link(elsewhere, "link")
			return "link/inner"
		}},
		{"a directory that does not exist yet beneath such a link", func(p *testProject, elsewhere string) string {
			p.link(elsewhere, "link")
			return "link/later"
		}},
		{"a link to a link to a directory outside", func(p *testProject, elsewhere string) string {
			p.link(elsewhere, "second")
			p.link("second", "first")
			return "first"
		}},
		{"a link whose target does not exist yet", func(p *testProject, elsewhere string) string {
			p.link(filepath.Join(elsewhere, "later"), "dangling")
			return "dangling"
		}},
		{"a link inside a directory of the project", func(p *testProject, elsewhere string) string {
			p.link(elsewhere, filepath.Join("sub", "link"))
			return "sub/link"
		}},
	}
	commands := [][]string{
		{"index"}, {"status"}, {"status", "--verify"}, {"search", "leak"}, {"inspect", "component:leak"},
		{"context", "leak", "--evidence-text"}, {"impact", "component:leak"},
		{"explore", "--evidence-text"}, {"export", "--out", "out.html", "--evidence-text"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, elsewhere := roots(t)
			p.write(".atlas/config.json", sourceAt(c.root(p, elsewhere), `,"agentAccess":true`))
			for _, argv := range commands {
				code, stdout, stderr := p.atlas(append(argv, "--json")...)
				output, err := jsonx.Parse(stdout)
				if err != nil {
					t.Fatalf("atlas %v printed %q", argv, stdout)
				}
				if code != 1 || at(output, "error.code") != "source_outside_project" {
					t.Errorf("atlas %v: exit %d, %s", argv, code, stdout)
				}
				if message, _ := at(output, "error.message").(string); !strings.Contains(message, "src:repo") {
					t.Errorf("atlas %v: the message does not name the source: %q", argv, message)
				}
				if printed := stdout + stderr; strings.Contains(printed, leaked) || strings.Contains(printed, elsewhere) {
					t.Errorf("atlas %v printed text or the place of what is outside: %s", argv, printed)
				}
			}
			for _, written := range []string{".atlas/atlas-index.json", ".atlas/explorer.html", "out.html"} {
				if _, err := os.Lstat(filepath.Join(p.directory, filepath.FromSlash(written))); err == nil {
					t.Errorf("%s was written", written)
				}
			}
			_, text, complaint := p.atlas("index")
			if text != "" || !strings.Contains(complaint, "not the project directory or a directory in it") {
				t.Errorf("for people: %q %q", text, complaint)
			}
		})
	}
}

func TestOneSourceOutsideRefusesTheWholeConfiguration(t *testing.T) {
	p, _ := roots(t)
	source := func(id, adapter, root string) string {
		return `{"id":"` + id + `","adapter":"` + adapter + `","description":"x","root":"` + root + `"}`
	}
	p.write(".atlas/config.json", `{"version":1,"sources":[`+source("src:in", "filesystem", "sub")+`,`+source("src:out", "filesystem", "../elsewhere")+`,`+source("src:git", "git", "..")+`]}`)
	code, output := p.json("index")
	message, _ := at(output, "error.message").(string)
	if code != 1 || at(output, "error.code") != "source_outside_project" || !strings.Contains(message, "src:out, src:git") || strings.Contains(message, "src:in") {
		t.Errorf("exit %d: %v", code, output)
	}
	if _, err := os.Lstat(filepath.Join(p.directory, ".atlas", "atlas-index.json")); err == nil {
		t.Error("the source inside was indexed although the configuration is refused")
	}
}

func TestASourceInsideTheProjectIsRead(t *testing.T) {
	cases := []struct {
		name string
		root func(p *testProject) string
	}{
		{"the project directory", func(*testProject) string { return "." }},
		{"a directory in it", func(*testProject) string { return "sub" }},
		{"a path that leaves a directory and stays in the project", func(*testProject) string { return "sub/../sub" }},
		{"an absolute path in the project", func(p *testProject) string { return filepath.Join(p.directory, "sub") }},
		{"a path that climbs out and comes back in", func(*testProject) string { return "../project/sub" }},
		{"a directory whose name starts with two dots", func(*testProject) string { return "..dots" }},
		{"a link to a directory in the project", func(p *testProject) string {
			p.link(filepath.Join(p.directory, "sub"), "alias")
			return "alias"
		}},
		{"a relative link to a directory in the project", func(p *testProject) string {
			p.link("sub", "alias")
			return "alias"
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _ := roots(t)
			p.write(".atlas/config.json", sourceAt(c.root(p), ""))
			code, output := p.json("index")
			if code != 0 || at(output, "records.entities") == 0.0 || at(output, "records.entities") == nil {
				t.Errorf("exit %d: %v", code, output)
			}
		})
	}

	// The project itself reached through a link: what counts is where things are.
	p, _ := roots(t)
	p.write(".atlas/config.json", sourceAt("sub", ""))
	through := filepath.Join(filepath.Dir(p.directory), "through")
	if err := os.Symlink(p.directory, through); err != nil {
		t.Fatal(err)
	}
	var stdout strings.Builder
	code := Main([]string{"index", "--dir", through, "--json"}, IO{
		Cwd: filepath.Dir(p.directory), Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Now: func() string { return testNow }, Catalog: notesCatalog,
	})
	if code != 0 {
		t.Errorf("a project reached through a link: exit %d, %s", code, stdout.String())
	}

	// A root that does not exist is not a root outside: it fails as it did, when it is read.
	missing, _ := roots(t)
	missing.write(".atlas/config.json", sourceAt("no-such-directory", ""))
	if _, output := missing.json("index"); at(output, "error.code") == "source_outside_project" {
		t.Errorf("a root that does not exist: %v", output)
	}
}

func TestAtlasDoctorSaysWhyASourceOutsideTheProjectIsRefused(t *testing.T) {
	p, elsewhere := roots(t)
	p.link(elsewhere, "link")
	p.write(".atlas/config.json", sourceAt("link", `,"agentAccess":true`))
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(p.directory))
	code, output := p.json("doctor")
	found := checks(output)
	reason := found["source-root:src:repo"]
	for _, want := range []string{"failed: ", "not the project directory or a directory in it", "refuse", "agentAccess"} {
		if !strings.Contains(reason, want) {
			t.Errorf("the check lacks %q: %q", want, reason)
		}
	}
	if code != 1 || !strings.HasPrefix(found["config"], "ok") {
		t.Errorf("exit %d, %v", code, found)
	}
	if _, listed := found["source:src:repo"]; listed {
		t.Error("the source was read to see whether it can be listed")
	}
	if printed := jsonx.Stringify(output, 0); strings.Contains(printed, elsewhere) || strings.Contains(printed, leaked) {
		t.Errorf("the output names what is outside: %s", printed)
	}
	_, text, _ := p.atlas("doctor")
	if !strings.Contains(text, "failed  source-root:src:repo  ") {
		t.Errorf("for people:\n%s", text)
	}

	inside := newProject(t, sourceAt("sub", ""), "sub/a.notes", "entity component:a A")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(inside.directory))
	code, output = inside.json("doctor")
	if _, said := checks(output)["source-root:src:repo"]; said || code != 0 {
		t.Errorf("a source inside the project: exit %d, %v", code, checks(output))
	}
}
