package cli

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
)

// home is a configuration home of a person, for the projects they register (ADR 0083).
func home(t *testing.T) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

// inHome runs the CLI in this project with XDG_CONFIG_HOME at config, and returns the exit code,
// what it printed and what it said on standard error.
func (p *testProject) inHome(config string, argv ...string) (int, string, string) {
	p.t.Helper()
	var stdout, stderr strings.Builder
	catalog := p.catalog
	if catalog == nil {
		catalog = notesCatalog
	}
	code := Main(argv, IO{
		Cwd: p.directory, Now: func() string { return p.now }, Catalog: catalog, Build: func() string { return p.build },
		Stdout: func(text string) { stdout.WriteString(text) },
		Stderr: func(text string) { stderr.WriteString(text) },
		Getenv: func(name string) string {
			if name == "XDG_CONFIG_HOME" {
				return config
			}
			return ""
		},
	})
	return code, stdout.String(), stderr.String()
}

func (p *testProject) inHomeJSON(config string, argv ...string) (int, jsonx.Object) {
	p.t.Helper()
	code, stdout, stderr := p.inHome(config, append(argv, "--json")...)
	value, err := jsonx.Parse(stdout)
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q %q", argv, stdout, stderr)
	}
	return code, value.(jsonx.Object)
}

const alphaNotes = "entity api The API\nentity db The database\nedge api db\nunknown db Why it is kept is not recorded.\n"

