package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The eighth round of canaries (ADR 0099, decision 8): a value near a word such as login, user,
// pass or key, and a string of about 40 characters of base64 with no word near it. All invented,
// and put together here so that no line of this file has the form itself.
var (
	wordedLogin   = "Cnry8801" + "-LoginA"
	wordedLoginB  = "Cnry8802" + "-LoginB"
	wordedUser    = "canarypass" + "user"
	wordedID      = "CanaryIdPw" + "Only"
	wordedColon   = "Cnry8805" + "Colon"
	wordedJapan   = "kanari" + "japan"
	wordedPassEq  = "canarypass" + "eq"
	wordedPhrase  = "Cnry8808" + "-Phrase"
	wordedSSH     = "Cnry8809" + "-Ssh"
	wordedFuncKey = "Cnry8810" + "FuncKeyAbcd"
	wordedKey     = "Cnry8811" + "KeyAbcde"
	wordedAWS     = "wJalrXUtnFEMI/K7MDENG/" + "bPxRfiCYCNRY881201"
)

var wordedSecrets = []string{wordedLogin, wordedLoginB, wordedUser, wordedID, wordedColon, wordedJapan, wordedPassEq, wordedPhrase, wordedSSH, wordedFuncKey, wordedKey, wordedAWS}

func wordedSecretsProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentAccess":true,"agentExtraction":true,"features":true}]}`,
		"infra/main.tf", "variable \"retention_days\" {\n  description = \"Days to keep automated backups\"\n  type        = number\n  default     = 14\n}\n\n"+
			"variable \"console_access\" {\n  description = \"Console login svcadm / "+wordedLoginB+"\"\n  type        = string\n  default     = \"pass="+wordedPassEq+"\"\n}\n\n"+
			"output \"queue_reader\" {\n  description = \"Reader key "+wordedKey+"\"\n  value       = \"x\"\n}\n\n"+
			"resource \"aws_sns_topic\" \"alerts\" {\n  name = \"alerts\"\n  # "+wordedPhrase+" is the root passphrase\n}\n",
		"docs/operate.md", "# Operate\n\n## ID svcadm, PW "+wordedID+"\n\nThe queue is operated from the ops network.\n\n"+
			"On the console, login: svcadm / "+wordedLogin+" and open the queue.\n\n"+
			"The job runs as user svcadm pass "+wordedUser+" each night.\n\n"+
			"Reach the queue as svcadm:"+wordedColon+" from the bastion.\n\n"+
			"ユーザー svcadm、パスワード "+wordedJapan+" で入ります。\n\n"+
			"Run ssh svcadm@bastion.internal with "+wordedSSH+" to restart it.\n\n"+
			"Send x-functions-key "+wordedFuncKey+" with each call.\n\n"+
			"The deploy job reads "+wordedAWS+" from the vault.\n",
	)
	p.catalog = BuiltInDomains
	return p
}

// A value near a word such as login, user, pass or key reaches no output: not the index, what the
// run remembers, the explorer, any format of export, search, inspect, context, impact, the tools of
// `atlas mcp`, what a model is sent or what a dry run lists.
func TestAValueNearACredentialWordReachesNoOutput(t *testing.T) {
	p := wordedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, "Days to keep automated backups") {
		t.Fatal("text that gives no secret is not kept: the test sees nothing")
	}
	shown := outputsOf(t, p, outputQueries{
		searches: []string{"console_access", "queue_reader", "operate", "svcadm", "alerts"},
		inspects: []string{"infra/main.tf", "docs/operate.md"},
		contexts: []string{"console_access", "operate queue", "alerts topic", "queue_reader"},
		entity:   "config:infra/var.console_access",
		question: "How is the queue operated?",
	})
	shown = append(shown, index)
	_, output := p.json("impact", "infra/main.tf")
	shown = append(shown, jsonx.Stringify(output, 0))
	for _, value := range wordedSecrets {
		for i, text := range shown {
			if strings.Contains(text, value) {
				t.Errorf("output %d holds %q", i, value)
			}
		}
	}
}

