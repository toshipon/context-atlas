package pipeline

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Made up, and put together here so that no line of this file gives one.
var invented = "Qz7" + "-mango-41"

func TestTheLinesOfASecretAreFound(t *testing.T) {
	for name, c := range map[string]struct {
		text, path string
		lines      []int
	}{
		"a word and a value":           {"a\nthe password is " + invented + "\nb", "", []int{2}},
		"a key in PEM":                 {"a\n-----BEGIN RSA PRIVATE KEY-----\nQ2FuYXJ5\n-----END RSA PRIVATE KEY-----\nb", "", []int{2, 3, 4}},
		"a variable named for it":      {"variable \"db_password\" {\n  type = string\n  default = \"" + invented + "\"\n}", "", []int{3}},
		"a parameter named for it":     {"Parameters:\n  DbPassword:\n    Type: String\n    Default: " + invented + "\n", "", []int{4}},
		"the same in JSON":             {"{\"DbPassword\": {\n\"Type\": \"String\",\n\"Default\": \"" + invented + "\"}}", "", []int{3}},
		"after a nested block":         {"variable \"db_password\" {\n  validation {\n    condition = length(var.db_password) > 1 # }\n  }\n  default = \"" + invented + "\"\n}", "", []int{5}},
		"after a brace in a string":    {"{\"DbPassword\": {\n\"AllowedPattern\": \"[a-z}]{8,}\",\n\"Default\": \"" + invented + "\"}}", "", []int{3}},
		"after a list in YAML":         {"Parameters:\n  DbPassword:\n    AllowedValues:\n      - a\n\n    # a comment\n    Default: " + invented + "\n  Other:\n    Default: region-one-1\n", "", []int{7}},
		"in a heredoc":                 {"variable \"db_password\" {\n  default = <<EOT\n" + invented + "\nEOT\n}", "", []int{3}},
		"in an object":                 {"variable \"db_passwords\" {\n  default = {\n    prod = \"" + invented + "\"\n  }\n}", "", []int{3}},
		"folded in YAML":               {"DbPassword:\n  Default: >-\n    " + invented + "\n  Type: String", "", []int{3}},
		"said again with no word":      {"the password is " + invented + "\nthen type " + strings.ToUpper(invented) + " there", "", []int{1, 2}},
		"a default with a slash":       {"variable \"db_password\" {\n  default = \"aB3/xy-41\"\n}", "", []int{2}},
		"a default with a mark":        {"DbPassword:\n  Default: \"!Qz7-mango\"", "", []int{2}},
		"a default of the next block":  {"variable \"db_password\" {\n  type = string\n}\nvariable \"zone\" {\n  default = \"region-one-1\"\n}", "", nil},
		"a default that points away":   {"variable \"db_password\" {\n  default = \"${local.given}\"\n}", "", nil},
		"a variable of another name":   {"variable \"region\" {\n  default = \"eu-west-1a\"\n}", "", nil},
		"a word and no value":          {"the password of the console\nis asked for", "", nil},
		"the key an item is listed by": {"Key: doc-adr-000008\nTitle: Retention", "files/doc-adr-000008.md", nil},
		"a key its path does not say":  {"Key: doc-adr-000008\nTitle: Retention", "files/other.md", []int{1}},
	} {
		found := secretIn(c.text, c.path)
		var lines []int
		if found != nil {
			for line := range found.lines {
				lines = append(lines, line)
			}
			slices.Sort(lines)
			if strings.Contains(found.masked(c.text), invented) || strings.Count(found.masked(c.text), "\n") != strings.Count(c.text, "\n") {
				t.Errorf("%s: masked as %q", name, found.masked(c.text))
			}
		}
		if !slices.Equal(lines, c.lines) {
			t.Errorf("%s: lines %v, want %v", name, lines, c.lines)
		}
	}
}

// Evidence states the hash of lines beside a secret, and none of lines it stands on.
func TestNoHashIsStatedOfLinesWithASecret(t *testing.T) {
	text := "one\nthe password is " + invented + "\nthree\nfour"
	secret := secretIn(text, "")
	for _, lines := range []*core.Lines{nil, {Start: 2, End: 2}, {Start: 1, End: 3}, {Start: 2, End: 9}} {
		if hash := secret.hashOf(text, lines); hash != "" {
			t.Errorf("%v: %s", lines, hash)
		}
	}
	for _, lines := range []core.Lines{{Start: 1, End: 1}, {Start: 3, End: 4}} {
		if hash := secret.hashOf(text, &lines); hash != core.ContentHashOf(core.SelectLines(text, &lines)) {
			t.Errorf("%v: %s", lines, hash)
		}
	}
}

