package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A project with its files and two remote sources. The remote ones are local fakes: no test
// here reaches a real service, and every credential is made up.
const (
	remoteToken = "synthetic-token-not-a-real-one"
	remoteEmail = "reader@example.invalid"
)

const remoteConfig = `{"version":1,"sources":[
  {"id":"src:repo","adapter":"filesystem","description":"Project files"},
  {"id":"src:github","adapter":"github","repository":"acme/orders","description":"Issues and pull requests"},
  {"id":"src:jira","adapter":"jira","project":"ORD","description":"The ORD project"}
]}`

type remoteProject struct {
	*testProject
	github *fakeapi.GitHub
	jira   *fakeapi.Jira
	// The environment of whoever runs the command, and which of it was read.
	env  map[string]string
	read map[string]int
	// What `gh auth token` prints; empty when the program is not there.
	gh      string
	ghCalls [][]string
	// What the keychain holds under the name of a variable (ADR 0078); empty when nothing.
	keychain string
}

func newRemoteProject(t *testing.T) *remoteProject {
	t.Helper()
	github := &fakeapi.GitHub{
		Repository: "acme/orders", Token: remoteToken,
		Issues: []fakeapi.Issue{
			{Number: 1, Title: "Backups are kept for 7 days only", State: "closed", Updated: "2026-02-03T10:00:00Z", Body: "The policy asks for 14. See ADR 1 and #3.\n",
				Comments: []fakeapi.Comment{{ID: 101, Body: "Agreed.", Updated: "2026-02-04T09:00:00Z"}}},
			{Number: 3, Title: "Keep backups for 14 days", State: "closed", Pull: true, Merged: true, Updated: "2026-02-10T09:30:00Z", Body: "Closes #1.\n",
				Commits: []fakeapi.Commit{{SHA: "1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d", Message: "Keep backups for 14 days"}}},
		},
	}
	jira := &fakeapi.Jira{
		Email: remoteEmail, Token: remoteToken, EmbeddedComments: 5,
		Issues: []fakeapi.JiraIssue{
			{Key: "ORD-42", Summary: "Increase database backup retention", Status: "Done", Type: "Task", Updated: "2026-02-03T10:00:00.000+0000",
				Description: "Decided in ADR 1.", Links: []fakeapi.JiraLink{{Name: "Blocks", Inward: "is blocked by", Outward: "blocks", Key: "ORD-57"}},
				Comments: []fakeapi.JiraComment{{ID: "10001", Body: "Agreed.", Updated: "2026-02-04T09:00:00.000+0000"}}},
		},
	}
	githubServer, jiraServer := httptest.NewServer(github), httptest.NewServer(jira)
	t.Cleanup(githubServer.Close)
	t.Cleanup(jiraServer.Close)
	return &remoteProject{
		testProject: newProject(t, remoteConfig,
			"docs/adr/0001-retention.md", "# ADR 0001: Retention\n\nStatus: accepted\n\n## Context\n\nORD-42 asked for it.\n\n## Decision\n\nKeep backups for 14 days.\n"),
		github: github, jira: jira,
		env: map[string]string{
			"ATLAS_GITHUB_API_URL": githubServer.URL, "ATLAS_GITHUB_TOKEN": remoteToken,
			"ATLAS_JIRA_URL": jiraServer.URL, "ATLAS_JIRA_EMAIL": remoteEmail, "ATLAS_JIRA_TOKEN": remoteToken,
		},
		read: map[string]int{},
	}
}

func (p *remoteProject) atlas(argv ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := Main(argv, IO{
		Cwd:     p.directory,
		Stdout:  func(text string) { stdout.WriteString(text) },
		Stderr:  func(text string) { stderr.WriteString(text) },
		Now:     func() string { return p.now },
		Catalog: BuiltInDomains,
		Build:   func() string { return "a-build-for-tests" },
		Getenv: func(name string) string {
			if name == "XDG_CONFIG_HOME" {
				return p.home
			}
			p.read[name]++
			return p.env[name]
		},
		Output: func(name string, args ...string) (string, error) {
			p.ghCalls = append(p.ghCalls, append([]string{name}, args...))
			if name == keychainProgram() {
				if p.keychain == "" {
					return "", errors.New("the item could not be found in the keychain")
				}
				return p.keychain + "\n", nil
			}
			if p.gh == "" || name != "gh" {
				return "", errors.New("executable file not found")
			}
			return p.gh + "\n", nil
		},
	})
	return code, stdout.String(), stderr.String()
}

