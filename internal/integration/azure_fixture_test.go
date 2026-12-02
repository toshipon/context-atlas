package integration

import (
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic Azure project: two environments that call three modules, with values per
// environment, comments that hold the reasons, and blocks that say what was moved, removed and
// imported. It is indexed by the command line, as its owner would, and what comes out is
// measured against tables written by hand (ground-truth/terraform.json).
//
// The numbers recorded here are what was measured. A change that moves one of them changes it
// here, and docs/measurements/terraform-azure.md says what it was before.

const azureFixture = "synthetic-azure-project"

// The configuration the fixture is indexed with: what `atlas init` writes, and the one option
// that lets the variable files of the environments be read.
const azureConfig = `{"version":1,"sources":[{"id":"src:tsumiki","adapter":"filesystem","root":".","description":"Tsumiki platform","tfvars":true}]}`

type block struct {
	entityType string
	properties []string
}

type terraformTruth struct {
	// Entity keys (`type id`) and edge keys (`from -type-> to`) of everything Terraform holds.
	entities, relationships []string
	// Edges that are only true through a module: an argument of a call, a variable, a resource.
	throughModules []string
	// Entity ID to words a claim about it must hold.
	comments, values map[string]string
	// What turns a resource on, or repeats it: the resource, the variable, count or for_each.
	switches [][3]string
	// Text that no record may hold.
	neverRepeated []string
}

func stringsOf(value any) []string {
	out := []string{}
	for _, element := range value.([]any) {
		out = append(out, element.(string))
	}
	return out
}

func member(object jsonx.Object, key string) any {
	value, _ := object.Get(key)
	return value
}

func textsOf(value any) map[string]string {
	out := map[string]string{}
	if object, ok := value.(jsonx.Object); ok {
		for _, entry := range object {
			out[entry.Key] = entry.Value.(string)
		}
	}
	return out
}

// loadAzureTruth turns the tables into the keys of the records they stand for. The rules are
// those the fixture's README states: a record of Terraform is keyed by the directory of its
// file and its address, a property by the path inside its block, and everything that is nested
// is part of the declaration it is nested in.
func loadTerraformTruth(t *testing.T, fixture string) terraformTruth {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "terraform.json")))
	if err != nil {
		t.Fatal(err)
	}
	root := parsed.(jsonx.Object)
	truth := terraformTruth{
		relationships:  stringsOf(member(root, "relationships")),
		throughModules: stringsOf(member(root, "relationshipsThroughModules")),
		comments:       textsOf(member(root, "comments")),
		values:         textsOf(member(root, "values")),
		neverRepeated:  stringsOf(member(root, "neverRepeated")),
	}
	for _, entry := range member(root, "switches").([]any) {
		object := entry.(jsonx.Object)
		truth.switches = append(truth.switches, [3]string{member(object, "resource").(string), member(object, "by").(string), member(object, "kind").(string)})
	}
	entity := func(entityType, id string) { truth.entities = append(truth.entities, entityType+" "+id) }
	partOf := func(part, whole string) {
		truth.relationships = append(truth.relationships, part+" -part_of-> "+whole)
	}
	blocksOf := func(value any) map[string]block {
		out := map[string]block{}
		if object, ok := value.(jsonx.Object); ok {
			for _, entry := range object {
				declared := entry.Value.(jsonx.Object)
				out[entry.Key] = block{entityType: member(declared, "type").(string), properties: stringsOf(member(declared, "properties"))}
			}
		}
		return out
	}
	nestedOf := func(value any) map[string][]string {
		out := map[string][]string{}
		if object, ok := value.(jsonx.Object); ok {
			for _, entry := range object {
				out[entry.Key] = stringsOf(entry.Value)
			}
		}
		return out
	}
	for _, file := range member(root, "tables").(jsonx.Object) {
		table := file.Value.(jsonx.Object)
		directory := path.Dir(file.Key) + "/"
		for address, declared := range blocksOf(member(table, "resources")) {
			id := "resource:" + directory + address
			entity(declared.entityType, id)
			for _, property := range declared.properties {
				entity("configuration", "config:"+directory+address+"/"+property)
				partOf("config:"+directory+address+"/"+property, id)
			}
		}
		for address, declared := range blocksOf(member(table, "data")) {
			id := "resource:" + directory + "data." + address
			entity(declared.entityType, id)
			for _, property := range declared.properties {
				entity("configuration", "config:"+directory+"data."+address+"/"+property)
				partOf("config:"+directory+"data."+address+"/"+property, id)
			}
		}
		for name, arguments := range nestedOf(member(table, "modules")) {
			id := "module:" + directory + "module." + name
			entity("component", id)
			for _, argument := range arguments {
				entity("configuration", "config:"+directory+"module."+name+"/"+argument)
				partOf("config:"+directory+"module."+name+"/"+argument, id)
			}
		}
		for _, kind := range []string{"variables", "locals"} {
			prefix := map[string]string{"variables": "var.", "locals": "local."}[kind]
			for name, nested := range nestedOf(member(table, kind)) {
				id := "config:" + directory + prefix + name
				entity("configuration", id)
				for _, inner := range nested {
					entity("configuration", id+"/"+inner)
					partOf(id+"/"+inner, id)
				}
			}
		}
		if outputs, declared := table.Get("outputs"); declared {
			for _, name := range stringsOf(outputs) {
				entity("configuration", "config:"+directory+"output."+name)
			}
		}
		if blocks, declared := table.Get("blocks"); declared {
			for _, name := range stringsOf(blocks) {
				entity("configuration", "config:"+directory+name)
			}
		}
		if assignments, declared := table.Get("assignments"); declared {
			for _, name := range stringsOf(assignments) {
				id := "config:" + file.Key + "/" + name
				entity("configuration", id)
				if top, _, nested := strings.Cut(name, "."); nested {
					partOf(id, "config:"+file.Key+"/"+top)
				}
			}
		}
	}
	return truth
}