// Every command that reads an index refuses one that holds a detected secret, as ask does, an index
// an earlier version wrote among them; doctor still says where.
func TestEveryCommandRefusesAnIndexThatHoldsASecret(t *testing.T) {
	p := wordedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	planted := strings.Replace(index, "Days to keep automated backups", "Days to keep, login: svcadm / "+wordedLogin, 1)
	if planted == index {
		t.Fatal("nothing planted")
	}
	p.write(".atlas/atlas-index.json", planted)
	for _, argv := range [][]string{
		{"search", "retention"}, {"inspect", "infra/main.tf"}, {"context", "retention"}, {"impact", "infra/main.tf"},
		{"ask", "How is the queue operated?", "--provider", "fake"}, {"export", "--out", "page.html"}, {"explore"}, {"quiz"}, {"features"},
	} {
		code, output := p.json(argv...)
		if code == 0 || at(output, "error.code") != "secret_detected" {
			t.Errorf("%v: %d %v", argv, code, output)
		}
		if strings.Contains(jsonx.Stringify(output, 0), wordedLogin) {
			t.Errorf("%v says the secret", argv)
		}
	}
	session := p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	for _, call := range []struct {
		tool      string
		arguments jsonx.Object
	}{
		{"search", jsonx.Object{{Key: "query", Value: "retention"}}},
		{"context", jsonx.Object{{Key: "question", Value: "retention"}}},
		{"inspect", jsonx.Object{{Key: "entityId", Value: "config:infra/var.retention_days"}}},
	} {
		if said := session.call(call.tool, call.arguments).text; !strings.Contains(said, "secret_detected") && !strings.Contains(said, "detected secret") {
			t.Errorf("mcp %s: %s", call.tool, said)
		}
	}
	session.end()
	if _, output := p.json("doctor"); at(checkNamed(output, "index-secrets"), "status") != "failed" {
		t.Errorf("doctor: %v", checkNamed(output, "index-secrets"))
	}
}

// doctor says how many rules it looked with and names forms it does not look for, by example; the
// version of the rules is kept with what the run remembers, and doctor asks for a full run when the
// rules changed since.
func TestDoctorSaysTheScopeOfTheRulesAndWhenTheyChanged(t *testing.T) {
	p := wordedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	_, output := p.json("doctor")
	secrets := checkNamed(output, "index-secrets")
	message, _ := at(secrets, "message").(string)
	if at(secrets, "status") != "ok" || !strings.Contains(message, "Nothing found within the ") || !strings.Contains(message, " rules in ") || !strings.Contains(message, "for example") {
		t.Errorf("index-secrets: %v", secrets)
	}
	_, output = p.json("doctor", "--lang", "ja")
	if said, _ := at(checkNamed(output, "index-secrets"), "message").(string); !strings.Contains(said, "件の範囲で検出なし") || !strings.Contains(said, "対象外の形") {
		t.Errorf("in Japanese: %s", said)
	}
	if rules := checkNamed(output, "secret-rules"); at(rules, "status") != "ok" {
		t.Errorf("secret-rules: %v", rules)
	}
	state := p.read(".atlas/atlas-state.jsonl")
	if !strings.Contains(state, `"secretRules":"rules-`) {
		t.Fatalf("the state keeps no version of the rules")
	}
	p.write(".atlas/atlas-state.jsonl", strings.Replace(state, `"secretRules":"rules-`, `"secretRules":"rules-old`, 1))
	_, output = p.json("doctor")
	rules := checkNamed(output, "secret-rules")
	if message, _ := at(rules, "message").(string); at(rules, "status") != "failed" || !strings.Contains(message, "atlas index --full") {
		t.Errorf("secret-rules after a change: %v", rules)
	}
	_, output = p.json("doctor", "--lang", "ja")
	if said, _ := at(checkNamed(output, "secret-rules"), "message").(string); !strings.Contains(said, "--full で再 index してください") {
		t.Errorf("in Japanese: %s", said)
	}
	// An audit pack says the same in doctor.json.
	p.write(".atlas/atlas-state.jsonl", state)
	if code, _, stderr := p.atlas("export", "--out", "pack", "--format", "audit-pack"); code != 0 {
		t.Fatal(stderr)
	}
	if doctor := p.read("pack/doctor.json"); !strings.Contains(doctor, "Nothing found within the ") || !strings.Contains(doctor, "secret-rules") {
		t.Errorf("doctor.json: %s", doctor)
	}
}

