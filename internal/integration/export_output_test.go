package integration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
)

// exportOf runs `atlas index` and then each export on a copy of a fixture, as a reader does,
// with files written into the copy first.
func exportOf(t *testing.T, fixture string, files map[string]string, exports ...[]string) string {
	t.Helper()
	directory := copyFixture(t, fixture, initConfig)
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range append([][]string{{"index"}}, exports...) {
		var errors []string
		code := cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(text string) { errors = append(errors, text) }, Now: func() string { return now },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }})
		if code != 0 {
			t.Fatalf("%s %v: %d %v", fixture, argv, code, errors)
		}
	}
	return directory
}

// Every line of a draw.io file that stands for relationships says them in the value of its cell,
// the text draw.io and every reader of the file shows, and not only in a property of the object
// around it: PR #87 wrote the words in `<object label>` alone, and a reader of the file found
// every line empty. A line of one relationship, or of one of each type, says only the types;
// a line of more says how many.
func TestEveryLineOfADrawingSaysWhatItStandsFor(t *testing.T) {
	edge := regexp.MustCompile(`<object id="([^"]+)" label="([^"]*)"[^>]*atlasIds="([^"]*)">\s*<mxCell( value="([^"]*)")? style="[^"]*" edge="1"`)
	for fixture, files := range map[string]map[string][]string{
		awsFixture:              {"resources.drawio": {"export", "--format", "drawio", "--lang", "ja", "--out", "resources.drawio"}},
		multiEnvironmentFixture: {"components.drawio": {"export", "--format", "drawio", "--lang", "ja", "--out", "components.drawio"}},
	} {
		var exports [][]string
		for _, argv := range files {
			exports = append(exports, argv)
		}
		directory := exportOf(t, fixture, nil, exports...)
		for file := range files {
			text := readText(t, filepath.Join(directory, file))
			lines := edge.FindAllStringSubmatch(text, -1)
			if len(lines) == 0 {
				t.Fatalf("%s/%s: no line", fixture, file)
			}
			for _, line := range lines {
				id, label, value := line[1], line[2], line[5]
				if value == "" || value != label {
					t.Errorf("%s/%s: line %s says %q in its value, its label is %q", fixture, file, id, value, label)
				}
				if count := len(strings.Fields(line[3])); count == 1 && strings.Contains(value, "×") {
					t.Errorf("%s/%s: line %s of one relationship says a count: %q", fixture, file, id, value)
				}
			}
		}
	}
}

// What a wiki writes is Markdown, never HTML escaped: no `&lt;`, `&gt;`, `&amp;` or `&quot;` is
// left in any of its files, whatever the lines it quotes hold. PR #91 left the text outside a span
// of code escaped for HTML. A decision record with `<name>`, `->` and `&amp;` in it is written into
// the AWS fixture, as the documents of context-atlas itself hold them.
func TestNoFileOfAWikiHoldsTextEscapedForHTML(t *testing.T) {
	angled := map[string]string{"docs/adr/0009-angled-words.md": "# ADR 0009: Name an entity <entity-id> in a command\n\nStatus: accepted\nDate: 2026-03-09\n\n" +
		"## Decision\n\nRun `./atlas impact <entity-id>` and read a -> b; a comment on <name> says: <text> & &amp; stays.\n"}
	// A `\&amp;` is what a source wrote, kept as text.
	escaped := regexp.MustCompile(`(^|[^\\])&(lt|gt|amp|quot|#39|#x?[0-9a-fA-F]+);`)
	entries, err := os.ReadDir(examples)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, err := os.Stat(filepath.Join(examples, entry.Name(), "source")); err != nil {
			continue
		}
		var files map[string]string
		if entry.Name() == awsFixture {
			files = angled
		}
		directory := exportOf(t, entry.Name(), files, []string{"export", "--format", "wiki", "--lang", "ja", "--out", "wiki"}, []string{"export", "--format", "wiki", "--lang", "en", "--out", "wiki-en"})
		for _, out := range []string{"wiki", "wiki-en"} {
			pages, _ := filepath.Glob(filepath.Join(directory, out, "*.md"))
			if len(pages) == 0 {
				t.Fatalf("%s: no page in %s", entry.Name(), out)
			}
			for _, file := range pages {
				for n, line := range strings.Split(readText(t, file), "\n") {
					if found := escaped.FindString(line); found != "" {
						t.Errorf("%s/%s/%s:%d holds %s: %s", entry.Name(), out, filepath.Base(file), n+1, found, line)
					}
				}
			}
			if entry.Name() == awsFixture {
				all := ""
				for _, file := range pages {
					all += readText(t, file)
				}
				if !strings.Contains(all, `\<entity-id>`) || !strings.Contains(all, "a -> b") {
					t.Errorf("%s/%s: the decision with <entity-id> is not in the wiki as written", entry.Name(), out)
				}
			}
		}
	}
}
