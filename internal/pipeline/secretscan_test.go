package pipeline

import (
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

// Built at run time so that no credential-shaped literal sits in the repository.
var (
	awsKeyID    = "AKIA" + "IOSFODNN7EXAMPLE"
	githubToken = "ghp" + "_" + strings.Repeat("a", 36)
	slackToken  = strings.Join([]string{"xoxb", "1234567890", "abcdefghij"}, "-")
	jwt         = strings.Join([]string{"eyJhbGciOiJIUzI1NiJ9", "eyJzdWIiOiIxMjM0NTY3ODkwIn0", "c2lnbmF0dXJlLXZhbHVl"}, ".")
	privateKey  = strings.Join([]string{"-----BEGIN RSA PRIVATE", "KEY-----\nMIIEow\n-----END RSA PRIVATE", "KEY-----"}, " ")
)

func redacted(input string) (string, string) {
	text, rules := RedactText(input)
	return text, strings.Join(rules, ",")
}

func TestRedactText(t *testing.T) {
	for _, c := range []struct{ rule, input, want string }{
		{"aws-access-key-id", "key " + awsKeyID + " in use", "key [redacted] in use"},
		{"github-token", "token: " + githubToken, "token: [redacted]"},
		{"slack-token", "hook " + slackToken, "hook [redacted]"},
		{"jwt", "bearer " + jwt + " end", "bearer [redacted] end"},
		{"private-key-block", "before " + privateKey + " after", "before [redacted] after"},
		{"url-credentials", "postgres://orders:s3cr3tpass@db.internal:5432/orders", "postgres://orders:[redacted]@db.internal:5432/orders"},
		{"assigned-secret", `password is "hunter2hunter2".`, `password is "[redacted]".`},
		{"assigned-secret", `db_password = 'correct-horse'`, `db_password = '[redacted]'`},
		{"assigned-secret", `"api_key": "abcdef123456"`, `"api_key": "[redacted]"`},
		{"named-secret-pair", `{ name = "DB_PASSWORD", value = "hunter2hunter2" }`, `{ name = "DB_PASSWORD", value = "[redacted]" }`},
		{"named-secret-pair", `{"name": "API_TOKEN", "value": "abcdef123456"}`, `{"name": "API_TOKEN", "value": "[redacted]"}`},
		{"env-secret", "export API_TOKEN=abcdef123456 && run", "export API_TOKEN=[redacted] && run"},
		{"env-secret", "DB_PASSWORD=correct-horse", "DB_PASSWORD=[redacted]"},
	} {
		if text, rules := redacted(c.input); text != c.want || rules != c.rule {
			t.Errorf("%s: %q, rules %s; want %q", c.rule, text, rules, c.want)
		}
	}

	for _, input := range []string{
		"backup_retention_period is 14.",
		"password is set from var.db_password.",
		`password = "${var.db_password}"`,
		`token = "<your-token-here>"`,
		`The secret rotation policy is "strict".`,
		`{ name = "LOG_LEVEL", value = "verbose-mode" }`,
		"API_TOKEN=$CI_TOKEN",
		"TOKEN_TTL=3600",
		"https://example.com/path?x=1",
		"commit 3fddd6d0a1b2c3d4e5f60718293a4b5c6d7e8f90",
	} {
		if text, rules := redacted(input); text != input || rules != "" {
			t.Errorf("ordinary text is changed: %q -> %q (%s)", input, text, rules)
		}
	}

	// Only a whole reference or placeholder is harmless, not text that starts like one.
	for _, value := range []string{"$Tr0ub4dor3", "$db_password1", "VAR.Tr0ub4dor3", "var.x-Tr0ub4dor&3", "${prefix}Tr0ub4dor&3", "<b>Tr0ub4dor", "xxxxTr0ub4dor"} {
		if text, rules := redacted(`password = "` + value + `"`); text != `password = "[redacted]"` || rules != "assigned-secret" {
			t.Errorf("%s is taken for a placeholder: %q", value, text)
		}
	}
	for _, value := range []string{"$DB_PASSWORD", "var.db_password", "${var.db.password}", `local.secrets["db"]`, "<redacted>", "********"} {
		if _, rules := redacted(`password = "` + value + `"`); rules != "" {
			t.Errorf("%s is taken for a secret", value)
		}
	}

	// The password of the URL is itself a key ID: two rules, one span.
	if text, rules := redacted("postgres://orders:" + awsKeyID + "@db.internal/orders"); text != "postgres://orders:[redacted]@db.internal/orders" || rules != "aws-access-key-id,url-credentials" {
		t.Errorf("overlapping matches: %q (%s)", text, rules)
	}
	// A quoted value that holds a longer token: nothing of either may remain.
	inside, _ := redacted(`api_key = "` + slackToken + `" and ` + privateKey + " with " + awsKeyID + " inside")
	if regexp.MustCompile(`xoxb|MIIE|AKIA|PRIVATE`).MatchString(inside) {
		t.Errorf("part of a secret remains: %q", inside)
	}
	if text, rules := redacted(awsKeyID + " and " + awsKeyID + " and " + githubToken); text != "[redacted] and [redacted] and [redacted]" || rules != "aws-access-key-id,github-token" {
		t.Errorf("every secret, each rule once: %q (%s)", text, rules)
	}
}

func inferred() core.Assertion {
	return core.Assertion{Status: core.Inference, EvidenceIDs: []string{}, Confidence: 0.5, AssertedBy: core.Asserter{Kind: "extractor", ID: "test"}, CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}
}

func TestRedactSecrets(t *testing.T) {
	evidence := func(id, path, summary string) core.Evidence {
		return core.Evidence{ID: id, Locator: core.Locator{SourceID: "src:repo", Path: path}, Revision: "r1", ContentHash: "sha256:" + strings.Repeat("0", 64), CapturedAt: "2026-01-01T00:00:00Z", Summary: summary, Availability: "available"}
	}
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Repo " + awsKeyID, Availability: "available"}},
		Evidence: []core.Evidence{evidence("ev:a", "a.tf", "uses "+githubToken)},
		Entities: []core.Entity{
			{ID: "config:a/password", Type: "configuration", Name: "password", Description: "Connects with " + slackToken + ".", ConfigPath: "password", Assertion: inferred()},
			{ID: "component:clean", Type: "component", Name: "clean", Description: "Nothing here.", Assertion: inferred()},
		},
		Claims: []core.Claim{{ID: "claim:a", SubjectIDs: []string{"config:a/password"}, Statement: `password is "hunter2hunter2".`, Assertion: inferred()}},
	}
	leaked := regexp.MustCompile(`AKIA|ghp_|xoxb|hunter2`)

	clean, findings := RedactSecrets(index)
	if leaked.MatchString(jsonx.Stringify(clean, 0)) || clean.Claims[0].Statement != `password is "[redacted]".` {
		t.Errorf("a secret remains: %s", jsonx.Stringify(clean, 0))
	}
	same(t, "where, never what", findings, []SecretFinding{
		{Kind: "source", RecordID: "src:repo", Field: "description", Rule: "aws-access-key-id", Redacted: true},
		{Kind: "evidence", RecordID: "ev:a", Field: "summary", Rule: "github-token", Redacted: true},
		{Kind: "entity", RecordID: "config:a/password", Field: "description", Rule: "slack-token", Redacted: true},
		{Kind: "claim", RecordID: "claim:a", Field: "statement", Rule: "assigned-secret", Redacted: true},
	})
	if !leaked.MatchString(jsonx.Stringify(index, 0)) {
		t.Error("the index that was given was changed")
	}

	again, none := RedactSecrets(clean)
	if len(none) != 0 || jsonx.Stringify(again, 0) != jsonx.Stringify(clean, 0) || len(ScanForSecrets(clean)) != 0 {
		t.Error("a clean index is not left as it was")
	}

	withSecretPath := &core.Index{Evidence: []core.Evidence{evidence("ev:b", "keys/"+awsKeyID+".txt", "")}}
	unchanged, findings := RedactSecrets(withSecretPath)
	want := []SecretFinding{{Kind: "evidence", RecordID: "ev:b", Field: "locator.path", Rule: "aws-access-key-id", Redacted: false}}
	same(t, "a field that cannot be rewritten", findings, want)
	same(t, "the same from a scan", ScanForSecrets(withSecretPath), want)
	if jsonx.Stringify(unchanged, 0) != jsonx.Stringify(withSecretPath, 0) {
		t.Error("a field that cannot be rewritten was rewritten")
	}

	leaky := "component:" + awsKeyID
	claim := core.Claim{ID: "claim:b", SubjectIDs: []string{"component:a", leaky}, Statement: "Fine.", Assertion: inferred()}
	claim.EvidenceIDs = []string{"ev:" + awsKeyID}
	claim.AssertedBy = core.Asserter{Kind: "extractor", ID: "x-" + awsKeyID}
	withReferences := &core.Index{
		Relationships: []core.Relationship{{ID: "rel:a", Type: "depends_on", From: "component:a", To: leaky, Assertion: inferred()}},
		Claims:        []core.Claim{claim},
	}
	var where []string
	for _, finding := range ScanForSecrets(withReferences) {
		where = append(where, finding.RecordID+" "+finding.Field)
	}
	same(t, "any field, including references to other records", where, []string{"rel:a to", "claim:b subjectIds", "claim:b evidenceIds", "claim:b assertedBy.id"})

	long := strings.Repeat("x", 980) + " " + awsKeyID
	shortened, _ := RedactSecrets(&core.Index{Claims: []core.Claim{{ID: "claim:long", SubjectIDs: []string{"e:1"}, Statement: long, Assertion: inferred()}}})
	if statement := shortened.Claims[0].Statement; len(statement) > len(long) || strings.Contains(statement, "AKIA") {
		t.Errorf("a redacted text outgrew its field: %d characters", len(statement))
	}
}