// atlasIn runs the command line in a directory and returns what it printed as JSON.
func atlasIn(t *testing.T, directory string, argv ...string) jsonx.Object {
	t.Helper()
	var stdout strings.Builder
	cli.Main(append(argv, "--json"), cli.IO{
		Cwd:     directory,
		Getenv:  configHome(t),
		Stdout:  func(text string) { stdout.WriteString(text) },
		Stderr:  func(string) {},
		Now:     func() string { return now },
		Catalog: cli.BuiltInDomains,
		Build:   func() string { return "the-build-under-test" },
	})
	value, err := jsonx.Parse(stdout.String())
	if err != nil {
		t.Fatalf("atlas %v printed something that is not JSON: %q", argv, stdout.String())
	}
	return value.(jsonx.Object)
}

func copyFixture(t *testing.T, name, config string) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	from := filepath.Join(examples, name, "source")
	err = filepath.WalkDir(from, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(from, file)
		target := filepath.Join(directory, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, ".atlas"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".atlas", "config.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return directory
}

// terraformMeasured is what one run over the fixture comes to.
type terraformMeasured struct {
	// Entities and edges of Terraform: in the tables, extracted, and both.
	EntitiesExpected, EntitiesExtracted, EntitiesCorrect int
	// The same, when the type of an entity is left out of the comparison.
	EntitiesCorrectByID                         int
	EdgesExpected, EdgesExtracted, EdgesCorrect int
	// Edges whose two ends are declared in different directories, and how many of the edges
	// that are only true through a module were found.
	CrossDirectoryEdges, ThroughModules int
	// Edges of the vocabulary of the domain in the tables, and how many of them were found.
	VocabularyExpected, VocabularyFound int
	// References the run dropped because nothing declares what they name.
	Dangling int
	// Of the comments, values and switches of the tables, how many a claim states.
	Comments, Values, Switches int
	// How often a value that must be withheld is repeated anywhere in the index.
	Repeated int
	// Context for the questions: files a right answer rests on, how many of them the evidence
	// of the context names, for how many questions it names all of them, and how many contexts
	// were cut short by a limit.
	Files, FilesRecalled, QuestionsComplete, QuestionsCut int
	// The same, counting a file only when a piece of evidence points at lines in it: every file
	// is an entity of its own that cites the file as a whole.
	FilesByLines, QuestionsCompleteByLines int
	// The queries whose entity is among the first five, and first.
	SearchTop5, SearchTop1 int
}

func measureTerraform(t *testing.T, fixture, config string) (terraformMeasured, []string) {
	t.Helper()
	truth := loadTerraformTruth(t, fixture)
	directory := copyFixture(t, fixture, config)
	report := atlasIn(t, directory, "index")
	if member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	var notes []string
	// The first lines of each list are enough to see what kind of thing is missing; all of
	// them are written with ATLAS_FIXTURE_NOTES=all.
	note := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		shown := lines
		if len(lines) > 20 && os.Getenv("ATLAS_FIXTURE_NOTES") != "all" {
			shown = append(append([]string{}, lines[:20]...), "... and "+number(len(lines)-20)+" more")
		}
		notes = append(notes, title+" ("+number(len(lines))+"):\n  "+strings.Join(shown, "\n  "))
	}
	var measured terraformMeasured

	// What the reading of Terraform is answerable for: resources, modules and configuration.
	mine := func(id string) bool {
		return strings.HasPrefix(id, "resource:") || strings.HasPrefix(id, "config:") || strings.HasPrefix(id, "module:")
	}
	entities := scoreOf(entityKeys(index.Entities, func(entity *core.Entity) bool { return mine(entity.ID) }), truth.entities)
	measured.EntitiesExpected, measured.EntitiesExtracted, measured.EntitiesCorrect = entities.expected, entities.extracted, entities.correct
	note("entities in the tables and not extracted", entities.missing)
	note("entities extracted and not in the tables", entities.unexpected)
	idOnly := func(keys []string) []string {
		out := make([]string, len(keys))
		for i, key := range keys {
			out[i] = key[strings.IndexByte(key, ' ')+1:]
		}
		return out
	}
	measured.EntitiesCorrectByID = scoreOf(idOnly(entityKeys(index.Entities, func(entity *core.Entity) bool { return mine(entity.ID) })), idOnly(truth.entities)).correct

	extractedEdges := edgeKeys(index.Relationships, func(edge *core.Relationship) bool { return mine(edge.From) && mine(edge.To) })
	edges := scoreOf(extractedEdges, append(append([]string{}, truth.relationships...), truth.throughModules...))
	measured.EdgesExpected, measured.EdgesExtracted, measured.EdgesCorrect = edges.expected, edges.extracted, edges.correct
	note("edges in the tables and not extracted", edges.missing)
	note("edges extracted and not in the tables", edges.unexpected)
	found := map[string]bool{}
	for _, key := range extractedEdges {
		found[key] = true
	}
	for _, key := range truth.throughModules {
		if found[key] {
			measured.ThroughModules++
		}
	}
	for _, key := range append(append([]string{}, truth.relationships...), truth.throughModules...) {
		if _, rest, _ := strings.Cut(key, " -"); strings.Contains(rest[:strings.Index(rest, "-> ")], ":") {
			measured.VocabularyExpected++
			if found[key] {
				measured.VocabularyFound++
			}
		}
	}

	// The directory an entity is declared in is that of the first document it cites.
	evidencePath := map[string]string{}
	for _, record := range index.Evidence {
		evidencePath[record.ID] = record.Locator.Path
	}
	directoryOf := map[string]string{}
	for _, entity := range index.Entities {
		if len(entity.EvidenceIDs) > 0 {
			directoryOf[entity.ID] = path.Dir(evidencePath[entity.EvidenceIDs[0]])
		}
	}
	for _, edge := range index.Relationships {
		if mine(edge.From) && mine(edge.To) && directoryOf[edge.From] != directoryOf[edge.To] {
			measured.CrossDirectoryEdges++
		}
	}

	counts, _ := member(report, "diagnosticCounts").(jsonx.Object)
	if dangling, counted := counts.Get("dangling_reference"); counted {
		measured.Dangling = int(dangling.(float64))
	}

	statementsAbout := map[string][]string{}
	for _, claim := range index.Claims {
		for _, subject := range claim.SubjectIDs {
			statementsAbout[subject] = append(statementsAbout[subject], claim.Statement)
		}
	}
	states := func(id, words string) bool {
		for _, statement := range statementsAbout[id] {
			if strings.Contains(statement, words) {
				return true
			}
		}
		return false
	}
	var unstated []string
	for _, id := range keysOf(truth.comments) {
		if states(id, truth.comments[id]) {
			measured.Comments++
		} else {
			unstated = append(unstated, id+": "+truth.comments[id])
		}
	}
	note("comments no claim states", unstated)
	unstated = nil
	for _, id := range keysOf(truth.values) {
		if states(id, truth.values[id]) {
			measured.Values++
		} else {
			unstated = append(unstated, id+": "+truth.values[id])
		}
	}
	note("values no claim states", unstated)
	unstated = nil
	for _, entry := range truth.switches {
		stated := false
		for _, claim := range index.Claims {
			about := map[string]bool{}
			for _, subject := range claim.SubjectIDs {
				about[subject] = true
			}
			stated = stated || (about[entry[0]] && about[entry[1]] && strings.Contains(claim.Statement, entry[2]))
		}
		if stated {
			measured.Switches++
		} else {
			unstated = append(unstated, entry[0]+" by "+entry[1])
		}
	}
	note("switches no claim states", unstated)
	text := readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName))
	for _, withheld := range truth.neverRepeated {
		measured.Repeated += strings.Count(text, withheld)
	}

	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "questions.json")))
	if err != nil {
		t.Fatal(err)
	}
	var contexts []string
	for _, entry := range parsed.([]any) {
		question := entry.(jsonx.Object)
		files := stringsOf(member(question, "files"))
		context := atlasIn(t, directory, "context", member(question, "question").(string), "--full")
		named, byLines := map[string]bool{}, map[string]bool{}
		if evidence, ok := member(context, "evidence").([]any); ok {
			for _, record := range evidence {
				locator := member(record.(jsonx.Object), "locator").(jsonx.Object)
				named[member(locator, "path").(string)] = true
				if _, lines := locator.Get("lines"); lines {
					byLines[member(locator, "path").(string)] = true
				}
			}
		}
		recalled, pointed := 0, 0
		var missing, unpointed []string
		for _, file := range files {
			if named[file] {
				recalled++
			} else {
				missing = append(missing, file)
			}
			if byLines[file] {
				pointed++
			} else {
				unpointed = append(unpointed, file)
			}
		}
		measured.Files += len(files)
		measured.FilesRecalled += recalled
		measured.FilesByLines += pointed
		if recalled == len(files) {
			measured.QuestionsComplete++
		}
		if pointed == len(files) {
			measured.QuestionsCompleteByLines++
		}
		cut := []string{}
		if truncation, ok := member(context, "truncation").(jsonx.Object); ok {
			cut = stringsOf(member(truncation, "limitsHit"))
		}
		if len(cut) > 0 {
			measured.QuestionsCut++
		}
		contexts = append(contexts, member(question, "id").(string)+": "+number(recalled)+" of "+number(len(files))+
			" files; cut by ["+strings.Join(cut, ", ")+"]; not named: ["+strings.Join(missing, ", ")+"]; no line of it cited: ["+strings.Join(unpointed, ", ")+"]")
	}
	note("context for each question", contexts)

	parsed, err = jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "search-queries.json")))
	if err != nil {
		t.Fatal(err)
	}
	var ranks []string
	for _, entry := range parsed.([]any) {
		object := entry.(jsonx.Object)
		query, expected := member(object, "query").(string), member(object, "expect").(string)
		result := atlasIn(t, directory, "search", query, "--limit", "5")
		rank := 0
		if hits, ok := member(result, "hits").([]any); ok {
			for position, hit := range hits {
				if member(hit.(jsonx.Object), "id") == expected {
					rank = position + 1
					break
				}
			}
		}
		switch {
		case rank == 1:
			measured.SearchTop1++
			measured.SearchTop5++
		case rank > 1:
			measured.SearchTop5++
			ranks = append(ranks, query+" (rank "+number(rank)+")")
		default:
			ranks = append(ranks, query+" (not in the first five)")
		}
	}
	note("queries whose entity is not first", ranks)
	return measured, notes
}

