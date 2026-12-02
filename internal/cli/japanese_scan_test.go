package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/toshipon/context-atlas/internal/paritytest"
	"github.com/toshipon/context-atlas/internal/query"
)

// What the command line says in its own voice is written in the Go files of this package, as
// string literals; what a source or an extractor wrote is not. A line printed with `--lang ja`
// that still holds four words in a row of those literals is English the command line left in
// it (ADR 0070). What is code in a line (an option, a path, an ID, a quoted command, the name
// of a command after "atlas") is not words, and a line that lists a record says what the
// record says.

var (
	ownEnglishOnce sync.Once
	ownEnglish     map[string]bool
	wordRun        = regexp.MustCompile(`[A-Za-z][a-z']*(?: [A-Za-z][a-z']*)+`)
	// A line that lists a record starts with its ID: what follows is what the record says.
	listedRecord = regexp.MustCompile(`^\s*[a-z][a-z0-9_-]*:\S`)
	codeLike     = regexp.MustCompile(`"[^"]*"|` + "`[^`]*`" + `|<[^>]*>|\[[^\]]*\]|--\S+|\S*[0-9]\S*|\S*\w[:/._=|@#-]\w\S*|\batlas(?: [a-z]+){1,2}\b`)
)

// shingles are the runs of four words of a text, in lower case, code left out.
func shingles(text string) []string {
	var out []string
	for _, run := range wordRun.FindAllString(codeLike.ReplaceAllString(text, " | "), -1) {
		words := strings.Fields(strings.ToLower(run))
		for i := 0; i+4 <= len(words); i++ {
			out = append(out, strings.Join(words[i:i+4], " "))
		}
	}
	return out
}

// theCommandLinesEnglish is every run of four words of the string literals of this package.
func theCommandLinesEnglish(t *testing.T) map[string]bool {
	ownEnglishOnce.Do(func() {
		ownEnglish = map[string]bool{}
		files, _ := filepath.Glob("*.go")
		set := token.NewFileSet()
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parser.ParseFile(set, file, source, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					if text, err := strconv.Unquote(literal.Value); err == nil {
						for _, shingle := range shingles(text) {
							ownEnglish[shingle] = true
						}
					}
				}
				return true
			})
		}
	})
	return ownEnglish
}

// englishLeft is the first run of four words of the command line's own English in a line, or
// empty.
func englishLeft(t *testing.T, line string) string {
	own := theCommandLinesEnglish(t)
	if listedRecord.MatchString(line) {
		return ""
	}
	for _, shingle := range shingles(line) {
		if own[shingle] {
			return shingle
		}
	}
	return ""
}

// leftInEnglish collects the lines of a run in Japanese that kept English of the command line,
// by their shape, outside the blocks of data.
type leftInEnglish map[string]string

func (left leftInEnglish) scan(t *testing.T, where, text string) {
	inBlock := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case line == query.DataOpen || line == query.DataClose:
			inBlock = line == query.DataOpen
		case !inBlock:
			if words := englishLeft(t, line); words != "" {
				shape := regexp.MustCompile(`\d+`).ReplaceAllString(line, "N")
				if _, seen := left[shape]; !seen {
					left[shape] = where + " (" + words + ")"
				}
			}
		}
	}
}

func (left leftInEnglish) report(t *testing.T) {
	shapes := make([]string, 0, len(left))
	for shape := range left {
		shapes = append(shapes, shape)
	}
	sort.Strings(shapes)
	for _, shape := range shapes {
		t.Errorf("left in English: %.160s\n    by %s", shape, left[shape])
	}
}

