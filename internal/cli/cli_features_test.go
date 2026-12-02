package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A small project whose documents are named for its features (ADR 0029).
func featuresProject(t *testing.T) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[{"id":"src:docs","adapter":"filesystem","root":".","description":"Docs","features":true}]}`,
		"02_要件定義/アプリ要件_注文要件定義書.md", "# アプリ要件 注文 要件定義書\n\n## 1. 概要\n\n注文を受ける。\n\n## 2. 機能一覧\n\n### 2.1 注文の作成\n\n### 2.2 注文の取消\n\n## 3. 画面\n\n### 3.1 SCR-01 注文画面\n",
		"02_要件定義/API要件_注文要件定義書.md", "# API要件 注文 要件定義書\n\n## 1. API一覧\n\n### 1.1 POST /v1/orders\n",
		"03_設計/アプリ設計_注文設計書.md", "# アプリ設計 注文 設計書\n\n## 1. 概要\n\n注文は queue に入れる。\n",
		"02_要件定義/アプリ要件_配送要件定義書.md", "# アプリ要件 配送 要件定義書\n\n## 1. 概要\n\n配送の状況を見せる。\n",
		"02_要件定義/非機能要件_可用性要件定義書.md", "# 非機能要件 可用性 要件定義書\n\n## 1. 稼働率\n\n99.9%。\n",
	)
}

func TestTheFeaturesAreListedAsTheyAreRecorded(t *testing.T) {
	p := featuresProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "features")
	if code != 0 || at(data, "count") != float64(3) {
		t.Fatalf("exit %d %v", code, data)
	}
	if at(data, "features.0.kind") != "feature" || at(data, "features.2.kind") != "foundation" {
		t.Errorf("features come before foundations: %v", at(data, "features"))
	}
	order := at(data, "features.0")
	if at(order, "name") != "注文" || len(at(order, "entries").([]any)) != 2 || len(at(order, "subFeatures").([]any)) != 2 || len(at(order, "documents").([]any)) != 3 {
		t.Errorf("注文: %v", order)
	}
	if at(order, "entries.0.evidence.0.lines") == nil {
		t.Errorf("an entry point says where it is written: %v", at(order, "entries.0"))
	}
	code, one, _ := p.with(nil, "features", "配送")
	// No design, no entry point, and neither its name nor its headings say what it is (ADR 0031).
	if code != 0 || at(one, "count") != float64(1) || len(at(one, "features.0.notKnown").([]any)) != 3 {
		t.Errorf("one feature: %v", one)
	}
	if code, missing, _ := p.with(nil, "features", "存在しない"); code == 0 || at(missing, "error.code") != "not_found" {
		t.Errorf("exit %d %v", code, missing)
	}
	p.catalog = BuiltInDomains
	_, text, _ := p.atlas("features", "配送")
	if !strings.Contains(text, "Entry points: not recorded") || !strings.Contains(text, "Not known:") {
		t.Errorf("the text says what is not recorded:\n%s", text)
	}
}

func TestTheFeaturesToolReturnsWhatTheCommandPrints(t *testing.T) {
	p := featuresProject(t)
	p.catalog = BuiltInDomains
	p.atlas("index")
	s := p.mcp(BuiltInDomains)
	for _, request := range []struct {
		arguments jsonx.Object
		argv      []string
	}{
		{jsonx.Object{}, []string{"features"}},
		{jsonx.Object{{Key: "name", Value: "注文"}}, []string{"features", "注文"}},
		{jsonx.Object{{Key: "name", Value: "存在しない"}}, []string{"features", "存在しない"}},
	} {
		result := s.call("features", request.arguments)
		code, want := p.printed(request.argv...)
		if (code != 0) != result.isError || jsonx.Stringify(result.data, 0) != jsonx.Stringify(want, 0) {
			t.Errorf("%v: %s, want %s", request.argv, jsonx.Stringify(result.data, 0), jsonx.Stringify(want, 0))
		}
	}
}

// The map is written as Markdown a person can keep in the repository: what they write outside
// the generated block is kept when it is written again.
func TestTheFeatureMapIsWrittenAndWhatAPersonWroteIsKept(t *testing.T) {
	p := featuresProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "export", "--format", "feature-map", "--out", "features", "--lang", "ja")
	if code != 0 || at(data, "features") != float64(3) {
		t.Fatalf("exit %d %v", code, data)
	}
	readme := p.read("features/README.md")
	for _, want := range []string{"# 機能の一覧", "[注文](./1-注文.md)", "## システムの基盤", "[可用性](./3-可用性.md)"} {
		if !strings.Contains(readme, want) {
			t.Errorf("the index lacks %q:\n%s", want, readme)
		}
	}
	order := p.read("features/1-注文.md")
	for _, want := range []string{"# 注文", "## 入口（利用者がたどり着く場所）", "- api: POST /v1/orders — `src:docs 02_要件定義/API要件_注文要件定義書.md:5`", "## 機能の部分", "- 注文の作成", "## メモ"} {
		if !strings.Contains(order, want) {
			t.Errorf("the file of 注文 lacks %q:\n%s", want, order)
		}
	}
	note := "\n人が書いたメモ: 取消は 30 分以内。\n"
	file := filepath.Join(p.directory, "features", "1-注文.md")
	if err := os.WriteFile(file, []byte(order+note), 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("03_設計/アプリ設計_注文設計書.md", "# アプリ設計 注文 設計書\n\n## 1. 概要\n\n注文は queue に入れる。\n\n## 2. 画面\n\n### 2.1 SCR-02 注文確認画面\n")
	p.with(nil, "index")
	p.with(nil, "export", "--format", "feature-map", "--out", "features", "--lang", "ja")
	again := p.read("features/1-注文.md")
	if !strings.Contains(again, "SCR-02 注文確認画面") || !strings.Contains(again, "人が書いたメモ: 取消は 30 分以内。") {
		t.Errorf("written again:\n%s", again)
	}
	p.catalog = BuiltInDomains
	if code, _, _ := p.atlas("export", "--format", "feature-map", "--out", "features", "--evidence-text"); code == 0 {
		t.Error("--evidence-text is taken for a map")
	}
}

// A file of the map that is a link is not written through, and neither is a directory that is
// a link.
func TestTheFeatureMapIsNotWrittenThroughALink(t *testing.T) {
	p := featuresProject(t)
	p.with(nil, "index")
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.directory, "features"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(p.directory, "features", "1-注文.md")); err != nil {
		t.Skip("no symbolic links here")
	}
	p.catalog = BuiltInDomains
	if code, _, _ := p.atlas("export", "--format", "feature-map", "--out", "features"); code == 0 {
		t.Error("a link was written through")
	}
	if data, _ := os.ReadFile(outside); string(data) != "kept" {
		t.Errorf("the file the link points to was written: %q", data)
	}
	linked := filepath.Join(p.directory, "linked")
	if err := os.Symlink(t.TempDir(), linked); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := p.atlas("export", "--format", "feature-map", "--out", "linked"); code == 0 {
		t.Error("a directory that is a link was written into")
	}
}

// A project of code (ADR 0062): its decision records are not documents of features, whatever
// the words of their names, and without a document named for a feature the commands its README
// shows are listed.
func commandsProject(t *testing.T) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","features":true}]}`,
		"README.md", "# kura-synthetic\n\nkura keeps stock.\n\n## Usage\n\n```sh\nkura serve --port 8080   # serves the API\nkura import stock.csv    # reads stock from a file\n```\n",
		"docs/adr/0057-decisions-requirements-issues-and-conflicts-tied-to-settings.md", "# ADR 0057: Decisions, requirements, issues and conflicts tied to settings\n\n## Status\n\nAccepted.\n\n## Context\n\nA reader asks why a setting is what it is.\n\n## Decision\n\nTie them.\n",
	)
}

