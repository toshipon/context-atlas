package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// englishRun is five English words in a row: a sentence left in English.
var englishRun = regexp.MustCompile(`(?:\b[A-Za-z]{2,}\b[ ,;:]+){4}\b[A-Za-z]{2,}\b`)

// englishSentences is the lines of a text with a sentence in English, leaving out what is quoted with
// backquotes (a key, a name an agent passes back).
func englishSentences(text string) []string {
	var left []string
	unquoted := regexp.MustCompile("`[^`]*`")
	for _, line := range strings.Split(text, "\n") {
		if englishRun.MatchString(unquoted.ReplaceAllString(line, "``")) {
			left = append(left, line)
		}
	}
	return left
}

// With --lang ja a result of `atlas mcp` said what stands around its data in English ("Context
// Atlas, list_projects: the projects this server serves.", "The lines between <<<ATLAS-DATA …"),
// and so did error.message, and the names of the cards of list_projects were not explained (the
// interviews of 2026-12-03). What the server says in its own voice is said in Japanese; the data
// is the same.
func TestTheServerSaysWhatStandsAroundTheDataInJapanese(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	p.catalog = BuiltInDomains
	config := home(t)
	if code, _, stderr := p.inHome(config, "projects", "add", "orders", "--name", "受注基盤"); code != 0 {
		t.Fatal(stderr)
	}
	calls := []struct {
		tool      string
		arguments jsonx.Object
	}{
		{"list_projects", nil},
		{"search", jsonx.Object{{Key: "query", Value: "backup retention"}}},
		{"search", jsonx.Object{{Key: "query", Value: "zzzz nothing"}}},
		{"inspect", jsonx.Object{{Key: "entityId", Value: "decision:adr-0003"}}},
		{"inspect", jsonx.Object{{Key: "entityId", Value: "decision:none"}}},
		{"context", jsonx.Object{{Key: "question", Value: "why 14 days"}}},
		{"context", jsonx.Object{{Key: "question", Value: "why 14 days"}, {Key: "full", Value: true}}},
		{"context", jsonx.Object{{Key: "question", Value: "why 14 days"}, {Key: "evidenceText", Value: true}}},
		{"impact", jsonx.Object{{Key: "entityId", Value: "decision:adr-0003"}}},
		{"quiz_material", nil},
		{"features", nil},
	}
	s := p.mcpWith(BuiltInDomains, inHomeEnv(config), "--projects", "--lang", "ja")
	for _, c := range calls {
		arguments := c.arguments
		if c.tool != "list_projects" {
			arguments = withProject("orders", arguments)
		}
		got := s.call(c.tool, arguments)
		if left := englishSentences(got.outside); len(left) > 0 {
			t.Errorf("%s %s says in English:\n%s", c.tool, jsonx.Stringify(c.arguments, 0), strings.Join(left, "\n"))
		}
		if c.tool == "list_projects" {
			for _, card := range []string{"`bearing`", "`fillable`", "`proposals`"} {
				if !strings.Contains(got.outside, card) {
					t.Errorf("list_projects does not say what %s counts:\n%s", card, got.outside)
				}
			}
		}
		if c.tool == "inspect" && got.isError {
			message, _ := at(got.data, "error.message").(string)
			if len(englishSentences(message)) > 0 || message == "" {
				t.Errorf("error.message in English: %q", message)
			}
		}
	}
	unknown := s.call("search", withProject("nope", jsonx.Object{{Key: "query", Value: "x"}}))
	if message, _ := at(unknown.data, "error.message").(string); !strings.Contains(message, "nope") || len(englishSentences(message)) > 0 {
		t.Errorf("the message of an unknown project in English: %q", message)
	}
	if left := englishSentences(unknown.outside); len(left) > 0 {
		t.Errorf("a refused call says in English:\n%s", strings.Join(left, "\n"))
	}
	s.end()

	// In English, the same data, and the names of the cards explained.
	en := p.mcpWith(BuiltInDomains, inHomeEnv(config), "--projects", "--lang", "en")
	listed := en.call("list_projects", nil)
	en.end()
	if !strings.Contains(listed.outside, "`bearing`") {
		t.Errorf("list_projects does not say what bearing counts:\n%s", listed.outside)
	}
}

// The text of an impact said "and 473 more" in Japanese where the walk was cut.
func TestTheImpactSaysHowManyMoreInJapanese(t *testing.T) {
	if got := japaneseLine("  the walk was cut by maxEntities; next: a.go, b.go, and 473 more"); strings.Contains(got, "more") || !strings.Contains(got, "473") {
		t.Errorf("in Japanese: %q", got)
	}
}