// A person registers projects by name, lists them with how each stands, and forgets one; the file
// in their home holds the names and the directories and nothing else.
func TestProjectsAreRegisteredByNameAndListed(t *testing.T) {
	config := home(t)
	alpha := newProject(t, defaultConfig, "a.notes", alphaNotes)
	beta := newProject(t, defaultConfig, "b.notes", "entity web The web\n")
	if code, _, stderr := alpha.inHome(config, "index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	if code, _, stderr := alpha.inHome(config, "projects", "add", "alpha"); code != 0 {
		t.Fatalf("add alpha: %d %s", code, stderr)
	}
	if code, _, stderr := alpha.inHome(config, "projects", "add", "beta", "--dir", beta.directory); code != 0 {
		t.Fatalf("add beta: %d %s", code, stderr)
	}

	file := filepath.Join(config, "context-atlas", "projects.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"projects":[{"name":"alpha","directory":` + jsonx.Stringify(alpha.directory, 0) + `},{"name":"beta","directory":` + jsonx.Stringify(beta.directory, 0) + `}]}`
	if got := strings.Join(strings.Fields(string(data)), ""); got != strings.Join(strings.Fields(want), "") {
		t.Errorf("the file holds more than names and directories:\n%s", data)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v, not for its owner only", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Dir(file)); info.Mode().Perm() != 0o700 {
		t.Errorf("its directory is %v, not for its owner only", info.Mode().Perm())
	}

	// What is refused: a name taken, a directory taken, a name that is not a short word, a
	// directory where atlas was not set up.
	elsewhere := newProject(t, "")
	for _, argv := range [][]string{
		{"projects", "add", "alpha", "--dir", elsewhere.directory},
		{"projects", "add", "again", "--dir", alpha.directory},
		{"projects", "add", "Not a name", "--dir", alpha.directory},
		{"projects", "add", "gamma", "--dir", elsewhere.directory},
		{"projects", "add"},
	} {
		if code, _, _ := alpha.inHome(config, argv...); code == 0 {
			t.Errorf("atlas %v was not refused", argv)
		}
	}

	code, listed := alpha.inHomeJSON(config, "projects", "list")
	if code != 0 {
		t.Fatalf("list: %v", listed)
	}
	projects := at(listed, "projects").([]any)
	if len(projects) != 2 || at(projects[0], "name") != "alpha" || at(projects[1], "name") != "beta" {
		t.Fatalf("listed %v", projects)
	}
	if at(projects[0], "directory") != alpha.directory || at(projects[0], "cards.indexedAt") != testNow || at(projects[0], "cards.mode") != "full" {
		t.Errorf("alpha: %v", projects[0])
	}
	if at(projects[0], "cards.unknowns") != 1.0 || at(projects[0], "cards.fillable") != 1.0 || at(projects[0], "cards.conflicts") != 0.0 || at(projects[0], "cards.changed") == 0.0 {
		t.Errorf("the counts of alpha: %v", at(projects[0], "cards"))
	}
	// A project that cannot be read is listed with why, and the others still are.
	if at(projects[1], "error.code") != "no_index" || at(projects[1], "cards") != nil {
		t.Errorf("beta, not indexed: %v", projects[1])
	}
	_, text, _ := alpha.inHome(config, "projects", "list")
	for _, line := range []string{"alpha  " + alpha.directory, "indexed " + testNow + ", the first index: ", "0 disagreements, 0 proposals, 1 of 1 unknowns fillable", "beta  " + beta.directory, "not indexed"} {
		if !strings.Contains(text, line) {
			t.Errorf("the list does not say %q:\n%s", line, text)
		}
	}

	// And in Japanese, every line of its own voice.
	_, japanese, _ := alpha.inHome(config, "projects", "list", "--lang", "ja")
	for _, line := range []string{"インデックス " + testNow + "（初回 index）：エンティティ ", "食い違い 0 件、提案 0 件、埋められる不明 1 件（不明 1 件中）", "未インデックス：\"atlas index --project beta\""} {
		if !strings.Contains(japanese, line) {
			t.Errorf("the list in Japanese does not say %q:\n%s", line, japanese)
		}
	}
	if code, _, stderr := alpha.inHome(config, "projects", "remove", "beta"); code != 0 {
		t.Fatalf("remove: %s", stderr)
	}
	if code, _, _ := alpha.inHome(config, "projects", "remove", "beta"); code == 0 {
		t.Error("a name not registered was removed")
	}
	_, listed = alpha.inHomeJSON(config, "projects", "list")
	if names := namesOf(at(listed, "projects").([]any)); !reflect.DeepEqual(names, []string{"alpha"}) {
		t.Errorf("after remove: %v", names)
	}
	if _, err := os.Stat(filepath.Join(beta.directory, ".atlas", "config.json")); err != nil {
		t.Error("remove changed the project it forgot")
	}
}

// A project has an ID, a short word of lower-case letters for paths and commands, and a name
// shown, which may be any text (ADR 0083, decision 11). A name in capitals is offered its ID in
// lower case; one in Japanese is told to give an ID beside it.
func TestAProjectHasAnIDAndANameShown(t *testing.T) {
	config := home(t)
	alpha := newProject(t, defaultConfig, "a.notes", alphaNotes)
	beta := newProject(t, defaultConfig, "b.notes", "entity web The web\n")
	code, _, stderr := alpha.inHome(config, "projects", "add", "Orders")
	if code == 0 || !strings.Contains(stderr, `atlas projects add orders --name "Orders"`) {
		t.Errorf("a name in capitals: %d %s", code, stderr)
	}
	code, _, stderr = alpha.inHome(config, "projects", "add", "勤怠")
	if code == 0 || !strings.Contains(stderr, `atlas projects add <id> --name "勤怠"`) {
		t.Errorf("a name in Japanese: %d %s", code, stderr)
	}
	_, _, japanese := alpha.inHome(config, "projects", "add", "Orders", "--lang", "ja")
	if !strings.Contains(japanese, `ID は小文字です。ID を "orders"、表示名を "Orders" として登録してください：atlas projects add orders --name "Orders"`) {
		t.Errorf("in Japanese: %s", japanese)
	}
	if code, _, stderr := alpha.inHome(config, "projects", "add", "orders", "--name", "Orders 受注"); code != 0 {
		t.Fatalf("add with a name: %s", stderr)
	}
	if code, _, stderr := alpha.inHome(config, "projects", "add", "kintai", "--name", "勤怠", "--dir", beta.directory); code != 0 {
		t.Fatalf("add kintai: %s", stderr)
	}
	for _, argv := range [][]string{
		{"projects", "add", "other", "--name", "", "--dir", beta.directory},
		{"projects", "add", "other", "--name", strings.Repeat("x", 101), "--dir", beta.directory},
	} {
		if code, _, _ := alpha.inHome(config, argv...); code == 0 {
			t.Errorf("atlas %v was not refused", argv)
		}
	}
	_, listed := alpha.inHomeJSON(config, "projects", "list")
	projects := at(listed, "projects").([]any)
	if at(projects[0], "name") != "orders" || at(projects[0], "title") != "Orders 受注" || at(projects[1], "title") != "勤怠" {
		t.Errorf("listed %v", projects)
	}
	_, text, _ := alpha.inHome(config, "projects", "list")
	if !strings.Contains(text, "勤怠 (kintai)  "+beta.directory) {
		t.Errorf("the list does not show the name:\n%s", text)
	}
	// The page of each project shows the names, and goes under the IDs.
	beta.inHome(config, "index")
	alpha.inHome(config, "index")
	getenv := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	address := servingWith(t, newProject(t, ""), getenv, agent.NewFakeExplainer(), "--projects", "--watch", "0")
	got := jsonx.Stringify(at(serverGet(t, address, "/p/kintai"+serve.DataPath), "projects.list"), 0)
	if got != `[{"name":"orders","href":"../orders/","title":"Orders 受注"},{"name":"kintai","href":"../kintai/","title":"勤怠"}]` {
		t.Errorf("the projects of the page: %s", got)
	}
}

func namesOf(projects []any) []string {
	names := []string{}
	for _, project := range projects {
		names = append(names, at(project, "name").(string))
	}
	return names
}

// `--project <name>` names the directory registered under it, for every command.
func TestTheProjectOptionNamesTheDirectory(t *testing.T) {
	config := home(t)
	alpha := newProject(t, defaultConfig, "a.notes", alphaNotes)
	alpha.inHome(config, "index")
	alpha.inHome(config, "projects", "add", "alpha")
	elsewhere := newProject(t, "")

	code, byName := elsewhere.inHomeJSON(config, "status", "--project", "alpha")
	_, byDirectory := elsewhere.inHomeJSON(config, "status", "--dir", alpha.directory)
	if code != 0 || jsonx.Stringify(byName, 0) != jsonx.Stringify(byDirectory, 0) {
		t.Errorf("status by name differs from status by directory:\n%v\n%v", byName, byDirectory)
	}
	if code, _, stderr := elsewhere.inHome(config, "search", "api", "--project", "alpha"); code != 0 {
		t.Errorf("search --project: %s", stderr)
	}
	// Before the command too, as --dir may be.
	if code, _, stderr := elsewhere.inHome(config, "--project", "alpha", "status"); code != 0 {
		t.Errorf("--project before the command: %s", stderr)
	}
	if code, _, _ := elsewhere.inHome(config, "status", "--project", "alpha", "--dir", alpha.directory); code != exitUsage {
		t.Errorf("--project and --dir together: exit %d", code)
	}
	code, failed := elsewhere.inHomeJSON(config, "status", "--project", "nope")
	if code == 0 || at(failed, "error.code") != "unknown_project" || !strings.Contains(at(failed, "error.message").(string), "alpha") {
		t.Errorf("an unknown name: %v", failed)
	}
	// Without a home, there is nothing to look a name up in.
	if code, _, stderr := elsewhere.inHome("", "status", "--project", "alpha"); code == 0 || !strings.Contains(stderr, "XDG_CONFIG_HOME") {
		t.Errorf("no home: exit %d %s", code, stderr)
	}
}

// A file of projects that is not what atlas writes is refused with why, and left as it is.
func TestABrokenFileOfProjectsIsRefusedAndKept(t *testing.T) {
	config := home(t)
	alpha := newProject(t, defaultConfig, "a.notes", alphaNotes)
	file := filepath.Join(config, "context-atlas", "projects.json")
	os.MkdirAll(filepath.Dir(file), 0o700)
	broken := `{"version":1,"projects":[{"name":"alpha","directory":"relative/path","token":"x"}]}`
	os.WriteFile(file, []byte(broken), 0o600)
	for _, argv := range [][]string{{"projects", "list"}, {"projects", "add", "beta"}, {"status", "--project", "alpha"}} {
		code, _, stderr := alpha.inHome(config, argv...)
		if code == 0 || !strings.Contains(stderr, "projects.json") {
			t.Errorf("atlas %v: exit %d %s", argv, code, stderr)
		}
	}
	if data, _ := os.ReadFile(file); string(data) != broken {
		t.Error("the broken file was written over")
	}
}

// The entry of an MCP client names a project by its name (ADR 0083), or serves them all (ADR 0116).
func TestTheMCPEntriesOfRegisteredProjects(t *testing.T) {
	config := home(t)
	alpha := newProject(t, defaultConfig, "a.notes", alphaNotes)
	beta := newProject(t, defaultConfig, "b.notes", "entity web The web\n")
	alpha.inHome(config, "projects", "add", "alpha")
	alpha.inHome(config, "projects", "add", "beta", "--dir", beta.directory)

	code, one, stderr := beta.inHome(config, "mcp", "--print-config", "--project", "alpha")
	value, err := jsonx.Parse(one)
	if code != 0 || err != nil {
		t.Fatalf("exit %d %s %s", code, one, stderr)
	}
	if got := jsonx.Stringify(at(value, "mcpServers"), 0); got != `{"context-atlas-alpha":{"command":"atlas","args":["mcp","--project","alpha"]}}` {
		t.Errorf("one entry: %s", got)
	}
	// One server for every registered project (ADR 0116), unless an entry per project is asked for.
	code, all, stderr := beta.inHome(config, "mcp", "--print-config", "--projects")
	value, err = jsonx.Parse(all)
	if code != 0 || err != nil {
		t.Fatalf("exit %d %s %s", code, all, stderr)
	}
	if got := jsonx.Stringify(at(value, "mcpServers"), 0); got != `{"context-atlas":{"command":"atlas","args":["mcp","--projects"]}}` {
		t.Errorf("the one server: %s", got)
	}
	_, named, _ := beta.inHome(config, "mcp", "--print-config", "--projects", "--name", "atlas-all")
	if value, _ := jsonx.Parse(named); jsonx.Stringify(at(value, "mcpServers"), 0) != `{"atlas-all":{"command":"atlas","args":["mcp","--projects"]}}` {
		t.Errorf("the one server, named: %s", named)
	}
	_, codex, _ := beta.inHome(config, "mcp", "--print-config", "--projects", "--client", "codex")
	if codex != "[mcp_servers.context-atlas]\ncommand = \"atlas\"\nargs = [\"mcp\", \"--projects\"]\n" {
		t.Errorf("codex: %q", codex)
	}
	code, each, stderr := beta.inHome(config, "mcp", "--print-config", "--projects", "--per-project")
	value, err = jsonx.Parse(each)
	if code != 0 || err != nil {
		t.Fatalf("exit %d %s %s", code, each, stderr)
	}
	if got := jsonx.Stringify(at(value, "mcpServers"), 0); got != `{"context-atlas-alpha":{"command":"atlas","args":["mcp","--project","alpha"]},"context-atlas-beta":{"command":"atlas","args":["mcp","--project","beta"]}}` {
		t.Errorf("every entry: %s", got)
	}
	_, codex, _ = beta.inHome(config, "mcp", "--print-config", "--projects", "--per-project", "--client", "codex")
	if !strings.Contains(codex, "[mcp_servers.context-atlas-alpha]\ncommand = \"atlas\"\nargs = [\"mcp\", \"--project\", \"alpha\"]\n") || !strings.Contains(codex, "[mcp_servers.context-atlas-beta]") {
		t.Errorf("codex: %s", codex)
	}
	for _, argv := range [][]string{
		{"mcp", "--print-config", "--projects", "--per-project", "--name", "x"},
		{"mcp", "--print-config", "--per-project"},
		{"mcp", "--per-project"},
	} {
		if code, _, _ := beta.inHome(config, argv...); code != exitUsage {
			t.Errorf("%v: exit %d", argv, code)
		}
	}
	// One server serves the project it was started for, by name.
	alpha.inHome(config, "index")
	beta.input = nil
	var stdout strings.Builder
	code = Main([]string{"mcp", "--project", "alpha"}, IO{
		Cwd: beta.directory, Now: func() string { return testNow }, Catalog: notesCatalog,
		Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Getenv: func(name string) string {
			if name == "XDG_CONFIG_HOME" {
				return config
			}
			return ""
		},
		Stdin: strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search","arguments":{"query":"api"}}}` + "\n"),
	})
	if code != 0 || !strings.Contains(stdout.String(), `\"id\":\"api\"`) {
		t.Errorf("mcp --project: %d %s", code, stdout.String())
	}
}

// `atlas serve --projects` serves every registered project on one port (ADR 0083): each page holds
// the names of the projects to switch to and its own cards, its data is its own, and a question
// is asked of the project whose page asked it, from its index alone.
func TestOneServerServesEveryRegisteredProject(t *testing.T) {
	config := home(t)
	alpha := askProject(t, true)
	beta := newProject(t, `{"version":1,"sources":[{"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs","sections":true,"agentExtraction":true}]}`,
		"docs/shipping.md", "# Shipping\n\n## Parcels\n\nParcels are sent by `parcel-router` every hour.\n")
	for _, p := range []*testProject{alpha, beta} {
		p.with(nil, "index")
	}
	alpha.inHome(config, "projects", "add", "alpha")
	alpha.inHome(config, "projects", "add", "beta", "--dir", beta.directory)
	getenv := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	fake := agent.NewFakeExplainer()
	// Run where no project is.
	elsewhere := newProject(t, "")
	address := servingWith(t, elsewhere, getenv, fake, "--projects", "--watch", "0")

	data := serverGet(t, address, "/p/beta"+serve.DataPath)
	if at(data, "projects.current") != "beta" || at(data, "projects.base") != "/p/beta" {
		t.Errorf("the projects of beta's page: %v", at(data, "projects"))
	}
	if got := jsonx.Stringify(at(data, "projects.list"), 0); got != `[{"name":"alpha","href":"../alpha/"},{"name":"beta","href":"../beta/"}]` {
		t.Errorf("the projects to switch to: %s", got)
	}
	if at(data, "projects.cards.decisions") == nil {
		t.Errorf("the cards of beta: %v", at(data, "projects.cards"))
	}
	text := jsonx.Stringify(data, 0)
	if !strings.Contains(text, "parcel-router") && !strings.Contains(text, "Parcels") || strings.Contains(text, "Invoices") || strings.Contains(text, alpha.directory) {
		t.Error("the data of beta holds what is alpha's, or not its own")
	}
	page := serverGetText(t, address, "/p/alpha/")
	if !strings.Contains(page, `"current":"alpha"`) || strings.Contains(page, "Parcels") {
		t.Error("the page of alpha does not say it is alpha's, or holds beta's")
	}

	answer := askServerAt(t, address, "/p/beta", `{"question":"How are parcels sent?"}`)
	if at(answer, "found") != true || len(fake.Requests) == 0 {
		t.Fatalf("beta's answer: %v", answer)
	}
	for _, request := range fake.Requests {
		if strings.Contains(request.Prompt, "invoice") || !strings.Contains(request.Prompt, "parcel") {
			t.Fatalf("beta's question was asked with what is not beta's: %s", request.Prompt)
		}
	}
	// The threads of one project are not the other's.
	threads := serverGet(t, address, "/p/alpha"+serve.ThreadsPath)
	if listed := at(threads, "threads").([]any); len(listed) != 0 {
		t.Errorf("alpha lists beta's threads: %v", listed)
	}
}

func serverGetText(t *testing.T, address, path string) string {
	t.Helper()
	response, err := http.Get("http://" + address + path)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return string(data)
}

func askServerAt(t *testing.T, address, base, body string) jsonx.Object {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, "http://"+address+base+serve.AskPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(serve.KeyHeader, testLearningKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	value, err := jsonx.Parse(lines[len(lines)-1])
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("%d %s", response.StatusCode, data)
	}
	return value.(jsonx.Object)
}

// A project none of whose sources may go to a model is served without questions among the others:
// the server starts, its page says why and how to allow them, and the other projects are asked as
// before (ADR 0083, amended).
func TestAProjectThatSendsNothingIsServedWithoutQuestions(t *testing.T) {
	config := home(t)
	alpha := askProject(t, true)
	beta := askProject(t, false)
	for _, p := range []*testProject{alpha, beta} {
		p.with(nil, "index")
	}
	alpha.inHome(config, "projects", "add", "alpha")
	alpha.inHome(config, "projects", "add", "beta", "--dir", beta.directory)
	getenv := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	fake := agent.NewFakeExplainer()
	address := servingWith(t, newProject(t, ""), getenv, fake, "--projects", "--watch", "0")

	if off := at(serverGet(t, address, "/p/beta"+serve.DataPath), "projects.questionsOff"); off != "no_source_opted_in" {
		t.Errorf("beta's page does not say its questions are off: %v", off)
	}
	if off := at(serverGet(t, address, "/p/alpha"+serve.DataPath), "projects.questionsOff"); off != nil {
		t.Errorf("alpha's page says its questions are off: %v", off)
	}
	if answer := askServerAt(t, address, "/p/beta", `{"question":"What are invoices?"}`); at(answer, "error") != "no_source_opted_in" || len(fake.Requests) != 0 {
		t.Errorf("beta was asked: %v, %d requests", answer, len(fake.Requests))
	}
	if answer := askServerAt(t, address, "/p/alpha", `{"question":"What are invoices?"}`); at(answer, "found") != true {
		t.Errorf("alpha is not asked as before: %v", answer)
	}
}

// A project whose provider may not reach the network without --allow-network is served without
// questions among the others, as one that sends nothing is: the server starts, and its page says
// why and how to allow them (ADR 0083, decision 10).
func TestAProjectWhoseProviderNeedsTheNetworkIsServedWithoutQuestions(t *testing.T) {
	config := home(t)
	alpha := askProject(t, true)
	beta := askProject(t, false)
	for _, p := range []*testProject{alpha, beta} {
		p.with(nil, "index")
	}
	alpha.inHome(config, "projects", "add", "alpha")
	alpha.inHome(config, "projects", "add", "beta", "--dir", beta.directory)
	getenv := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	// No provider is handed in: the default, `claude -p`, reaches the network.
	address := servingWith(t, newProject(t, ""), getenv, nil, "--projects", "--watch", "0")
	if off := at(serverGet(t, address, "/p/alpha"+serve.DataPath), "projects.questionsOff"); off != "network_not_allowed" {
		t.Errorf("alpha's page does not say its questions are off: %v", off)
	}
	if off := at(serverGet(t, address, "/p/beta"+serve.DataPath), "projects.questionsOff"); off != "no_source_opted_in" {
		t.Errorf("beta's page: %v", off)
	}
	if answer := askServerAt(t, address, "/p/alpha", `{"question":"What are invoices?"}`); at(answer, "error") != "network_not_allowed" {
		t.Errorf("alpha was asked: %v", answer)
	}
}

// Questions of a project whose model is off this machine are allowed by its line in the file of
// projects, so that `atlas serve --projects` needs no --allow-network each time it starts (the
// interviews of 2026-12-03). A project registered without it is served as before.
func TestAProjectRegisteredWithTheNetworkIsAskedWithoutTheOption(t *testing.T) {
	config := home(t)
	alpha := askProject(t, true)
	gamma := askProject(t, true)
	for _, p := range []*testProject{alpha, gamma} {
		p.with(nil, "index")
	}
	if code, _, stderr := alpha.inHome(config, "projects", "add", "alpha", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	alpha.inHome(config, "projects", "add", "gamma", "--dir", gamma.directory)
	bytes, err := os.ReadFile(filepath.Join(config, "context-atlas", "projects.json"))
	if err != nil {
		t.Fatal(err)
	}
	saved := string(bytes)
	if !strings.Contains(saved, `"allowNetwork": true`) || strings.Count(saved, "allowNetwork") != 1 {
		t.Errorf("the file of projects does not say which project may use the network:\n%s", saved)
	}
	getenv := func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	address := servingWith(t, newProject(t, ""), getenv, nil, "--projects", "--watch", "0")
	if off := at(serverGet(t, address, "/p/alpha"+serve.DataPath), "projects.questionsOff"); off != nil {
		t.Errorf("alpha's questions are off: %v", off)
	}
	if off := at(serverGet(t, address, "/p/gamma"+serve.DataPath), "projects.questionsOff"); off != "network_not_allowed" {
		t.Errorf("gamma's questions are not off: %v", off)
	}
}

// A project registered without a name is shown on a server of several by the name its documents
// give it, not by its ID (the interviews of 2026-12-03); one registered with a name keeps it.
func TestAProjectRegisteredWithoutANameIsShownByTheNameOfItsDocuments(t *testing.T) {
	config := home(t)
	orders := fixture(t, "synthetic-aws-project", "")
	orders.catalog = BuiltInDomains
	named := askProject(t, false)
	named.with(nil, "index")
	if code, _, stderr := orders.inHome(config, "projects", "add", "alpha-multi"); code != 0 {
		t.Fatal(stderr)
	}
	orders.inHome(config, "projects", "add", "beta", "--name", "Beta 社", "--dir", named.directory)
	address := servingWith(t, newProject(t, ""), inHomeEnv(config), agent.NewFakeExplainer(), "--projects", "--watch", "0")
	list, _ := at(serverGet(t, address, "/p/beta"+serve.DataPath), "projects.list").([]any)
	if len(list) != 2 || at(list[0], "described") != "Orders service (synthetic)" || at(list[0], "title") != nil {
		t.Errorf("alpha-multi is not shown by the name its documents give: %v", list)
	}
	if len(list) == 2 && at(list[1], "title") != "Beta 社" {
		t.Errorf("beta lost its name: %v", list[1])
	}
}