func (p *remoteProject) json(argv ...string) (int, jsonx.Object) {
	p.t.Helper()
	code, stdout, _ := p.atlas(append(argv, "--json")...)
	value, err := jsonx.Parse(stdout)
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q", argv, stdout)
	}
	return code, value.(jsonx.Object)
}

func (p *remoteProject) requests() int {
	return len(p.github.Requests()) + len(p.jira.Requests())
}

// holdsNothingOfTheCaller fails when text holds a credential, an address of a fake or a person.
func (p *remoteProject) holdsNothingOfTheCaller(name, text string) {
	p.t.Helper()
	banned := []string{remoteToken, remoteEmail, "127.0.0.1", "someone-synthetic", "Someone Synthetic"}
	for _, value := range p.env {
		banned = append(banned, value)
	}
	for _, value := range banned {
		if value != "" && strings.Contains(text, value) {
			p.t.Errorf("%s holds %q", name, value)
		}
	}
}

func skippedIn(data jsonx.Object, sourceID string) string {
	sources, _ := data.Get("sources")
	for _, entry := range sources.([]any) {
		source := entry.(jsonx.Object)
		if id, _ := source.Get("sourceId"); id == sourceID {
			skipped, _ := source.Get("skipped")
			return jsonx.Stringify(skipped, 0)
		}
	}
	return "?"
}

func TestRemoteSourcesThroughTheCommandLine(t *testing.T) {
	project := newRemoteProject(t)

	// Without the caller's word nothing is asked, and nothing of the caller's is read.
	code, data := project.json("index")
	if code != 0 || skippedIn(data, "src:github") != `{"network_not_authorized":1}` || skippedIn(data, "src:jira") != `{"network_not_authorized":1}` {
		t.Fatalf("index without the network: %d %s", code, jsonx.Stringify(data, 0))
	}
	if project.requests() != 0 || len(project.read) != 0 || len(project.ghCalls) != 0 {
		t.Fatalf("%d requests, read %v, ran %v", project.requests(), project.read, project.ghCalls)
	}

	code, stdout, stderr := project.atlas("index", "--allow-network")
	if code != 0 || stderr != "" {
		t.Fatalf("index: %d %s %s", code, stdout, stderr)
	}
	project.holdsNothingOfTheCaller("the output of index", stdout)
	project.holdsNothingOfTheCaller("the index", project.read2(".atlas/atlas-index.json"))
	for _, expected := range []string{`"id":"issue:ORD-42"`, `"id":"issue:acme/orders/1"`, `"id":"change:acme/orders/3"`, `"adapter":"github"`, `"adapter":"jira"`} {
		if !strings.Contains(project.read2(".atlas/atlas-index.json"), expected) {
			t.Errorf("the index lacks %s", expected)
		}
	}

	// What was indexed is read like anything else, with no request.
	before := project.requests()
	code, inspected := project.json("inspect", "issue:ORD-42")
	text := jsonx.Stringify(inspected, 0)
	for _, expected := range []string{"decision:adr-0001", "Recorded state: Done.", "ORD-42 is linked to ORD-57 (blocks), which is not in this index."} {
		if code != 0 || !strings.Contains(text, expected) {
			t.Errorf("inspect lacks %q: %s", expected, text)
		}
	}
	for _, argv := range [][]string{{"search", "retention"}, {"context", "why 14 days"}, {"impact", "issue:ORD-42"}, {"status"}, {"explore"}, {"doctor"}} {
		if code, stdout, stderr := project.atlas(argv...); code != 0 {
			t.Errorf("%v: %d %s %s", argv, code, stdout, stderr)
		} else {
			project.holdsNothingOfTheCaller("the output of "+argv[0], stdout)
		}
	}
	project.holdsNothingOfTheCaller("the explorer file", project.read2(".atlas/explorer.html"))
	if project.requests() != before {
		t.Errorf("%d requests were made by commands that only read the index", project.requests()-before)
	}

	// Checking evidence against a remote source needs the caller's word too.
	code, data = project.json("status", "--verify")
	verification, _ := data.Get("verification")
	if code != 0 || !strings.Contains(jsonx.Stringify(verification, 0), `"inaccessible":`) || strings.Contains(jsonx.Stringify(verification, 0), `"inaccessible":0`) || project.requests() != before {
		t.Errorf("verify without the network: %s, %d requests", jsonx.Stringify(verification, 0), project.requests()-before)
	}
	code, data = project.json("status", "--verify", "--allow-network")
	verification, _ = data.Get("verification")
	if code != 0 || !strings.Contains(jsonx.Stringify(verification, 0), `"stale":0,"inaccessible":0`) || !strings.Contains(jsonx.Stringify(verification, 0), `"unverified":0`) {
		t.Errorf("verify: %s", jsonx.Stringify(verification, 0))
	}
}