// The cheap test that comes before the patterns may never say no to a text a pattern would
// match: it would let the secret through.
func TestTheCheapTestNeverRulesOutASecret(t *testing.T) {
	vectors := paritytest.Load(t, "pipeline.json", "redactText")
	held := 0
	for _, input := range vectors.Inputs() {
		for _, rule := range secretRules {
			matches := func(text string) bool {
				if rule.find != nil {
					return len(rule.find(text)) > 0
				}
				return rule.expression.MatchString(text)
			}
			if matches(input) {
				held++
				if !mayHoldSecret(input) {
					t.Errorf("%s matches a text the cheap test rules out: %q", rule.id, input)
				}
				// And in any case of its letters.
				if !mayHoldSecret(strings.ToUpper(input)) && matches(strings.ToUpper(input)) {
					t.Errorf("%s, in capitals: %q", rule.id, input)
				}
			}
		}
	}
	if held < 500 {
		t.Errorf("only %d matches to check against", held)
	}
	for _, plain := range []string{"", "2026-11-27T00:00:00.000Z", "sha256:0000", "docs/adr/0003.md", "confirmed_fact", "ev:infra/main.tf#L3"} {
		if mayHoldSecret(plain) {
			t.Errorf("%q is not ruled out", plain)
		}
	}
}