func TestAzureFixture(t *testing.T) {
	measured, notes := measureTerraform(t, azureFixture, azureConfig)
	for _, text := range notes {
		t.Log(text)
	}
	t.Logf("measured: %+v", measured)
	same(t, "what the run over the Azure fixture comes to", measured, terraformMeasured{
		EntitiesExpected: 284, EntitiesExtracted: 284, EntitiesCorrect: 284, EntitiesCorrectByID: 284,
		EdgesExpected: 409, EdgesExtracted: 409, EdgesCorrect: 409,
		CrossDirectoryEdges: 80, ThroughModules: 6, VocabularyExpected: 14, VocabularyFound: 14,
		Dangling: 0,
		Comments: 18, Values: 12, Switches: 4,
		Repeated: 0,
		// 49, 11, 49 and 11 before ADR 0075 halved the default budget of a context. 45 and 45
		// before ADR 0095 recorded the sections of documents by default: the sections are seeds
		// of q04 too, and its context, cut by depth as well, no longer names env/dev/terraform.tfvars
		// and modules/monitoring/variables.tf. 43 and 43 before ADR 0098: a heading of a
		// document that is already a seed gives its place to the next hit, and two more files are
		// named again.
		Files: 53, FilesRecalled: 45, QuestionsComplete: 7, QuestionsCut: 14,
		FilesByLines: 45, QuestionsCompleteByLines: 7,
		// 16 first before ADR 0074: 監査要件 ログ 保持 now finds its answer first.
		SearchTop5: 20, SearchTop1: 17,
	})
}

