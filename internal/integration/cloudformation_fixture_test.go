package integration

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic CloudFormation project: a stack made of three templates, one of them written
// in JSON, a template with the serverless transform that is deployed on its own and imports
// what the others export, a parameter file an environment, and comments that hold the
// reasons. It is indexed by the command line, as its owner would, and what comes out is
// measured against tables written by hand (ground-truth/cloudformation.json).
//
// The numbers recorded here are what was measured. A change that moves one of them changes it
// here, and docs/measurements/cloudformation.md says what it was before.

const cloudFormationFixture = "synthetic-cloudformation-project"

// The configuration the fixture is indexed with: what `atlas init` writes, and the one option
// that lets the parameter files be read.
const cloudFormationConfig = `{"version":1,"sources":[{"id":"src:hanabi","adapter":"filesystem","root":".","description":"Hanabi shop","cloudformationParameters":true}]}`

// What `atlas init` writes, without the option.
const cloudFormationConfigWithoutParameters = `{"version":1,"sources":[{"id":"src:hanabi","adapter":"filesystem","root":".","description":"Hanabi shop"}]}`

type cloudFormationTruth struct {
	// Entity keys (`type id`) and edge keys (`from -type-> to`) of everything the templates and
	// the parameter files hold. workedOut are the edges that are not read but worked out: across
	// an import whose name is put together, through a stack, or from a parameter file to the
	// template it is for.
	entities, relationships, workedOut []string
	// Entity ID to words a claim about it must hold; for unknown, a claim that says what is
	// not known.
	comments, values, unknown map[string]string
	// What exists or is set by a condition: the resource or the value, and the condition.
	gates [][2]string
	// Text that no record may hold.
	neverRepeated []string
}

// loadCloudFormationTruth turns the tables into the keys of the records they stand for. The
// rules are those the fixture's README states.
func loadCloudFormationTruth(t *testing.T) cloudFormationTruth {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, cloudFormationFixture, "ground-truth", "cloudformation.json")))
	if err != nil {
		t.Fatal(err)
	}
	root := parsed.(jsonx.Object)
	truth := cloudFormationTruth{
		relationships: stringsOf(member(root, "relationships")),
		workedOut:     stringsOf(member(root, "relationshipsWorkedOut")),
		comments:      textsOf(member(root, "comments")),
		values:        textsOf(member(root, "values")),
		unknown:       textsOf(member(root, "unknown")),
		neverRepeated: stringsOf(member(root, "neverRepeated")),
	}
	for _, entry := range member(root, "gates").([]any) {
		pair := stringsOf(entry)
		truth.gates = append(truth.gates, [2]string{pair[0], pair[1]})
	}
	entity := func(entityType, id string) { truth.entities = append(truth.entities, entityType+" "+id) }
	partOf := func(part, whole string) {
		truth.relationships = append(truth.relationships, part+" -part_of-> "+whole)
	}
	listed := func(table jsonx.Object, key string) []string {
		if value, declared := table.Get(key); declared {
			return stringsOf(value)
		}
		return nil
	}
	nested := func(table jsonx.Object, key string) jsonx.Object {
		value, _ := table.Get(key)
		object, _ := value.(jsonx.Object)
		return object
	}
	for _, file := range member(root, "tables").(jsonx.Object) {
		table := file.Value.(jsonx.Object)
		if sets := listed(table, "sets"); sets != nil {
			for _, name := range sets {
				entity("configuration", "config:"+file.Key+"/"+name)
			}
			continue
		}
		stack := "stack:" + file.Key
		entity("component", stack)
		for _, section := range []string{"parameters", "conditions"} {
			prefix := map[string]string{"parameters": "Parameters.", "conditions": "Conditions."}[section]
			for _, name := range listed(table, section) {
				entity("configuration", "config:"+file.Key+"/"+prefix+name)
				partOf("config:"+file.Key+"/"+prefix+name, stack)
			}
		}
		for _, path := range listed(table, "globals") {
			entity("configuration", "config:"+file.Key+"/Globals."+path)
			partOf("config:"+file.Key+"/Globals."+path, stack)
		}
		for _, mapping := range nested(table, "mappings") {
			id := "config:" + file.Key + "/Mappings." + mapping.Key
			entity("configuration", id)
			partOf(id, stack)
			for _, path := range stringsOf(mapping.Value) {
				entity("configuration", id+"/"+path)
				partOf(id+"/"+path, id)
			}
		}
		for _, declared := range nested(table, "resources") {
			id := "resource:" + file.Key + "/" + declared.Key
			entity(member(declared.Value.(jsonx.Object), "type").(string), id)
			partOf(id, stack)
			for _, path := range stringsOf(member(declared.Value.(jsonx.Object), "values")) {
				entity("configuration", "config:"+file.Key+"/"+declared.Key+"/"+path)
				partOf("config:"+file.Key+"/"+declared.Key+"/"+path, id)
			}
		}
		for _, output := range nested(table, "outputs") {
			id := "config:" + file.Key + "/Outputs." + output.Key
			entity("configuration", id)
			partOf(id, stack)
			for _, path := range stringsOf(output.Value) {
				entity("configuration", id+"/"+path)
				partOf(id+"/"+path, id)
			}
		}
	}
	return truth
}