// What reads as a secret by a word and a value, and what does not (ADR 0099, decision 6).
func TestReadsAsSecret(t *testing.T) {
	for text, want := range map[string]bool{
		"Master password CANARY-PW-9f3a1c77":                                        true,
		"Use api_key CANARY-DESC-KEY-99 to reach":                                   true,
		"admin token CANARY-CMT-5b6c for the console":                               true,
		"The staging Password is Hunter-Shaped-71x":                                 true,
		"was: token = abcdefghijklmnop":                                             true,
		"password: changeme-now":                                                    true,
		"set the secret to s#cr#t-ish":                                              true,
		"The key is AKIAIOSFODNN7EXAMPLE today.":                                    true,
		"Days to keep automated database backups":                                   false,
		"Password of the database":                                                  false,
		"The token budget is 4,000.":                                                false,
		"the password is told in person":                                            false,
		"the password is changeme":                                                  true,
		"MasterUserPassword of OrdersDb.":                                           false,
		"Parameters.DbPassword is declared with Type String.":                       true,
		"Outputs.DbSecretArn is declared only if the condition IsProd holds.":       true,
		"Export.Name of Outputs.DbSecretArn is prod-hanabi-db-secret-arn.":          true,
		"arn:aws:secretsmanager:eu-west-1:000000000000:secret:hanabi-orders-AbCdEf": false,
		"box:secrets:support":                                                       false,
		"db_password = var.db_password":                                             false,
		`password = "[redacted]"`:                                                   false,
		"The description is not shown: it reads as if it gave a secret.":            false,
	} {
		if got := ReadsAsSecret(text); got != want {
			t.Errorf("ReadsAsSecret(%q) = %v", text, got)
		}
	}
}