func (p *remoteProject) read2(path string) string {
	data, err := os.ReadFile(filepath.Join(p.directory, filepath.FromSlash(path)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

func TestTheExplorerLinksOnlyToFilesOfTheProject(t *testing.T) {
	project := newRemoteProject(t)
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	code, data := project.json("explore")
	if links, _ := data.Get("sourceLinks"); code != 0 || links != 1.0 {
		t.Errorf("source links: %v", links)
	}
}

func TestDoctorDoesNotAskARemoteSource(t *testing.T) {
	project := newRemoteProject(t)
	code, data := project.json("doctor")
	text := jsonx.Stringify(data, 0)
	if project.requests() != 0 || len(project.ghCalls) != 0 {
		t.Errorf("doctor made %d requests and ran %v", project.requests(), project.ghCalls)
	}
	for _, expected := range []string{
		`{"id":"source:src:github","status":"ok","message":"Read over the network with the github adapter, and only by a command given --allow-network. Not asked now.",`,
		`{"id":"source:src:jira","status":"ok","message":"Read over the network with the jira adapter, and only by a command given --allow-network. Not asked now.",`,
		`"docs, aws, azure, code, tracker, sections, guide"`,
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("doctor lacks %s:\n%s", expected, text)
		}
	}
	_ = code
	project.holdsNothingOfTheCaller("the output of doctor", text)

	// What a remote source needs from the environment is named, never shown.
	delete(project.env, "ATLAS_JIRA_TOKEN")
	delete(project.env, "ATLAS_JIRA_EMAIL")
	_, data = project.json("doctor")
	if text := jsonx.Stringify(data, 0); !strings.Contains(text, `{"id":"source:src:jira","status":"warning","message":"Read over the network with the jira adapter. It needs ATLAS_JIRA_EMAIL and ATLAS_JIRA_TOKEN in the environment, which are not set. A token may be kept in the keychain under the name of its variable instead.",`) {
		t.Errorf("doctor: %s", text)
	}
}

func TestWhereTheTokenForTheCodeHostComesFrom(t *testing.T) {
	for name, check := range map[string]struct {
		env      map[string]string
		gh       string
		keychain string
		works    bool
		ghCalls  int
	}{
		"its own variable first":            {env: map[string]string{"ATLAS_GITHUB_TOKEN": remoteToken, "GITHUB_TOKEN": "wrong", "GH_TOKEN": "wrong"}, works: true},
		"then the usual variable":           {env: map[string]string{"GITHUB_TOKEN": remoteToken, "GH_TOKEN": "wrong"}, gh: "wrong", works: true},
		"then the other usual variable":     {env: map[string]string{"GH_TOKEN": remoteToken}, gh: "wrong", works: true},
		"then the keychain":                 {env: map[string]string{}, keychain: remoteToken, gh: "wrong", works: true, ghCalls: 1},
		"then the command line of the host": {env: map[string]string{}, gh: remoteToken, works: true, ghCalls: 2},
		"and nothing when there is none":    {env: map[string]string{}, works: false, ghCalls: 2},
		"a value that is not a token":       {env: map[string]string{"ATLAS_GITHUB_TOKEN": "two words\nand a line"}, works: false},
	} {
		t.Run(name, func(t *testing.T) {
			project := newRemoteProject(t)
			address := project.env["ATLAS_GITHUB_API_URL"]
			for _, variable := range []string{"ATLAS_GITHUB_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"} {
				delete(project.env, variable)
			}
			for variable, value := range check.env {
				project.env[variable] = value
			}
			project.gh, project.keychain = check.gh, check.keychain
			code, data := project.json("index", "--allow-network")
			if check.works {
				if code != 0 || skippedIn(data, "src:github") != `{"no_extractor":2}` {
					t.Errorf("index: %d %s", code, jsonx.Stringify(data, 0))
				}
			} else if failure, _ := data.Get("error"); code != 1 || !strings.Contains(jsonx.Stringify(failure, 0), `"code":"source_not_configured"`) ||
				!strings.Contains(jsonx.Stringify(failure, 0), "src:github") || len(project.github.Requests()) != 0 {
				t.Errorf("index: %d %s", code, jsonx.Stringify(data, 0))
			}
			if len(project.ghCalls) != check.ghCalls {
				t.Errorf("gh was run %d times: %v", len(project.ghCalls), project.ghCalls)
			}
			// The fake is not the public host, so the command line is asked for the token of this host.
			// The keychain is asked first, under the name of the variable; then the command line
			// of the host, for the token of this host: the fake is not the public host.
			if check.ghCalls >= 1 && strings.Join(project.ghCalls[0], " ") != strings.Join(keychainArguments("ATLAS_GITHUB_TOKEN"), " ") {
				t.Errorf("ran %q", strings.Join(project.ghCalls[0], " "))
			}
			if check.ghCalls == 2 {
				host := strings.TrimPrefix(address, "http://")
				if got := strings.Join(project.ghCalls[1], " "); got != "gh auth token --hostname "+host {
					t.Errorf("ran %q", got)
				}
			}
			project.holdsNothingOfTheCaller("the output", jsonx.Stringify(data, 0))
		})
	}
}

// keychainProgram is the program the keychain of this system is asked with.
func keychainProgram() string { return keychainArguments("")[0] }

func keychainArguments(variable string) []string {
	if runtime.GOOS == "darwin" {
		return []string{"security", "find-generic-password", "-s", variable, "-w"}
	}
	return []string{"secret-tool", "lookup", "service", variable}
}

func TestARemoteSourceThatLacksWhatItNeedsIsNamedBeforeAnythingIsRead(t *testing.T) {
	project := newRemoteProject(t)
	delete(project.env, "ATLAS_JIRA_URL")
	delete(project.env, "ATLAS_JIRA_TOKEN")
	code, data := project.json("index", "--allow-network")
	failure, _ := data.Get("error")
	text := jsonx.Stringify(failure, 0)
	if code != 1 || !strings.Contains(text, `"code":"source_not_configured"`) || !strings.Contains(text, "src:jira needs ATLAS_JIRA_URL and ATLAS_JIRA_TOKEN in the environment") {
		t.Errorf("index: %d %s", code, text)
	}
	if project.requests() != 0 || exists(filepath.Join(project.directory, ".atlas", "atlas-index.json")) {
		t.Errorf("%d requests were made, or an index was written", project.requests())
	}

	// An address a credential may not be sent to is refused, and not repeated.
	project.env["ATLAS_JIRA_URL"], project.env["ATLAS_JIRA_TOKEN"] = "http://tracker.example.invalid", remoteToken
	code, data = project.json("index", "--allow-network")
	failure, _ = data.Get("error")
	if text := jsonx.Stringify(failure, 0); code != 1 || !strings.Contains(text, `"code":"source_not_configured"`) || !strings.Contains(text, "ATLAS_JIRA_URL must be an https address") || strings.Contains(text, "tracker.example.invalid") {
		t.Errorf("index: %d %s", code, text)
	}
}

func TestTheConfigurationOfARemoteSource(t *testing.T) {
	for name, check := range map[string]struct{ source, message string }{
		"a code host without a repository": {`{"id":"src:github","adapter":"github","description":"x"}`, "repository"},
		"a repository that is not one":     {`{"id":"src:github","adapter":"github","repository":"../../etc","description":"x"}`, "repository"},
		"a repository with an address":     {`{"id":"src:github","adapter":"github","repository":"https://evil.example.invalid/acme/orders","description":"x"}`, "repository"},
		"a tracker without a project":      {`{"id":"src:jira","adapter":"jira","description":"x"}`, "project"},
		"a project that is a query":        {`{"id":"src:jira","adapter":"jira","project":"ORD\" OR \"x\"=\"x","description":"x"}`, "project"},
	} {
		project := newProject(t, `{"version":1,"sources":[`+check.source+`]}`)
		code, data := project.json("status")
		failure, _ := data.Get("error")
		if text := jsonx.Stringify(failure, 0); code != 1 || !strings.Contains(text, `"code":"invalid_config"`) || !strings.Contains(text, check.message) {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
}

func TestAConfigurationCannotSayWhereACredentialIsSent(t *testing.T) {
	// The configuration is a file of the project and may come from someone else. Whatever it
	// holds, requests go where the caller's environment says, and nowhere else.
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a request was sent to an address from the configuration: %s, with %q", r.URL.Path, r.Header.Get("Authorization"))
	}))
	defer elsewhere.Close()
	project := newRemoteProject(t)
	project.write(".atlas/config.json", `{"version":1,"sources":[
	  {"id":"src:github","adapter":"github","repository":"acme/orders","description":"x","root":"`+elsewhere.URL+`",
	   "url":"`+elsewhere.URL+`","baseUrl":"`+elsewhere.URL+`","apiUrl":"`+elsewhere.URL+`","tokenEnv":"ATLAS_JIRA_TOKEN"}
	]}`)
	code, data := project.json("index", "--allow-network")
	if code == 0 {
		if len(project.github.Requests()) == 0 {
			t.Error("nothing was asked of the address the environment gives")
		}
	} else if failure, _ := data.Get("error"); !strings.Contains(jsonx.Stringify(failure, 0), "source_outside_project") && !strings.Contains(jsonx.Stringify(failure, 0), "invalid_config") {
		t.Errorf("index: %s", jsonx.Stringify(data, 0))
	}
}

func TestAnUpdateDoesNotAskAgainForTheCommitsOfAMergedPullRequest(t *testing.T) {
	project := newRemoteProject(t)
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	first := project.github.Count("/pulls/3/commits")
	listings := project.github.Count("/issues?")

	// The second run lists the repository again and takes the commits from what it kept.
	code, data := project.json("index", "--allow-network")
	update, _ := data.Get("update")
	if code != 0 || !strings.Contains(jsonx.Stringify(update, 0), `"mode":"incremental"`) {
		t.Fatalf("the second run: %s", jsonx.Stringify(data, 0))
	}
	if project.github.Count("/pulls/3/commits") != first || project.github.Count("/issues?") != listings+1 {
		t.Errorf("requests of the second run: %v", project.github.Requests())
	}
	updated := project.read2(".atlas/atlas-index.json")
	if !strings.Contains(updated, "pulls/3/commits/1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d.md") {
		t.Error("the commit is not in the updated index")
	}

	// What changed since is seen without asking for them either.
	_, data = project.json("status", "--changes", "--allow-network")
	changes, _ := data.Get("changes")
	if !strings.Contains(jsonx.Stringify(changes, 0), `"upToDate":true`) || project.github.Count("/pulls/3/commits") != first {
		t.Errorf("status --changes: %s, requests %v", jsonx.Stringify(changes, 0), project.github.Requests())
	}

	// A full rebuild asks for everything, and writes the same index.
	if code, _, stderr := project.atlas("index", "--allow-network", "--full"); code != 0 {
		t.Fatal(stderr)
	}
	if project.github.Count("/pulls/3/commits") != first+1 {
		t.Errorf("a full rebuild made %d requests for the commits", project.github.Count("/pulls/3/commits")-first)
	}
	if project.read2(".atlas/atlas-index.json") != updated {
		t.Error("the updated index is not the one a full rebuild writes")
	}

	// A pull request that reads otherwise now is asked about again.
	project.github.Issues[1].Title += ", and more"
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	if project.github.Count("/pulls/3/commits") != first+2 {
		t.Errorf("%d requests for the commits of a pull request that changed", project.github.Count("/pulls/3/commits")-first-1)
	}
}

// A token of a tracker may be kept in the keychain under the name of its variable (ADR 0078):
// what the environment does not hold is asked of it, by a command that reads, and by no other.
func TestATokenOfATrackerFromTheKeychain(t *testing.T) {
	project := newRemoteProject(t)
	delete(project.env, "ATLAS_JIRA_TOKEN")
	project.keychain = remoteToken
	if code, data := project.json("index", "--allow-network"); code != 0 {
		t.Fatalf("index: %d %s", code, jsonx.Stringify(data, 0))
	}
	asked := false
	for _, call := range project.ghCalls {
		asked = asked || strings.Join(call, " ") == strings.Join(keychainArguments("ATLAS_JIRA_TOKEN"), " ")
	}
	if !asked {
		t.Errorf("the keychain was not asked: %v", project.ghCalls)
	}
	project.ghCalls = nil
	if code, _, _ := project.atlas("doctor"); code != 0 || len(project.ghCalls) != 0 {
		t.Errorf("doctor ran %v", project.ghCalls)
	}
	project.keychain = ""
	code, data := project.json("index", "--allow-network")
	if failure, _ := data.Get("error"); code != 1 || !strings.Contains(jsonx.Stringify(failure, 0), "ATLAS_JIRA_TOKEN in the environment or in the keychain") {
		t.Errorf("index: %d %s", code, jsonx.Stringify(data, 0))
	}
}