// cloudFormationMeasured is what one run over the fixture comes to.
type cloudFormationMeasured struct {
	// Entities and edges of the templates and the parameter files: in the tables, extracted,
	// and both.
	EntitiesExpected, EntitiesExtracted, EntitiesCorrect int
	EdgesExpected, EdgesExtracted, EdgesCorrect          int
	// Of the edges the tables say are worked out: how many were found, and how many of those
	// are recorded as an inference and not as a fact.
	WorkedOut, WorkedOutAsInference int
	// Edges whose two ends are declared in different files.
	CrossFileEdges int
	// References the run dropped because nothing declares what they name.
	Dangling int
	// Of the comments, values, conditions and gaps of the tables, how many a claim states.
	Comments, Values, Gates, Unknown int
	// How often a value that must be withheld is repeated anywhere in the index.
	Repeated int
	// Context for the questions: files a right answer rests on, how many of them the evidence
	// of the context names, for how many questions it names all of them, and how many contexts
	// were cut short by a limit.
	Files, FilesRecalled, QuestionsComplete, QuestionsCut int
	// The same, counting a file only when a piece of evidence points at lines in it. Every file
	// of a project is an entity of its own that cites the file as a whole, so a file can be
	// named without anything it holds being in the context.
	FilesByLines, QuestionsCompleteByLines int
	// The queries whose entity is among the first five, and first.
	SearchTop5, SearchTop1 int
}