// What a linker keeps of a text loses the hashes that tell of a secret and no other.
func TestWhatALinkerKeepsLosesTheHashesOfASecret(t *testing.T) {
	text := "see ADR-0001\nthe password is " + invented
	kept := scanMentions("a.txt", false)(core.UntrustedText(text))
	left := jsonx.Stringify(secretIn(text, "").withoutHashesOfSecrets(kept, scanMentions("a.txt", false)(core.UntrustedText(secretIn(text, "").masked(text)))), 0)
	for hash, stays := range map[string]bool{
		core.ContentHashOf(text):                         false,
		core.ContentHashOf(strings.Split(text, "\n")[1]): false,
		keyHash(invented):                                false,
		core.ContentHashOf(strings.Split(text, "\n")[0]): true,
		keyHash("ADR-0001"):                              true,
	} {
		if !strings.Contains(jsonx.Stringify(kept, 0), hash) {
			t.Fatalf("the linker kept no %s: the test sees nothing", hash)
		}
		if strings.Contains(left, hash) != stays {
			t.Errorf("%s: kept %v, want %v", hash, !stays, stays)
		}
	}
}

// A value of letters alone is looked for again only where the text gives it as a secret, and as a
// whole word: a word of code or of prose that a rule took for one does not take the hash of every
// line that holds it.
func TestAValueOfLettersIsFoundAgainOnlyWhenItIsGiven(t *testing.T) {
	letters := "correct" + "horse"
	for text, again := range map[string]bool{
		"password: " + letters + "\nSay " + letters + ".":           true,
		"password " + letters + "\nSay " + strings.ToUpper(letters): true,
		"the password is " + letters + "\n## Correct" + "horse":     true,
		"パスワードは" + letters + "\n「" + letters + "」と言う":               true,
		"token = " + letters + "\n`" + letters + "`":                true,
		// No rule takes letters after a weak word for a value (ADR 0099, decision 8).
		"key: " + letters + "\n" + letters:                             false,
		"postgres://app:" + letters + "@db\n" + letters:                true,
		letters + " is the password\n" + letters:                       false,
		"password: " + letters + "\n" + letters + "s and my" + letters: false,
		"password: string\na string":                                   false,
		"api_token: required\nit is required":                          false,
		"a password without digits\nwithout it":                        false,
		"the token is written\nit is written":                          false,
		"password: correct_horse\nSay correct_horse.":                  true,
		"password: correct-horse\nSay correct-horse.":                  true,
		"token = append(tokens, x)\nappend to it":                      false,
		"user: " + letters + "\n" + letters:                            false,
	} {
		found := secretIn(text, "a.md")
		if got := found != nil && found.lines[2]; got != again {
			t.Errorf("%q: the second line holds it: %v, want %v", text, got, again)
		}
	}
}

// The hash of a value that was found is emptied also where the masked text still gives it, as for one
// that is not looked for again.
func TestTheHashOfAValueIsEmptiedWhereverItIs(t *testing.T) {
	text := "the token is orders-table\nsee orders-table and ADR-0001"
	secret := secretIn(text, "")
	if secret == nil || secret.lines[2] {
		t.Fatal("the value is not found once: the test sees nothing")
	}
	scan := scanMentions("a.txt", false)
	left := jsonx.Stringify(secret.withoutHashesOfSecrets(scan(core.UntrustedText(text)), scan(core.UntrustedText(secret.masked(text)))), 0)
	if strings.Contains(left, keyHash("orders-table")) || !strings.Contains(left, keyHash("ADR-0001")) {
		t.Errorf("left: %s", left)
	}
}

// A name of code a value is read from is no secret of the records; a value in quotes is, and so is one
// a document of prose gives.
func TestANameOfCodeStaysInTheRecords(t *testing.T) {
	for _, c := range []struct {
		text, path string
		given      int
	}{
		{"token: accessHandle,", "a.ts", 0}, {"password = user_input", "a.py", 0}, {"token: \"accessHandle\",", "a.ts", 1}, {"password: accessHandle", "a.md", 1},
		{"password: accessHandle", "a.yaml", 1}, {"PASSWORD=access_handle", ".env", 1}, {"password: accessHandle", "a.txt", 1},
	} {
		if found := secretIn(c.text, c.path); found == nil || len(found.given) != c.given {
			t.Errorf("%s in %s: %+v, want %d given", c.text, c.path, found, c.given)
		}
	}
}

