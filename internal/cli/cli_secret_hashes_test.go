package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// Made-up secrets short enough to be tried one by one, put together here so that no line of this
// file gives one.
var (
	shortSecret  = "Qz7" + "-mango-41"
	secondShort  = "Vk3" + "-lemon-88"
	digitsAlone  = "8317" + "5209"
	keyLineOfPEM = "Q2FuYXJ5UEVN" + "SGFzaA77"
)

const hashesConfig = `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","agentAccess":true,"features":true}]}`

// The texts of a project with a secret in a decision record, a variable, a file of code, a
// manifest and a key in PEM: one is read by every kind of extractor and linker.
func textsWithSecrets(secret string) map[string]string {
	return map[string]string{
		"docs/adr/0001-retention.md": "# ADR 0001: Retention\n\n- Status: accepted\n\n## Context\n\nThe console password is " + secret + " and ADR 2 names it 14 times.\n\nOnce more: " + secret + ", as ADR 2 says.\n\nOr " + strings.ToUpper(secret) + ".\n\n## Decision\n\nKeep backups for 14 days, as var.retention_days says.\n",
		"docs/adr/0002-access.md":    "# ADR 0002: Access\n\n- Status: accepted\n\n## Context\n\nSee ADR 1.\n\n## Decision\n\nRotate every 30 days.\n",
		"docs/keys.md":               "# Keys\n\nThe build signs with ADR 1.\n\n-----BEGIN ENCRYPTED KEY-----\n" + keyLineOfPEM + "\n-----END ENCRYPTED KEY-----\n\nNothing else.\n",
		"infra/main.tf":              "variable \"retention_days\" {\n  type    = number\n  default = 14\n}\n\nvariable \"db_password\" {\n  type    = string\n  default = \"" + secret + "\"\n}\n\nresource \"aws_db_instance\" \"orders\" {\n  password                = \"" + secret + "\"\n  backup_retention_period = var.retention_days\n}\n",
		"src/chat.ts":                "// Reaches the console.\nimport { a } from './data.ts';\nexport const KEY_HEADER = 'x-console';\nexport const CONSOLE_PASSWORD = '" + secret + "';\n",
		"docs/login.md":              "# Login\n\nThe console password is " + digitsAlone + " days.\n\nType " + digitsAlone + " days twice, as ADR 1 says.\n",
		"infra/nested.tf":            "variable \"api_token\" {\n  type = string\n  validation {\n    condition = length(var.api_token) > 3\n  }\n  default = \"" + secret + "\"\n}\n",
		"src/data.ts":                "export const a = 1;\n",
		"package.json":               "{\n  \"name\": \"console\",\n  \"description\": \"The password is " + secret + "\",\n  \"dependencies\": {}\n}\n",
	}
}

func projectWithSecrets(t *testing.T, secret string) (*testProject, map[string]string) {
	t.Helper()
	texts := textsWithSecrets(secret)
	var files []string
	for path, text := range texts {
		files = append(files, path, text)
	}
	p := newProject(t, hashesConfig, files...)
	p.catalog = BuiltInDomains
	p.settle()
	return p, texts
}