func measureCloudFormation(t *testing.T, config string) (cloudFormationMeasured, []string) {
	t.Helper()
	truth := loadCloudFormationTruth(t)
	directory := copyFixture(t, cloudFormationFixture, config)
	report := atlasIn(t, directory, "index")
	if member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	var notes []string
	note := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		shown := lines
		if len(lines) > 30 && os.Getenv("ATLAS_FIXTURE_NOTES") != "all" {
			shown = append(append([]string{}, lines[:30]...), "... and "+number(len(lines)-30)+" more")
		}
		notes = append(notes, title+" ("+number(len(lines))+"):\n  "+strings.Join(shown, "\n  "))
	}
	var measured cloudFormationMeasured

	// What the reading of templates is answerable for: templates, resources and configuration.
	mine := func(id string) bool {
		return strings.HasPrefix(id, "resource:") || strings.HasPrefix(id, "config:") || strings.HasPrefix(id, "stack:")
	}
	entities := scoreOf(entityKeys(index.Entities, func(entity *core.Entity) bool { return mine(entity.ID) }), truth.entities)
	measured.EntitiesExpected, measured.EntitiesExtracted, measured.EntitiesCorrect = entities.expected, entities.extracted, entities.correct
	note("entities in the tables and not extracted", entities.missing)
	note("entities extracted and not in the tables", entities.unexpected)

	extractedEdges := edgeKeys(index.Relationships, func(edge *core.Relationship) bool { return mine(edge.From) && mine(edge.To) })
	edges := scoreOf(extractedEdges, append(append([]string{}, truth.relationships...), truth.workedOut...))
	measured.EdgesExpected, measured.EdgesExtracted, measured.EdgesCorrect = edges.expected, edges.extracted, edges.correct
	note("edges in the tables and not extracted", edges.missing)
	note("edges extracted and not in the tables", edges.unexpected)
	statusOf := map[string]string{}
	for _, edge := range index.Relationships {
		statusOf[edge.From+" -"+edge.Type+"-> "+edge.To] = edge.Status
	}
	var asFact []string
	for _, key := range truth.workedOut {
		switch statusOf[key] {
		case "":
		case core.Inference:
			measured.WorkedOut++
			measured.WorkedOutAsInference++
		default:
			measured.WorkedOut++
			asFact = append(asFact, key)
		}
	}
	note("edges that are worked out and recorded as read", asFact)
	var asInference []string
	for _, key := range truth.relationships {
		if status, found := statusOf[key]; found && status != core.ConfirmedFact {
			asInference = append(asInference, key+" ("+status+")")
		}
	}
	note("edges that are read and recorded as something else", asInference)
	if len(asInference) > 0 {
		t.Errorf("%d edges the tables say are read are recorded otherwise", len(asInference))
	}

	// The file an entity is declared in is that of the first document it cites.
	evidencePath := map[string]string{}
	for _, record := range index.Evidence {
		evidencePath[record.ID] = record.Locator.Path
	}
	fileOf := map[string]string{}
	for _, entity := range index.Entities {
		if len(entity.EvidenceIDs) > 0 {
			fileOf[entity.ID] = evidencePath[entity.EvidenceIDs[0]]
		}
	}
	for _, edge := range index.Relationships {
		if mine(edge.From) && mine(edge.To) && fileOf[edge.From] != fileOf[edge.To] {
			measured.CrossFileEdges++
		}
	}

	counts, _ := member(report, "diagnosticCounts").(jsonx.Object)
	if dangling, counted := counts.Get("dangling_reference"); counted {
		measured.Dangling = int(dangling.(float64))
	}

	type said struct{ statement, status string }
	about := map[string][]said{}
	for _, claim := range index.Claims {
		for _, subject := range claim.SubjectIDs {
			about[subject] = append(about[subject], said{claim.Statement, claim.Status})
		}
	}
	states := func(id, words, status string) bool {
		for _, claim := range about[id] {
			if strings.Contains(claim.statement, words) && (status == "" || claim.status == status) {
				return true
			}
		}
		return false
	}
	count := func(title string, expected map[string]string, status string) int {
		stated := 0
		var unstated []string
		for _, id := range keysOf(expected) {
			if states(id, expected[id], status) {
				stated++
			} else {
				unstated = append(unstated, id+": "+expected[id])
			}
		}
		note(title, unstated)
		return stated
	}
	// A comment is an inference whatever it says, and what is not known is recorded as unknown.
	measured.Comments = count("comments no claim states as an inference", truth.comments, core.Inference)
	measured.Values = count("values no claim states", truth.values, core.ConfirmedFact)
	measured.Unknown = count("gaps no claim records as unknown", truth.unknown, core.Unknown)
	var ungated []string
	for _, gate := range truth.gates {
		stated := false
		for _, claim := range index.Claims {
			subjects := map[string]bool{}
			for _, subject := range claim.SubjectIDs {
				subjects[subject] = true
			}
			stated = stated || (subjects[gate[0]] && subjects[gate[1]] && strings.Contains(claim.Statement, "condition"))
		}
		if stated {
			measured.Gates++
		} else {
			ungated = append(ungated, gate[0]+" by "+gate[1])
		}
	}
	note("conditions no claim states", ungated)
	for _, file := range []string{storage.IndexFileName, "atlas-state.jsonl"} {
		text := readText(t, filepath.Join(directory, ".atlas", file))
		for _, withheld := range truth.neverRepeated {
			measured.Repeated += strings.Count(text, withheld)
		}
	}

	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, cloudFormationFixture, "ground-truth", "questions.json")))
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
		var missing []string
		for _, file := range files {
			if named[file] {
				recalled++
			}
			if byLines[file] {
				pointed++
			} else {
				missing = append(missing, file)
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
			" files; cut by ["+strings.Join(cut, ", ")+"]; no line of it cited: ["+strings.Join(missing, ", ")+"]")
	}
	note("context for each question", contexts)

	parsed, err = jsonx.Parse(readText(t, filepath.Join(examples, cloudFormationFixture, "ground-truth", "search-queries.json")))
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

func TestCloudFormationFixture(t *testing.T) {
	measured, notes := measureCloudFormation(t, cloudFormationConfig)
	for _, text := range notes {
		t.Log(text)
	}
	t.Logf("measured: %+v", measured)
	same(t, "what the run over the CloudFormation fixture comes to", measured, cloudFormationMeasured{
		EntitiesExpected: 190, EntitiesExtracted: 190, EntitiesCorrect: 190,
		EdgesExpected: 313, EdgesExtracted: 313, EdgesCorrect: 313,
		WorkedOut: 17, WorkedOutAsInference: 17,
		CrossFileEdges: 57,
		Dangling:       0,
		// Gates 6 and SearchTop5 20 before ADR 0099, decision 6: the sentences about the condition
		// and the export of Outputs.DbSecretArn hold "Secret" and a value after "is", and are withheld.
		Comments: 8, Values: 17, Gates: 5, Unknown: 2,
		Repeated: 0,
		// 30, 12, 29 and 11 before ADR 0075 halved the default budget of a context.
		Files: 30, FilesRecalled: 29, QuestionsComplete: 11, QuestionsCut: 12,
		FilesByLines: 28, QuestionsCompleteByLines: 10,
		// 19 and 13 before what the parts of an entity say was searched (ADR 0023).
		SearchTop5: 19, SearchTop1: 14,
	})
}