// A secret the document gives leaves the texts of a record also where the text holds another that the
// scan replaces in place, and no ID keeps it, whatever joins the words of the ID.
func TestAGivenSecretLeavesEveryFieldOfARecord(t *testing.T) {
	letters, signed, key := "correct"+"horse", "Qz7.mango"+"/41", "AK"+"IACANARY77310ABCDEF"
	secret := secretIn("password: "+letters+"\nthe password is "+signed+"\nuser "+key, "a.md")
	behind := func([]string) givenSecrets { return givenSecrets{secret} }
	for _, text := range []string{
		"Say " + letters, key + " and " + letters, "DB_PASSWORD=" + letters + " and " + letters, "The password is " + letters, "Type " + signed + " twice",
	} {
		index := &core.Index{Entities: []core.Entity{{ID: "a:b", Name: text, Description: text}}, Claims: []core.Claim{{ID: "a:c", Statement: text}}}
		made := withoutGivenSecrets(core.ExtractionResult{Entities: index.Entities, Claims: index.Claims}, behind, func() {})
		written, _ := RedactSecrets(&core.Index{Entities: made.Entities, Claims: made.Claims})
		for _, field := range []string{written.Entities[0].Name, written.Entities[0].Description, written.Claims[0].Statement} {
			if strings.Contains(strings.ToLower(field), letters) || strings.Contains(field, signed) || strings.Contains(field, key) {
				t.Errorf("%q is written as %q", text, field)
			}
		}
	}
	for _, id := range []string{"term:a/say_" + letters + "_twice", "term:" + letters, "section:a#say-" + letters, "term:" + RecordKey(signed)} {
		dropped := 0
		made := withoutGivenSecrets(core.ExtractionResult{Entities: []core.Entity{{ID: id, Name: "x"}}}, behind, func() { dropped++ })
		if len(made.Entities) != 0 || dropped != 1 {
			t.Errorf("a record stays under %s", id)
		}
	}
	if made := withoutGivenSecrets(core.ExtractionResult{Entities: []core.Entity{{ID: "term:" + letters + "s", Name: "x"}}}, behind, func() {}); len(made.Entities) != 1 {
		t.Error("another word is taken for the secret")
	}
}

// What is looked for again in the lines is what is taken out of the records: a value with a digit or a
// sign also as a part of a longer word, and where "is" or "to" gives it.
func TestAValueWithASignLeavesTheRecordsWhereverItIsGiven(t *testing.T) {
	signed := "Qz7mango" + "41"
	for _, text := range []string{"the token is " + signed, "set the secret to " + signed, "password: " + signed, "api_key = " + signed, "password " + signed + " opens it"} {
		secret := secretIn(text+"\n", "a.md")
		for _, said := range []string{"Say " + signed, "Say x" + strings.ToUpper(signed) + "y", "`" + signed + "`"} {
			if got := secret.withoutGiven(said); strings.Contains(strings.ToLower(got), strings.ToLower(signed)) {
				t.Errorf("%q: %q is written as %q", text, said, got)
			}
		}
		if !secret.inID("term:a/x" + strings.ToLower(signed) + "y") {
			t.Errorf("%q: it stays in an ID", text)
		}
	}
	// After a weak word alone it is hidden in the lines and stays in the records: taken out of them too
	// on such a word, names of files and constants went with it.
	for _, text := range []string{"The password to access it", "a token to another", "the password adr-0046", "key: " + signed, "login " + signed} {
		if secret := secretIn(text+"\n", "a.md"); secret != nil && len(secret.given) != 0 {
			t.Errorf("%q gives %v", text, secret.given)
		}
	}
}

// An ID that no longer shows a secret may still hold a fingerprint of it (RecordKey).
func TestNoIDKeepsAFingerprintOfASecret(t *testing.T) {
	for _, value := range []string{"合い鍵の言葉", "correct" + "horse"} {
		secret := secretIn("パスワード: "+value+"\npassword: "+value+"\n", "a.md")
		if secret == nil || len(secret.given) == 0 {
			t.Fatalf("%s is not given: the test sees nothing", value)
		}
		behind := func([]string) givenSecrets { return givenSecrets{secret} }
		id := "term:" + RecordKey(strings.Repeat("a long path/", 20)+value)
		if !fingerprintSuffix.MatchString(id) {
			t.Fatalf("no fingerprint: %s", id)
		}
		made := withoutGivenSecrets(core.ExtractionResult{
			Entities: []core.Entity{{ID: id, Name: "Say " + value}, {ID: "term:" + RecordKey("用語"), Name: "Term"}},
			Claims:   []core.Claim{{ID: "claim:" + id, Statement: "It is said: " + value}},
		}, behind, func() {})
		if len(made.Entities) != 1 || len(made.Claims) != 0 {
			t.Errorf("%s: %+v", value, made)
		}
	}
}