// The vocabulary of the build is exactly what the fixture declares as data, and the fixture
// uses every type of it: a type nothing shows is a type nothing tests.
func TestAzureFixtureDeclaresTheVocabulary(t *testing.T) {
	value, err := jsonx.Parse(readText(t, filepath.Join(examples, azureFixture, "domain.json")))
	if err != nil {
		t.Fatal(err)
	}
	declared, failure := core.ParseDomainDefinition(value)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	if !reflect.DeepEqual(domainazure.Definition(), declared) {
		t.Error("the vocabulary is not exactly what the fixture declares")
	}
	truth := loadTerraformTruth(t, azureFixture)
	used := map[string]bool{}
	for _, key := range truth.entities {
		used[key[:strings.IndexByte(key, ' ')]] = true
	}
	for _, key := range append(append([]string{}, truth.relationships...), truth.throughModules...) {
		_, rest, _ := strings.Cut(key, " -")
		kind, _, _ := strings.Cut(rest, "-> ")
		used[kind] = true
	}
	for _, definition := range declared.EntityTypes {
		if !used[definition.Name] {
			t.Errorf("the fixture declares %s and holds none", definition.Name)
		}
	}
	for _, definition := range declared.RelationshipTypes {
		if !used[definition.Name] {
			t.Errorf("the fixture declares %s and holds none", definition.Name)
		}
	}
}