var lettersAndDigits = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*`)

// holdsNoHashOf fails when a file under .atlas holds a secret, or the hash of a text one stands in:
// of the document, of any range of its lines that meets one of the secret, or of the secret itself,
// as a linker hashes a word (the first 64 bits after three digits, see keyHash).
func (p *testProject) holdsNoHashOf(secrets []string, texts map[string]string) {
	p.t.Helper()
	forbidden := map[string]string{}
	word := func(text string) { forbidden[core.ContentHashOf(text)[7:23]] = "a word" }
	for _, secret := range secrets {
		for _, text := range []string{secret, strings.ToLower(secret)} {
			word(text)
			word(strings.Join(lettersAndDigits.FindAllString(text, -1), ""))
			for end := range text {
				if end >= 5 {
					word(text[:end])
				}
			}
		}
	}
	for path, text := range texts {
		lines := strings.Split(text, "\n")
		for start := range lines {
			for end := start; end < len(lines); end++ {
				part := strings.Join(lines[start:end+1], "\n")
				for _, secret := range secrets {
					if strings.Contains(part, secret) {
						forbidden[core.ContentHashOf(part)[7:23]] = path
					}
				}
			}
		}
	}
	err := filepath.WalkDir(filepath.Join(p.directory, ".atlas"), func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, secret := range secrets {
			if strings.Contains(string(content), secret) {
				p.t.Errorf("%s holds a secret", entry.Name())
			}
		}
		for hash, of := range forbidden {
			if strings.Contains(string(content), hash) {
				p.t.Errorf("%s holds the hash of a text with a secret in it: %s", entry.Name(), of)
			}
		}
		return nil
	})
	if err != nil {
		p.t.Fatal(err)
	}
}

// No file under .atlas holds a secret, or a hash by which one could be tried: not of the line, not
// of the lines around it, not of the document, not of the word it is. Not after the first run, not
// after an update, not with the words of search, the page of the explorer and the answers of a
// learner beside it.
func TestNoFileOfAtlasHoldsAHashOfASecret(t *testing.T) {
	p, texts := projectWithSecrets(t, shortSecret)
	secrets := []string{shortSecret, strings.ToUpper(shortSecret), keyLineOfPEM, digitsAlone}
	p.index()
	p.holdsNoHashOf(secrets, texts)
	first := p.read(".atlas/atlas-index.json")
	for _, part := range []string{"variable", "adr-0001", "KEY_HEADER"} {
		if !strings.Contains(strings.ToLower(first), strings.ToLower(part)) {
			t.Fatalf("the index holds nothing of %s: the test sees nothing", part)
		}
	}

	// An update works through what holds a secret in its records, and writes what a rebuild writes.
	update := p.index()
	expect(t, "mode", update.mode, "incremental")
	expect(t, "the index after an update", p.read(".atlas/atlas-index.json") == first, true)
	p.atlas("explore", "--evidence-text")
	p.atlas("quiz")
	p.holdsNoHashOf(secrets, texts)

	for path, text := range textsWithSecrets(secondShort) {
		texts["now "+path] = text
		p.write(path, text)
	}
	p.settle()
	p.index()
	p.holdsNoHashOf(append(secrets, secondShort), texts)
	updated := p.read(".atlas/atlas-index.json")
	p.index("--full")
	expect(t, "the index of a full run", p.read(".atlas/atlas-index.json") == updated, true)
	p.holdsNoHashOf(append(secrets, secondShort), texts)
}

// A linker finds in a document with a secret what it finds in one without: the lines beside the
// secret name what they name.
func TestADocumentWithASecretKeepsItsLinks(t *testing.T) {
	edges := func(secret string) []string {
		p, _ := projectWithSecrets(t, secret)
		p.index()
		index, err := jsonx.Parse(p.read(".atlas/atlas-index.json"))
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		relationships, _ := at(index, "relationships").([]any)
		for _, edge := range relationships {
			ids = append(ids, at(edge, "id").(string))
		}
		return ids
	}
	with, without := edges(shortSecret), edges("x")
	if len(without) == 0 {
		t.Fatal("no edges: the test sees nothing")
	}
	same(t, "edges", with, without)
}

// Evidence whose lines hold a detected secret has no hash, and is nowhere said to be verified: not by
// status --verify, not by status --changes, not in a snapshot, not in the explorer. Every other line
// still verifies.
func TestALineWithASecretIsNotSaidToBeVerified(t *testing.T) {
	p, _ := projectWithSecrets(t, shortSecret)
	p.index()
	index, err := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	if err != nil {
		t.Fatal(err)
	}
	evidence, _ := at(index, "evidence").([]any)
	var without, with []string
	for _, record := range evidence {
		id := at(record, "id").(string)
		if at(record, "contentHash") == nil {
			without = append(without, id)
		} else {
			with = append(with, id)
		}
	}
	if len(without) == 0 || len(with) == 0 {
		t.Fatalf("%d evidence without a hash, %d with one: the test sees nothing", len(without), len(with))
	}

	_, data := p.json("status", "--verify")
	expect(t, "verified", at(data, "verification.evidence.fetched"), float64(len(with)))
	expect(t, "stale", at(data, "verification.evidence.stale"), 0.0)
	expect(t, "cannot be verified", at(data, "verification.evidence.unverifiable"), float64(len(without)))
	if unverified, _ := at(data, "verification.confirmed.unverified").(float64); unverified == 0 {
		t.Error("every confirmed record is said to be verified")
	}
	_, text, _ := p.atlas("status", "--verify")
	if !strings.Contains(text, "cannot be verified by hash") {
		t.Errorf("status --verify does not say it: %s", text)
	}
	_, text, _ = p.atlas("status", "--verify", "--lang", "ja")
	if strings.Contains(text, "cannot be verified by hash") || !strings.Contains(text, "ハッシュで確かめられない") {
		t.Errorf("status --verify in Japanese: %s", text)
	}

	// The secret alone changes, to one of the same length: the state tells by the time.
	for path, text := range textsWithSecrets(secondShort) {
		p.write(path, text)
	}
	p.settle()
	_, data = p.json("status", "--changes")
	if changed, _ := at(data, "changes.documents.changed").(float64); changed < 4 {
		t.Errorf("documents changed: %v", changed)
	}
	if count, _ := at(data, "changes.evidence.unverifiable").(float64); count == 0 {
		t.Errorf("status --changes does not say what it cannot verify: %v", at(data, "changes.evidence"))
	}
	_, data = p.json("status", "--verify")
	expect(t, "cannot be verified after an edit", at(data, "verification.evidence.unverifiable"), float64(len(without)))

	if code, _, stderr := p.atlas("explore"); code != 0 {
		t.Fatal(stderr)
	}
	_, page := p.embedded(".atlas/explorer.html")
	marked := 0
	listed, _ := at(page, "index.evidence").([]any)
	for _, record := range listed {
		if at(record, "unverifiable") == true {
			marked++
		}
	}
	expect(t, "evidence the explorer marks", marked, len(without))
}

// A snapshot still tells by a keyed hash that a value that is withheld changed (ADR 0172): the hash
// is of the lines as they are read when it is written, and the key stays with the project.
func TestASnapshotStillTellsThatASecretChanged(t *testing.T) {
	p, _ := projectWithSecrets(t, shortSecret)
	p.index()
	p.atlas("export", "--format", "snapshot", "--out", "one.json")
	for path, text := range textsWithSecrets(secondShort) {
		p.write(path, text)
	}
	p.settle()
	p.index()
	p.atlas("export", "--format", "snapshot", "--out", "two.json")
	_, text, stderr := p.atlas("diff", "one.json", "two.json")
	if !strings.Contains(text, "db_password changed (the value is withheld)") {
		t.Errorf("diff: %s%s", text, stderr)
	}
	_, text, _ = p.atlas("diff", "two.json", "two.json")
	if strings.Contains(text, "withheld") {
		t.Errorf("a snapshot and itself: %s", text)
	}
}

// What a remote source listed is kept for the next sync, and of an item with a secret not its tag,
// the hash of its text. The item is not new in every sync for it: nothing is taken in when nothing
// changed, and the next change of it is.
func TestTheSyncFileHoldsNoHashOfASecret(t *testing.T) {
	p := newRemoteProject(t)
	issues := p.github.Issues
	p.github.Issues = append(issues[:len(issues):len(issues)],
		fakeapi.Issue{Number: 5, Title: "Reach the console", State: "open", Updated: "2026-02-12T09:00:00Z", Body: "The password is " + shortSecret + ".\n\nSee ADR 1.\n",
			Comments: []fakeapi.Comment{{ID: 105, Body: "As ADR 1 says.\n\nUse password " + shortSecret, Updated: "2026-02-12T09:00:00Z"}}})
	tagOf := func(path string) (tag string) {
		state, err := jsonx.Parse(p.read2(".atlas/atlas-sync.json"))
		if err != nil {
			t.Fatal(err)
		}
		sources, _ := at(state, "sources").([]any)
		for _, source := range sources {
			items, _ := at(source, "items").([]any)
			for _, item := range items {
				if at(item, "path") == path {
					tag, _ = at(item, "tag").(string)
				}
			}
		}
		return tag
	}
	sync := func(listed string, taken ...string) {
		t.Helper()
		code, data := p.json("sync", "--allow-network")
		if code != 0 {
			t.Fatal(data)
		}
		same(t, "listed", listedAs(t, data)[0], "src:github "+listed)
		same(t, "taken in", takenIn(t, data), append([]string{}, taken...))
		for _, path := range []string{"issues/5.md", "issues/5/comments/105.md"} {
			if strings.HasPrefix(tagOf(path), "sha256:") {
				t.Errorf("the hash of the text of %s is kept", path)
			}
		}
		if !strings.HasPrefix(tagOf("issues/1.md"), "sha256:") {
			t.Error("an item without a secret lost its tag")
		}
		p.holdsNoHashOf([]string{shortSecret, secondShort}, nil)
	}
	sync("whole", "src:repo 1 0 0", "src:github 6 0 0", "src:jira 2 0 0")
	sync("changes")
	sync("changes")
	p.github.Issues[2].Body, p.github.Issues[2].Updated = "The password is "+secondShort+".\n\nSee ADR 1.\n", "2099-02-13T09:00:00Z"
	sync("changes", "src:github 0 1 0")
	sync("changes")
	_, data := p.json("status", "--changes", "--allow-network")
	same(t, "nothing changed", changesOf(t, data), nothingChanged)

	// A run that is not allowed the network keeps what was made of the issue.
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	if !strings.Contains(p.read2(".atlas/atlas-index.json"), "issues/5.md") {
		t.Error("an offline run lost the issue")
	}
	p.holdsNoHashOf([]string{shortSecret, secondShort}, nil)
}

// An index and a state an earlier version wrote, with the hashes of secrets in them, are written
// again whole by the next run, which says why; until then doctor asks for it.
func TestFilesOfOtherRulesAreWrittenAgain(t *testing.T) {
	p, texts := projectWithSecrets(t, shortSecret)
	p.index()
	state := p.read(".atlas/atlas-state.jsonl")
	p.write(".atlas/atlas-state.jsonl", strings.Replace(state, pipeline.SecretRulesVersion, "rules-3c66ecf0c472", 1))
	_, output := p.json("doctor")
	expect(t, "secret-rules", at(checkNamed(output, "secret-rules"), "status"), "failed")
	expect(t, "reason", p.index().reason, fullOtherRules)
	p.holdsNoHashOf([]string{shortSecret, keyLineOfPEM}, texts)
	if pipeline.SecretRulesVersion == "rules-3c66ecf0c472" {
		t.Error("the version of the rules is the one whose index holds hashes of secrets")
	}
}

// A secret of letters alone is one wherever its document says it again, with no word near it and no
// sign in it to tell it by: in prose, in backticks, in a list, and in a heading, whose words the
// index would hold as they are. Nothing of it is in any file under .atlas.
func TestASecretOfLettersAloneSaidAgainLeavesNothing(t *testing.T) {
	letters, digits, joined := "correct"+"horse", "c0rrect"+"horse", "correct_"+"horse"
	for name, again := range map[string]string{
		"prose": "Then say %s to the guard, as ADR 1 says.", "backticks": "Use `%s` when asked.", "a list": "- %s",
		"a heading": "## %s\n\nText under it.", "words in a heading": "## Say %s twice\n\nText.", "a table": "| word | use |\n| --- | --- |\n| %s | gate |",
		"a line of code": "```sh\nopen --with %s\n```",
	} {
		for _, secret := range []string{letters, digits, joined} {
			for _, given := range []string{"password: " + secret, "The password is " + secret + ".", "api_token = \"" + secret + "\"", "login password " + secret} {
				// No rule takes words joined by `_` for a value after a word alone: they name code (ADR
				// 0099, decision 8). Such a secret is not found, so it is not found again.
				if secret == joined && strings.HasPrefix(given, "login") {
					continue
				}
				for _, said := range []string{secret, strings.ToUpper(secret[:1]) + secret[1:]} {
					t.Run(name+", "+given+", "+said, func(t *testing.T) {
						text := "# Setup\n\n" + given + "\n\n" + strings.ReplaceAll(again, "%s", said) + "\n\nMore of it.\n"
						p := newProject(t, hashesConfig, "docs/a.md", text, "docs/adr/0001-gate.md", "# ADR 0001: Gate\n\n- Status: accepted\n\n## Decision\n\nAsk.\n")
						p.catalog = BuiltInDomains
						p.settle()
						p.index()
						p.atlas("explore", "--evidence-text")
						p.holdsNoHashOf([]string{secret, said}, map[string]string{"docs/a.md": text})
						if !strings.Contains(p.read(".atlas/atlas-index.json"), "docs/a.md") {
							t.Error("the index holds nothing of the document: the test sees nothing")
						}
						first := p.read(".atlas/atlas-index.json")
						p.index()
						expect(t, "the index after an update", p.read(".atlas/atlas-index.json") == first, true)
						if _, output := p.json("doctor"); at(checkNamed(output, "index-secrets"), "status") != "ok" {
							t.Errorf("index-secrets: %v", checkNamed(output, "index-secrets"))
						}
					})
				}
			}
		}
	}
}

// The same where a linker reads the document itself, as a file of values and the arguments of a module,
// and where the heading that says the secret again holds the word for it too.
func TestASecretOfLettersAloneSaidAgainElsewhereLeavesNothing(t *testing.T) {
	secret := "correct" + "horse"
	declared := "variable \"db_password\" {\n  type = string\n}\n\nvariable \"stable_name\" {\n  type = string\n}\n"
	for name, texts := range map[string]map[string]string{
		"a file of values": {"infra/variables.tf": declared, "infra/terraform.tfvars": "db_password = \"" + secret + "\"\nstable_name = \"" + secret + "\"\n"},
		"a module":         {"modules/db/variables.tf": declared, "infra/main.tf": "module \"db\" {\n  source      = \"../modules/db\"\n  db_password = \"" + secret + "\"\n  stable_name = \"" + secret + "\"\n}\n"},
		"a resource":       {"infra/main.tf": "resource \"aws_db_instance\" \"orders\" {\n  password   = \"" + secret + "\"\n  identifier = \"" + secret + "\"\n}\n"},
		"a default":        {"infra/main.tf": "variable \"db_password\" {\n  default = \"" + secret + "\"\n}\n\nvariable \"stable_name\" {\n  default = \"" + secret + "\"\n}\n"},
		"a heading":        {"docs/a.md": "# Setup\n\npassword: " + secret + "\n\n## Password " + secret + "\n\nText.\n\n## " + secret + " token\n\nText.\n"},
		"code":             {"src/a.ts": "const password = '" + secret + "';\nexport const " + secret + " = 1;\n// Opens " + secret + ".\nexport const shown = '" + secret + "';\n"},
	} {
		t.Run(name, func(t *testing.T) {
			files := []string{"README.md", "# Tool\n\nA tool.\n"}
			for path, text := range texts {
				files = append(files, path, text)
			}
			p := newProject(t, hashesConfig, files...)
			p.catalog = BuiltInDomains
			p.settle()
			p.index()
			p.atlas("explore", "--evidence-text")
			p.holdsNoHashOf([]string{secret}, texts)
			first := p.read(".atlas/atlas-index.json")
			p.index()
			expect(t, "the index after an update", p.read(".atlas/atlas-index.json") == first, true)
			p.holdsNoHashOf([]string{secret}, texts)
		})
	}
}
