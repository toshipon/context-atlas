package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

func stringify(value any) string { return jsonx.Stringify(value, 0) }

// A context asked to fold leaves out the replaced decision no current one reaches, with what was
// drawn from its document, and names it in a summary; one not asked is as it was (ADR 0190).
func TestAContextFoldsWhatIsSettledWhenAsked(t *testing.T) {
	p := builtProject(t, decisionFiles...)
	_, plain := p.json("context", "queue", "--seed", "file:src/queue.go", "--full")
	if plain.Has("folded") {
		t.Fatalf("folded without being asked: %v", at(plain, "folded"))
	}
	if !strings.Contains(stringify(at(plain, "entities")), "decision:adr-0001") {
		t.Fatalf("the replaced decision is not in the context to begin with: %s", stringify(plain))
	}

	code, output := p.json("context", "queue", "--seed", "file:src/queue.go", "--full", "--fold-settled")
	expect(t, "exit code", code, 0)
	entities := stringify(at(output, "entities"))
	if strings.Contains(entities, "decision:adr-0001") || !strings.Contains(entities, "decision:adr-0002") {
		t.Errorf("entities: %s", entities)
	}
	expect(t, "the summary names it", at(output, "folded.0.settled.0.id"), "decision:adr-0001")
	expect(t, "and the rule now", at(output, "folded.0.settled.0.current"), "decision:adr-0002")
	if !strings.HasPrefix(at(output, "folded.0.id").(string), "summary:") {
		t.Errorf("id: %v", at(output, "folded.0.id"))
	}
	expect(t, "it is not listed as replaced", output.Has("replaced"), false)
	rules, _ := output.Get("answeringRules")
	last := rules.([]any)[len(rules.([]any))-1]
	if !strings.HasPrefix(last.(string), "A summary in folded stands for settled records") {
		t.Errorf("the last rule: %v", last)
	}

	_, text, _ := p.atlas("context", "queue", "--seed", "file:src/queue.go", "--full", "--fold-settled")
	if !strings.Contains(text, "\nFolded, settled and reached by nothing current (") || !strings.Contains(text, "decision:adr-0001 → decision:adr-0002") {
		t.Errorf("the text does not say it:\n%s", text)
	}
	_, ja, _ := p.atlas("context", "queue", "--seed", "file:src/queue.go", "--full", "--fold-settled", "--lang", "ja")
	if !strings.Contains(ja, "\n決着済みで、今の決定にも進行中の作業にもつながらないためたたんだもの（") {
		t.Errorf("the Japanese text does not say it:\n%s", ja)
	}
}