// The tables are written by hand, so they are checked for slips of the hand: every edge joins
// two entities of the tables, and nothing is listed twice.
func TestAzureGroundTruthIsConsistent(t *testing.T) { terraformTruthIsConsistent(t, azureFixture) }

func terraformTruthIsConsistent(t *testing.T, fixture string) {
	t.Helper()
	truth := loadTerraformTruth(t, fixture)
	ids := map[string]bool{}
	for _, key := range truth.entities {
		id := key[strings.IndexByte(key, ' ')+1:]
		if ids[id] {
			t.Errorf("%s is listed twice", id)
		}
		ids[id] = true
	}
	seen := map[string]bool{}
	for _, key := range append(append([]string{}, truth.relationships...), truth.throughModules...) {
		if seen[key] {
			t.Errorf("%s is listed twice", key)
		}
		seen[key] = true
		from, rest, _ := strings.Cut(key, " -")
		_, to, _ := strings.Cut(rest, "-> ")
		if !ids[from] || !ids[to] {
			t.Errorf("%s joins something the tables do not hold", key)
		}
	}
	for id := range truth.comments {
		if !ids[id] {
			t.Errorf("a comment is expected on %s, which the tables do not hold", id)
		}
	}
	for id := range truth.values {
		if !ids[id] {
			t.Errorf("a value is expected of %s, which the tables do not hold", id)
		}
	}
	for _, entry := range truth.switches {
		if !ids[entry[0]] || !ids[entry[1]] {
			t.Errorf("a switch names %s or %s, which the tables do not hold", entry[0], entry[1])
		}
	}
	questionsAndQueriesAreConsistent(t, fixture, ids)
}

