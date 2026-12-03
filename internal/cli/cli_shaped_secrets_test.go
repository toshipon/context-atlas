package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Secrets known by their form alone, with no word of pipeline.SecretWords near them (ADR 0099,
// decision 7). All invented, and put together here so that no line of this file has the form
// itself.
var (
	shapedJWT      = "ey" + "JhbGciOiJIUzI1NiJ9.ey" + "JjYW5hcnkiOiI3NzMxIn0.Q2FuYXJ5SldU"
	shapedGitHub   = "gh" + "p_CanaryGh7731abcdEFGH"
	shapedAccount  = "Account" + "Key=Q2FuYXJ5QWNjb3VudEtleTc3MzE="
	shapedBasic    = "Q2FuYXJ5" + "QmFzaWM3NzMx"
	shapedLogin    = "CanaryLogin" + "-7731"
	shapedSig      = "Q2FuYXJ5U2ln" + "Nzczcw%3D%3D"
	shapedAWS      = "AK" + "IACANARY77310ABCDEF"
	shapedPEM      = "Q2FuYXJ5UEVN" + "NzczMQ"
	shapedURL      = "CanaryPass" + "7731"
	shapedEntropy  = "Zq7Xw2Lp9Rt" + "4Vb8Nm3Kc6Hd1Gf5Js0Ya"
	shapedBearer   = "Q2FuYXJ5" + "QmVhcmVy"
	shapedPrimary  = "canary-pk" + "-7731-zz"
	shapedHeading  = "ghs_CanaryHead" + "7731abcd"
	shapedVariable = "ghu_CanaryDesc" + "7731abcd"
)

var shapedSecrets = []string{shapedJWT, shapedGitHub, shapedAccount, shapedBasic, shapedLogin, shapedSig, shapedAWS, shapedPEM, shapedURL, shapedEntropy, shapedBearer, shapedPrimary, shapedHeading, shapedVariable}

func shapedSecretsProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentAccess":true,"agentExtraction":true,"features":true}]}`,
		"infra/main.tf", "variable \"retention_days\" {\n  description = \"Days to keep automated backups\"\n  type        = number\n  default     = 14\n}\n\n"+
			"variable \"endpoint_auth\" {\n  description = \"Header the gateway sends\"\n  type        = string\n  default     = \"Bearer "+shapedJWT+"\"\n}\n\n"+
			"variable \"upstream_header\" {\n  description = \"Upstream "+shapedVariable+"\"\n  type        = string\n  default     = \"Bearer "+shapedBearer+"\"\n}\n\n"+
			"output \"storage_primary\" {\n  description = \"Primary key: "+shapedPrimary+"\"\n  value       = \"x\"\n  sensitive   = true\n}\n\n"+
			"resource \"aws_sns_topic\" \"alerts\" {\n  name = \"alerts\"\n  # reached with "+shapedGitHub+"\n}\n",
		"docs/connect.md", "# Connect\n\n## Reach "+shapedHeading+"\n\nThe gateway is reached from the ops network.\n\n"+
			"The storage string is DefaultEndpointsProtocol=https;AccountName=canary;"+shapedAccount+";EndpointSuffix=core.windows.net\n\n"+
			"Send Authorization: Basic "+shapedBasic+" with each call.\n\n"+
			"On the console, login admin/"+shapedLogin+" and open the queue.\n\n"+
			"The shared link is https://canary.blob.core.windows.net/c?sv=2022-11-02&sig="+shapedSig+"\n\n"+
			"The deploy user is "+shapedAWS+" in the build account.\n\n"+
			"-----BEGIN ENCRYPTED KEY-----\n"+shapedPEM+"\n-----END ENCRYPTED KEY-----\n\n"+
			"The database is at ops:"+shapedURL+"@db.internal:5432 for now.\n\n"+
			"The seed is "+shapedEntropy+" for the generator.\n",
	)
	p.catalog = BuiltInDomains
	return p
}

