package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// Decision records with front matter (ADR 0186): a chain of replacements, tags and dates.
var decisionFiles = []string{
	"src/queue.go", "package src\n\n// Size is how many messages the queue holds.\nconst Size = 10\n",
	"docs/adr/0001-a-queue.md", "---\nid: adr-0001\nstatus: accepted\ndate: 2026-01-05\ntags: [queue, storage]\n---\n\n# ADR 0001: A queue of 10\n\n## Context\n\nMessages pile up.\n\n## Decision\n\nsrc/queue.go holds 10 messages.\n",
	"docs/adr/0002-a-bigger-queue.md", "---\nid: adr-0002\nstatus: accepted\ndate: 2026-02-01\ntags: [queue]\nsupersedes: [adr-0001]\n---\n\n# ADR 0002: A queue of 20\n\n## Context\n\nTen was not enough.\n\n## Decision\n\nsrc/queue.go holds 20 messages.\n",
	"docs/adr/0003-logs.md", "---\nid: adr-0003\nstatus: proposed\ntags: [logs]\n---\n\n# ADR 0003: Keep the logs\n\n## Decision\n\nKeep them.\n",
}

func TestTheTimelineOfDecisions(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	code, output := p.json("decisions")
	expect(t, "exit code", code, 0)
	expect(t, "newest first", at(output, "decisions.0.id"), "decision:adr-0002")
	expect(t, "then", at(output, "decisions.1.id"), "decision:adr-0001")
	expect(t, "undated last", at(output, "decisions.2.id"), "decision:adr-0003")
	expect(t, "undated", at(output, "decisions.2.date"), nil)
	expect(t, "date", at(output, "decisions.1.date"), "2026-01-05")
	expect(t, "tags", at(output, "decisions.1.tags.1"), "storage")
	expect(t, "superseded by", at(output, "decisions.1.supersededBy.0"), "decision:adr-0002")
	expect(t, "the rule now", at(output, "decisions.1.current"), "decision:adr-0002")
	expect(t, "replaced", at(output, "replaced"), 1.0)

	code, text, _ := p.atlas("decisions", "--tag", "queue")
	expect(t, "exit code", code, 0)
	want := "2026-02-01  decision:adr-0002  [confirmed_decision]  ADR 0002: A queue of 20  tags: queue\n" +
		"2026-01-05  decision:adr-0001  [confirmed_decision]  ADR 0001: A queue of 10  tags: queue, storage  replaced by decision:adr-0002; the rule now is decision:adr-0002\n" +
		"2 decision records, 1 replaced\n"
	expect(t, "text", text, want)

	_, ja, _ := p.atlas("decisions", "--since", "2026-01-01", "--lang", "ja")
	for _, line := range []string{
		"2026-01-05  decision:adr-0001  [確定した決定]  ADR 0001: A queue of 10  タグ：queue, storage  decision:adr-0002 に置き換え済み。今の決定は decision:adr-0002",
		"決定の記録 2 件、うち置き換え済み 1 件",
	} {
		if !strings.Contains(ja, line+"\n") {
			t.Errorf("no %q in:\n%s", line, ja)
		}
	}
	code, output = p.json("decisions", "--since", "January")
	if code == 0 || at(output, "error.code") != "invalid_request" {
		t.Errorf("a day that is not one: %d %v", code, output)
	}
}

func TestSearchByTagOnTheCommandLine(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	_, output := p.json("search", "queue", "--tag", "storage")
	expect(t, "the one tagged", at(output, "hits.0.id"), "decision:adr-0001")
	expect(t, "only it", at(output, "hits.1"), nil)
}

// A decision another supersedes is never shown as the rule now: a context and an impact say which
// one replaced it, and a context tells whoever answers not to present it as the rule (ADR 0187).
func TestAReplacedDecisionIsNotTheRule(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	_, output := p.json("context", "queue", "--seed", "decision:adr-0001", "--full")
	expect(t, "replaced", at(output, "replaced.0.id"), "decision:adr-0001")
	expect(t, "by", at(output, "replaced.0.current"), "decision:adr-0002")
	rules, _ := output.Get("answeringRules")
	last := rules.([]any)[len(rules.([]any))-1]
	expect(t, "the rule for it", last, "A decision listed in replaced is superseded and is no longer the rule: do not present it as the rule, and name the decision that replaced it (current, or supersededBy).")
	_, text, _ := p.atlas("context", "queue", "--seed", "decision:adr-0001", "--full")
	if !strings.Contains(text, "\nReplaced, not the rule now (1):\n  decision:adr-0001 is replaced by decision:adr-0002; the rule now is decision:adr-0002\n") {
		t.Errorf("the text does not say it:\n%s", text)
	}
	// A context without a replaced decision is as it was.
	_, plain := p.json("context", "logs", "--seed", "decision:adr-0003", "--full")
	if plain.Has("replaced") {
		t.Errorf("replaced in a context without one: %v", at(plain, "replaced"))
	}

	_, impact := p.json("impact", "file:src/queue.go", "--full")
	expect(t, "the replaced one bears on it as replaced", at(impact, "bearing.replaced.0.id"), "decision:adr-0001")
	decisions, _ := impact.Get("bearing")
	for _, id := range at(decisions, "decisions").([]any) {
		if id == "decision:adr-0001" {
			t.Errorf("the replaced decision is among those decided: %v", at(decisions, "decisions"))
		}
	}
	_, text, _ = p.atlas("impact", "file:src/queue.go", "--full")
	if !strings.Contains(text, "  Replaced “ADR 0001: A queue of 10”: the rule now is “ADR 0002: A queue of 20”") {
		t.Errorf("the impact does not say it:\n%s", text)
	}
}

func TestAReplacedDecisionInJapanese(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	_, text, _ := p.atlas("context", "queue", "--seed", "decision:adr-0001", "--full", "--lang", "ja")
	if !strings.Contains(text, "\n置き換え済みで、今の決定ではないもの（1）：\n  decision:adr-0001 は decision:adr-0002 に置き換え済み。今の決定は decision:adr-0002\n") {
		t.Errorf("the context does not say it in Japanese:\n%s", text)
	}
	_, text, _ = p.atlas("impact", "file:src/queue.go", "--full", "--lang", "ja")
	if !strings.Contains(text, "  置き換え済み「ADR 0001: A queue of 10」：今の決定は「ADR 0002: A queue of 20」") {
		t.Errorf("the impact does not say it in Japanese:\n%s", text)
	}
}

// A model asked about a replaced decision is told it is replaced, and by which (ADR 0187).
func TestAskTellsTheModelADecisionIsReplaced(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	fake := &agent.Fake{ID: "fake:silent", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	p.with(fake, "ask", "How many messages does the queue hold?")
	if len(fake.Requests) == 0 {
		t.Fatal("the model was not asked")
	}
	prompt := fake.Requests[0].Prompt
	for _, want := range []string{`"replacedBy":["decision:adr-0002"]`, `"current":"decision:adr-0002"`, agent.ReplacedRule} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not hold %s:\n%s", want, prompt)
		}
	}
}
