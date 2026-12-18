// Package archtest holds the rules about the shape of this module that nothing else enforces:
// which package may reach the outside world, what core and the code structure layer may not
// name, and that there is no dependency and no way to write to a source.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

const module = "github.com/toshipon/context-atlas"

func root(t *testing.T) string {
	t.Helper()
	directory, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

// sources returns the Go files of a package that are not tests, relative to the root.
func sources(t *testing.T, pkg string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root(t), pkg))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, entry := range entries {
		if name := entry.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, filepath.Join(pkg, name))
		}
	}
	if len(files) == 0 {
		t.Fatalf("%s has no source files to check", pkg)
	}
	return files
}

// Packages that are pure: they compute, and reach a source only through an adapter they are
// given. They run the same wherever they are given the same input (docs/architecture.md).
var pure = []string{
	"internal/jstext", "internal/jsonx", "internal/jsmath", "internal/schema", "internal/core", "internal/pipeline",
	"internal/query", "internal/learning", "internal/domaindocs", "internal/terraform", "internal/cloudformation", "internal/domainaws", "internal/domainazure", "internal/domaincode", "internal/domaincode/languages",
	"internal/workitem", "internal/domaintracker", "internal/domainlibrary", "internal/domainfeatures",
	// The server an agent talks to: it is handed two streams and can open nothing itself, so it
	// has no port to listen on.
	"internal/mcp",
	// What is asked of a model and what is kept of its answer. The model is a provider it is
	// handed, so this package reaches none.
	"internal/agent",
	// The harness that compares ways to an answer: it is handed the documents and the index.
	"internal/evaluation",
	// The structure of a project as a draw.io file: it is handed the graph and returns text.
	"internal/drawio",
	// The components of a project and the flows between them: it is handed the graph.
	"internal/components",
	// What is kept of an icon a person downloaded: it is handed the text of a file.
	"internal/svgicon",
	// The wiki of a project: it is handed the graph, the components and the map of features.
	"internal/wiki",
	// The large synthetic project: text, written from nothing it is handed.
	"internal/largeproject",
	// The words of the names of a record in Japanese (ADR 0096): a table.
	"internal/terms",
	// Exploratory design-review pages (issue 22). A model goes in and HTML comes out.
	// Not the index, and not a decision the architecture has accepted.
	"internal/designreview",
}

// What a pure package may not import: the file system, processes, the network, and the ways
// around the type system.
func outside(path string) bool {
	for _, banned := range []string{"os", "net", "syscall", "path/filepath", "io/ioutil", "io/fs", "unsafe", "plugin", "embed"} {
		if path == banned || strings.HasPrefix(path, banned+"/") {
			return true
		}
	}
	return false
}