func TestADecisionRecordIsNoDocumentOfAFeature(t *testing.T) {
	p := commandsProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "features")
	if features, _ := at(data, "features").([]any); code != 0 || len(features) != 0 || at(data, "count") != float64(2) {
		t.Fatalf("a decision record named with the word requirements is no feature, and the commands are counted: exit %d %v", code, data)
	}
	commands, _ := at(data, "commands").([]any)
	if len(commands) != 2 || at(data, "commands.0.name") != "kura serve" || at(data, "commands.1.name") != "kura import" {
		t.Errorf("the commands the README shows: %v", at(data, "commands"))
	}
	p.catalog = BuiltInDomains
	_, text, _ := p.atlas("features")
	if !strings.Contains(text, "kura serve") || strings.Contains(text, `Set "features": true`) {
		t.Errorf("the text lists the commands, and does not ask for what is set:\n%s", text)
	}
}

// A configuration atlas init writes reads features, and says how to list them; one that does not
// say "features" stays as it was, and status and doctor say how to turn them on and what it gives
// (ADR 0062, ADR 0095, decision 6).
func TestInitStatusAndDoctorSayHowToListTheFeatures(t *testing.T) {
	p := newProject(t, "", "README.md", "# kura\n\nkura keeps stock.\n")
	p.catalog = BuiltInDomains
	_, initText, _ := p.atlas("init")
	if config := p.read(".atlas/config.json"); !strings.Contains(config, `"features": true`) {
		t.Errorf("init turns features on:\n%s", config)
	}
	if !strings.Contains(initText, `Next: run "atlas index", then "atlas status" and "atlas features".`) || strings.Contains(initText, `set "features": true`) {
		t.Errorf("init says how to list the features it turned on:\n%s", initText)
	}
	p.atlas("index")
	if _, text, _ := p.atlas("status"); strings.Contains(text, `"features": true`) {
		t.Errorf("status asks for what init set:\n%s", text)
	}
	if _, text, _ := p.atlas("doctor"); !strings.Contains(text, "features  on for src:project") {
		t.Errorf("doctor says where features are on:\n%s", text)
	}

	off := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`, "README.md", "# kura\n\nkura keeps stock.\n")
	off.catalog = BuiltInDomains
	off.atlas("index")
	_, statusText, _ := off.atlas("status")
	_, doctorText, _ := off.atlas("doctor")
	for name, text := range map[string]string{"status": statusText, "doctor": doctorText} {
		if !strings.Contains(text, `"features": true`) || !strings.Contains(text, "atlas features") {
			t.Errorf("%s says how to list the features:\n%s", name, text)
		}
	}
}

// A command the README shows is implemented by the code named for it, and `atlas features`
// finds it by its name, the end of its identifier or its word (ADR 0081).
func TestACommandIsImplementedByTheCodeNamedForIt(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","features":true}]}`,
		"README.md", "# kura-synthetic\n\nkura keeps stock.\n\n## Usage\n\n```sh\nkura serve --port 8080   # serves the API\nkura import stock.csv    # reads stock from a file\nkura index               # builds the index\n```\n",
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/cli/serve.go", "package cli\n",
		"internal/cli/serve_test.go", "package cli\n",
		"internal/serve/server.go", "package serve\n",
		"internal/cli/import.go", "package cli\n",
		"web/src/index.ts", "export const a = 1;\n",
		"docs/serve.md", "# Serving\n",
	)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "features")
	if code != 0 {
		t.Fatalf("features: exit %d %v", code, data)
	}
	codeOf := func(command any) []string {
		var out []string
		list, _ := at(command, "code").([]any)
		for _, cited := range list {
			out = append(out, at(cited, "id").(string)+" "+at(cited, "status").(string))
		}
		return out
	}
	want := map[string]string{
		"kura serve":  "dir:internal/serve inference,file:internal/cli/serve.go inference",
		"kura import": "file:internal/cli/import.go inference",
		"kura index":  "",
	}
	commands, _ := at(data, "commands").([]any)
	if len(commands) != 3 {
		t.Fatalf("the commands: %v", commands)
	}
	for _, command := range commands {
		name := at(command, "name").(string)
		if got := strings.Join(codeOf(command), ","); got != want[name] {
			t.Errorf("%s is implemented by %q, want %q", name, got, want[name])
		}
	}
	for _, asked := range []string{"kura serve", "kura-serve", "serve"} {
		code, one, _ := p.with(nil, "features", asked)
		if code != 0 || at(one, "commands.0.name") != "kura serve" || len(at(one, "commands").([]any)) != 1 {
			t.Errorf("features %q finds the command: exit %d %v", asked, code, one)
		}
	}
	_, text := p.withText(nil, "features", "kura-serve")
	for _, line := range []string{"kura serve  [command]  capability:kura-synthetic/kura-serve", "  README: src:project README.md:8", "  Package (inferred): internal/cli, internal/serve", "  Main files (inferred): internal/cli/serve.go", "  Tests (inferred): internal/cli/serve_test.go"} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the text says %q:\n%s", line, text)
		}
	}
	if code, _, _ := p.with(nil, "features", "ghost"); code == 0 {
		t.Errorf("a name no command has is not found")
	}
}

