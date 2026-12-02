package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A page of the wiki (ADR 0039) is prose under headings. Each sentence passes the check every
// explanation passes and keeps the heading of its section and the place of its paragraph; a
// sentence about a document is not shown.
func TestAPageOfTheWikiIsCheckedSentenceBySentence(t *testing.T) {
	answer := `{"sections":[` +
		`{"heading":"注文の流れ","paragraphs":[` +
		`{"sentences":[{"text":"` + "`api`" + ` は注文を検証してキュー ` + "`orders`" + ` に送る。","citations":[{"excerpt":"e1","start":12,"end":12}]},` +
		`{"text":"` + "`worker`" + ` が受け取る。","citations":[{"excerpt":"e1","start":12,"end":12}]}]},` +
		`{"sentences":[{"text":"この文書は ` + "`orders`" + ` を定めている。","citations":[{"excerpt":"e1","start":12,"end":12}]}]}]},` +
		`{"heading":"ログ","paragraphs":[{"sentences":[{"text":"本番のログは 90 日以上残す。","citations":[{"excerpt":"e2","start":3,"end":3,"quote":"本番のログは 90 日以上保持する"}]}]}]}]}`
	provider := &Fake{ID: "fake:wiki", Answer: func(Request) (string, error) { return answer, nil }}
	task := ExplanationTask{Kind: ExplainWikiPage, Subject: "overview", Title: "概要"}
	explanation, outcome := Explain(context.Background(), provider, task, excerptsForTest(), ExplainOptions{Language: "ja"})
	if outcome.Why != "" || explanation == nil {
		t.Fatalf("%+v", outcome)
	}
	var got []string
	for _, sentence := range explanation.Sentences {
		got = append(got, sentence.Heading+"/"+string(rune('0'+sentence.Paragraph))+"/"+sentence.Text)
	}
	want := []string{"注文の流れ/1/`api` は注文を検証してキュー `orders` に送る。", "ログ/1/本番のログは 90 日以上残す。"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("kept %q, want %q", got, want)
	}
	if explanation.Proposed != 4 || explanation.Dropped[DroppedTermNotCited] != 1 || explanation.Dropped[DroppedAboutDocuments] != 1 {
		t.Errorf("proposed %d, dropped %v", explanation.Proposed, explanation.Dropped)
	}
	// What is kept is read back as it was written.
	read := ParseExplanations(ExplanationsFile([]*Explanation{explanation}, nil))
	if len(read) != 1 || len(read[0].Sentences) != 2 || read[0].Sentences[1].Heading != "ログ" || read[0].Sentences[1].Paragraph != 1 {
		t.Errorf("read back: %+v", read)
	}
}

func TestThePromptOfAPageOfTheWikiAsksForProse(t *testing.T) {
	prompt := ExplanationPrompt(ExplanationTask{Kind: ExplainWikiSection, Subject: "flow:x", Title: "申込の流れ",
		Facts: jsonx.Object{
			{Key: "focus", Value: "how this flow goes"},
			{Key: "topics", Value: []any{
				jsonx.Object{{Key: "id", Value: "purpose"}, {Key: "status", Value: "covered"}},
				jsonx.Object{{Key: "id", Value: "rationale"}, {Key: "status", Value: "missing"}},
			}},
		}}, excerptsForTest(), "ja")
	for _, want := range []string{`"sections":[{"heading"`, "paragraphs", "Never write that a document", "give an example from the excerpts",
		"facts.topics", "reason is not recorded", "up to 30 sentences"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
	// Topic coverage replaces a rigid "2 to 4 sentences per paragraph" budget as the main ask.
	if strings.Contains(prompt, "2 to 4 sentences") && !strings.Contains(prompt, "facts.topics") {
		t.Error("the prompt still leads with a rigid sentence budget instead of topics")
	}
	if !IsWiki(ExplainWikiPage) || !IsWiki(ExplainWikiSection) || IsWiki(ExplainProject) {
		t.Error("the kinds of the wiki")
	}
}

// A component is asked for purpose, responsibilities, dependencies, implementation and
// rationale, and to say when rationale is missing rather than invent it.
func TestThePromptOfAComponentAsksForTopicCoverage(t *testing.T) {
	prompt := ExplanationPrompt(ExplanationTask{Kind: ExplainComponent, Subject: "api", Title: "api",
		Facts: jsonx.Object{
			{Key: "topics", Value: []any{
				jsonx.Object{{Key: "id", Value: "purpose"}, {Key: "status", Value: "covered"}},
				jsonx.Object{{Key: "id", Value: "rationale"}, {Key: "status", Value: "missing"}},
			}},
		}}, excerptsForTest(), "en")
	for _, want := range []string{"purpose", "responsibilities", "depends", "rationale", "not recorded"} {
		if !strings.Contains(strings.ToLower(prompt), strings.ToLower(want)) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
}

// An answer in the form of the other explanations is not a page of the wiki: asked again, and
// dropped when it is still not one.
func TestAPageOfTheWikiInAnotherFormIsAskedAgain(t *testing.T) {
	provider := &Fake{ID: "fake:flat", Answer: func(Request) (string, error) { return `{"sentences":[]}`, nil }}
	_, outcome := Explain(context.Background(), provider, ExplanationTask{Kind: ExplainWikiPage, Subject: "overview"}, excerptsForTest(), ExplainOptions{Language: "en"})
	if outcome.Why != "invalid_response" || len(outcome.Attempts) != 2 {
		t.Errorf("%+v", outcome)
	}
}

// The fake writes a page whose sentences are the lines it was shown, and three that the check
// drops.
func TestTheFakeWritesAPageOfTheWiki(t *testing.T) {
	task := ExplanationTask{Kind: ExplainWikiPage, Subject: "overview", Title: "概要"}
	explanation, outcome := Explain(context.Background(), NewFakeExplainer(), task, excerptsForTest(), ExplainOptions{Language: "ja"})
	if outcome.Why != "" || explanation == nil || len(explanation.Sentences) == 0 {
		t.Fatalf("%+v %+v", outcome, explanation)
	}
	if explanation.Proposed-len(explanation.Sentences) != 3 || explanation.Sentences[0].Heading != "注文の受付" {
		t.Errorf("%+v", explanation)
	}
}
