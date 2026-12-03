package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// What a declaration says is never to be shown (ADR 0099): the default of a Terraform variable
// declared sensitive, the value of an output declared sensitive, the default of a CloudFormation
// parameter declared NoEcho and what a parameter file or a stack sets for it, what a stack whose
// template is not read is given, and what a call of a module gives a
// variable the module declares sensitive. All invented. None of them
// has the form of a secret the scan of the pipeline knows, so only the declaration keeps it out.
var declaredSecrets = []string{"invented-secret-4Fd", "InventedHeredoc-6Lm", "OutputLiteral-8Qw", "NoEchoDefault-2Vb", "NoEchoGiven-7Kc", "ModuleGiven-3Tz", "StackGiven-5Hn", "AwayGiven-9Jm"}

func sensitiveDeclarationsProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","cloudformationParameters":true,"agentAccess":true,"agentExtraction":true}]}`,
		"main.tf", "variable \"location\" {\n  default = \"japaneast\"\n}\n\n"+
			"variable \"db_password\" {\n  description = \"Password of the database\"\n  sensitive   = true\n  default     = \"invented-secret-4Fd\"\n}\n\n"+
			"variable \"bootstrap\" {\n  sensitive = true\n  default   = <<-EOT\n    InventedHeredoc-6Lm\n  EOT\n}\n\n"+
			"module \"db\" {\n  source       = \"./modules/db\"\n  setup_phrase = \"ModuleGiven-3Tz\"\n  tier         = \"standard\"\n}\n\n"+
			"output \"admin_token\" {\n  value     = \"OutputLiteral-8Qw\"\n  sensitive = true\n}\n\n"+
			"resource \"azurerm_resource_group\" \"main\" {\n  name     = \"rg-main\"\n  location = var.location\n}\n",
		"modules/db/main.tf", "variable \"setup_phrase\" {\n  sensitive = true\n}\n\nvariable \"tier\" {}\n",
		"stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Location:\n    Type: String\n    Default: ap-northeast-1\n  OpsKey:\n    Type: String\n    NoEcho: true\n    Default: NoEchoDefault-2Vb\nResources:\n  Topic:\n    Type: AWS::SNS::Topic\n",
		"root.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  Db:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: stack.yaml\n      Parameters:\n        Location: ap-southeast-2\n        OpsKey: StackGiven-5Hn\n  Away:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: https://example.invalid/away.yaml\n      Parameters:\n        Pin: AwayGiven-9Jm\n",
		"prod.json", "[\n  {\"ParameterKey\": \"Location\", \"ParameterValue\": \"ap-northeast-1\"},\n  {\"ParameterKey\": \"OpsKey\", \"ParameterValue\": \"NoEchoGiven-7Kc\"}\n]\n",
	)
	p.catalog = BuiltInDomains
	return p
}

// A value a declaration says is sensitive reaches no index, no explorer, no export and no
// output: not when the declaration is stated, not when the text behind the evidence is quoted
// to a reader given agentAccess, and not when it is sent to a model the source opted into.
func TestAValueDeclaredSensitiveReachesNoOutput(t *testing.T) {
	p := sensitiveDeclarationsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	for _, said := range []string{
		"var.db_password has a default, withheld because the variable is sensitive.",
		"output.admin_token has a value, withheld because the output is sensitive.",
		"Parameters.OpsKey has a default, withheld because the parameter is declared NoEcho.",
		"setup_phrase is set to a value that is withheld because the module declares that variable sensitive.",
		`tier is \"standard\".`,
		"Parameters.Location of Db is ap-southeast-2.",
	} {
		if !strings.Contains(index, said) {
			t.Errorf("the index does not say: %s", said)
		}
	}
	shown := []string{index, p.read(".atlas/atlas-state.jsonl")}

	// What may be quoted still is.
	_, located := p.json("context", "location", "--evidence-text")
	if !strings.Contains(jsonx.Stringify(located, 0), `default = \"japaneast\"`) {
		t.Errorf("the line of a default that may be stated is not quoted: %v", at(located, "evidenceText"))
	}
	for _, question := range []string{"db password", "bootstrap", "admin token", "OpsKey", "setup phrase", "Pin", "root.yaml", "prod.json", "main.tf", "stack.yaml"} {
		_, context := p.json("context", question, "--evidence-text")
		shown = append(shown, jsonx.Stringify(context, 0))
	}
	for _, id := range []string{"config:main.tf/var.db_password", "config:main.tf/output.admin_token"} {
		_, inspected := p.json("inspect", id)
		shown = append(shown, jsonx.Stringify(inspected, 0))
	}

	p.atlas("explore", "--evidence-text")
	shown = append(shown, p.read(".atlas/explorer.html"))
	for _, argv := range [][]string{
		{"export", "--evidence-text", "--out", "share/page.html"},
		{"export", "--format", "wiki", "--out", "share/wiki"},
		{"export", "--format", "snapshot", "--out", "share/snapshot.json"},
	} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	shown = append(shown, filesUnder(t, filepath.Join(p.directory, "share"))...)

	session := p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	for _, question := range []string{"db password", "admin token", "OpsKey"} {
		result := session.call("context", jsonx.Object{{Key: "question", Value: question}, {Key: "evidenceText", Value: true}})
		shown = append(shown, result.text)
	}
	session.end()

	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	for _, argv := range [][]string{
		{"ask", "What is the default of db_password?", "--dry-run", "--report", "ask.md"},
		{"ask", "What is the default of db_password?"},
		{"ask", "What does the output admin_token hold?"},
		{"ask", "What is OpsKey set to in prod?"},
		{"summarize"},
	} {
		_, data, stderr := p.with(model, argv...)
		shown = append(shown, jsonx.Stringify(data, 0), stderr)
	}
	shown = append(shown, p.read("ask.md"), fmt.Sprintf("%+v", model.Requests))
	if len(model.Requests) == 0 {
		t.Error("no model was asked: the test sees nothing of what is sent")
	}

	for _, secret := range declaredSecrets {
		for i, text := range shown {
			if strings.Contains(text, secret) {
				t.Errorf("output %d holds %q", i, secret)
			}
		}
	}
}