// Without a document named for a feature, the commands of the README are the features: each
// with the package and the files that implement it, its tests and the decision records about
// it (ADR 0115).
func TestTheCommandsOfTheReadmeAreTheFeatures(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","features":true}]}`,
		"README.md", "# kura-synthetic\n\nkura keeps stock.\n\n## Usage\n\n```sh\nkura serve --port 8080   # serves the API\nkura import stock.csv    # reads stock from a file\nkura index               # builds the index\n```\n",
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/cli/serve.go", "package cli\n",
		"internal/cli/serve_test.go", "package cli\n",
		"internal/cli/cli_import_test.go", "package cli\n",
		"internal/serve/server.go", "package serve\n",
		"internal/cli/import.go", "package cli\n",
		"docs/adr/0003-one-port.md", "# ADR 0003: One port\n\n## Status\n\nAccepted.\n\n## Decision\n\nThe server of `internal/cli/serve.go` listens on one port.\n",
		"docs/adr/0004-kura-import-reads-a-file.md", "# ADR 0004: kura import reads a file\n\n## Status\n\nAccepted.\n\n## Decision\n\nIt reads one file.\n",
	)
	p.with(nil, "index")
	_, data, _ := p.with(nil, "features")
	if at(data, "count") != 3.0 {
		t.Errorf("the commands are counted as the features: %v", at(data, "count"))
	}
	names := func(command any, key string) string {
		var out []string
		list, _ := at(command, key).([]any)
		for _, cited := range list {
			out = append(out, at(cited, "name").(string))
		}
		return strings.Join(out, ",")
	}
	want := map[string][4]string{
		"kura serve":  {"internal/cli,internal/serve", "internal/serve,internal/cli/serve.go", "internal/cli/serve_test.go", "ADR 0003: One port"},
		"kura import": {"internal/cli", "internal/cli/import.go", "internal/cli/cli_import_test.go", "ADR 0004: kura import reads a file"},
		"kura index":  {"", "", "", ""},
	}
	commands, _ := at(data, "commands").([]any)
	for _, command := range commands {
		name := at(command, "name").(string)
		got := [4]string{names(command, "packages"), names(command, "code"), names(command, "tests"), names(command, "decisions")}
		if got != want[name] {
			t.Errorf("%s: packages, files, tests, decisions %q, want %q", name, got, want[name])
		}
	}
	_, text := p.withText(nil, "features")
	for _, line := range []string{
		"No document is named for a feature: the commands the README shows are the features (3).",
		"kura serve  [command]  capability:kura-synthetic/kura-serve",
		"  README: src:project README.md:8",
		"  Package (inferred): internal/cli, internal/serve",
		"  Main files (inferred): internal/cli/serve.go",
		"  Tests (inferred): internal/cli/serve_test.go",
		"  Decision records (inferred): ADR 0003: One port",
		"kura index  [command]  capability:kura-synthetic/kura-index",
		"  Package (inferred): not recorded: no file or directory of code is named for index.",
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the text says %q:\n%s", line, text)
		}
	}
	// The page of the command in the wiki says the same (ADR 0115).
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("export", "--format", "wiki", "--out", "wiki"); code != 0 {
		t.Fatalf("export: %d %s", code, stderr)
	}
	pages, _ := filepath.Glob(filepath.Join(p.directory, "wiki", "*.md"))
	var serve string
	for _, page := range pages {
		if text, _ := os.ReadFile(page); strings.HasPrefix(string(text), "# ") && strings.Contains(strings.SplitN(string(text), "\n", 2)[0], "kura serve") {
			serve = string(text)
		}
	}
	for _, line := range []string{"## Packages that implement it (inferred)", "- `internal/serve`", "## Main files (inferred)", "- `internal/cli/serve.go`", "## Tests (inferred)", "- `internal/cli/serve_test.go`", "## Decision records about it (inferred)", "- `ADR 0003: One port`"} {
		if !strings.Contains(serve, line) {
			t.Errorf("the page of kura serve says %q:\n%s", line, serve)
		}
	}
}

