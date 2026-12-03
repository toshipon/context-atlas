package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// ---------------------------------------------------------------------------------------------
// One server, every registered project (ADR 0116)
// ---------------------------------------------------------------------------------------------

func inHomeEnv(config string) func(string) string {
	return func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
}

// twoProjects registers two indexed projects in a home: alpha, shown by its ID, and beta, shown
// by a name of its own.
func twoProjects(t *testing.T) (config string, alpha, beta *testProject) {
	t.Helper()
	config = home(t)
	alpha = newProject(t, defaultConfig, "a.notes", alphaNotes)
	beta = newProject(t, defaultConfig, "b.notes", "entity web The web\nentity cdn The CDN\nedge web cdn\n")
	for _, step := range [][]string{
		{"projects", "add", "alpha"},
		{"projects", "add", "beta", "--name", "Beta 社", "--dir", beta.directory},
		{"index"},
		{"index", "--project", "beta"},
	} {
		if code, _, stderr := alpha.inHome(config, step...); code != 0 {
			t.Fatalf("%v: %s", step, stderr)
		}
	}
	return config, alpha, beta
}

func withProject(project string, arguments jsonx.Object) jsonx.Object {
	return append(jsonx.Object{{Key: "project", Value: project}}, arguments...)
}

func TestOneMCPServerServesEveryRegisteredProject(t *testing.T) {
	config, alpha, beta := twoProjects(t)
	elsewhere := newProject(t, "")
	s := elsewhere.mcpWith(notesCatalog, inHomeEnv(config), "--projects")

	instructions, _ := at(s.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}}), "result.instructions").(string)
	for _, said := range []string{"several projects", "`project`", "list_projects", "one project"} {
		if !strings.Contains(instructions, said) {
			t.Errorf("the instructions do not mention %q:\n%s", said, instructions)
		}
	}

	// Every tool takes the project, and must be given it; list_projects comes first.
	tools, _ := at(s.request("tools/list", nil), "result.tools").([]any)
	var names []string
	for _, tool := range tools {
		name, _ := at(tool, "name").(string)
		names = append(names, name)
		if at(tool, "annotations.readOnlyHint") != true {
			t.Errorf("%s is not read-only", name)
		}
		if name == "list_projects" {
			continue
		}
		required, _ := at(tool, "inputSchema.required").([]any)
		if len(required) == 0 || required[0] != "project" || at(tool, "inputSchema.properties.project.type") != "string" {
			t.Errorf("%s does not require a project: %s", name, jsonx.Stringify(at(tool, "inputSchema"), 0))
		}
	}
	if want := append([]string{"list_projects"}, toolNames...); !reflect.DeepEqual(names, want) {
		t.Errorf("the tools are %v, want %v", names, want)
	}

	// list_projects: the ID, the name shown, when each was indexed and what it holds.
	listed := s.call("list_projects", nil)
	if listed.isError {
		t.Fatalf("list_projects: %s", listed.text)
	}
	expect(t, "first ID", at(listed.data, "projects.0.id"), "alpha")
	expect(t, "first name", at(listed.data, "projects.0.name"), "alpha")
	expect(t, "second ID", at(listed.data, "projects.1.id"), "beta")
	expect(t, "second name", at(listed.data, "projects.1.name"), "Beta 社")
	expect(t, "entities of alpha", at(listed.data, "projects.0.records.entities"), 2.0)
	expect(t, "entities of beta", at(listed.data, "projects.1.records.entities"), 2.0)
	expect(t, "claims of alpha", at(listed.data, "projects.0.records.claims"), 1.0)
	expect(t, "unknowns of alpha", at(listed.data, "projects.0.cards.unknowns"), 1.0)
	if at(listed.data, "projects.0.indexedAt") != testNow || at(listed.data, "projects.1.indexedAt") != testNow {
		t.Errorf("when they were indexed: %s", jsonx.Stringify(listed.data, 0))
	}

	// Without a project, or with one that is not registered: refused, with the IDs that are.
	for name, arguments := range map[string]jsonx.Object{
		"no project":           {{Key: "query", Value: "api"}},
		"a project not listed": withProject("gamma", jsonx.Object{{Key: "query", Value: "api"}}),
		"a project of no kind": {{Key: "project", Value: 7.0}, {Key: "query", Value: "api"}},
	} {
		refused := s.call("search", arguments)
		code := map[string]string{"no project": "project_required", "a project not listed": "unknown_project", "a project of no kind": "project_required"}[name]
		if !refused.isError || at(refused.data, "error.code") != code {
			t.Errorf("%s: %s", name, refused.text)
		}
		if at(refused.data, "projects.0.id") != "alpha" || at(refused.data, "projects.1.id") != "beta" || at(refused.data, "projects.1.name") != "Beta 社" {
			t.Errorf("%s: the registered projects are not listed: %s", name, jsonx.Stringify(refused.data, 0))
		}
		if message, _ := at(refused.data, "error.message").(string); !strings.Contains(message, "alpha, beta") {
			t.Errorf("%s: the message does not name the IDs: %q", name, message)
		}
	}

	// A call reads the project it names and no other, and says which one it read.
	for _, check := range []struct {
		project, name, query, hit string
		of                        *testProject
	}{
		{"alpha", "alpha", "api", "api", alpha},
		{"beta", "Beta 社", "web", "web", beta},
	} {
		found := s.call("search", withProject(check.project, jsonx.Object{{Key: "query", Value: check.query}}))
		if found.isError || at(found.data, "hits.0.id") != check.hit {
			t.Fatalf("%s: %s", check.project, found.text)
		}
		expect(t, check.project+": the ID in the data", at(found.data, "project.id"), check.project)
		expect(t, check.project+": the name in the data", at(found.data, "project.name"), check.name)
		if found.data[0].Key != "project" {
			t.Errorf("%s: the project is not the first member of the data", check.project)
		}
		if !strings.Contains(found.outside, `project "`+check.name+`" (`+check.project+`)`) {
			t.Errorf("%s: the words outside do not name the project:\n%s", check.project, found.outside)
		}
		// The data is what the command prints for that project.
		_, printed := check.of.printed("search", check.query)
		if got, want := jsonx.Stringify(without(found.data, "project"), 0), jsonx.Stringify(printed, 0); got != want {
			t.Errorf("%s: the tool and the command differ:\n%s\n%s", check.project, got, want)
		}
	}
	// What one project holds is not found in the other.
	if crossed := s.call("search", withProject("beta", jsonx.Object{{Key: "query", Value: "api"}})); crossed.isError || len(at(crossed.data, "hits").([]any)) != 0 {
		t.Errorf("beta answered with alpha's records: %s", crossed.text)
	}

	// Every tool names its project, in a failure too.
	for _, tool := range toolNames {
		for _, project := range []string{"alpha", "beta"} {
			answer := s.request("tools/call", jsonx.Object{{Key: "name", Value: tool}, {Key: "arguments", Value: withProject(project, minimal(tool, "api", "zzz"))}})
			if problem, refused := answer.Get("error"); refused {
				// An entity that is not there is an error of the parameters, its project in its data.
				if at(problem, "data.project.id") != project {
					t.Errorf("%s of %s: %s", tool, project, jsonx.Stringify(answer, 0))
				}
				continue
			}
			text, _ := at(answer, "result.content.0.text").(string)
			data, _ := query.DataOfBlock(text)
			if at(data, "project.id") != project {
				t.Errorf("%s of %s: %s", tool, project, text)
			}
		}
	}

	// The file of projects is read for every call: a project forgotten is refused at once.
	if code, _, stderr := alpha.inHome(config, "projects", "remove", "beta"); code != 0 {
		t.Fatal(stderr)
	}
	if gone := s.call("search", withProject("beta", jsonx.Object{{Key: "query", Value: "web"}})); at(gone.data, "error.code") != "unknown_project" {
		t.Errorf("a project forgotten was still served: %s", gone.text)
	}
	for _, line := range s.lines {
		if strings.Contains(line, alpha.directory) || strings.Contains(line, beta.directory) {
			t.Errorf("a line names a path of this machine: %.300s", line)
		}
	}
	if code, rest := s.end(); code != 0 || rest != "" {
		t.Errorf("exit %d, %q", code, rest)
	}
}