// Free text that reads as a secret is written whole in place of what it said, and a finding says
// so; a configuration path keeps the marker of a known form, and an identifier is not judged by
// words.
func TestFreeTextThatReadsAsASecretIsWithheldWhole(t *testing.T) {
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:repo", Description: "Repo of the api_key Abc-1234"}},
		Entities: []core.Entity{{ID: "config:a/password-x", Name: "admin token Zz-9876", Description: "Master password Inv3nted-77"}},
		Claims:   []core.Claim{{ID: "claim:a", Statement: "A comment on a says: token Qq-5555"}, {ID: "claim:b", Statement: "Password of the database"}},
	}
	clean, findings := RedactSecrets(index)
	if clean.Sources[0].Description != WithheldText || clean.Entities[0].Name != WithheldText ||
		clean.Entities[0].Description != WithheldDescription || clean.Claims[0].Statement != WithheldText ||
		clean.Claims[1].Statement != "Password of the database" || clean.Entities[0].ID != "config:a/password-x" {
		t.Errorf("redacted: %+v", clean)
	}
	if len(findings) != 4 || findings[0].Rule != "worded-value" || !findings[0].Redacted {
		t.Errorf("findings: %+v", findings)
	}
	if again := ScanForSecrets(clean); len(again) != 0 {
		t.Errorf("what is written is found again: %+v", again)
	}
}

// Secrets known by their form alone, with no word of SecretWords near them (ADR 0099, decision 7).
// Built at run time, as above.
func TestASecretIsKnownByItsForm(t *testing.T) {
	for _, c := range []struct{ rule, input, want string }{
		{"jwt", "Bearer " + "ey" + "JhbGciOiJIUzI1NiJ9.Q2FuYXJ5Q2xhaW1z.c2ln", "Bearer [redacted]"},
		{"github-token", "use gh" + "p_Abc123def456GHI7 here", "use [redacted] here"},
		{"github-token", "use gh" + "o_Abc123def456GHI7", "use [redacted]"},
		{"github-token", "use github" + "_pat_11ABCDEFG0123456789_abc", "use [redacted]"},
		{"azure-account-key", "AccountName=a;Account" + "Key=Zm9vYmFyYmF6cXV4==;EndpointSuffix=x", "AccountName=a;AccountKey=[redacted];EndpointSuffix=x"},
		{"azure-account-key", "Endpoint=sb://a/;SharedAccessKeyName=r;SharedAccess" + "Key=Zm9vYmFyYmF6cXV4=", "Endpoint=sb://a/;SharedAccessKeyName=r;SharedAccessKey=[redacted]"},
		{"azure-sas", "?sv=2022-11-02&sig=" + "Zm9vYmFy%2BYmF6cXV4%3D&se=1", "?sv=2022-11-02&sig=[redacted]&se=1"},
		{"azure-sas", "SharedAccess" + "Signature sr=a&sig=x&se=1 end", "[redacted] end"},
		{"auth-header", "Authorization: Basic " + "QWxhZGRpbjpvcGVu", "Authorization: Basic [redacted]"},
		{"auth-header", "with Bearer " + "abc.def-123_xyz", "with Bearer [redacted]"},
		{"private-key-block", "-----BEGIN ENCRYPTED " + "KEY-----\nQUJD\n-----END ENCRYPTED KEY-----", "[redacted]"},
		{"login-pair", "then login admin/" + "Op3n-sesame and go", "then login admin/[redacted] and go"},
		{"user-pass-at", "at ops:" + "Op3nSesame@db.internal:5432", "at ops:[redacted]@db.internal:5432"},
		{"aws-access-key-id", "user AK" + "IACANARY77310ABCDEF in", "user [redacted] in"},
		{"high-entropy", "seed Zq7Xw2Lp9Rt" + "4Vb8Nm3Kc6Hd1Gf5Js0Ya end", "seed [redacted] end"},
	} {
		text, _ := RedactText(c.input)
		if text != c.want {
			t.Errorf("%s: %q; want %q", c.rule, text, c.want)
		}
		if !ReadsAsSecret(c.input) {
			t.Errorf("%s: %q does not read as a secret", c.rule, c.input)
		}
		if !mayHoldSecret(c.input) || !mayHoldSecret(strings.ToUpper(c.input)) {
			t.Errorf("%s: the cheap test rules out %q", c.rule, c.input)
		}
	}
	// Prose, hashes, paths and identifiers are not of these forms.
	for _, input := range []string{
		"Basic configuration of the gateway",
		"The Bearer token is sent by the client.",
		"Log in with your account and open the queue.",
		"sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		"commit 3fddd6d0a1b2c3d4e5f60718293a4b5c6d7e8f90",
		"00000000-0000-0000-0000-000000000000",
		"internal/integration/module_instances_fixture_test.go",
		"config:infra/var.backup_retention_days",
		"resource:infra/azurerm_storage_account.orders_archive_storage_2026",
		"https://example.com/path?x=1",
		"mail ops@example.com about it",
		"at 10:30 the job runs",
		"AbstractSingletonProxyFactoryBean",
	} {
		if text, rules := RedactText(input); text != input {
			t.Errorf("ordinary text is changed: %q -> %q (%v)", input, text, rules)
		}
	}
}