// A command no file is named for is implemented by the code that defines it: the file whose
// definition of a command says its usage, "kura index …" (the seventh interviews: init, index
// and status of atlas were "not recorded" four times in a row).
func TestACommandIsImplementedByTheCodeThatSaysItsUsage(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","features":true}]}`,
		"README.md", "# kura-synthetic\n\nkura keeps stock.\n\n## Usage\n\n```sh\nkura serve --port 8080   # serves the API\nkura index               # builds the index\nkura status              # says what is indexed\n```\n",
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/cli/serve.go", "package cli\n",
		"internal/cli/commands.go", "package cli\n\nvar indexCommand = command{\n\tname:  \"index\",\n\tusage: \"kura index [--full]\",\n}\n\nvar statusCommand = command{\n\tname:  \"status\",\n\tusage: \"kura status [--json]\",\n}\n",
		"internal/cli/cli_test.go", "package cli\n\nvar fake = command{usage: \"kura status\"}\n",
		// A comment that shows a usage defines nothing.
		"internal/docs/usage.go", "package docs\n\n// A command says its usage, as usage: \"kura index …\".\n",
	)
	p.with(nil, "index")
	_, text := p.withText(nil, "features")
	for _, line := range []string{
		"kura index  [command]  capability:kura-synthetic/kura-index",
		"  Package (inferred): internal/cli",
		"  Main files (inferred): internal/cli/commands.go\n  Tests (inferred): not recorded",
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the text says %q:\n%s", line, text)
		}
	}
	if strings.Contains(text, "not recorded: no file or directory of code is named for status") {
		t.Errorf("status is defined in internal/cli/commands.go:\n%s", text)
	}
	// The edge cites the line of the usage, an inference.
	_, data, _ := p.with(nil, "inspect", "capability:kura-synthetic/kura-status")
	found := false
	for _, connection := range at(data, "incoming").([]any) {
		if at(connection, "entity.id") == "file:internal/cli/commands.go" && at(connection, "type") == "implements" {
			found = true
		}
	}
	if !found {
		t.Errorf("no edge from the file that says its usage: %v", at(data, "incoming"))
	}
}