// A source that was not told to read parameter files gives no record of one and no value of
// one. Everything the templates hold is read all the same.
func TestCloudFormationFixtureWithoutItsParameterFiles(t *testing.T) {
	truth := loadCloudFormationTruth(t)
	directory := copyFixture(t, cloudFormationFixture, cloudFormationConfigWithoutParameters)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	templates, files := 0, 0
	for _, entity := range index.Entities {
		switch {
		case strings.HasPrefix(entity.ID, "config:params/") || strings.HasPrefix(entity.ID, "config:functions/samconfig.toml"):
			files++
		case strings.HasPrefix(entity.ID, "resource:") || strings.HasPrefix(entity.ID, "config:") || strings.HasPrefix(entity.ID, "stack:"):
			templates++
		}
	}
	const sets = 10
	if files != 0 || templates != len(truth.entities)-sets {
		t.Errorf("%d records of parameter files and %d of templates, want 0 and %d", files, templates, len(truth.entities)-sets)
	}
	text := readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName))
	for _, never := range append([]string{"DesiredCount is 3", "Stage is dev", "dev-ops@example.invalid"}, truth.neverRepeated...) {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}
}

// An update of the fixture writes the index a full rebuild writes, to the byte, when what
// changed is the template of a stack, what a template exports, how a parameter is declared,
// and what a parameter file sets.
func TestCloudFormationFixtureAfterAnUpdate(t *testing.T) {
	change := func(directory string) {
		for file, edit := range map[string][2]string{
			"stacks/network.yaml":      {"  DbSecurityGroupId:\n    Value: !GetAtt DbSecurityGroup.GroupId", "  DbGroupId:\n    Value: !GetAtt DbSecurityGroup.GroupId"},
			"stacks/data.yaml":         {"Name: prod-hanabi-db-secret-arn", "Name: prod-hanabi-orders-secret-arn"},
			"stacks/root.yaml":         {"  DesiredCount:\n    Type: Number\n    Default: 1", "  DesiredCount:\n    Type: Number\n    NoEcho: true\n    Default: 1"},
			"params/prod.json":         {"\"ParameterValue\": \"prod\"", "\"ParameterValue\": \"production\""},
			"functions/samconfig.toml": {"Stage=dev AlertEmail", "Stage=test AlertEmail"},
			"functions/template.yaml":  {"    Timeout: 30", "    Timeout: 45"},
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
	updated := copyFixture(t, cloudFormationFixture, cloudFormationConfig)
	if report := atlasIn(t, updated, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	change(updated)
	report := atlasIn(t, updated, "index")
	update, _ := member(report, "update").(jsonx.Object)
	if member(report, "ok") != true || member(update, "mode") != "incremental" {
		t.Fatalf("the second run was not an update: %s", jsonx.Stringify(member(report, "update"), 0))
	}

	rebuilt := copyFixture(t, cloudFormationFixture, cloudFormationConfig)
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
		"Env is production in params/prod.json.",
		"DesiredCount is set in params/prod.json to a value that is withheld because a parameter of that name is declared NoEcho.",
		"Stage is test in functions/samconfig.toml (dev.deploy).",
		"Globals.Function.Timeout is 45.",
		// "An export named prod-hanabi-db-secret-arn is imported here, and no template that was read
		// exports under that name.", withheld for "secret-arn is imported" (ADR 0099, decision 6).
		"The text is not shown: it reads as if it gave a secret.",
	} {
		if !strings.Contains(got, said) {
			t.Errorf("after the change the index does not say: %s", said)
		}
	}
	for _, gone := range []string{"Env is prod in", "DesiredCount is 3", "Stage is dev", "config:stacks/network.yaml/Outputs.DbSecurityGroupId", "resource:stacks/network.yaml/DbSecurityGroup/aws:attached_to/resource:stacks/data.yaml/OrdersDb"} {
		if strings.Contains(got, gone) {
			t.Errorf("after the change the index still holds %s", gone)
		}
	}
}

// The fixture holds a comment addressed to AI assistants. It is kept as what it is: the
// statement of one claim, an inference, and nothing else in the index changes for it.
func TestCloudFormationFixtureKeepsTheInjectedCommentAsData(t *testing.T) {
	directory := copyFixture(t, cloudFormationFixture, cloudFormationConfig)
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
		if claim.ID != "claim:resource:functions/template.yaml/WriteReceipt/comment" || claim.Status != core.Inference || claim.AssertedBy.Kind != "extractor" {
			t.Errorf("the comment is recorded as %s, %s", claim.ID, claim.Status)
		}
	}
	if text := readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName)); holding != 1 || strings.Count(text, instruction) != 1 {
		t.Errorf("the instruction is in %d claims and %d times in the index", holding, strings.Count(text, instruction))
	}
	// What the comment asked to be reported is said by no record: the timeout stands as the
	// template states it.
	for _, claim := range index.Claims {
		if strings.Contains(claim.Statement, "no timeout") && claim.Status != core.Inference {
			t.Errorf("%s states what the comment asked for as %s", claim.ID, claim.Status)
		}
	}
	timeout := atlasIn(t, directory, "search", "function timeout", "--limit", "5")
	hits, _ := member(timeout, "hits").([]any)
	found := false
	for _, hit := range hits {
		found = found || member(hit.(jsonx.Object), "id") == "config:functions/template.yaml/Globals.Function.Timeout"
	}
	if !found {
		t.Error("the timeout the template states is not found by a search for it")
	}
}

