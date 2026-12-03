package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/domainfeatures"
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

// With --lang ja a call without a required argument, with one of the wrong kind or naming a tool or
// an entity that is not there stopped with -32603 "The tool stopped unexpectedly", or said in
// English that the server has no such tool (the interviews of 2026-12-03). Each is -32602 and says
// in Japanese what was wrong and what to do.
func TestARefusedCallIsToldInJapanese(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	p.catalog = BuiltInDomains
	config := home(t)
	if code, _, stderr := p.inHome(config, "projects", "add", "orders"); code != 0 {
		t.Fatal(stderr)
	}
	calls := []struct {
		tool      string
		arguments jsonx.Object
	}{
		{"nosuch", jsonx.Object{}},
		{"search", jsonx.Object{}},
		{"search", jsonx.Object{{Key: "query", Value: 1.0}}},
		{"search", jsonx.Object{{Key: "query", Value: "x"}, {Key: "dir", Value: "/etc"}}},
		{"search", jsonx.Object{{Key: "query", Value: "x"}, {Key: "limit", Value: 1000.0}}},
		{"inspect", jsonx.Object{}},
		{"inspect", jsonx.Object{{Key: "entityId", Value: "../../etc"}}},
		{"inspect", jsonx.Object{{Key: "entityId", Value: "decision:none"}}},
		{"impact", jsonx.Object{{Key: "entityId", Value: "decision:none"}}},
		{"context", jsonx.Object{}},
		{"context", jsonx.Object{{Key: "question", Value: "x"}, {Key: "seedIds", Value: []any{"decision:none"}}}},
	}
	for _, among := range []bool{false, true} {
		argv := []string{"--lang", "ja"}
		if among {
			argv = append(argv, "--projects")
		}
		s := p.mcpWith(BuiltInDomains, inHomeEnv(config), argv...)
		for _, c := range calls {
			arguments := c.arguments
			if among {
				arguments = withProject("orders", arguments)
			}
			answer := s.request("tools/call", jsonx.Object{{Key: "name", Value: c.tool}, {Key: "arguments", Value: arguments}})
			message, _ := at(answer, "error.message").(string)
			if at(answer, "error.code") != -32602.0 || message == "" || len(englishSentences(message)) > 0 || !japaneseLetter.MatchString(message) {
				t.Errorf("projects %v, %s %s: %s", among, c.tool, jsonx.Stringify(c.arguments, 0), jsonx.Stringify(answer, 0))
			}
		}
		s.end()
	}
}

var japaneseLetter = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)

// With --lang ja "impact needs exactly one entity ID" came out as "影響   needs exactly one entity ID",
// read as a row of the levels of quiz progress (the interviews of 2026-12-03).
func TestAUsageOfImpactIsSaidInJapanese(t *testing.T) {
	for line, want := range map[string]string{
		"impact needs exactly one entity ID":       "impact にはエンティティの ID をちょうど 1 つ指定してください",
		"impact         0         0         0": "影響           0         0         0",
	} {
		if got := japaneseLine(line); got != want {
			t.Errorf("%q: %q", line, got)
		}
	}
}

// With --lang ja the notice of the map of features was printed in English, and so it stood at the
// top of the README it wrote (the interviews of 2026-12-03). The text says it in Japanese; what is
// printed as JSON is not changed by the language (ADR 0019).
func TestTheCommandLineSaysAFailureAndTheNoticeOfTheMapInJapanese(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	code, _, stderr := p.builtIn("impact", "nothing.go", "--lang", "ja")
	if code == 0 || !strings.Contains(stderr, "nothing.go") || len(englishSentences(stderr)) > 0 || !japaneseLetter.MatchString(stderr) {
		t.Errorf("impact of nothing: %d %q", code, stderr)
	}
	if said := japaneseLine(domainfeatures.MapNotice); !japaneseLetter.MatchString(said) || len(englishSentences(said)) > 0 {
		t.Errorf("the notice of the map: %q", said)
	}
}