// filesUnder is the text of every file under a directory.
func filesUnder(t *testing.T, directory string) []string {
	t.Helper()
	var texts []string
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		texts = append(texts, string(text))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

// What a model wrote before the lines it cites were withheld is not shown: a sentence that cites
// them is left out wherever an explanation is shown, and out of the file the next run writes.
func TestAnExplanationKeptBeforeTheLinesWereWithheldIsNotShown(t *testing.T) {
	p := sensitiveDeclarationsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	cited := func(start, end int, quote string) []agent.Citation {
		return []agent.Citation{{EvidenceID: "ev", SourceID: "src:repo", Path: "main.tf", Start: start, End: end, Quote: quote}}
	}
	kept := &agent.Explanation{
		Key: "k", Kind: agent.ExplainProject, Subject: "project", Title: "The project", Language: "en",
		Provider: "fake:recording", GeneratedAt: "2026-11-30T00:00:00Z", Proposed: 2, Dropped: map[string]int{},
		Sentences: []agent.Sentence{
			{Text: "The location is `japaneast`.", Citations: cited(1, 3, "japaneast")},
			{Text: "The password of the database is `invented-secret-4Fd`.", Citations: cited(8, 8, "invented-secret-4Fd")},
		},
	}
	p.write(".atlas/atlas-explanations.json", agent.ExplanationsFile([]*agent.Explanation{kept}, nil))
	p.atlas("explore")
	page := p.read(".atlas/explorer.html")
	if !strings.Contains(page, "The location is") {
		t.Fatal("the explanation is not shown at all: the test sees nothing")
	}
	if strings.Contains(page, "invented-secret-4Fd") {
		t.Error("the explorer shows a sentence that cites lines that are withheld")
	}
	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	p.with(model, "summarize", "--lang", "ja")
	if strings.Contains(p.read(".atlas/atlas-explanations.json"), "invented-secret-4Fd") {
		t.Error("the next run keeps a sentence that cites lines that are withheld")
	}
}

// Values on lines that hold a word that suggests a secret, where nothing declares them sensitive
// and the index does not withhold them: in a document, in another case and with `-` for `_`, and in
// a setting whose name suggests nothing. All invented, and none of the form the scan of the
// pipeline knows.
var secretWordValues = []string{"Hunter-Shaped-71x", "InventedKey-55pQ", "InventedConn-4Wq"}

func secretWordsProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentAccess":true,"agentExtraction":true}]}`,
		"docs/setup.md", "# Setup\n\nThe staging Password is told in person; for now it is Hunter-Shaped-71x.\n\n## Access\n\nAsk ops for the API-Key of the gateway, InventedKey-55pQ.\n",
		"docs/backups.md", "# Backups\n\nBackups of the orders database are kept for 14 days.\n",
		"main.tf", "resource \"azurerm_app_service\" \"web\" {\n  name              = \"app-web\"\n  connection_string = \"Server=db;Password=InventedConn-4Wq\"\n}\n\nresource \"azurerm_resource_group\" \"main\" {\n  name     = \"rg-main\"\n  location = \"japaneast\"\n}\n",
	)
	p.catalog = BuiltInDomains
	return p
}

