package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// The ninth round of canaries (ADR 0099, decision 9). All invented, and put together here so that
// no line of this file has the form itself.
var (
	splitFirst  = "Fh5" + "Dg8"
	splitSecond = "Sa2" + "Lk9"
	lonelyValue = "Xk9" + "pQ2Lm"
)

// splitValueProject is a project whose document gives two values on the lines after the line that
// says what they are, each alone on its line.
func splitValueProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentAccess":true,"agentExtraction":true}]}`,
		"docs/connect.md", "# 接続\n\n社外秘のキーは次の通り。\n"+splitFirst+"\n"+splitSecond+"\n\n接続先はステージングの検証環境です。\n")
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	return p
}

// A value split over the lines after the line that says what it is is sent by no path: ask judges
// a text by the one judgment every other output quotes it by.
func TestAValueOnTheLinesAfterItsWordReachesNoOutput(t *testing.T) {
	p := splitValueProject(t)
	shown := outputsOf(t, p, outputQueries{
		searches: []string{"接続"},
		inspects: []string{"docs/connect.md"},
		contexts: []string{"接続先", "社外秘のキー"},
		entity:   "section:src:repo/docs/connect.md:1",
		question: "接続先はどこですか",
	})
	sheet := p.read("share/ask.md")
	if !strings.Contains(sheet, "接続先はステージングの検証環境です。") {
		t.Fatalf("the sheet sends nothing of the document: the test sees nothing: %s", sheet)
	}
	for _, value := range []string{splitFirst, splitSecond} {
		for i, text := range shown {
			if strings.Contains(text, value) {
				t.Errorf("output %d holds %q", i, value)
			}
		}
	}
}

// The one judgment holds the lines of a value after its word, and says which word a line was held
// for.
func TestTheLinesAfterAWordOfASecretAreHeld(t *testing.T) {
	held := pipeline.HeldLines("# 接続\n\n社外秘のキーは次の通り。\n" + splitFirst + "\n" + splitSecond + "\n\n接続先はステージングの検証環境です。\n")
	lines := map[int]pipeline.HeldLine{}
	for _, line := range held {
		lines[line.Line] = line
	}
	for _, n := range []int{3, 4, 5} {
		if _, found := lines[n]; !found {
			t.Errorf("line %d is not held: %+v", n, held)
		}
	}
	if _, found := lines[7]; found {
		t.Errorf("a line of prose after a blank line is held: %+v", held)
	}
	if lines[3].Word != "キー" {
		t.Errorf("the word of line 3: %+v", lines[3])
	}
}

// A line that names code (askSecret, secretscan) and gives no value is sent; a line that gives a
// value next to such a name is not; and the reason of a line left out names the word.
func TestANameOfCodeAloneIsSentAndTheReasonNamesTheWord(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentExtraction":true}]}`,
		"docs/reader.md", "# Queue questions\n\nThe function askSecret reads the question of the queue.\n\nThe package secretscan holds the rules of the queue.\n",
		"docs/budget.md", "# Queue questions budget\n\nThe token budget of the queue is set per run.\n",
		"docs/tests.md", "# Queue questions tests\n\nSet askSecret = "+lonelyValue+"7 for tests of the queue.\n")
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	_, data := p.json("ask", "What are the queue questions?", "--provider", "azure-openai", "--dry-run", "--report", "ask.md")
	sheet := p.read("ask.md")
	for _, line := range []string{"The function askSecret reads the question of the queue.", "The package secretscan holds the rules of the queue."} {
		if !strings.Contains(sheet, line) {
			t.Errorf("a line that names code alone is not sent: %q\n%s", line, sheet)
		}
	}
	if strings.Contains(sheet, lonelyValue) || strings.Contains(sheet, "token budget") {
		t.Errorf("a line with a value or a word of prose is sent:\n%s", sheet)
	}
	if !strings.Contains(jsonx.Stringify(data, 0), `"word":"token"`) || !strings.Contains(sheet, "token") {
		t.Errorf("the reason does not name the word: %v\n%s", data, sheet)
	}
}

