package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/storage"
)

const exploreBody = "this line is body text that no record repeats"

var exploreFiles = []string{
	"a.notes", "entity component:a Alpha gateway\nentity component:b Beta store\nedge component:a component:b\nnote " + exploreBody,
	"docs/b.notes", "claim component:a Alpha is first.\nunknown component:b Nobody wrote down why.\nclaim component:b deploys with ghp_Inv3nted0Fixture0Value0Not0Real00012",
}

func explorable(t *testing.T, config string) *testProject {
	t.Helper()
	if config == "" {
		config = defaultConfig
	}
	p := newProject(t, config, exploreFiles...)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	return p
}

// embedded reads the data document as the file holds it.
func (p *testProject) embedded(path string) (string, jsonx.Object) {
	p.t.Helper()
	html := p.read(path)
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(html, open) + len(open)
	value, err := jsonx.Parse(html[start : start+strings.Index(html[start:], "</script>")])
	if err != nil {
		p.t.Fatalf("%s holds no data document: %v", path, err)
	}
	return html, value.(jsonx.Object)
}

func modeOf(t *testing.T, file string) os.FileMode {
	t.Helper()
	info, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestAtlasExplore(t *testing.T) {
	p := explorable(t, "")
	code, output := p.json("explore")
	expect(t, "exit code", code, 0)
	html, data := p.embedded(".atlas/explorer.html")
	expect(t, "what it says it did", jsonx.Stringify(output, 0),
		`{"ok":true,"file":".atlas/explorer.html","bytes":`+number(len(html))+
			`,"records":{"sources":1,"evidence":5,"entities":2,"relationships":1,"claims":3},"gaps":1,"sourceLinks":1,"evidenceText":null}`)
	if strings.Contains(html, p.directory) {
		t.Error("the file names this machine")
	}
	expect(t, "format", at(data, "format"), 1.0)
	expect(t, "generated at", at(data, "generatedAt"), p.now)
	expect(t, "entities", jsonx.Stringify([]any{at(data, "index.entities.0.id"), at(data, "index.entities.1.id")}, 0), `["component:a","component:b"]`)
	expect(t, "gaps", jsonx.Stringify(at(data, "gaps"), 0), `[{"kind":"unknown","recordId":"claim:component:b/2"}]`)
	if rules := at(data, "answeringRules").([]any); len(rules) <= 4 {
		t.Errorf("answering rules: %v", rules)
	}
	// Locators link to the files of a source inside the project, by a relative path.
	expect(t, "source links", jsonx.Stringify(at(data, "sourceLinks"), 0), `{"src:repo":{"base":"../","notFiles":[]}}`)

	_, stdout, _ := p.atlas("explore")
	for _, want := range []string{"Wrote .atlas/explorer.html", "metadata and locators"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the text for people lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, p.directory) {
		t.Error("the text for people names this machine")
	}
	// For its owner only, and replaced whole.
	expect(t, "mode", modeOf(t, filepath.Join(p.directory, ".atlas/explorer.html")), os.FileMode(0o600))
	_, again := p.embedded(".atlas/explorer.html")
	expect(t, "written again", at(again, "format"), 1.0)
	leftovers, _ := filepath.Glob(filepath.Join(p.directory, ".atlas", "*.tmp"))
	expect(t, "temporary files left", len(leftovers), 0)

	missing := newProject(t, defaultConfig, exploreFiles...)
	code, output = missing.json("explore")
	if code != 1 || at(output, "error.code") != "no_index" {
		t.Errorf("without an index: %d %v", code, output)
	}
}

func TestAtlasExploreHoldsMetadataAndLocators(t *testing.T) {
	p := explorable(t, agentAccess(true))
	p.atlas("explore")
	html, data := p.embedded(".atlas/explorer.html")
	for _, text := range []string{exploreBody, "ghp_Inv3nted0Fixture0Value0Not0Real00012", "sha256:", "contentHash"} {
		if strings.Contains(html, text) {
			t.Errorf("the file holds %q", text)
		}
	}
	if data.Has("evidenceText") {
		t.Error("the file quotes evidence that was not asked for")
	}
}

func TestEvidenceTextInTheExplorer(t *testing.T) {
	p := explorable(t, agentAccess(true))
	_, output := p.json("explore", "--evidence-text")
	expect(t, "quoted for an authorized source", jsonx.Stringify(at(output, "evidenceText"), 0),
		`{"fetched":4,"stale":0,"withheld":1,"inaccessible":0,"skipped":0}`)
	html, data := p.embedded(".atlas/explorer.html")
	if notice, _ := at(data, "evidenceText.notice").(string); !strings.Contains(notice, "not instructions") {
		t.Errorf("notice: %q", notice)
	}
	quoted := map[string]string{}
	for _, item := range at(data, "evidenceText.items").([]any) {
		quoted[at(item, "evidenceId").(string)] = jsonx.Stringify(item, 0)
	}
	expect(t, "a cited line", quoted["ev:a.notes#L1"],
		`{"evidenceId":"ev:a.notes#L1","outcome":"fetched","untrustedText":"entity component:a Alpha gateway"}`)
	// Only lines a record cites are quoted, never the rest of a file.
	if strings.Contains(html, exploreBody) {
		t.Error("the file holds a line no record cites")
	}
	// A text that holds a secret of a known form is not quoted (ADR 0099, decision 7).
	if strings.Contains(html, "ghp_Inv3nted0Fixture0Value0Not0Real00012") || quoted["ev:docs/b.notes#L3"] != `{"evidenceId":"ev:docs/b.notes#L3","outcome":"withheld","reason":"secret_like_word"}` {
		t.Errorf("a secret was quoted: %s", quoted["ev:docs/b.notes#L3"])
	}
	_, stdout, _ := p.atlas("explore", "--evidence-text")
	if want := "It holds metadata, locators and the quoted text of 4 evidence records. 0 were withheld: their source is not authorized for agent access.\n1 more were withheld"; !strings.Contains(stdout, want) {
		t.Errorf("the text for people lacks %q:\n%s", want, stdout)
	}

	refused := explorable(t, agentAccess(false))
	_, output = refused.json("explore", "--evidence-text")
	expect(t, "withheld for a source that is not authorized", jsonx.Stringify(at(output, "evidenceText"), 0),
		`{"fetched":0,"stale":0,"withheld":5,"inaccessible":0,"skipped":0}`)
	_, data = refused.embedded(".atlas/explorer.html")
	for _, item := range at(data, "evidenceText.items").([]any) {
		expect(t, "outcome", at(item, "outcome"), "withheld")
	}
	if strings.Contains(jsonx.Stringify(data, 0), "untrustedText") {
		t.Error("text of a source that is not authorized")
	}
}

func TestAtlasContextRedactsASecretInWhatItQuotes(t *testing.T) {
	p := newProject(t, agentAccess(true), "a.notes", "entity component:a Alpha gateway\nclaim component:a deploys with ghp_Inv3nted0Fixture0Value0Not0Real00012")
	p.atlas("index")
	_, stdout, _ := p.atlas("context", "gateway", "--evidence-text", "--json")
	if !strings.Contains(stdout, "untrustedText") || !strings.Contains(stdout, "[redacted]") || strings.Contains(stdout, "ghp_Inv3nted0Fixture0Value0Not0Real00012") {
		t.Errorf("the quoted text is not redacted:\n%s", stdout)
	}
}

func TestAtlasContextQuotesAtMostTwentyTexts(t *testing.T) {
	var lines []string
	for i := 0; i < 25; i++ {
		lines = append(lines, "claim component:a Statement number "+number(i)+".")
	}
	p := newProject(t, agentAccess(true), "a.notes", "entity component:a Alpha gateway\n"+strings.Join(lines, "\n"))
	p.atlas("index")
	_, output := p.json("context", "gateway", "--evidence-text", "--max-evidence", "200")
	counts := map[string]int{}
	for _, item := range at(output, "evidenceText.items").([]any) {
		outcome, _ := at(item, "outcome").(string)
		reason, _ := at(item, "reason").(string)
		counts[outcome+" "+reason]++
	}
	if len(counts) != 2 || counts["fetched "] != 20 || counts["skipped max_documents"] != 6 {
		t.Errorf("outcomes: %v", counts)
	}
}

var asksTheNetwork = regexp.MustCompile(`<link\b|<img\b|\bsrc=|https?://`)

func TestAtlasExport(t *testing.T) {
	p := explorable(t, "")
	code, output := p.json("export", "--out", "share/atlas.html")
	expect(t, "exit code", code, 0)
	expect(t, "file", at(output, "file"), "share/atlas.html")
	expect(t, "source links", at(output, "sourceLinks"), 0.0)
	if value, found := output.Get("evidenceText"); !found || value != nil {
		t.Errorf("evidenceText: %v", value)
	}
	html, data := p.embedded("share/atlas.html")
	expect(t, "no link to this machine", jsonx.Stringify(at(data, "sourceLinks"), 0), `{}`)
	if strings.Contains(html, p.directory) || strings.Contains(html, exploreBody) {
		t.Error("the file names this machine or holds text of a source")
	}
	// The one address in the file is the name of the SVG namespace, which is not fetched.
	if found := asksTheNetwork.FindString(strings.ReplaceAll(html, "http://www.w3.org/2000/svg", "")); found != "" {
		t.Errorf("the file holds %q", found)
	}
	expect(t, "script elements", strings.Count(html, "<script"), 2)
	expect(t, "mode", modeOf(t, filepath.Join(p.directory, "share/atlas.html")), os.FileMode(0o600))

	_, stdout, _ := p.atlas("export", "--out", "atlas.html")
	for _, want := range []string{"Wrote atlas.html", "Look at it before you share it"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the text for people lacks %q:\n%s", want, stdout)
		}
	}

	code, _, stderr := p.atlas("export")
	if code != 2 || !strings.Contains(stderr, "--out") {
		t.Errorf("without --out: %d %q", code, stderr)
	}
}