// A linker hashes a name in the case it is written in.
func TestTheHashOfAValueIsEmptiedInTheCaseItIsWrittenIn(t *testing.T) {
	text := "the token is Orders-Table\nsee ORDERS-table and Orders-Table and ADR-0001"
	secret := secretIn(text, "")
	scan := scanMentions("a.txt", false)
	left := jsonx.Stringify(secret.withoutHashesOfSecrets(scan(core.UntrustedText(text)), scan(core.UntrustedText(secret.masked(text)))), 0)
	for _, form := range []string{"Orders-Table", "ORDERS-table"} {
		if strings.Contains(left, keyHash(form)) {
			t.Errorf("the hash of %s is kept", form)
		}
	}
}

// Two rules may find one secret in part and whole: the whole of it is taken out, not what each found.
func TestASecretFoundInPartIsTakenOutWhole(t *testing.T) {
	whole := "Qz7mango" + ",lemon" + ";plum41"
	secret := secretIn("password: \""+whole+"\"\n", "a.md")
	if got := secret.withoutGiven("Say " + whole + " now"); got != "Say [redacted] now" {
		t.Errorf("written as %q (given %v)", got, secret.given)
	}
}

// What is assigned to a name for a secret is one, whatever else it looks like, but for an expression
// of code.
func TestWhatIsAssignedIsAValueWhateverItLooksLike(t *testing.T) {
	for _, value := range []string{"3f2b8c1e-" + "7a4d-4e2b-9c1f-5d6e7f8a9b0c", "correct.horse", "ORD-60771", "correct" + "horse"} {
		secret := secretIn("api_token: "+value+"\n\n## Say "+value+"\n", "a.md")
		if secret == nil || !secret.lines[3] || strings.Contains(secret.withoutGiven("Say "+value), value) {
			t.Errorf("%s is not found again: %+v", value, secret)
		}
	}
	if secret := secretIn("password: correct"+"horse(the old one)\nSay correct"+"horse\n", "a.md"); secret == nil || !secret.lines[2] {
		t.Error("a value before a bracket is not found again")
	}
	for _, text := range []string{"token = response.token", "token = readings(x)"} {
		if secret := secretIn(text+"\n"+"use response.token or readings\n", "a.ts"); secret != nil && (secret.lines[2] || len(secret.given) != 0) {
			t.Errorf("%s: %+v", text, secret)
		}
	}
}

// A text is cut to its limit before its document is known to give the secret on the cut: what is left
// of the secret goes too.
func TestWhatACutLeavesOfASecretIsTakenOut(t *testing.T) {
	letters := "correct" + "horse"
	secret := secretIn("password: "+letters+"\n", "a.md")
	for limit := 24; limit < 40; limit++ {
		got := secret.withoutGiven(SafeText(strings.Repeat("a", 20)+" "+letters+" and more of it", limit))
		if strings.Contains(got, letters[:4]) {
			t.Errorf("cut at %d: %q", limit, got)
		}
	}
	if got := secret.withoutGiven("It is cor…"); got != "It is cor…" {
		t.Errorf("a word is taken for what is left: %q", got)
	}
}

// A password in an address or a header is one in a file of code too, however it is written.
func TestAPasswordInAnAddressIsNoNameOfCode(t *testing.T) {
	for _, value := range []string{"correct_" + "horse", "correct" + "Horse", "correct.horse"} {
		for _, line := range []string{"url = \"postgres://app:" + value + "@db:5432/x\"", "send(\"Authorization: Bearer " + value + "\")"} {
			secret := secretIn(line+"\n// "+value+"\n", "a.ts")
			if secret == nil || !secret.lines[2] || strings.Contains(secret.withoutGiven("Say "+value), value) {
				t.Errorf("%s: %+v", line, secret)
			}
		}
	}
}

// The type of a resource is no value after the word in it, and a value that is a plain word once its
// signs are gone is looked for in an ID as a word: a record is not left out for the word "secret".
func TestARecordIsNotLeftOutForAWordOfItsID(t *testing.T) {
	for _, text := range []string{"Type: AWS::SecretsManager::Secret", "Type: AWS::SecretsManager::SecretTargetAttachment", "password: $ecret!", "password: (token)!"} {
		secret := secretIn(text+"\n", "t.yaml")
		for _, id := range []string{"resource:t.yaml/Secret", "config:t.yaml/Secret/Properties.Name", "config:t.yaml/AppSecrets", "config:t.yaml/AccessTokens"} {
			if secret.inID(id) {
				t.Errorf("%s: %s is left out, given %q", text, id, secret.given)
			}
		}
	}
}