// Two snapshots tell a withheld value that changed, wherever it was withheld: in a description the
// scan redacted in place, in a statement written whole, and on a line of a document that is never
// quoted.
func TestAWithheldValueThatChangesIsSaidToHaveChangedAfterIndex(t *testing.T) {
	sig := func(s string) string { return "Read with sig=Q2FuYXJ5U2ln" + s + "%3D%3D" }
	for _, c := range []struct {
		name, file, before, after string
	}{
		{"redacted in a description", "infra/main.tf",
			"variable \"export_link\" {\n  description = \"" + sig("QWFhYQ") + "\"\n  type        = string\n}\n",
			"variable \"export_link\" {\n  description = \"" + sig("QmJiYg") + "\"\n  type        = string\n}\n"},
		{"written whole in a statement", "infra/main.tf",
			"resource \"aws_sns_topic\" \"alerts\" {\n  display_name = \"login svcadm / Cnry" + "9901-Before\"\n}\n",
			"resource \"aws_sns_topic\" \"alerts\" {\n  display_name = \"login svcadm / Cnry" + "9902-After\"\n}\n"},
		{"on a line of a document", "docs/operate.md",
			"# Operate\n\nOn the console, login: svcadm / Cnry" + "9903-Before and open the queue.\n",
			"# Operate\n\nOn the console, login: svcadm / Cnry" + "9904-After and open the queue.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project"}]}`, c.file, c.before)
			p.catalog = BuiltInDomains
			if code, output := p.json("index"); code != 0 {
				t.Fatalf("index: %v", output)
			}
			if code, _, stderr := p.atlas("export", "--out", "../a.json", "--format", "snapshot"); code != 0 {
				t.Fatal(stderr)
			}
			p.write(c.file, c.after)
			if code, output := p.json("index"); code != 0 {
				t.Fatalf("index: %v", output)
			}
			if code, _, stderr := p.atlas("export", "--out", "../b.json", "--format", "snapshot"); code != 0 {
				t.Fatal(stderr)
			}
			before, _ := os.ReadFile(filepath.Join(p.directory, "..", "a.json"))
			after, _ := os.ReadFile(filepath.Join(p.directory, "..", "b.json"))
			for _, text := range []string{string(before), string(after)} {
				if strings.Contains(text, "Cnry99") || strings.Contains(text, "QWFhYQ") || strings.Contains(text, "QmJiYg") {
					t.Errorf("a snapshot holds the value")
				}
			}
			code, output := p.json("diff", "../a.json", "../b.json")
			changed, _ := at(output, "records.changed").([]any)
			withheld := 0
			for _, entry := range changed {
				if at(entry, "value.withheld") == true {
					withheld++
				}
			}
			if code != 0 || withheld != 1 {
				t.Errorf("diff: %v", output)
			}
			_, stdout, _ := p.atlas("diff", "../a.json", "../b.json", "--lang", "ja")
			if !strings.Contains(stdout, "値は非公開で変わりました") || strings.Contains(stdout, "Cnry99") {
				t.Errorf("diff in Japanese: %s", stdout)
			}
		})
	}
}

// An index written by other rules for secrets is said by every command that reads it, in one line,
// and a command that would send a text to a model refuses it.
func TestAnIndexWrittenByOtherRulesIsSaidAndNotSent(t *testing.T) {
	p := askProject(t, true)
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	if _, _, stderr := p.atlas("search", "invoices"); stderr != "" {
		t.Fatalf("a warning before the rules changed: %s", stderr)
	}
	state := p.read(".atlas/atlas-state.jsonl")
	p.write(".atlas/atlas-state.jsonl", strings.Replace(state, `"secretRules":"rules-`, `"secretRules":"rules-old`, 1))
	for _, argv := range [][]string{{"status"}, {"search", "invoices"}, {"context", "invoices"}} {
		code, _, stderr := p.atlas(argv...)
		if code != 0 || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "atlas index --full") {
			t.Errorf("%v: %d %q", argv, code, stderr)
		}
	}
	p.locale = "ja_JP.UTF-8"
	if _, _, stderr := p.atlas("search", "invoices"); !strings.Contains(stderr, "atlas index --full") || !strings.Contains(stderr, "規則") {
		t.Errorf("in Japanese: %q", stderr)
	}
	p.locale = ""
	fake := agent.NewFakeExplainer()
	for _, argv := range [][]string{{"ask", "What are invoices?"}, {"summarize"}} {
		code, data, _ := p.with(fake, argv...)
		if code == 0 || at(data, "error.code") != "secret_rules_changed" {
			t.Errorf("%v: %d %v", argv, code, data)
		}
	}
	if len(fake.Requests) != 0 {
		t.Errorf("a model was asked: %d", len(fake.Requests))
	}
	address := serving(t, p, fake)
	if answer := askServer(t, address, `{"question":"What are invoices?"}`); at(answer, "failed") != "secret_rules_changed" || len(fake.Requests) != 0 {
		t.Errorf("serve: %v", answer)
	}
}

// The refusal of an index that holds a secret says where, as doctor does, and never the value.
func TestTheRefusalOfAnIndexWithASecretSaysWhere(t *testing.T) {
	p := wordedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	p.write(".atlas/atlas-index.json", strings.Replace(index, "Days to keep automated backups", "Days to keep, login: svcadm / "+wordedLogin, 1))
	_, output := p.json("search", "retention")
	message, _ := at(output, "error.message").(string)
	if !strings.Contains(message, "config:infra/var.retention_days (description)") || strings.Contains(message, wordedLogin) {
		t.Errorf("refusal: %s", message)
	}
	_, _, stderr := p.atlas("search", "retention", "--lang", "ja")
	if !strings.Contains(stderr, "インデックスに秘密情報が見つかりました") || !strings.Contains(stderr, "config:infra/var.retention_days (description)") {
		t.Errorf("in Japanese: %s", stderr)
	}
}

// The sheet of a dry run of ask begins by saying what no rule looks for, marks a short string of
// letters and digits alone on its line, and says why lines were left out in the language of the
// machine.
func TestTheSheetOfAskSaysWhatNoRuleLooksFor(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentExtraction":true}]}`,
		"docs/queue.md", "# Queue\n\nThe queue keeps orders for seven days.\n\n"+lonelyValue+"\n\nThe queue is read by the billing job.\nUse the key from the vault.\n")
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	p.atlas("ask", "How long does the queue keep orders?", "--provider", "azure-openai", "--dry-run", "--report", "ask.md")
	sheet := p.read("ask.md")
	first := strings.SplitN(strings.SplitN(sheet, "\n\n", 3)[1], "\n", 2)[0]
	if !strings.Contains(first, "two lines") || !strings.Contains(first, "look") {
		t.Errorf("the sheet does not begin with what no rule looks for: %q", first)
	}
	if !strings.Contains(sheet, lonelyValue+"  ⟵") {
		t.Errorf("a short string alone on its line is not marked:\n%s", sheet)
	}
	p.locale = "ja_JP.UTF-8"
	_, stdout, _ := p.atlas("ask", "How long does the queue keep orders?", "--provider", "azure-openai", "--dry-run", "--report", "ask-ja.md")
	ja := p.read("ask-ja.md")
	if !strings.Contains(stdout, "秘密の語に近いため要確認") || strings.Contains(stdout, "needs a look") {
		t.Errorf("the reason is not in the language of the machine: %s", stdout)
	}
	if !strings.Contains(ja, "2 行に分かれた値") || !strings.Contains(ja, "要確認") {
		t.Errorf("the sheet in Japanese:\n%s", ja)
	}
}

// doctor says what each rule looks for, in Japanese too, with an invented example; the summary of
// security names every rule.
func TestDoctorSaysWhatEachRuleLooksFor(t *testing.T) {
	p := wordedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	_, output := p.json("doctor")
	rules, _ := at(checkNamed(output, "index-secrets"), "rules").([]any)
	names := pipeline.SecretRuleNames()
	if len(rules) != len(names) {
		t.Fatalf("rules: %v", rules)
	}
	for i, rule := range rules {
		if at(rule, "id") != names[i] || at(rule, "description") == "" || at(rule, "descriptionJa") == "" || at(rule, "example") == "" {
			t.Errorf("rule %d: %v", i, rule)
		}
	}
	summary, err := os.ReadFile(filepath.Join("..", "..", "docs", "security-summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if !strings.Contains(string(summary), "`"+name+"`") {
			t.Errorf("docs/security-summary.md does not say what %s is", name)
		}
	}
	// What doctor says of a rule is no secret to the rules themselves.
	if found := pipeline.FormsInDocument(output); len(found) > 0 {
		t.Errorf("doctor's examples read as secrets: %v", found)
	}
}