func TestTheDetectorOfEnglishLeftInJapanese(t *testing.T) {
	for line, want := range map[string]bool{
		"Since the index was built: 0 documents changed, 0 added, 0 removed":   true,
		"インデックスはソースと一致しています。":                                                  false,
		"  回答するには：atlas quiz answer q:claim:1 <a|b|c|d>":                       false,
		"エラー: No source may be sent to a model.":                               true,
		"  decision:adr-0001 [confirmed_fact] Use the database of the project": false,
		"Root directory of the source.":                                        false,
		"  標準入出力の Model Context Protocol で、インデックスを提供する":                        false,
	} {
		if got := englishLeft(t, line) != ""; got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// The commands the recorded scenarios do not run, in Japanese, on a project in Japanese whose
// sources opted in: nothing the command line says of its own is left in English.
func TestNothingTheCommandLineSaysIsLeftInEnglish(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Project files","agentExtraction":true,"agentAccess":true,"features":true,"sections":true}]}`)
	copyTree(t, filepath.Join(paritytest.Root(), "examples", "synthetic-japanese-project", "source"), p.directory)
	p.catalog = BuiltInDomains
	english := leftInEnglish{}
	run := func(argv ...string) {
		t.Helper()
		_, stdout, stderr := p.atlas(argv...)
		english.scan(t, strings.Join(argv, " "), stderr+"\n"+stdout)
	}
	run("--lang", "ja", "doctor")
	run("index", "--lang", "ja")
	run("index", "--lang", "ja")
	p.write("docs/新しいメモ.md", "# メモ\n\n受注データベースのメモ。\n")
	run("status", "--changes", "--lang", "ja")
	run("status", "--verify", "--lang", "ja")
	run("index", "--lang", "ja")
	run("search", "受注", "--lang", "ja")
	run("context", "受注データベースはなぜ RDS か", "--lang", "ja")
	run("features", "--lang", "ja")
	run("summarize", "--provider", "fake", "--dry-run", "--lang", "ja")
	run("summarize", "--provider", "fake", "--lang", "ja")
	run("summarize", "--provider", "fake", "--dry-run", "--report", "approval.md", "--lang", "ja")
	run("summarize", "--provider", "fake", "--report", "approval.md", "--lang", "ja")
	run("ask", "--provider", "fake", "--dry-run", "受注データベースは何を使うか", "--report", "ask.md", "--lang", "ja")
	run("ask", "--provider", "fake", "--dry-run", "--lang", "ja")
	run("summarize", "--lang", "ja")
	run("ask", "--provider", "fake", "受注データベースは何を使うか", "--lang", "ja")
	run("quiz", "--lang", "ja", "--limit", "2")
	run("quiz", "progress", "--lang", "ja")
	run("doctor", "--lang", "ja")
	run("explore", "--lang", "ja")
	// What the interviews of 2026-11-30 saw in English (ADR 0096).
	run("projects", "add", "projA", "--lang", "ja")
	run("export", "--format", "feature-map", "--confirmed-only", "--out", "map.md", "--lang", "ja")
	run("export", "--format", "drawio", "--out", "atlas.drawio", "--lang", "ja")
	run("export", "--format", "drawio", "--level", "resources", "--out", "atlas.drawio", "--lang", "ja")
	run("export", "--format", "wiki", "--out", "wiki", "--lang", "ja")
	run("export", "--format", "feature-map", "--out", "map.md", "--lang", "ja")
	run("serve", "--provider", "fake", "--port", "70000", "--lang", "ja")
	run("init", "--help", "--lang", "ja")
	// A source that did not opt in.
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Project files"}]}`)
	run("summarize", "--provider", "fake", "--lang", "ja")
	run("ask", "--provider", "fake", "受注", "--lang", "ja")
	english.report(t)
}

// The options of every command may come before its name as well as after it (ADR 0070):
// `atlas --lang ja doctor` was taken for a command named "ja".
func TestTheOptionsOfEveryCommandComeBeforeOrAfterIt(t *testing.T) {
	p := indexed(t, "")
	// Run elsewhere, so that --dir has to name the project.
	elsewhere := &testProject{t: t, directory: t.TempDir(), now: testNow, build: p.build}
	for _, argv := range [][]string{
		{"--lang", "ja", "doctor", "--dir", p.directory},
		{"doctor", "--lang", "ja", "--dir", p.directory},
		{"--json", "doctor", "--dir", p.directory},
		{"--dir", p.directory, "--lang", "en", "status"},
		{"--lang=ja", "--dir", p.directory, "search", "Alpha"},
	} {
		if code, stdout, stderr := elsewhere.atlas(argv...); code != 0 {
			t.Errorf("atlas %s: exit %d\n%s%s", strings.Join(argv, " "), code, stdout, stderr)
		}
	}
	// The value of an option is never the name of the command.
	if code, _, stderr := p.atlas("--lang", "ja"); code != exitUsage || !strings.Contains(stderr, "コマンドが指定されていません") {
		t.Errorf("no command: exit %d %s", code, stderr)
	}
}