// A key made of a sentence is no random string, whatever its letters.
func TestAKeyMadeOfASentenceIsNoSecret(t *testing.T) {
	for _, sentence := range []string{"agent/decision:adr-0001/ev:docs/adr/0001-retention.md#L7/The period follows from REQ-001.", "The Period Follows From REQ-001 And ADR-0042 In 2026"} {
		if key := RecordKey(sentence); ReadsAsSecret(key) {
			t.Errorf("%q reads as a secret", key)
		}
	}
}

// The eighth round of canaries (ADR 0099, decision 8): a value near a word such as login, user,
// pass or key, across `:`, `/`, `,`, `、`, `=` or a space, and a string of about 40 characters
// of base64 with no word near it. All invented and built at run time.
func TestAValueNearACredentialWordIsASecret(t *testing.T) {
	aws := "wJalrXUtnFEMI/K7MDENG/" + "bPxRfiCYCNRY881201"
	if len(aws) != 40 {
		t.Fatalf("the canary is %d characters", len(aws))
	}
	for _, c := range []struct{ input, value string }{
		{"login: svcadm / " + "Cnry8801-LoginA", "Cnry8801-LoginA"},
		{"login svcadm / " + "Cnry8802-LoginB", "Cnry8802-LoginB"},
		{"user svcadm pass " + "canarypassuser", "canarypassuser"},
		{"ID svcadm, PW " + "CanaryIdPwOnly", "CanaryIdPwOnly"},
		{"reach it as svcadm:" + "Cnry8805Colon", "Cnry8805Colon"},
		{"ユーザー svcadm、パスワード " + "kanarijapan", "kanarijapan"},
		{"パスワードは" + "Cnry8816Ja" + "です", "Cnry8816Ja"},
		{"pass=" + "canarypasseq", "canarypasseq"},
		{"Cnry8808-Phrase" + " is the root passphrase", "Cnry8808-Phrase"},
		{"ssh svcadm@bastion.internal with " + "Cnry8809-Ssh", "Cnry8809-Ssh"},
		{"send x-functions-key " + "Cnry8810FuncKeyAbcd", "Cnry8810FuncKeyAbcd"},
		{`{"x-functions-key": "` + "Cnry8810FuncKeyAbcd" + `"}`, "Cnry8810FuncKeyAbcd"},
		{"key " + "Cnry8811KeyAbcde", "Cnry8811KeyAbcde"},
		{"the deploy secret is stored as " + aws + " here", aws},
		{"暗証 " + "canaryanshou", "canaryanshou"},
		{"合言葉：" + "canaryaikotoba", "canaryaikotoba"},
	} {
		text, rules := RedactText(c.input)
		if strings.Contains(text, c.value) || len(rules) == 0 {
			t.Errorf("%q is redacted as %q (%v)", c.input, text, rules)
		}
		if !ReadsAsSecret(c.input) || !SuggestsSecret(c.input) {
			t.Errorf("%q does not read as a secret", c.input)
		}
	}
	// A word near ordinary words, an identifier and a hash are not of these forms.
	for _, input := range []string{
		"The token budget is spent first.",
		"Key Vault Secrets User",
		"the user interface of the console",
		"Each id is unique within its kind.",
		"the key\nBlue-9 is a colour",
		"decision:adr-0001",
		"password of aws_db_instance.orders is var.db_password.",
		`statement_id = "AllowFromReceiptsBucket"`,
		`tenant_id = "00000000-0000-0000-0000-000000000000"`,
		"SIGNING_KEY: !Ref ReceiptSigningKey",
		`{"kind":"issue","key":"ORD-60","on":""}`,
		`{"kind":"document","key":"doc-root-0001","in":"fld-root-0001"}`,
		"commit 3fddd6d0a1b2c3d4e5f60718293a4b5c6d7e8f90",
	} {
		if text, rules := RedactText(input); text != input {
			t.Errorf("ordinary text is changed: %q -> %q (%v)", input, text, rules)
		}
	}
}

