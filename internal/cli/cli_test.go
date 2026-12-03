package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
)

const testNow = "2026-06-01T00:00:00Z"

// notes reads a toy format for `.notes` files, one record per line: `entity <id> <name...>`,
// `edge <from> <to>`, `claim <subject> <statement...>`, `unknown <subject> <statement...>`.
// Each record cites its own line.
type notes struct{}

func (notes) ExtractorID() string { return "notes" }
func (notes) AppliesTo(item core.SourceItem) bool {
	return strings.HasSuffix(item.Locator.Path, ".notes")
}
func (notes) Extract(item core.SourceItem, content core.UntrustedText) (core.ExtractionResult, error) {
	records := pipeline.NewRecordBuilder("notes", item, string(content))
	for position, line := range strings.Split(string(content), "\n") {
		parts := strings.Split(line, " ")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		kind, first, text := parts[0], parts[1], strings.Join(parts[2:], " ")
		evidence := []core.Evidence{records.Evidence(&core.Lines{Start: position + 1, End: position + 1}, "")}
		switch kind {
		case "entity":
			name := text
			if name == "" {
				name = first
			}
			records.Entity(first, "component", name, "Declared in "+item.Locator.Path+".", "", pipeline.Asserted{Evidence: evidence})
		case "edge":
			records.Relationship("depends_on", first, text, pipeline.Asserted{Evidence: evidence})
		case "claim":
			records.Claim("claim:"+first+"/"+strconv.Itoa(position+1), []string{first}, text, pipeline.Asserted{Evidence: evidence})
		case "unknown":
			records.Claim("claim:"+first+"/"+strconv.Itoa(position+1), []string{first}, text, pipeline.Asserted{Status: core.Unknown})
		}
	}
	return records.Result(), nil
}

var notesCatalog = Catalog{{ID: "notes", New: func() DomainUnit {
	return DomainUnit{Domain: core.DomainAdapter{
		Definition: &core.DomainDefinition{ID: "notes", Version: "1", Description: "Toy domain for CLI tests"},
		Extractors: []core.Extractor{notes{}},
	}}
}}}

type testProject struct {
	t         *testing.T
	directory string
	now       string
	// Which build of atlas the test stands in for.
	build string
	// The domains; those of the toy format when nil.
	catalog Catalog
	// The clock a source judges the age of a file by; that of the machine when nil.
	clock func() time.Time
	// Lines of standard input for the next run.
	input []string
	// XDG_CONFIG_HOME of the person who runs the commands: where a learner's file is kept
	// (ADR 0097, amended). Empty: neither it nor HOME is set.
	home string
	// The locale of the machine the commands run on (LANG); English when empty.
	locale string
}

// The key every test project gives its learner's file, so that what is written is the same
// from run to run.
const testLearningKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

const defaultConfig = `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project"}]}`

// newProject makes a project directory with files and a configuration. An empty configuration
// leaves the project without one.
func newProject(t *testing.T, config string, files ...string) *testProject {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &testProject{t: t, directory: directory, now: testNow, build: "a-build-for-tests", home: t.TempDir()}
	for i := 0; i+1 < len(files); i += 2 {
		p.write(files[i], files[i+1])
	}
	if config != "" {
		p.write(".atlas/config.json", config)
	}
	return p
}

func (p *testProject) write(path, text string) {
	p.t.Helper()
	file := filepath.Join(p.directory, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *testProject) read(path string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.directory, filepath.FromSlash(path)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// atlas runs the CLI in this project and returns what it printed.
func (p *testProject) atlas(argv ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	catalog := p.catalog
	if catalog == nil {
		catalog = notesCatalog
	}
	code := Main(argv, IO{
		Cwd:     p.directory,
		Stdout:  func(text string) { stdout.WriteString(text) },
		Stderr:  func(text string) { stderr.WriteString(text) },
		Now:     func() string { return p.now },
		Catalog: catalog,
		Build:   func() string { return p.build },
		Clock:   p.clock,
		NewKey:  func() (string, error) { return testLearningKey, nil },
		Stdin:   strings.NewReader(strings.Join(p.input, "\n")),
		Getenv:  p.getenv,
		Locale:  p.locale,
	})
	p.input = nil
	return code, stdout.String(), stderr.String()
}

// getenv is the environment the commands of this project run in: XDG_CONFIG_HOME and nothing else.
func (p *testProject) getenv(name string) string {
	if name == "XDG_CONFIG_HOME" {
		return p.home
	}
	return ""
}

// learningDirectory is the directory of the learner's file of this project when it is registered
// under no name: under the home, by the hash of the directory of the project (ADR 0097, amended).
func (p *testProject) learningDirectory() string {
	sum := sha256.Sum256([]byte(p.directory))
	return filepath.Join(p.home, "context-atlas", "learning", "directories", hex.EncodeToString(sum[:16]))
}

// learningFile is the text of the learner's file of this project.
func (p *testProject) learningFile() string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.learningDirectory(), storage.LearningFileName))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// json runs with `--json` and parses the output.
func (p *testProject) json(argv ...string) (int, jsonx.Object) {
	p.t.Helper()
	code, stdout, _ := p.atlas(append(argv, "--json")...)
	value, err := jsonx.Parse(stdout)
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q", argv, stdout)
	}
	return code, value.(jsonx.Object)
}

