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
	left := jsonx.Stringify(withoutHashesOfSecrets(kept, scanMentions("a.txt", false)(core.UntrustedText(secretIn(text, "").masked(text)))), 0)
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
