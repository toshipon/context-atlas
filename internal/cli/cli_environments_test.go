package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A source can name the families of environments of a project that no rule recognizes: the
// explorer then sets exactly those directories side by side (ADR 0025).
func TestTheEnvironmentsAConfigurationNames(t *testing.T) {
	config := `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project",` +
		`"environments":{"web":["deploy/dev","deploy/prod"],"jobs":["batch/dev","batch/prod","batch/qa"]}}]}`
	p := explorable(t, config)
	if code, output := p.json("export", "--out", "page.html"); code != 0 {
		t.Fatalf("export: %d %v", code, output)
	}
	_, data := p.embedded("page.html")
	found, present := data.Get("environments")
	if !present {
		t.Fatal("the document holds no environments")
	}
	expect(t, "environments", jsonx.Stringify(found, 0),
		`{"src:repo":{"web":["deploy/dev","deploy/prod"],"jobs":["batch/dev","batch/prod","batch/qa"]}}`)

	// A document of a project whose configuration names none holds no such field.
	plain := explorable(t, "")
	if code, output := plain.json("export", "--out", "page.html"); code != 0 {
		t.Fatalf("export: %d %v", code, output)
	}
	if _, data := plain.embedded("page.html"); has(data, "environments") {
		t.Error("a document without environments in the configuration holds the field")
	}
}

func has(object jsonx.Object, key string) bool {
	_, present := object.Get(key)
	return present
}

func TestTheEnvironmentsOfAConfigurationAreChecked(t *testing.T) {
	source := func(environments string) string {
		return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"x","environments":` + environments + `}]}`
	}
	for name, environments := range map[string]string{
		"a path that leaves the source": `{"web":["../dev","prod"]}`,
		"an absolute path":              `{"web":["/dev","prod"]}`,
		"a path with a dot":             `{"web":["./dev","prod"]}`,
		"a path that ends in a slash":   `{"web":["dev/","prod"]}`,
		"the root of the source":        `{"web":[".","prod"]}`,
		"a backslash":                   `{"web":["env\\dev","prod"]}`,
		"one directory, nothing beside": `{"web":["dev"]}`,
		"a directory named twice":       `{"web":["dev","prod"],"jobs":["dev","qa"]}`,
		"a list that is not one":        `{"web":"dev"}`,
		"a family without a name":       `{"":["dev","prod"]}`,
	} {
		p := newProject(t, source(environments), noteFiles...)
		code, output := p.json("index")
		if code != 1 || at(output, "error.code") != "invalid_config" {
			t.Errorf("%s: %d %v", name, code, output)
			continue
		}
		if message, _ := at(output, "error.message").(string); !strings.Contains(message, "environments") {
			t.Errorf("%s: the message does not say where: %s", name, message)
		}
	}
	// No family at all is allowed: it says the source has no environments.
	p := newProject(t, source(`{}`), noteFiles...)
	if code, output := p.json("index"); code != 0 {
		t.Errorf("no family: %d %v", code, output)
	}
}

// A file of values a source does not read is said, wherever a reader could take its absence for
// "not set" (ADR 0084): at the end of what index prints, as the first check of doctor, and in the
// data document of the explorer. Its lines are not read for it.
func TestFilesOfValuesASourceDoesNotReadAreSaid(t *testing.T) {
	files := []string{
		"envs/dev/main.tf", "variable \"replicas\" {\n  default = 1\n}\n",
		"envs/dev/terraform.tfvars", "replicas = 2\n",
		"envs/prod/main.tf", "variable \"replicas\" {\n  default = 1\n}\n",
		"envs/prod/terraform.tfvars", "replicas = 4\n",
	}
	source := func(more string) string {
		return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project"` + more + `}]}`
	}
	plain := newProject(t, source(`,"tfvars":false`), files...)
	plain.catalog = BuiltInDomains
	code, text, _ := plain.atlas("index", "--lang", "ja")
	if code != 0 {
		t.Fatalf("index: exit %d\n%s", code, text)
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if last := lines[len(lines)-1]; last != `値ファイル 2 件を読んでいません（ソースが "tfvars": false としています。外すか true にすると読めます）。比べた値の「設定なし」は、これらのファイルで設定されているかもしれません。` {
		t.Errorf("the last line of index: %q", last)
	}
	_, english, _ := plain.atlas("index")
	if !strings.Contains(english, `2 files of values are not read (the source says "tfvars": false; remove it, or set it to true, to read them). A value compared as "not set" may be set in them.`) {
		t.Errorf("index in English:\n%s", english)
	}
	_, data := plain.json("index")
	if got := at(data, "unreadValueFiles.1.path"); got != "envs/prod/terraform.tfvars" {
		t.Errorf("unreadValueFiles: %v", at(data, "unreadValueFiles"))
	}
	_, doctor := plain.json("doctor")
	if at(doctor, "checks.0.id") != "value-files" || at(doctor, "checks.0.status") != "warning" {
		t.Errorf("the first check of doctor: %v", at(doctor, "checks.0"))
	}
	plain.atlas("explore")
	if page := plain.read(".atlas/explorer.html"); !strings.Contains(page, `"unreadValueFiles"`) || strings.Contains(page, "replicas = 4") {
		t.Error("the data document lists the files, and holds no line of them")
	}

	told := newProject(t, source(""), files...)
	told.catalog = BuiltInDomains
	_, said, _ := told.atlas("index")
	_, checks, _ := told.atlas("doctor")
	if strings.Contains(said, "files of values") || strings.Contains(checks, "value-files") {
		t.Errorf("a source that reads them says nothing of them:\n%s\n%s", said, checks)
	}
}

// The files of values are listed only for a source in the project, the way the source lists
// files: a root elsewhere on the machine is not looked at, and a Git source names only what Git
// lists (ADR 0084).
func TestFilesOfValuesAreListedOnlyWhereTheSourceWouldList(t *testing.T) {
	elsewhere := newProject(t, "", "env/prod/terraform.tfvars", "replicas = 4\n")
	p := newProject(t, `{"version":1,"sources":[{"id":"src:out","adapter":"filesystem","root":"`+elsewhere.directory+`","description":"Elsewhere","tfvars":false}]}`)
	if unread := unreadValueFiles(p.directory, mustConfig(t, p).sources, IO{}); len(unread) != 0 {
		t.Errorf("a root outside the project was listed: %v", unread)
	}
	_, checks, _ := p.atlas("doctor")
	if strings.Contains(checks, "value-files") {
		t.Errorf("doctor looked at a root outside the project:\n%s", checks)
	}
}

func mustConfig(t *testing.T, p *testProject) *config {
	t.Helper()
	loaded, failure := loadConfig(p.directory)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return loaded
}