// at reads a value out of JSON output by a path such as `error.code` or `hits.0.id`.
func at(value any, path string) any {
	for _, key := range strings.Split(path, ".") {
		switch v := value.(type) {
		case jsonx.Object:
			value, _ = v.Get(key)
		case []any:
			position, err := strconv.Atoi(key)
			if err != nil || position >= len(v) {
				return nil
			}
			value = v[position]
		default:
			return nil
		}
	}
	return value
}

func expect(t *testing.T, name string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

var noteFiles = []string{
	"a.notes", "entity component:a Alpha gateway\nentity component:b Beta store\nedge component:a component:b\nnote this line is body text that no record repeats",
	"docs/b.notes", "claim component:a Alpha is first.\nunknown component:b Nobody wrote down why.",
}

func indexed(t *testing.T, config string) *testProject {
	t.Helper()
	if config == "" {
		config = defaultConfig
	}
	p := newProject(t, config, noteFiles...)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	return p
}

func TestAtlasIndex(t *testing.T) {
	p := newProject(t, defaultConfig, noteFiles...)
	code, output := p.json("index")
	expect(t, "exit code", code, 0)
	expect(t, "ok", at(output, "ok"), true)
	expect(t, "index file", at(output, "indexFile"), ".atlas/atlas-index.json")
	expect(t, "entities", at(output, "records.entities"), 2.0)
	expect(t, "discovered", at(output, "sources.0.discovered"), 2.0)
	if _, failure, err := storage.LoadIndex(filepath.Join(p.directory, ".atlas")); failure != nil || err != nil {
		t.Errorf("the index does not load: %v %v", failure, err)
	}

	// Private to its owner, and no path of the machine in the output.
	info, _ := os.Stat(filepath.Join(p.directory, ".atlas", "atlas-index.json"))
	if info.Mode().Perm() != 0o600 || strings.Contains(jsonx.Stringify(output, 0), p.directory) {
		t.Errorf("mode %o, or a local path in the output", info.Mode().Perm())
	}

	// The same bytes when nothing changed, at any later time.
	before := p.read(".atlas/atlas-index.json")
	p.now = "2027-01-01T00:00:00Z"
	p.atlas("index")
	if p.read(".atlas/atlas-index.json") != before {
		t.Error("an unchanged project is indexed to other bytes")
	}

	_, text, _ := p.atlas("index")
	for _, want := range []string{"Indexed 2 of 2 documents", "2 entities, 1 relationships, 2 claims", "Wrote .atlas/atlas-index.json"} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary for people lacks %q:\n%s", want, text)
		}
	}
}

func TestAtlasIndexSecretsAndIgnoredFiles(t *testing.T) {
	keyID := "AKIA" + "IOSFODNN7EXAMPLE"
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project","ignore":["private/"]}]}`,
		"a.notes", "entity component:a Alpha\nclaim component:a The key is "+keyID+" today.",
		".env", "entity component:env Secret", "private/x.notes", "entity component:private Private", "node_modules/p/x.notes", "entity component:dep Dep")
	code, output := p.json("index")
	expect(t, "exit code", code, 0)
	expect(t, "where the secret was", at(output, "secretFindings.0.field"), "statement")
	expect(t, "what pattern", at(output, "secretFindings.0.rule"), "aws-access-key-id")
	index := p.read(".atlas/atlas-index.json")
	if strings.Contains(index, "AKIA") || strings.Contains(jsonx.Stringify(output, 0), "AKIA") || !strings.Contains(index, "[redacted]") {
		t.Error("the secret is in the index or in the output")
	}
	// Files that are ignored by default or by configuration are never read.
	for _, id := range []string{"component:env", "component:private", "component:dep"} {
		if strings.Contains(index, id) {
			t.Errorf("%s was indexed", id)
		}
	}
	expect(t, "discovered", at(output, "sources.0.discovered"), 1.0)
}