// Which of this module's packages each package may import. A package boundary costs nothing
// here, so the direction of the dependencies is what keeps the layers apart.
var mayImport = map[string][]string{
	"internal/jstext":               {},
	"internal/jsmath":               {},
	"internal/jsonx":                {"jstext"},
	"internal/schema":               {"jstext", "jsonx"},
	"internal/core":                 {"jstext", "jsonx", "schema"},
	"internal/storage":              {"jstext", "core", "learning"},
	"internal/sourcefs":             {"jstext", "core"},
	"internal/sourcegit":            {"jstext", "core", "sourcefs"},
	"internal/sourcehttp":           {"core"},
	"internal/sourcegithub":         {"core", "sourcehttp", "workitem"},
	"internal/sourcejira":           {"core", "sourcehttp", "workitem"},
	"internal/sourceconfluence":     {"core", "sourcehttp", "workitem"},
	"internal/sourcegdrive":         {"core", "sourcehttp", "workitem"},
	"internal/fakeapi":              {},
	"internal/testhome":             {},
	"internal/workitem":             {"core"},
	"internal/pipeline":             {"jstext", "jsonx", "schema", "core"},
	"internal/query":                {"jstext", "jsonx", "jsmath", "schema", "core"},
	"internal/learning":             {"jstext", "jsonx", "schema", "core"},
	"internal/domaindocs":           {"jstext", "jsonx", "core", "pipeline", "workitem"},
	"internal/terraform":            {"jstext", "jsonx", "core", "pipeline"},
	"internal/cloudformation":       {"jstext", "jsonx", "core", "pipeline"},
	"internal/domainaws":            {"core", "terraform", "cloudformation"},
	"internal/domainazure":          {"core", "terraform"},
	"internal/domaincode":           {"jstext", "jsonx", "core", "pipeline"},
	"internal/domaintracker":        {"jstext", "jsonx", "core", "pipeline", "workitem"},
	"internal/domainlibrary":        {"jsonx", "core", "pipeline", "workitem"},
	"internal/domainfeatures":       {"jstext", "jsonx", "core", "pipeline"},
	"internal/domaincode/languages": {"jstext", "jsonx", "core", "domaincode"},
	"internal/mcp":                  {"jsonx"},
	"internal/agent":                {"jstext", "jsonx", "schema", "core", "pipeline", "query", "components"},
	"internal/evaluation":           {"jstext", "jsonx", "schema", "core", "query", "agent"},
	"internal/drawio":               {"jstext", "core", "components", "terms"},
	"internal/components":           {"jstext", "jsonx", "core"},
	"internal/wiki":                 {"jstext", "jsonx", "core", "components", "domaindocs", "domainfeatures", "agent", "terms"},
	"internal/agenthttp":            {"agent"},
	"internal/agentcmd":             {"agent"},
	"internal/serve":                {"jstext", "jsonx", "schema"},
	"internal/svgicon":              {"jsonx"},
	"internal/largeproject":         {},
	"internal/terms":                {"jstext"},
	"internal/designreview":         {},
}

func TestPackagesKeepToTheirLayer(t *testing.T) {
	isPure := map[string]bool{}
	for _, pkg := range pure {
		isPure[pkg] = true
	}
	for pkg, allowed := range mayImport {
		permitted := map[string]bool{}
		for _, name := range allowed {
			permitted[module+"/internal/"+name] = true
		}
		for _, file := range sources(t, pkg) {
			parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root(t), file), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range parsed.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				switch {
				case strings.HasPrefix(path, module):
					if !permitted[path] {
						t.Errorf("%s imports %s, which its layer may not use", file, strings.TrimPrefix(path, module+"/"))
					}
				case strings.Contains(strings.SplitN(path, "/", 2)[0], "."):
					t.Errorf("%s imports %s: this module has no dependency", file, path)
				case isPure[pkg] && outside(path):
					t.Errorf("%s imports %s: a pure package touches nothing outside", file, path)
				}
			}
			if !isPure[pkg] {
				continue
			}
			// No clock either: a pure package is told the time.
			ast.Inspect(parsed, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok {
					if name, ok := selector.X.(*ast.Ident); ok && name.Name == "time" && (selector.Sel.Name == "Now" || selector.Sel.Name == "Since" || selector.Sel.Name == "Until") {
						t.Errorf("%s reads the clock", file)
					}
				}
				return true
			})
		}
	}
	// Every pure package is covered by the rule above.
	for _, pkg := range pure {
		if _, listed := mayImport[pkg]; !listed {
			t.Errorf("%s is pure and has no import rule", pkg)
		}
	}
}

func TestTheModuleHasNoDependency(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(root(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "require") {
		t.Errorf("go.mod requires something:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(root(t), "go.sum")); err == nil {
		t.Error("there is a go.sum: something was added as a dependency")
	}
}

// Names of specific domains and source systems. Core serves all of them and knows none
// (ADR 0006).
var domainVocabulary = regexp.MustCompile(`(?i)\b(aws|amazon|terraform|hcl|rds|s3|ec2|git|github|gitlab|jira|confluence)\b`)

func offences(t *testing.T, file string, vocabulary *regexp.Regexp) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), file))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for position, line := range strings.Split(string(data), "\n") {
		// The path of an import names a package of this repository, not what it reads.
		if strings.HasPrefix(strings.TrimSpace(line), `"`) {
			continue
		}
		if vocabulary.MatchString(line) {
			found = append(found, file+":"+strconv.Itoa(position+1)+": "+strings.TrimSpace(line))
		}
	}
	return found
}