// What a call may quote is decided by the configuration of the project it names, and by no other.
func TestEachProjectQuotesByItsOwnConfiguration(t *testing.T) {
	config := home(t)
	open := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Open","agentAccess":true}]}`, "a.notes", "entity component:a Alpha gateway\n")
	closed := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Closed"}]}`, "a.notes", "entity component:a Alpha gateway\n")
	for _, step := range [][]string{{"projects", "add", "open"}, {"index"}} {
		open.inHome(config, step...)
	}
	for _, step := range [][]string{{"projects", "add", "closed"}, {"index"}} {
		closed.inHome(config, step...)
	}
	s := newProject(t, "").mcpWith(notesCatalog, inHomeEnv(config), "--projects")
	request := jsonx.Object{{Key: "question", Value: "alpha"}, {Key: "seedIds", Value: []any{"component:a"}}, {Key: "evidenceText", Value: true}}
	for _, project := range []string{"open", "closed", "open"} {
		outcome := map[string]string{"open": "fetched", "closed": "withheld"}[project]
		quoted := s.call("context", withProject(project, request))
		if got := at(quoted.data, "evidenceText.items.0.outcome"); got != outcome {
			t.Errorf("%s: %v, want %s: %s", project, got, outcome, quoted.text)
		}
	}
}