func TestAtlasIndexSourceRootAndBrokenTarget(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":"sub","description":"Part"}]}`,
		"sub/a.notes", "entity component:a Alpha", "outside.notes", "entity component:outside Outside")
	_, output := p.json("index")
	expect(t, "a source root given relative to the project", at(output, "records.entities"), 1.0)

	// An index that is not a regular file is not replaced.
	other := newProject(t, defaultConfig, noteFiles...)
	other.write("elsewhere.json", "untouched")
	if err := os.Symlink(filepath.Join(other.directory, "elsewhere.json"), filepath.Join(other.directory, ".atlas", "atlas-index.json")); err != nil {
		t.Fatal(err)
	}
	code, output := other.json("index")
	expect(t, "exit code", code, 1)
	expect(t, "error code", at(output, "error.code"), "save_failed")
	expect(t, "the file behind the link", other.read("elsewhere.json"), "untouched")
	if strings.Contains(jsonx.Stringify(output, 0), other.directory) {
		t.Error("a local path in the output")
	}
}

func TestConfiguration(t *testing.T) {
	none := newProject(t, "", noteFiles...)
	for _, command := range []string{"index", "status", "search", "inspect", "context", "impact"} {
		code, output := none.json(command, "x")
		if code != 1 || at(output, "error.code") != "no_config" {
			t.Errorf("%s without a configuration: %d %v", command, code, output)
		}
	}
	_, _, stderr := none.atlas("status")
	if !strings.Contains(stderr, `Run "atlas init"`) {
		t.Errorf("no hint: %s", stderr)
	}

	for name, config := range map[string]string{
		"not JSON":                    "{ not json",
		"another version":             `{"version":2,"sources":[{"id":"s","adapter":"filesystem","description":"x"}]}`,
		"no source":                   `{"version":1,"sources":[]}`,
		"an adapter it lacks":         `{"version":1,"sources":[{"id":"s","adapter":"ftp","description":"x"}]}`,
		"a key it does not know":      `{"version":1,"sources":[{"id":"s","adapter":"filesystem","description":"x","token":"y"}]}`,
		"options the adapter refuses": `{"version":1,"sources":[{"id":"s","adapter":"filesystem","description":"x","ignore":["!negated"]}]}`,
	} {
		p := newProject(t, config, noteFiles...)
		if code, output := p.json("index"); code != 1 || at(output, "error.code") != "invalid_config" {
			t.Errorf("%s: %d %v", name, code, output)
		}
	}

	unknown := newProject(t, `{"version":1,"sources":[{"id":"s","adapter":"filesystem","description":"x"}],"domains":["notes","nope"]}`, noteFiles...)
	code, output := unknown.json("index")
	expect(t, "exit code", code, 1)
	expect(t, "a domain it does not have", at(output, "error.message"), "Unknown domains: nope. Available: notes.")

	// Another project directory, when told to.
	elsewhere := newProject(t, "")
	target := indexed(t, "")
	var stdout strings.Builder
	exit := Main([]string{"status", "--dir", target.directory, "--json"}, IO{Cwd: elsewhere.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {}, Now: func() string { return testNow }, Catalog: notesCatalog})
	if exit != 0 || !strings.Contains(stdout.String(), `"entities": 2`) {
		t.Errorf("--dir: exit %d, %s", exit, stdout.String())
	}
}