func TestCoreMentionsNoDomainOrSourceSystem(t *testing.T) {
	for _, file := range sources(t, "internal/core") {
		for _, offence := range offences(t, file, domainVocabulary) {
			t.Error(offence)
		}
	}
}

// Names of languages, of their tools and of their file formats. The layer that finds
// directories, files, packages and imports knows none of them (ADR 0007); each arrives as a
// manifest reader or an import extractor in the languages package.
var languageVocabulary = regexp.MustCompile(`(?i)\b(typescript|javascript|ecmascript|python|ruby|golang|rust|java|kotlin|swift|php|npm|yarn|pnpm|pip|poetry|cargo|gem|maven|gradle|node|pyproject|toml|json|yaml)\b|\.(ts|tsx|js|jsx|mjs|cjs|py|rb|go|rs|java)\b`)

func TestTheCodeStructureLayerNamesNoLanguageToolOrFileFormat(t *testing.T) {
	for _, file := range sources(t, "internal/domaincode") {
		for _, offence := range offences(t, file, languageVocabulary) {
			t.Error(offence)
		}
	}
}

// External integrations are read-only: an adapter can list and read, and optionally search and
// report changes. There is no method that writes, and none may be added (AGENTS.md, rule 4).
func TestASourceAdapterCannotWrite(t *testing.T) {
	methods := func(of any) []string {
		kind := reflect.TypeOf(of).Elem()
		var names []string
		for i := 0; i < kind.NumMethod(); i++ {
			names = append(names, kind.Method(i).Name)
		}
		sort.Strings(names)
		return names
	}
	for name, check := range map[string]struct {
		got, want []string
	}{
		"SourceAdapter":  {methods((*core.SourceAdapter)(nil)), []string{"AdapterID", "Capabilities", "Discover", "Fetch"}},
		"Searcher":       {methods((*core.Searcher)(nil)), []string{"Search"}},
		"ChangeDetector": {methods((*core.ChangeDetector)(nil)), []string{"DetectChanges"}},
	} {
		if !reflect.DeepEqual(check.got, check.want) {
			t.Errorf("%s has the methods %v, want exactly %v", name, check.got, check.want)
		}
	}
}