// A secret known by its form reaches no output, whether a word names it or not: not the index,
// not what the run remembers, not the explorer, no format of export, not search, inspect or
// context, not the tools of `atlas mcp`, and not what a model is sent or a dry run lists. The
// description of an output declared sensitive is not stored either.
func TestASecretKnownByItsFormReachesNoOutput(t *testing.T) {
	p := shapedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, "Days to keep automated backups") || !strings.Contains(index, "Header the gateway sends") {
		t.Fatal("a description that gives no secret is not kept: the test sees nothing")
	}

	shown := outputsOf(t, p, outputQueries{
		searches: []string{"endpoint_auth", "storage_primary", "connect", "Reach", "Canary"},
		inspects: []string{"infra/main.tf", "docs/connect.md"},
		contexts: []string{"endpoint_auth", "connect gateway", "alerts topic", "storage_primary"},
		entity:   "config:infra/output.storage_primary",
		question: "How is the gateway reached?",
	})
	shown = append(shown, index)
	for _, value := range shapedSecrets {
		for i, text := range shown {
			if strings.Contains(text, value) {
				t.Errorf("output %d holds %q", i, value)
			}
		}
	}
}

// doctor says which rules it checked the files of .atlas/ with and which forms it does not know;
// what an earlier version wrote with a secret of a known form in it, in the index, what the run
// remembers or the explorer, is found and named by where and how many, never by what it says.
func TestDoctorNamesTheRulesAndFindsWhatAnEarlierVersionWrote(t *testing.T) {
	p := shapedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	p.atlas("explore")
	_, output := p.json("doctor")
	secrets := checkNamed(output, "index-secrets")
	message, _ := at(secrets, "message").(string)
	for _, want := range []string{"github-token", "jwt", "azure-account-key", "azure-sas", "auth-header", "login-pair", "high-entropy", "secret-like-text", ".atlas/atlas-state.jsonl", "Outside them, for example:"} {
		if !strings.Contains(message, want) {
			t.Errorf("index-secrets of a clean index lacks %q: %v", want, secrets)
		}
	}
	if at(secrets, "status") != "ok" || strings.Contains(message, "No secret detected") {
		t.Errorf("index-secrets of a clean index: %v", secrets)
	}
	_, output = p.json("doctor", "--lang", "ja")
	if said, _ := at(checkNamed(output, "index-secrets"), "message").(string); !strings.Contains(said, "件の範囲で検出なし（private-key-block") || strings.Contains(said, "Outside them") {
		t.Errorf("in Japanese: %s", said)
	}

	// What an earlier version wrote: a description of the index, a line of the state and the page
	// as the source gave them.
	p.write(".atlas/atlas-index.json", strings.Replace(p.read(".atlas/atlas-index.json"), "Header the gateway sends", "Header "+shapedGitHub, 1))
	p.write(".atlas/atlas-state.jsonl", p.read(".atlas/atlas-state.jsonl")+`{"seed":"`+shapedEntropy+`"}`+"\n")
	p.write(".atlas/explorer.html", strings.Replace(p.read(".atlas/explorer.html"), "Header the gateway sends", "Header "+shapedGitHub, 1))
	_, output = p.json("doctor")
	secrets = checkNamed(output, "index-secrets")
	message, _ = at(secrets, "message").(string)
	if at(secrets, "status") != "failed" || !strings.Contains(message, "3 places") ||
		!strings.Contains(message, ".atlas/atlas-index.json: entity config:infra/var.endpoint_auth (description)") ||
		!strings.Contains(message, ".atlas/atlas-state.jsonl: line ") || !strings.Contains(message, ".atlas/explorer.html: config:infra/var.endpoint_auth (description)") {
		t.Errorf("index-secrets: %v", secrets)
	}
	for _, value := range shapedSecrets {
		if strings.Contains(message, value) {
			t.Errorf("doctor says %q", value)
		}
	}
}