// A line that holds a word that suggests a secret (password, token, api_key and the others of
// pipeline.SecretWords, in any case, with `_`, `-` or nothing between the parts) is never quoted
// and never sent to a model, as a line a declaration withholds is not (ADR 0099, amended): the
// reason is `secret_like_word`. A line that holds none is quoted as before.
func TestALineWithASecretLikeWordIsNeitherQuotedNorSent(t *testing.T) {
	p := secretWordsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}

	_, backups := p.json("context", "backups", "--evidence-text")
	if !strings.Contains(jsonx.Stringify(backups, 0), "kept for 14 days") {
		t.Errorf("a line with no such word is not quoted: %v", at(backups, "evidenceText"))
	}
	_, setup := p.json("context", "setup access", "--evidence-text")
	if !strings.Contains(jsonx.Stringify(at(setup, "evidenceText"), 0), `"reason":"secret_like_word"`) {
		t.Errorf("the reason is not said: %v", at(setup, "evidenceText"))
	}

	var shown []string
	for _, question := range []string{"setup", "access", "staging password", "api key", "connection string", "app-web", "main.tf", "docs"} {
		_, context := p.json("context", question, "--evidence-text")
		shown = append(shown, jsonx.Stringify(context, 0))
	}
	for _, word := range []string{"Hunter", "InventedKey", "InventedConn"} {
		_, found := p.json("search", word)
		shown = append(shown, jsonx.Stringify(found, 0))
		if hits, _ := at(found, "hits").([]any); len(hits) > 0 {
			t.Errorf("search finds %q in a text that is never quoted: %v", word, hits)
		}
	}
	// Nor by the words an earlier version kept of it.
	index, _, _ := storage.LoadIndex(filepath.Join(p.directory, ".atlas"))
	for _, evidence := range index.Evidence {
		if evidence.Locator.Path == "docs/setup.md" {
			kept := query.SerializeWords(map[string][]string{evidence.ContentHash: query.TextWords(p.read("docs/setup.md"))})
			p.write(".atlas/"+storage.WordsFileName, strings.Replace(kept, `"version":3`, `"version":2`, 1))
		}
	}
	if _, found := p.json("search", "Hunter"); len(at(found, "hits").([]any)) > 0 {
		t.Errorf("search finds a word an earlier version kept of a text that is never quoted: %v", at(found, "hits"))
	}

	p.atlas("explore", "--evidence-text")
	shown = append(shown, p.read(".atlas/explorer.html"))
	if code, _, stderr := p.atlas("export", "--evidence-text", "--out", "share/page.html"); code != 0 {
		t.Fatal(stderr)
	}
	shown = append(shown, filesUnder(t, filepath.Join(p.directory, "share"))...)

	session := p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	for _, question := range []string{"setup", "access", "connection string"} {
		result := session.call("context", jsonx.Object{{Key: "question", Value: question}, {Key: "evidenceText", Value: true}})
		shown = append(shown, result.text)
	}
	session.end()

	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	for _, argv := range [][]string{
		{"ask", "What is the staging password?"},
		{"ask", "How do I get access to the gateway?"},
		{"ask", "What is the connection string of app-web?"},
		{"ask", "How long are backups kept?"},
		{"summarize"},
	} {
		_, data, stderr := p.with(model, argv...)
		shown = append(shown, jsonx.Stringify(data, 0), stderr)
	}
	sent := fmt.Sprintf("%+v", model.Requests)
	if !strings.Contains(sent, "kept for 14 days") {
		t.Error("a line with no such word is not sent: the test sees nothing of what is sent")
	}
	shown = append(shown, sent)

	for _, value := range secretWordValues {
		for i, text := range shown {
			if strings.Contains(text, value) {
				t.Errorf("output %d holds %q", i, value)
			}
		}
	}
}

// What a model wrote before a line with a word that suggests a secret was withheld is not shown
// when the sentence or what it quotes holds such a word.
func TestAnExplanationThatQuotesASecretLikeWordIsNotShown(t *testing.T) {
	p := secretWordsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	cited := func(start, end int, quote string) []agent.Citation {
		return []agent.Citation{{EvidenceID: "ev", SourceID: "src:repo", Path: "docs/setup.md", Start: start, End: end, Quote: quote}}
	}
	kept := &agent.Explanation{
		Key: "k", Kind: agent.ExplainProject, Subject: "project", Title: "The project", Language: "en",
		Provider: "fake:recording", GeneratedAt: "2026-11-30T00:00:00Z", Proposed: 2, Dropped: map[string]int{},
		Sentences: []agent.Sentence{
			{Text: "Backups are kept for 14 days.", Citations: []agent.Citation{{EvidenceID: "ev", SourceID: "src:repo", Path: "docs/backups.md", Start: 3, End: 3, Quote: "kept for 14 days"}}},
			{Text: "The staging value is `Hunter-Shaped-71x`.", Citations: cited(3, 3, "the staging Password is told in person; for now it is Hunter-Shaped-71x")},
			{Text: "Ops hand out the API-Key `InventedKey-55pQ`.", Citations: cited(7, 7, "InventedKey-55pQ")},
		},
	}
	p.write(".atlas/atlas-explanations.json", agent.ExplanationsFile([]*agent.Explanation{kept}, nil))
	p.atlas("explore")
	page := p.read(".atlas/explorer.html")
	if !strings.Contains(page, "Backups are kept for 14 days.") {
		t.Fatal("the explanation is not shown at all: the test sees nothing")
	}
	for _, value := range []string{"Hunter-Shaped-71x", "InventedKey-55pQ"} {
		if strings.Contains(page, value) {
			t.Errorf("the explorer shows a sentence that quotes a line with a secret-like word: %s", value)
		}
	}
}
