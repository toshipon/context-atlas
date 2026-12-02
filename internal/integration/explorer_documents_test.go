package integration

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/query"
)

// The documents the explorer is tested with are what the read path writes for each fixture's
// ground truth. They are kept as files so that the explorer's own tests need nothing but JSON.
// When a change to a fixture or to the read path is meant, run this test with -update and read
// the diff before committing it.
var updateGolden = flag.Bool("update", false, "rewrite the explorer's golden files")

var explorerGolden = filepath.Join("..", "..", "packages", "explorer", "test", "golden")

const generatedAt = "2026-11-27T00:00:00Z"

var explorerFixtures = []struct{ name, fixture, sourceID string }{
	{"aws", "synthetic-aws-project", "src:orders-repo"},
	{"research", "synthetic-research-project", "src:study-folder"},
	{"code", "synthetic-code-project", "src:inventory-repo"},
}

func compareWithGolden(t *testing.T, file, text string) {
	t.Helper()
	if *updateGolden {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if stored := readText(t, file); stored != text {
		t.Errorf("%s is not what the read path writes (%d and %d bytes); run with -update and read the diff", filepath.Base(file), len(stored), len(text))
	}
}

func TestExplorerDocumentsOfTheFixtures(t *testing.T) {
	for _, entry := range explorerFixtures {
		t.Run(entry.name, func(t *testing.T) {
			loaded := loadFixture(t, entry.fixture, entry.sourceID)
			document := query.ExplorerDocument(loaded.index, loaded.graph, query.ExplorerDocumentOptions{
				GeneratedAt: generatedAt,
				Domains:     []*core.DomainDefinition{loaded.domain},
				Learning:    learning.Generate(loaded.index, loaded.graph, learningKey).JSON(),
				Audit: query.Audit(loaded.index, loaded.graph, query.AuditRules{
					IssueOpen:     func(graph *core.Graph, id string) bool { return domaindocs.IssueOpen(graph.ClaimsAbout(id)) },
					AboutCoverage: domaincode.AboutCoverage,
				}, nil),
			})
			compareWithGolden(t, filepath.Join(explorerGolden, entry.name+".data.json"), jsonx.Stringify(document, 2)+"\n")
		})
	}
}

// The explorer is also tested with projects in several environments, as the command line
// indexes them and writes their explorer, without links to this machine: the Azure fixture,
// and the fixture of environment roots beside modules and an unrelated root. Their index is what
// the extractors make of them, not a ground truth written by hand.
func TestExplorerDocumentOfTheAzureFixture(t *testing.T) {
	writeExplorerDocument(t, azureFixture, azureConfig, "azure.data.json")
}

// A workspace of two repositories side by side and no README at the top (ADR 0026).
func TestExplorerDocumentOfTheWorkspaceFixture(t *testing.T) {
	writeExplorerDocument(t, workspaceFixture, workspaceConfig, "workspace.data.json")
}

func TestExplorerDocumentOfTheMultiEnvironmentFixture(t *testing.T) {
	writeExplorerDocument(t, multiEnvironmentFixture, multiEnvironmentConfig, "multienv.data.json")
}

// The multi-cloud fixture, with explanations the fake provider wrote in both languages
// (ADR 0027): what the explorer shows of components, flows and generated text.
func TestExplorerDocumentOfTheMultiCloudFixture(t *testing.T) {
	writeExplorerDocument(t, multicloudFixture, multicloudConfig, "multicloud.data.json",
		[]string{"summarize", "--provider", "fake", "--lang", "ja"},
		[]string{"summarize", "--provider", "fake", "--lang", "en"})
}

// A workspace of Azure Terraform and Japanese documents named for their features (ADR 0029): the
// map of features, and the explanations the fake writes, as the explorer shows them.
func TestExplorerDocumentOfTheBigPictureFixture(t *testing.T) {
	writeExplorerDocument(t, bigPictureFixture, featuresConfig, "bigpicture.data.json",
		[]string{"summarize", "--provider", "fake", "--lang", "ja"})
}

// Three environments that call 31 modules more than 100 times (ADR 0028): components made of
// several calls, as the explorer shows them.
func TestExplorerDocumentOfTheModuleInstancesFixture(t *testing.T) {
	writeExplorerDocument(t, moduleInstancesFixture, moduleInstancesConfig, "instances.data.json")
}

const multiEnvironmentFixture = "synthetic-multi-environment-project"

// One root applied with a variable file per environment under it (ADR 0060).
func TestExplorerDocumentOfTheVariableFilesFixture(t *testing.T) {
	writeExplorerDocument(t, variableFilesFixture, variableFilesConfig, "variablefiles.data.json")
}

const variableFilesFixture = "synthetic-variable-files-project"

const variableFilesConfig = `{"version":1,"sources":[{"id":"src:ledger","adapter":"filesystem","root":".","description":"Ledger service","tfvars":true}]}`

// What `atlas init` writes, with the variable files read.
const multiEnvironmentConfig = `{"version":1,"sources":[{"id":"src:kumo","adapter":"filesystem","root":".","description":"Kumo platform","tfvars":true}]}`

// writeExplorerDocument indexes a fixture, runs the steps given, and writes its explorer.
func writeExplorerDocument(t *testing.T, fixture, config, golden string, steps ...[]string) {
	t.Helper()
	compareWithGolden(t, filepath.Join(explorerGolden, golden), jsonx.Stringify(explorerDocumentOf(t, fixture, config, steps...), 2)+"\n")
}

// explorerDocumentOf is the data document of the explorer of a fixture, after the steps.
func explorerDocumentOf(t *testing.T, fixture, config string, steps ...[]string) jsonx.Object {
	t.Helper()
	directory := copyFixture(t, fixture, config)
	run := func(argv ...string) string {
		var stdout strings.Builder
		cli.Main(argv, cli.IO{
			Cwd:     directory,
			Getenv:  configHome(t),
			Stdout:  func(text string) { stdout.WriteString(text) },
			Stderr:  func(string) {},
			Now:     func() string { return generatedAt },
			Catalog: cli.BuiltInDomains,
			Build:   func() string { return "the-build-under-test" },
			NewKey:  func() (string, error) { return learningKey, nil },
		})
		return stdout.String()
	}
	run("index")
	for _, step := range steps {
		run(step...)
	}
	run("export", "--out", "explorer.html")
	page := readText(t, filepath.Join(directory, "explorer.html"))
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	if start < 0 || end < 0 {
		t.Fatal("the page holds no data")
	}
	document, err := jsonx.Parse(page[start+len(open) : start+end])
	if err != nil {
		t.Fatal(err)
	}
	return document.(jsonx.Object)
}

// What `atlas init` writes in a directory of files.
const initConfig = `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`

// The AWS fixture as a reader gets it: its files indexed by the command line, not its ground
// truth (ADR 0056). The explorer's tests of the diagram (M12) are run on it too.
func TestExplorerDocumentOfTheBuiltAwsFixture(t *testing.T) {
	writeExplorerDocument(t, awsFixture, initConfig, "aws-built.data.json")
}