func TestTheServerOfEveryProjectTakesNoProjectOfItsOwn(t *testing.T) {
	config, alpha, _ := twoProjects(t)
	for _, argv := range [][]string{
		{"mcp", "--projects", "--project", "alpha"},
		{"mcp", "--projects", "--dir", alpha.directory},
	} {
		code, stdout, stderr := alpha.inHome(config, argv...)
		if code != exitUsage || stdout != "" || !strings.Contains(stderr, "--projects") {
			t.Errorf("%v: exit %d, %q, %q", argv, code, stdout, stderr)
		}
	}
	// The server of one project still takes no project: it is bound when it starts.
	s := alpha.mcpWith(notesCatalog, inHomeEnv(config), "--project", "alpha")
	if answer := s.request("tools/call", jsonx.Object{{Key: "name", Value: "search"}, {Key: "arguments", Value: withProject("beta", jsonx.Object{{Key: "query", Value: "web"}})}}); at(answer, "error.data.code") != "invalid_arguments" {
		t.Errorf("a server of one project took another: %s", jsonx.Stringify(answer, 0))
	}
	tools, _ := at(s.request("tools/list", nil), "result.tools").([]any)
	if len(tools) != len(toolNames) {
		t.Errorf("a server of one project lists %d tools", len(tools))
	}
}

// With no project registered the server starts, and says so from every tool.
func TestTheServerOfEveryProjectWithNoneRegistered(t *testing.T) {
	s := newProject(t, "").mcpWith(notesCatalog, inHomeEnv(home(t)), "--projects")
	if listed := s.call("list_projects", nil); listed.isError || len(at(listed.data, "projects").([]any)) != 0 {
		t.Errorf("list_projects: %s", listed.text)
	}
	refused := s.call("search", withProject("alpha", jsonx.Object{{Key: "query", Value: "api"}}))
	if at(refused.data, "error.code") != "unknown_project" || !strings.Contains(refused.text, "atlas projects add") {
		t.Errorf("search: %s", refused.text)
	}
}

// What a search may read of a text is decided by the project it names (ADR 0102, ADR 0116): two
// copies of the AWS fixture, one of which lets an agent read its texts, served by one server.
func TestEachProjectIsSearchedByItsOwnConfiguration(t *testing.T) {
	config := home(t)
	for _, access := range []string{"false", "true"} {
		p := fixture(t, "synthetic-aws-project", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentAccess":`+access+`}]}`)
		p.catalog = BuiltInDomains
		if code, _, stderr := p.inHome(config, "projects", "add", map[string]string{"false": "closed", "true": "open"}[access]); code != 0 {
			t.Fatal(stderr)
		}
	}
	s := newProject(t, "").mcpWith(BuiltInDomains, inHomeEnv(config), "--projects")
	for _, project := range []string{"open", "closed", "open", "closed"} {
		found := s.call("search", withProject(project, jsonx.Object{{Key: "query", Value: "failover"}}))
		hits, _ := at(found.data, "hits").([]any)
		byText := len(hits) > 0 && at(hits[0], "id") == "decision:adr-0005"
		if found.isError || byText != (project == "open") || at(found.data, "project.id") != project {
			t.Errorf("%s: found by a word of the text %v: %s", project, byText, jsonx.Stringify(found.data, 0))
		}
	}
}
