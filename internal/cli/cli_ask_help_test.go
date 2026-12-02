package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// An answer that finds nothing says what else to ask and where to read, and every answer says
// which kinds of source it did not consult because none is connected (ADR 0076).
func TestAnAnswerThatFindsNothingSaysWhatToTryAndWhatWasNotConsulted(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	guessing := &agent.Fake{ID: "fake:guess", Answer: func(agent.Request) (string, error) {
		return `{"sentences":[{"text":"It is ` + "`kafka`" + `.","citations":[{"excerpt":"e1","start":1,"end":1}]}]}`, nil
	}}
	_, data, _ := p.with(guessing, "ask", "who retries the invoices")
	if at(data, "found") != false {
		t.Fatalf("found: %v", data)
	}
	documents, _ := at(data, "suggestions.documents").([]any)
	if len(documents) == 0 || len(documents) > 3 || at(documents[0], "path") != "billing.md" {
		t.Errorf("the documents near the question: %v", at(data, "suggestions"))
	}
	rephrasings, _ := at(data, "suggestions.rephrasings").([]any)
	if len(rephrasings) == 0 || len(rephrasings) > 3 {
		t.Errorf("what else to ask: %v", at(data, "suggestions"))
	}
	notConnected, _ := at(data, "notConnected").([]any)
	if len(notConnected) != 4 || at(notConnected[0], "adapter") != "github" {
		t.Errorf("what was not consulted: %v", at(data, "notConnected"))
	}
	_, text := p.withText(guessing, "ask", "who retries the invoices")
	// A question that touches no source system is told in one line what is not connected (the
	// interviews of 2026-11-30: eight lines after every answer).
	for _, want := range []string{"Documents near the question:", "  src:docs billing.md", "You could ask:", "Not connected: GitHub, Jira, Confluence, Google Drive (atlas doctor says how to connect them)"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	if strings.Contains(text, "Not consulted") || strings.Contains(text, "To connect") {
		t.Errorf("the guidance of each source for a question about none:\n%s", text)
	}
	// A question about tickets is told how to connect what holds them, and the rest in one line.
	_, text = p.withText(guessing, "ask", "which ticket asked for the invoices to be retried")
	for _, want := range []string{"Not consulted, as it is not connected: Jira (issues)", `  To connect Jira, add a source with "adapter": "jira" to .atlas/config.json.`, "Not connected: GitHub, Confluence, Google Drive (atlas doctor says how to connect them)"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	if _, japanese := p.withText(guessing, "ask", "who retries the invoices", "--lang", "ja"); !strings.Contains(japanese, "未接続：GitHub、Jira、Confluence、Google Drive（atlas doctor で接続方法）") {
		t.Errorf("in Japanese:\n%s", japanese)
	}
	// The answer as text has no backquotes: a terminal does not draw them (the interviews of
	// 2026-11-30). The JSON keeps the sentence as it was written.
	_, answered := p.withText(agent.NewFakeExplainer(), "ask", "invoices")
	if !strings.Contains(answered, "Answer, inferred by") || strings.Contains(answered, "`") {
		t.Errorf("backquotes in the answer:\n%s", answered)
	}

	// An answer that is found makes no suggestion, and still says what was not consulted.
	_, found, _ := p.with(agent.NewFakeExplainer(), "ask", "invoices")
	if at(found, "found") != true || at(found, "suggestions") != nil || at(found, "notConnected") == nil {
		t.Errorf("an answer: %v", found)
	}
	if at(data, "suggestions.near") != true {
		t.Errorf("what is offered is near the question: %v", at(data, "suggestions"))
	}
	// A question nothing matches is offered nothing: no record unrelated to it, only where to
	// write what would answer it, and no heading with nothing under it (ADR 0173).
	_, nothing, _ := p.with(guessing, "ask", "zebracorn")
	if at(nothing, "suggestions.near") != false || len(at(nothing, "suggestions.documents").([]any))+len(at(nothing, "suggestions.rephrasings").([]any)) != 0 {
		t.Errorf("for a question nothing matches: %v", at(nothing, "suggestions"))
	}
	for _, lang := range []string{"en", "ja"} {
		_, text := p.withText(guessing, "--lang", lang, "ask", "zebracorn")
		for _, heading := range []string{"Records of the project to start from", "Documents to start from", "You could ask", "このプロジェクトの記録から始めるなら", "最初に読む文書", "こう聞くこともできます"} {
			if strings.Contains(text, heading) {
				t.Errorf("%s: %q is said of a question nothing matches:\n%s", lang, heading, text)
			}
		}
		if !strings.Contains(text, map[string]string{"en": "Nothing recorded is near the question.", "ja": "質問に近い記録はありません。"}[lang]) {
			t.Errorf("%s: not said where to write:\n%s", lang, text)
		}
	}
}

// doctor says which kinds of remote source are not connected and how to add one: what an answer
// points to in its one line.
func TestDoctorSaysHowToConnectWhatIsNotConnected(t *testing.T) {
	p := indexed(t, "")
	_, output, _ := doctorIn(t, p, nil, "en")
	if message, _ := at(checkNamed(output, "connectors"), "message").(string); !strings.HasPrefix(message, "Not connected: GitHub, Jira, Confluence, Google Drive. To connect one, add a source with the adapter \"github\"") {
		t.Errorf("connectors: %q", message)
	}
	_, _, text := doctorIn(t, p, nil, "ja")
	if !strings.Contains(text, "connectors  未接続：GitHub、Jira、Confluence、Google Drive。接続するには、.atlas/config.json の sources に adapter が \"github\"・\"jira\"・\"confluence\"・\"gdrive\" のソースを足します。") {
		t.Errorf("in Japanese:\n%s", text)
	}
}