// A word and a value in an identifier do not drop a record: only a known form does.
func TestAnIdentifierIsNotJudgedByAWordNearIt(t *testing.T) {
	index := &core.Index{Claims: []core.Claim{{ID: "claim:login/Cnry8801-LoginA", Statement: "A plain statement."}}}
	if findings := ScanForSecrets(index); len(findings) != 0 {
		t.Errorf("findings: %+v", findings)
	}
}

// The rules have a version that changes with them, and say how many there are.
func TestTheRulesHaveAVersion(t *testing.T) {
	if !strings.HasPrefix(SecretRulesVersion, "rules-") || len(SecretRulesVersion) != len("rules-")+12 {
		t.Errorf("version: %q", SecretRulesVersion)
	}
	if len(SecretRuleNames()) < 20 {
		t.Errorf("rules: %v", SecretRuleNames())
	}
}

// Every rule has a note, and no example of one is of a form the scan knows: what repeats it
// (doctor.json) is not taken for a secret.
func TestEveryRuleSaysWhatItLooksFor(t *testing.T) {
	for _, name := range SecretRuleNames() {
		note, found := SecretRuleNotes[name]
		if !found || note.Description == "" || note.DescriptionJa == "" || note.Example == "" {
			t.Errorf("%s has no note", name)
		}
		if found := findSecretsOf(note.Example, false); len(found) > 0 {
			t.Errorf("the example of %s is of a form: %v", name, found)
		}
	}
	if len(SecretRuleNotes) != len(SecretRuleNames()) {
		t.Errorf("notes of rules that do not exist: %d notes, %d rules", len(SecretRuleNotes), len(SecretRuleNames()))
	}
}

// A word of a secret with digits or signs joined to it is a value, not a name of code: the line is
// held (ADR 0099, decision 9).
func TestAWordWithDigitsJoinedIsNoNameOfCode(t *testing.T) {
	for _, line := range []string{"The vault opens with Secret2024 today.", "Use token9876xyz for the queue.", "Reach it as db_password_2024 from the job."} {
		if len(HeldLines(line)) == 0 {
			t.Errorf("not held: %q", line)
		}
	}
	for _, line := range []string{"The function askSecret reads the question.", "The package secretscan holds the rules.", "Read pipeline.SecretWords first."} {
		if held := HeldLines(line); len(held) != 0 {
			t.Errorf("a name of code is held: %q %+v", line, held)
		}
	}
}

// The hash of a text next to a name is no value of it, as a run keeps a constant, its line and the
// hash of that, and as an image is named; a value in that place is, and so is a hash a password is
// kept as.
func TestTheHashOfATextIsNotAValue(t *testing.T) {
	invented := "Qz7" + "-mango-41"
	hash := core.ContentHashOf("export const a = 1;")
	for _, text := range []string{
		`["KEY_HEADER",16,"` + hash + `"]`, `["PASSWORD_FIELD",16,"` + hash + `"]`, "key " + hash, "image id: " + hash,
	} {
		if ReadsAsSecret(text) {
			t.Errorf("taken for a secret: %s", text)
		}
	}
	for _, text := range []string{
		`["KEY_HEADER",16,"` + invented + `"]`, `["PASSWORD_FIELD",16,"` + invented + `"]`, "key " + invented, "id: " + invented,
		`["KEY_HEADER",16,"` + hash[7:] + `"]`, `["KEY_HEADER",16,"` + hash[:40] + `"]`, `["KEY_HEADER","` + hash + `0 ` + invented + `"]`,
		"password " + hash, "password: " + hash, `"password": "` + hash + `"`, "api_key: " + hash, "pw " + hash,
	} {
		if !ReadsAsSecret(text) {
			t.Errorf("not taken for a secret: %s", text)
		}
	}
}