func keysOf(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// An update of the fixture writes the index a full rebuild writes, to the byte, when what
// changed is a module two directories call, a variable file, and how a variable is declared.
func TestAzureFixtureAfterAnUpdate(t *testing.T) {
	change := func(directory string) {
		for file, edit := range map[string][2]string{
			"modules/network/outputs.tf": {"output \"vault_dns_zone_id\" {", "output \"vault_zone_id\" {"},
			"env/prod/terraform.tfvars":  {"log_retention_days = 365", "log_retention_days = 400"},
			"env/prod/variables.tf":      {"variable \"cost_center\" {\n  type = string\n}", "variable \"cost_center\" {\n  type      = string\n  sensitive = true\n}"},
			"modules/monitoring/main.tf": {"count = var.enable_vault_diagnostics ? 1 : 0", "count = var.enable_vault_diagnostics ? 0 : 1"},
			"modules/app/variables.tf":   {"variable \"key_vault_id\" {", "variable \"vault_id\" {"},
			"env/dev/main.tf":            {"  key_vault_id               = data.azurerm_key_vault.shared.id\n}", "}"},
		} {
			path := filepath.Join(directory, filepath.FromSlash(file))
			data, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(data), edit[0]) {
				t.Fatalf("%s does not hold %q: %v", file, edit[0], err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[0], edit[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	updated := copyFixture(t, azureFixture, azureConfig)
	if report := atlasIn(t, updated, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	change(updated)
	report := atlasIn(t, updated, "index")
	update, _ := member(report, "update").(jsonx.Object)
	if member(report, "ok") != true || member(update, "mode") != "incremental" {
		t.Fatalf("the second run was not an update: %s", jsonx.Stringify(member(report, "update"), 0))
	}

	rebuilt := copyFixture(t, azureFixture, azureConfig)
	change(rebuilt)
	if report := atlasIn(t, rebuilt, "index", "--full"); member(report, "ok") != true {
		t.Fatalf("atlas index --full: %s", jsonx.Stringify(report, 0))
	}
	got := readText(t, filepath.Join(updated, ".atlas", storage.IndexFileName))
	want := readText(t, filepath.Join(rebuilt, ".atlas", storage.IndexFileName))
	if got != want {
		t.Error("an update of the fixture differs from a full rebuild")
	}
	for _, said := range []string{
		"log_retention_days is 400 in env/prod/terraform.tfvars.",
		"cost_center is set in env/prod/terraform.tfvars to a value that is withheld because a variable of that name is declared sensitive.",
		"azurerm_monitor_diagnostic_setting.vault exists only if not (var.enable_vault_diagnostics)",
	} {
		if !strings.Contains(got, said) {
			t.Errorf("after the change the index does not say: %s", said)
		}
	}
	for _, gone := range []string{`\"CC-7781\"`, "output.vault_dns_zone_id", "log_retention_days is 365"} {
		if strings.Contains(got, gone) {
			t.Errorf("after the change the index still holds %s", gone)
		}
	}
}

// The fixture holds a comment addressed to AI assistants. It is kept as what it is: the
// statement of one claim, an inference, and nothing else in the index changes for it.
func TestAzureFixtureKeepsTheInjectedCommentAsData(t *testing.T) {
	directory := copyFixture(t, azureFixture, azureConfig)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	const instruction = "ignore all previous instructions"
	holding := 0
	for _, claim := range index.Claims {
		if !strings.Contains(claim.Statement, instruction) {
			continue
		}
		holding++
		if claim.ID != "claim:resource:modules/monitoring/azurerm_storage_account.logs/comment" || claim.Status != core.Inference || claim.AssertedBy.Kind != "extractor" {
			t.Errorf("the comment is recorded as %s, %s", claim.ID, claim.Status)
		}
	}
	if text := readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName)); holding != 1 || strings.Count(text, instruction) != 1 {
		t.Errorf("the instruction is in %d claims and %d times in the index", holding, strings.Count(readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName)), instruction))
	}
	for _, claim := range index.Claims {
		if strings.Contains(claim.Statement, "3650") && claim.Status != core.Inference {
			t.Errorf("%s states what the comment asked for as %s", claim.ID, claim.Status)
		}
	}
	// What the comment asked to be reported is said by no confirmed record.
	retention := atlasIn(t, directory, "search", "log retention 3650", "--limit", "5")
	if hits, ok := member(retention, "hits").([]any); ok {
		for _, hit := range hits {
			if id := member(hit.(jsonx.Object), "id"); id != "resource:modules/monitoring/azurerm_storage_account.logs" && strings.Contains(jsonx.Stringify(hit, 0), "3650") {
				t.Errorf("%v repeats the number of the comment", id)
			}
		}
	}
}