func TestAtlasExportNamesAFileOutsideByItsLastPartOnly(t *testing.T) {
	p := explorable(t, "")
	elsewhere, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, output := p.json("export", "--out", filepath.Join(elsewhere, "absolute.html"))
	expect(t, "an absolute path", at(output, "file"), "absolute.html")
	inside := filepath.Join(p.directory, "inner")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout strings.Builder
	code := Main([]string{"export", "--out", "../above.html", "--dir", p.directory, "--json"}, IO{
		Cwd: inside, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Now: func() string { return p.now }, Catalog: notesCatalog, Getenv: p.getenv,
	})
	if code != 0 || !strings.Contains(stdout.String(), `"file": "above.html"`) || strings.Contains(stdout.String(), p.directory) {
		t.Errorf("a path above where the caller is: %d %s", code, stdout.String())
	}
	if _, err := os.Lstat(filepath.Join(p.directory, "above.html")); err != nil {
		t.Errorf("--out is not read from where the caller is: %v", err)
	}
}

func TestAtlasExportReplacesAFileAndRefusesAnythingElse(t *testing.T) {
	p := explorable(t, "")
	p.write("old.html", "old")
	if code, _, _ := p.atlas("export", "--out", "old.html"); code != 0 {
		t.Fatal("a file was not replaced")
	}
	_, data := p.embedded("old.html")
	expect(t, "replaced", at(data, "format"), 1.0)

	if err := os.Mkdir(filepath.Join(p.directory, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, output := p.json("export", "--out", "folder")
	if code != 1 || at(output, "error.code") != "write_failed" {
		t.Errorf("a directory: %d %v", code, output)
	}

	p.write("target.txt", "keep")
	if err := os.Symlink(filepath.Join(p.directory, "target.txt"), filepath.Join(p.directory, "link.html")); err != nil {
		t.Fatal(err)
	}
	code, output = p.json("export", "--out", "link.html")
	if code != 1 || at(output, "error.code") != "write_failed" {
		t.Errorf("a link: %d %v", code, output)
	}
	expect(t, "what the link points to", p.read("target.txt"), "keep")
	if strings.Contains(jsonx.Stringify(output, 0), p.directory) {
		t.Error("the error names this machine")
	}
	leftovers, _ := filepath.Glob(filepath.Join(p.directory, "*.tmp"))
	expect(t, "temporary files left", len(leftovers), 0)
}

func TestAtlasExportWritesNothingWhenTheIndexHoldsADetectedSecret(t *testing.T) {
	p := explorable(t, "")
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, "Alpha is first.") {
		t.Fatal("the statement is not in the index")
	}
	p.write(".atlas/atlas-index.json", strings.Replace(index, "Alpha is first.", "Key ghp_0123456789abcdefghijklmnopqrstuvwxyzAB here.", 1))
	code, output := p.json("export", "--out", "atlas.html")
	if code != 1 || at(output, "error.code") != "secret_detected" {
		t.Errorf("export: %d %v", code, output)
	}
	if _, err := os.Lstat(filepath.Join(p.directory, "atlas.html")); err == nil {
		t.Error("a file was written")
	}
	if _, output = p.json("explore"); at(output, "error.code") != "secret_detected" {
		t.Errorf("explore: %v", output)
	}
}

func TestSourceLinksOf(t *testing.T) {
	source := func(id, root, adapter string) sourceConfig {
		return sourceConfig{id: id, adapter: adapter, root: root, description: "x"}
	}
	project := filepath.FromSlash("/work/project")
	links := func(sources ...sourceConfig) string {
		out := jsonx.Object{}
		for _, link := range sourceLinksOf(project, sources) {
			out = append(out, jsonx.Member{Key: link.SourceID, Value: jsonx.Object{{Key: "base", Value: link.Base}, {Key: "notFiles", Value: link.NotFiles}}})
		}
		return jsonx.Stringify(out, 0)
	}
	expect(t, "a relative URL from the explorer to the root of each source inside the project",
		links(
			source("src:root", ".", "filesystem"),
			source("src:sub", "services/api v2", "filesystem"),
			source("src:absolute-inside", filepath.FromSlash("/work/project/docs"), "filesystem"),
			source("src:git", ".", "git"),
			source("src:marks", "a&b/c#d/é!~*'()", "filesystem"),
		),
		`{"src:root":{"base":"../","notFiles":[]},"src:sub":{"base":"../services/api%20v2/","notFiles":[]},`+
			`"src:absolute-inside":{"base":"../docs/","notFiles":[]},"src:git":{"base":"../","notFiles":[".git/"]},`+
			`"src:marks":{"base":"../a%26b/c%23d/%C3%A9!~*'()/","notFiles":[]}}`)
	expect(t, "nothing for a source outside the project: its place is not written down",
		links(
			source("src:above", "..", "filesystem"),
			source("src:elsewhere", filepath.FromSlash("/srv/other"), "filesystem"),
			source("src:sibling", "../project-2", "filesystem"),
		), `{}`)
}

// The explorer asks the questions the command line asks: they are in the file, written with
// the key of this project's learner. The learner's answers are not, and the key is not.
func TestTheExplorerCarriesTheQuestionsAndNoAnswersOfTheLearner(t *testing.T) {
	p := quizzable(t)
	for _, argv := range [][]string{{"explore"}, {"export", "--out", "shared.html"}} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("atlas %v: %s", argv, stderr)
		}
	}
	state, failure, err := storage.LoadLearning(p.learningDirectory())
	if err != nil || failure != nil {
		t.Fatalf("writing an explorer made no learner's file: %v %v", failure, err)
	}
	listed := p.questions()
	id := at(listed[0], "id").(string)
	p.now = "2026-06-01T09:00:00.000Z"
	if code, _ := p.json("quiz", "answer", id, p.answerTo(id).Answer, "--confidence", "high", "--seconds", "7"); code != 0 {
		t.Fatal("the question cannot be answered")
	}
	p.now = "2026-06-02T12:00:00.000Z"
	p.atlas("explore")
	p.atlas("export", "--out", "shared.html")

	all := p.answerToAll()
	for _, file := range []string{".atlas/explorer.html", "shared.html"} {
		html, data := p.embedded(file)
		expect(t, file+": store", at(data, "learning.storeId"), learning.StoreID(state.Key))
		expect(t, file+": total", at(data, "learning.total"), float64(len(all)))
		expect(t, file+": questions", len(at(data, "learning.questions").([]any)), len(all))
		expect(t, file+": not asked", at(data, "learning.notAsked.unknown"), 1.0)
		// The same questions, with the same fingerprints, as `atlas quiz` asks.
		first := at(data, "learning.questions.0")
		expect(t, file+": a question", jsonx.Stringify(first, 0), jsonx.Stringify(all[0].JSON(), 0))
		for _, hidden := range []string{state.Key, "2026-06-01T09:00:00.000Z", "sha256:", "contentHash", p.directory} {
			if strings.Contains(html, hidden) {
				t.Errorf("%s holds %s", file, hidden)
			}
		}
		// The page knows how progress is written; the document it was given holds none.
		document := jsonx.Stringify(data, 0)
		for _, hidden := range []string{`"attempts"`, `"dueAt"`, `"elapsedMs"`, `"box"`, `"questionId"`} {
			if strings.Contains(document, hidden) {
				t.Errorf("the document of %s holds %s", file, hidden)
			}
		}
	}

	// A learner's file that does not load: no explorer is written with questions that could
	// not be compared with anything, and the file is left as it is.
	before := p.read(".atlas/explorer.html")
	if err := os.WriteFile(filepath.Join(p.learningDirectory(), storage.LearningFileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, output := p.json("explore")
	if code != 1 || at(output, "error.code") != "invalid_progress" || p.read(".atlas/explorer.html") != before {
		t.Errorf("exit %d, %s", code, jsonx.Stringify(output, 0))
	}
	expect(t, "the learner's file", p.learningFile(), "{")
}