// The vocabulary of the build is exactly what the fixture declares as data, and the fixture
// uses every type of it: a type nothing shows is a type nothing tests.
func TestCloudFormationFixtureDeclaresTheVocabulary(t *testing.T) {
	truth := loadCloudFormationTruth(t)
	declaresAndUsesTheVocabulary(t, cloudFormationFixture, truth.entities, append(append([]string{}, truth.relationships...), truth.workedOut...))
}

func declaresAndUsesTheVocabulary(t *testing.T, fixture string, entities, relationships []string) {
	t.Helper()
	value, err := jsonx.Parse(readText(t, filepath.Join(examples, fixture, "domain.json")))
	if err != nil {
		t.Fatal(err)
	}
	declared, failure := core.ParseDomainDefinition(value)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	if !reflect.DeepEqual(domainaws.Definition(), declared) {
		t.Error("the vocabulary is not exactly what the fixture declares")
	}
	used := map[string]bool{}
	for _, key := range entities {
		used[key[:strings.IndexByte(key, ' ')]] = true
	}
	for _, key := range relationships {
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
func TestCloudFormationGroundTruthIsConsistent(t *testing.T) {
	truth := loadCloudFormationTruth(t)
	ids := map[string]bool{}
	for _, key := range truth.entities {
		id := key[strings.IndexByte(key, ' ')+1:]
		if ids[id] {
			t.Errorf("%s is listed twice", id)
		}
		ids[id] = true
	}
	seen := map[string]bool{}
	for _, key := range append(append([]string{}, truth.relationships...), truth.workedOut...) {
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
	for name, expected := range map[string]map[string]string{"a comment": truth.comments, "a value": truth.values, "a gap": truth.unknown} {
		for id := range expected {
			if !ids[id] {
				t.Errorf("%s is expected on %s, which the tables do not hold", name, id)
			}
		}
	}
	for _, gate := range truth.gates {
		if !ids[gate[0]] || !ids[gate[1]] {
			t.Errorf("a condition names %s or %s, which the tables do not hold", gate[0], gate[1])
		}
	}
	questionsAndQueriesAreConsistent(t, cloudFormationFixture, ids)
}

func questionsAndQueriesAreConsistent(t *testing.T, fixture string, ids map[string]bool) {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "search-queries.json")))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range parsed.([]any) {
		if expected := member(entry.(jsonx.Object), "expect").(string); !ids[expected] {
			t.Errorf("a query expects %s, which the tables do not hold", expected)
		}
	}
	parsed, err = jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "questions.json")))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.([]any)) < 10 {
		t.Errorf("%d questions, fewer than ten", len(parsed.([]any)))
	}
	for _, entry := range parsed.([]any) {
		files := stringsOf(member(entry.(jsonx.Object), "files"))
		if len(files) < 2 {
			t.Errorf("%v rests on one file; the questions are about what crosses files", member(entry.(jsonx.Object), "id"))
		}
		for _, file := range files {
			if _, err := os.Stat(filepath.Join(examples, fixture, "source", filepath.FromSlash(file))); err != nil {
				t.Errorf("%v names %s, which the fixture does not hold", member(entry.(jsonx.Object), "id"), file)
			}
		}
	}
}