func TestAtlasStatus(t *testing.T) {
	p := indexed(t, "")
	code, output := p.json("status")
	expect(t, "exit code", code, 0)
	expect(t, "entities", at(output, "records.entities"), 2.0)
	expect(t, "types", at(output, "entityTypes.component"), 2.0)
	expect(t, "relationship types", at(output, "relationshipTypes.depends_on"), 1.0)
	expect(t, "statuses", at(output, "statuses.confirmed_fact"), 4.0)
	expect(t, "unknown", at(output, "gaps.unknown"), 1.0)
	expect(t, "evidence of the source", at(output, "sources.0.evidence"), 4.0)

	fresh := newProject(t, defaultConfig, noteFiles...)
	code, output = fresh.json("status")
	expect(t, "before an index is built", at(output, "error.code"), "no_index")
	expect(t, "exit code", code, 1)

	code, output = p.json("status", "--verify")
	expect(t, "exit code", code, 0)
	expect(t, "fetched", at(output, "verification.evidence.fetched"), 4.0)
	expect(t, "unverified", at(output, "verification.confirmed.unverified"), 0.0)
	expect(t, "share", at(output, "verification.confirmed.share"), 0.0)

	// Evidence that went stale or missing after indexing.
	p.write("a.notes", "entity component:a Alpha gateway, renamed\nentity component:b Beta store\nedge component:a component:b")
	if err := os.Remove(filepath.Join(p.directory, "docs", "b.notes")); err != nil {
		t.Fatal(err)
	}
	_, output = p.json("status", "--verify")
	expect(t, "stale", at(output, "verification.evidence.stale"), 1.0)
	expect(t, "inaccessible", at(output, "verification.evidence.inaccessible"), 1.0)
	expect(t, "the stale one", at(output, "verification.staleEvidenceIds.0"), "ev:a.notes#L1")
	expect(t, "confirmed records that no longer verify", at(output, "verification.confirmed.unverified"), 2.0)
	expect(t, "their share", at(output, "verification.confirmed.share"), 0.5)

	_, text, _ := p.atlas("status", "--verify")
	for _, want := range []string{"Index: .atlas/atlas-index.json", "2 entities, 1 relationships, 2 claims, 4 evidence from 1 source(s)", "Gaps: 1 unknown, 0 conflict", "Evidence verified: 2 of 4 (1 stale, 1 inaccessible)"} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary for people lacks %q:\n%s", want, text)
		}
	}
}

func TestCommandLine(t *testing.T) {
	p := newProject(t, defaultConfig)
	code, help, _ := p.atlas("--help")
	expect(t, "exit code", code, 0)
	for _, command := range []string{"init", "index", "status", "search", "inspect", "context", "impact", "doctor", "--dir", "--json"} {
		if !strings.Contains(help, command) {
			t.Errorf("the help does not mention %s", command)
		}
	}
	for name, argv := range map[string][]string{"no command": {}, "a command it does not have": {"frobnicate"}, "an option it does not have": {"status", "--frobnicate"}, "a method of an object": {"constructor"}} {
		code, stdout, stderr := p.atlas(argv...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "atlas --help") {
			t.Errorf("%s: exit %d, %q", name, code, stderr)
		}
	}

	// The binary itself.
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not installed")
	}
	binary := filepath.Join(t.TempDir(), "atlas")
	if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/atlas").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(binary, "--help").Output()
	if err != nil || string(out) != help {
		t.Errorf("the binary prints something else than Main: %v", err)
	}
	command := exec.Command(binary, "status", "--json", "--dir", p.directory)
	out, _ = command.Output()
	if command.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), `"no_index"`) {
		t.Errorf("the binary: exit %d, %s", command.ProcessState.ExitCode(), out)
	}
}

// The variable files of Terraform are read unless the configuration of a source says not to
// (ADR 0095), and what they set is stated only as far as the declarations of the source allow.
func TestVariableFilesAreReadUnlessASourceSaysNot(t *testing.T) {
	files := []string{
		"main.tf", "variable \"location\" {}\n\nvariable \"ops_contact\" {\n  sensitive = true\n}\n",
		"prod.tfvars", "location    = \"japaneast\"\nops_contact = \"oncall@example.invalid\"\n",
		"prod.tfvars.json", "{\"location\": \"elsewhere\"}\n",
	}
	source := func(more string) string {
		return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project"` + more + `}]}`
	}

	plain := newProject(t, source(`,"tfvars":false`), files...)
	plain.catalog = BuiltInDomains
	code, output := plain.json("index")
	expect(t, "exit code", code, 0)
	expect(t, "discovered when told not to", at(output, "sources.0.discovered"), 1.0)
	if strings.Contains(plain.read(".atlas/atlas-index.json"), "tfvars") {
		t.Error("a variable file was indexed by a source that was told not to read it")
	}

	told := newProject(t, source(""), files...)
	told.catalog = BuiltInDomains
	code, output = told.json("index")
	expect(t, "exit code", code, 0)
	expect(t, "discovered by default", at(output, "sources.0.discovered"), 3.0)
	index := told.read(".atlas/atlas-index.json")
	for _, want := range []string{`location is \"japaneast\" in prod.tfvars.`, "ops_contact is set in prod.tfvars to a value that is withheld because a variable of that name is declared sensitive.", `location is \"elsewhere\" in prod.tfvars.json.`} {
		if !strings.Contains(index, want) {
			t.Errorf("the index does not say: %s", want)
		}
	}
	for _, file := range []string{".atlas/atlas-index.json", ".atlas/atlas-state.jsonl"} {
		if text := told.read(file); strings.Contains(text, "oncall@example.invalid") {
			t.Errorf("%s holds a value that is withheld", file)
		}
	}
	_, found := told.json("search", "japaneast")
	expect(t, "found by its value", at(found, "hits.0.id"), "config:prod.tfvars/location")

	// An update says the same as a full rebuild.
	told.write("main.tf", "variable \"location\" {\n  sensitive = true\n}\n\nvariable \"ops_contact\" {\n  sensitive = true\n}\n")
	if code, _ := told.json("index"); code != 0 {
		t.Fatal("the update failed")
	}
	if strings.Contains(told.read(".atlas/atlas-index.json"), "japaneast") {
		t.Error("a value is still stated after its variable was declared sensitive")
	}

	refused := newProject(t, source(`,"tfvars":"yes"`), files...)
	refused.catalog = BuiltInDomains
	code, output = refused.json("index")
	expect(t, "exit code", code, 1)
	expect(t, "code", at(output, "error.code"), "invalid_config")
}