// A value redacted in place that changes is said to have changed, without its value: two snapshots
// of a setting whose signature alone changed differ.
func TestARedactedValueThatChangesIsSaidToHaveChanged(t *testing.T) {
	sig := func(s string) string { return "https://canary.blob.core.windows.net/c?sv=2022-11-02&sig=" + s }
	first, second := "Q2FuYXJ5U2ln"+"QWFhYQ%3D%3D", "Q2FuYXJ5U2ln"+"QmJiYg%3D%3D"
	tf := func(s string) string {
		return "variable \"export_link\" {\n  description = \"Where the export is read\"\n  type        = string\n  default     = \"" + sig(s) + "\"\n}\n"
	}
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project"}]}`, "infra/main.tf", tf(first))
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	if code, _, stderr := p.atlas("export", "--out", "a.json", "--format", "snapshot"); code != 0 {
		t.Fatal(stderr)
	}
	p.write("infra/main.tf", tf(second))
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	if code, _, stderr := p.atlas("export", "--out", "b.json", "--format", "snapshot"); code != 0 {
		t.Fatal(stderr)
	}
	for _, file := range []string{"a.json", "b.json"} {
		if text := p.read(file); strings.Contains(text, first) || strings.Contains(text, second) || strings.Contains(text, "[redacted]") {
			t.Errorf("%s holds the value or its marker", file)
		}
	}
	code, output := p.json("diff", "a.json", "b.json")
	changed, _ := at(output, "records.changed").([]any)
	if code != 0 || len(changed) != 1 || at(changed[0], "value.withheld") != true {
		t.Errorf("diff: %v", output)
	}
	_, stdout, _ := p.atlas("diff", "a.json", "b.json", "--lang", "ja")
	if !strings.Contains(stdout, "値は非公開で変わりました") || strings.Contains(stdout, first) || strings.Contains(stdout, second) {
		t.Errorf("diff in Japanese: %s", stdout)
	}
}

// The sheet of a dry run of ask holds the text of each line it would send, of a local source, and
// keeps a line next to a word of a secret out of what is sent, as one to look at first.
func TestTheSheetOfAskSaysTheLinesItWouldSend(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentExtraction":true}]}`,
		"docs/queue.md", "# Queue\n\nThe queue keeps orders for seven days.\n\nThe queue is read by the billing job.\nUse the key from the vault.\n")
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	_, data := p.json("ask", "How long does the queue keep orders?", "--provider", "azure-openai", "--dry-run", "--report", "ask.md")
	sheet := p.read("ask.md")
	if !strings.Contains(sheet, "The queue keeps orders for seven days.") || !strings.Contains(sheet, "## ") {
		t.Errorf("the sheet holds no text of the lines: %s", sheet)
	}
	if strings.Contains(sheet, "Use the key from the vault.") {
		t.Errorf("a line with a word of a secret is in the sheet: %s", sheet)
	}
	if !strings.Contains(sheet, "needs a look") || !strings.Contains(jsonx.Stringify(data, 0), "needs_review") {
		t.Errorf("the line to look at is not said: %s %v", sheet, data)
	}
	_, data = p.json("ask", "How long does the queue keep orders?", "--provider", "azure-openai", "--dry-run", "--report", "ask-ja.md", "--lang", "ja")
	if ja := p.read("ask-ja.md"); !strings.Contains(ja, "要確認") {
		t.Errorf("in Japanese: %s %v", ja, data)
	}
}

// What index prints says where secrets were redacted and by which rules, in English and in
// Japanese, and the explorer in Japanese says the marker in Japanese.
func TestIndexSaysWhereSecretsWereRedacted(t *testing.T) {
	p := wordedSecretsProject(t)
	_, stdout, _ := p.atlas("index")
	if !strings.Contains(stdout, "Secrets redacted: ") || !strings.Contains(stdout, "worded-value") || !strings.Contains(stdout, "config:infra/var.console_access") || strings.Contains(stdout, "see --json") {
		t.Errorf("index: %s", stdout)
	}
	p.write(".atlas/atlas-state.jsonl", "")
	_ = os.Remove(filepath.Join(p.directory, ".atlas", "atlas-state.jsonl"))
	_, stdout, _ = p.atlas("index", "--full", "--lang", "ja")
	if !strings.Contains(stdout, "秘密を伏せた所：") || !strings.Contains(stdout, "規則：") || strings.Contains(stdout, "see --json") {
		t.Errorf("index in Japanese: %s", stdout)
	}
	shaped := shapedSecretsProject(t)
	shaped.atlas("index")
	_, stdout, _ = shaped.atlas("inspect", "config:infra/var.endpoint_auth", "--lang", "ja")
	if strings.Contains(stdout, "[redacted]") || !strings.Contains(stdout, "[伏せ字]") {
		t.Errorf("inspect in Japanese says the marker in English: %s", stdout)
	}
}