// A snapshot, a page or a pack an earlier version wrote is looked at with --scan: what holds a
// secret of a known form is named, and doctor asks for it to be written again.
func TestDoctorFindsASecretInAFileAnEarlierExportWrote(t *testing.T) {
	p := shapedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	if code, _, stderr := p.atlas("export", "--out", "share/snapshot.json", "--format", "snapshot"); code != 0 {
		t.Fatal(stderr)
	}
	if code, _, stderr := p.atlas("export", "--out", "share/pack", "--format", "audit-pack"); code != 0 {
		t.Fatal(stderr)
	}
	for _, target := range []string{"share/snapshot.json", "share/pack"} {
		_, output := p.json("doctor", "--scan", target)
		if scanned := checkNamed(output, "export-secrets"); at(scanned, "status") != "ok" {
			t.Errorf("%s as written now: %v", target, scanned)
		}
	}
	p.write("share/old-snapshot.json", `{"format":"atlas-snapshot","version":2,"records":[{"id":"claim:a","statement":"Reach it with `+shapedGitHub+`"}]}`)
	p.write("share/pack/wiki/old.md", "# Old\n\nThe seed is "+shapedEntropy+".\n")
	for target, want := range map[string]string{
		"share/old-snapshot.json": "share/old-snapshot.json: claim:a (statement)",
		"share/pack":              "share/pack/wiki/old.md: line 3",
	} {
		_, output := p.json("doctor", "--scan", target)
		scanned := checkNamed(output, "export-secrets")
		message, _ := at(scanned, "message").(string)
		if at(scanned, "status") != "failed" || !strings.Contains(message, want) || !strings.Contains(message, `"atlas export"`) || strings.Contains(message, "Canary") {
			t.Errorf("%s: %v", target, scanned)
		}
	}
	if code, _, stderr := p.atlas("doctor", "--scan", "share/missing.json"); code == 0 || !strings.Contains(stderr, "--scan") {
		t.Errorf("a file that is not there: %d %s", code, stderr)
	}
}