// The parameter files of CloudFormation are read only for a source whose configuration says
// so, and what they set is stated only as far as the templates of the source allow.
func TestParameterFilesAreReadOnlyWhenASourceSaysSo(t *testing.T) {
	files := []string{
		"stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Location:\n    Type: String\n  OpsContact:\n    Type: String\n    NoEcho: true\nResources:\n  Topic:\n    Type: AWS::SNS::Topic\n",
		"prod.json", "[\n  {\"ParameterKey\": \"Location\", \"ParameterValue\": \"ap-northeast-1\"},\n  {\"ParameterKey\": \"OpsContact\", \"ParameterValue\": \"oncall@example.invalid\"}\n]\n",
	}
	source := func(more string) string {
		return `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project"` + more + `}]}`
	}

	plain := newProject(t, source(""), files...)
	plain.catalog = BuiltInDomains
	code, _ := plain.json("index")
	expect(t, "exit code", code, 0)
	index := plain.read(".atlas/atlas-index.json")
	if !strings.Contains(index, `"stack:stack.yaml"`) {
		t.Error("the template was not indexed")
	}
	if strings.Contains(index, "config:prod.json") || strings.Contains(index, "ap-northeast-1") {
		t.Error("a parameter file was indexed by a source that was not told to read it")
	}

	told := newProject(t, source(`,"cloudformationParameters":true`), files...)
	told.catalog = BuiltInDomains
	code, _ = told.json("index")
	expect(t, "exit code", code, 0)
	index = told.read(".atlas/atlas-index.json")
	for _, want := range []string{"Location is ap-northeast-1 in prod.json.", "OpsContact is set in prod.json to a value that is withheld because a parameter of that name is declared NoEcho."} {
		if !strings.Contains(index, want) {
			t.Errorf("the index does not say: %s", want)
		}
	}
	for _, file := range []string{".atlas/atlas-index.json", ".atlas/atlas-state.jsonl"} {
		if text := told.read(file); strings.Contains(text, "oncall@example.invalid") {
			t.Errorf("%s holds a value that is withheld", file)
		}
	}
	// What a run remembers holds nothing a parameter file sets, stated or not.
	if strings.Contains(told.read(".atlas/atlas-state.jsonl"), "ap-northeast-1") {
		t.Error("what the run remembers holds a value of a parameter file")
	}
	_, found := told.json("search", "ap-northeast-1")
	expect(t, "found by its value", at(found, "hits.0.id"), "config:prod.json/Location")

	// An update says the same as a full rebuild.
	told.write("stack.yaml", strings.Replace(files[1], "  Location:\n    Type: String\n", "  Location:\n    Type: String\n    NoEcho: true\n", 1))
	if code, _ := told.json("index"); code != 0 {
		t.Fatal("the update failed")
	}
	if strings.Contains(told.read(".atlas/atlas-index.json"), "ap-northeast-1") {
		t.Error("a value is still stated after its parameter was declared NoEcho")
	}

	refused := newProject(t, source(`,"cloudformationParameters":"yes"`), files...)
	refused.catalog = BuiltInDomains
	code, output := refused.json("index")
	expect(t, "exit code", code, 1)
	expect(t, "code", at(output, "error.code"), "invalid_config")
}