// Every package of the module that is not a test, a fake for tests or a tool.
func shippedPackages(t *testing.T) []string {
	t.Helper()
	var packages []string
	err := filepath.WalkDir(root(t), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root(t), path)
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			if name := entry.Name(); name == "node_modules" || name == "testdata" || name == "examples" || name == "packages" || (strings.HasPrefix(name, ".") && relative != ".") {
				return filepath.SkipDir
			}
			if relative == "internal/fakeapi" || relative == "internal/tools" || relative == "internal/archtest" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(relative, ".go") && !strings.HasSuffix(relative, "_test.go") {
			if directory := filepath.ToSlash(filepath.Dir(relative)); len(packages) == 0 || packages[len(packages)-1] != directory {
				packages = append(packages, directory)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return packages
}

// A remote source reads and never writes (AGENTS.md, rule 4). That is held in one place: only
// the shared client opens a connection, and the only request it knows is a GET. A source that
// reads over HTTP is built on it and imports no network package of its own.
func TestOnlyTheSharedClientTalksToTheNetworkAndItOnlyReads(t *testing.T) {
	const client = "internal/sourcehttp"
	// The provider that asks a model over the network (ADR 0027): it posts a prompt, and is
	// held to that below.
	const modelClient = "internal/agenthttp"
	// The server of `atlas serve` (ADR 0048): it listens on this machine and asks nothing; held
	// to that below.
	const listener = "internal/serve"
	writing := regexp.MustCompile(`Method(Post|Put|Patch|Delete)\b|"(POST|PUT|PATCH|DELETE)"|\.Post(Form)?\(|NewRequest\(`)
	checked := 0
	for _, pkg := range shippedPackages(t) {
		for _, file := range sources(t, pkg) {
			checked++
			parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root(t), file), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range parsed.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				if pkg != client && pkg != modelClient && pkg != listener && (path == "net" || path == "net/http" || strings.HasPrefix(path, "net/http/") || path == "net/rpc" || path == "net/smtp" || path == "crypto/tls") {
					// The command line names the headers of a credential, which is a type of net/http.
					if !(pkg == "internal/cli" && path == "net/http") {
						t.Errorf("%s imports %s: only %s talks to the network", file, path, client)
					}
				}
			}
			data, err := os.ReadFile(filepath.Join(root(t), file))
			if err != nil {
				t.Fatal(err)
			}
			if pkg == client || pkg == "internal/cli" {
				for position, line := range strings.Split(string(data), "\n") {
					if writing.MatchString(line) {
						t.Errorf("%s:%d can write to a remote source: %s", file, position+1, strings.TrimSpace(line))
					}
				}
			}
			if pkg == "internal/cli" && regexp.MustCompile(`\bhttp\.(Client|Get|Head|Do|DefaultClient|Transport|DefaultTransport|NewRequestWithContext)\b`).Match(data) {
				t.Errorf("%s makes requests of its own", file)
			}
		}
	}
	if checked < 40 {
		t.Errorf("only %d files were checked", checked)
	}
	// The client itself asks in one way.
	data, err := os.ReadFile(filepath.Join(root(t), client, "sourcehttp.go"))
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), "http.NewRequestWithContext(ctx, http.MethodGet,"); count != 1 || strings.Count(string(data), "NewRequest") != 1 {
		t.Errorf("the client builds a request in %d places with GET, and it must be the only one", count)
	}
	// The provider asks in one way too: one POST of a prompt. Only the command line wires it.
	data, err = os.ReadFile(filepath.Join(root(t), modelClient, "agenthttp.go"))
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(data), "http.NewRequestWithContext(ctx, http.MethodPost,"); count != 1 || strings.Count(string(data), "NewRequest") != 1 {
		t.Errorf("the provider builds a request in %d places with POST, and it must be the only one", count)
	}
	// Every provider of the package (ADR 0071) asks through that one request.
	for _, file := range sources(t, modelClient) {
		if filepath.Base(file) == "agenthttp.go" {
			continue
		}
		other, err := os.ReadFile(filepath.Join(root(t), file))
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`NewRequest|\.Do\(|http\.(Get|Post|Head)\(`).Match(other) {
			t.Errorf("%s makes a request of its own: a provider asks through send", file)
		}
	}
	// The server listens in one place, on the loopback address, and makes no request.
	data, err = os.ReadFile(filepath.Join(root(t), listener, "serve.go"))
	if err != nil {
		t.Fatal(err)
	}
	server := string(data)
	if strings.Count(server, "net.Listen(") != 1 || !strings.Contains(server, `const Host = "127.0.0.1"`) || !strings.Contains(server, `net.JoinHostPort(Host,`) {
		t.Error("the server must listen once, on 127.0.0.1 and nowhere else")
	}
	if regexp.MustCompile(`\bhttp\.(Client|Get|Head|Post|Do|DefaultClient|Transport|DefaultTransport|NewRequest|NewRequestWithContext)\b|net\.Dial|tls\.`).MatchString(server) {
		t.Error("the server makes a request of its own")
	}
	for _, pkg := range shippedPackages(t) {
		if pkg == listener {
			continue
		}
		for _, file := range sources(t, pkg) {
			data, err := os.ReadFile(filepath.Join(root(t), file))
			if err != nil {
				t.Fatal(err)
			}
			if regexp.MustCompile(`\bnet\.Listen|ListenAndServe|http\.Serve\b`).Match(data) {
				t.Errorf("%s listens: only %s does", file, listener)
			}
		}
	}
	for pkg, allowed := range mayImport {
		for _, name := range allowed {
			if (name == "agenthttp" || name == "agentcmd") && pkg != "internal/cli" {
				t.Errorf("%s may use a provider that reaches the network: only the command line wires one", pkg)
			}
		}
	}
}