// A pack whose files hold text that reads as a secret is not written, unless --force says so;
// then doctor.json says where.
func TestAnAuditPackWithASecretNeedsForce(t *testing.T) {
	p := shapedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	afterPackWritten = func(directory string) {
		if err := os.WriteFile(filepath.Join(directory, "wiki", "planted.md"), []byte("# Planted\n\nThe seed is "+shapedEntropy+".\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { afterPackWritten = func(string) {} }()
	code, _, stderr := p.atlas("export", "--out", "pack", "--format", "audit-pack")
	if code == 0 || !strings.Contains(stderr, "wiki/planted.md: line 3") || !strings.Contains(stderr, "--force") {
		t.Errorf("without --force: %d %s", code, stderr)
	}
	if entries, _ := os.ReadDir(filepath.Join(p.directory, "pack")); len(entries) != 0 {
		t.Errorf("without --force the pack leaves %d files", len(entries))
	}
	if code, _, stderr := p.atlas("export", "--out", "pack", "--format", "audit-pack", "--force"); code != 0 {
		t.Fatalf("with --force: %s", stderr)
	}
	doctor := p.read("pack/doctor.json")
	if !strings.Contains(doctor, `"status": "failed"`) || !strings.Contains(doctor, "wiki/planted.md: line 3") || strings.Contains(doctor, shapedEntropy) {
		t.Errorf("doctor.json: %s", doctor)
	}
	if code, _, _ := p.atlas("export", "--out", "page.html", "--force"); code == 0 {
		t.Error("--force is taken for a format other than audit-pack")
	}
}

// The next run over an index an earlier version wrote, with a secret in a value it stated, does not
// write that value as what the value was before: not in what the run remembers, not in the explorer.
func TestTheRunAfterAnEarlierIndexDoesNotSayItsSecretAsTheValueBefore(t *testing.T) {
	p := shapedSecretsProject(t)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, `Bearer [redacted]`) {
		t.Fatal("the default is not stated with the marker: the test sees nothing")
	}
	p.write(".atlas/atlas-index.json", strings.Replace(index, `Bearer [redacted]`, "Bearer "+shapedBearer, 1))
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index again: %v", output)
	}
	p.atlas("explore")
	for _, file := range []string{".atlas/atlas-index.json", ".atlas/atlas-state.jsonl", ".atlas/explorer.html"} {
		if strings.Contains(p.read(file), shapedBearer) {
			t.Errorf("%s holds the secret of the earlier index", file)
		}
	}
	if _, output := p.json("doctor"); at(checkNamed(output, "index-secrets"), "status") != "ok" {
		t.Errorf("index-secrets: %v", checkNamed(output, "index-secrets"))
	}
}

// What outputsOf asks of a project.
type outputQueries struct {
	searches, inspects, contexts []string
	// An entity the tool inspect of `atlas mcp` is asked for.
	entity   string
	question string
}

// outputsOf is every output of a built project a secret could reach: what the run remembers, what
// search, inspect, context, features, status and doctor print, the explorer, every format of
// export, the tools of `atlas mcp`, what a model is sent by ask and summarize, and what a dry run
// and its sheet list.
func outputsOf(t *testing.T, p *testProject, q outputQueries) []string {
	t.Helper()
	shown := []string{p.read(".atlas/atlas-state.jsonl")}
	var argvs [][]string
	for _, query := range q.searches {
		argvs = append(argvs, []string{"search", query})
	}
	for _, path := range q.inspects {
		argvs = append(argvs, []string{"inspect", path})
	}
	for _, question := range q.contexts {
		argvs = append(argvs, []string{"context", question, "--evidence-text"})
	}
	argvs = append(argvs, []string{"features"}, []string{"status"}, []string{"doctor"})
	for _, argv := range argvs {
		_, output := p.json(argv...)
		shown = append(shown, jsonx.Stringify(output, 0))
	}
	p.atlas("explore", "--evidence-text")
	shown = append(shown, p.read(".atlas/explorer.html"))
	for _, argv := range [][]string{
		{"export", "--out", "share/page.html", "--evidence-text"},
		{"export", "--out", "share/structure.drawio", "--format", "drawio"},
		{"export", "--out", "share/wiki", "--format", "wiki"},
		{"export", "--out", "share/snapshot.json", "--format", "snapshot"},
		{"export", "--out", "share/pack", "--format", "audit-pack"},
	} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Errorf("%v: %s", argv, stderr)
		}
	}
	shown = append(shown, filesUnder(t, filepath.Join(p.directory, "share"))...)

	session := p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	for _, question := range q.contexts {
		shown = append(shown, session.call("search", jsonx.Object{{Key: "query", Value: question}}).text)
		shown = append(shown, session.call("context", jsonx.Object{{Key: "question", Value: question}, {Key: "evidenceText", Value: true}}).text)
	}
	shown = append(shown, session.call("inspect", jsonx.Object{{Key: "entityId", Value: q.entity}}).text)
	session.end()

	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	for _, argv := range [][]string{{"ask", q.question}, {"summarize"}} {
		_, data, stderr := p.with(model, argv...)
		shown = append(shown, jsonx.Stringify(data, 0), stderr)
	}
	shown = append(shown, fmt.Sprintf("%+v", model.Requests))
	for _, argv := range [][]string{{"summarize", "--provider", "azure-openai", "--dry-run", "--report", "share/sheet.md"}, {"ask", q.question, "--provider", "azure-openai", "--dry-run", "--report", "share/ask.md"}} {
		_, data := p.json(argv...)
		shown = append(shown, jsonx.Stringify(data, 0), p.read(argv[len(argv)-1]))
	}
	return shown
}
