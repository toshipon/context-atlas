package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// Asked which decisions the owner has not confirmed, ask named four decision records and did not
// say that 192 proposals were recorded (the interviews of 2026-12-03: "a reader who takes it for
// all of them is put to shame at the meeting"). A question that asks for every one of a kind of
// record is told how many the records hold and where they are all listed, after the answer.
func TestAQuestionThatAsksForEveryOneIsToldHowManyTheRecordsHold(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	_, data, _ := p.with(agent.NewFakeExplainer(), "ask", "Which decisions has the owner not confirmed yet?")
	whole, _ := at(data, "whole").([]any)
	if len(whole) != 2 || at(whole[0], "kind") != "proposal" || at(whole[0], "count") != 1.0 || at(whole[1], "kind") != "decision" || at(whole[1], "count") != 2.0 {
		t.Errorf("whole = %v", at(data, "whole"))
	}
	_, text := p.withText(agent.NewFakeExplainer(), "ask", "Which decisions has the owner not confirmed yet?")
	if !strings.Contains(text, "This answer may name only some of them: the records hold 1 proposal not decided and 2 decisions. The explorer lists every one on #/gaps and #/decisions, and atlas status counts them.") {
		t.Errorf("the text does not say how many the records hold:\n%s", text)
	}
	_, ja := p.withText(agent.NewFakeExplainer(), "ask", "オーナーがまだ確認していない決定はどれですか？", "--lang", "ja")
	if !strings.Contains(ja, "この答えは一部かもしれません。記録には未決の提案が 1 件、確定した決定が 2 件あります。すべては explorer の #/gaps と #/decisions にあり、atlas status で数えられます。") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	// atlas status, which the sentence points to, counts them.
	if _, status, _ := p.builtIn("status"); !strings.Contains(status, "Decisions: 2 confirmed, 1 proposal not decided") {
		t.Errorf("status does not count the decisions:\n%s", status)
	}
	// A question that asks for one thing is not told.
	_, one, _ := p.with(agent.NewFakeExplainer(), "ask", "Why 14 days of backups?")
	if one.Has("whole") {
		t.Errorf("a question about one thing is told the whole: %v", at(one, "whole"))
	}
}
