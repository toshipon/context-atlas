package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// A project whose records are written in English, with a document in Japanese whose kana say
// nothing of the question.
func searchAskProject(t *testing.T) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[
  {"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs","sections":true,"agentExtraction":true}]}`,
		"docs/adr/0001-search-across-languages.md", "# ADR 0001: Search across the two languages\n\n- Status: accepted\n\n## Decision\n\nSearch finds Japanese words where a record says English.\n",
		"docs/adr/0002-lines.md", "# ADR 0002: Lines of the drawing\n\n- Status: accepted\n\n## Decision\n\n線はまたいで引かない。なぜなら読みにくいのですから。\n",
		"docs/guide.md", "# Guide\n\n## 2. The flows, right after roughly how it is built\n\nInvoices are sent every night.\n",
	)
}

// Ask gathers its excerpts by the words of the question, as search does: a question in Japanese
// finds the record in English (ADR 0085).
func TestAskFindsByTheWordsOfAQuestionInJapanese(t *testing.T) {
	p := searchAskProject(t)
	p.with(nil, "index")
	_, data, _ := p.with(agent.NewFakeExplainer(), "ask", "なぜ検索は日本語と英語をまたいで探すのですか", "--dry-run")
	excerpts, _ := at(data, "excerpts").([]any)
	if len(excerpts) == 0 || at(excerpts[0], "path") != "adr/0001-search-across-languages.md" {
		t.Errorf("the excerpts: %v", excerpts)
	}
}

// What an answer that found nothing offers to ask is a whole question, about a record near
// enough to it; when nothing is, it says where to write what would answer it, and where a
// source is connected (ADR 0085).
func TestWhatToAskInsteadIsAWholeQuestionAboutWhatIsNear(t *testing.T) {
	p := searchAskProject(t)
	p.with(nil, "index")
	guessing := &agent.Fake{ID: "fake:guess", Answer: func(agent.Request) (string, error) {
		return `{"sentences":[{"text":"It is ` + "`kafka`" + `.","citations":[{"excerpt":"e1","start":1,"end":1}]}]}`, nil
	}}
	for _, question := range []string{"why does search find japanese words", "how are the vacation days approved"} {
		for _, lang := range []string{"en", "ja"} {
			_, data, _ := p.with(guessing, "--lang", lang, "ask", question)
			rephrasings, _ := at(data, "suggestions.rephrasings").([]any)
			for _, rephrasing := range rephrasings {
				said := rephrasing.(string)
				if strings.Contains(said, "right after") || strings.Contains(said, "2.") {
					t.Errorf("%s: a fragment of a heading is offered: %q", lang, said)
				}
				if lang == "ja" && !(strings.HasPrefix(said, "「") && strings.HasSuffix(said, "について教えてください。")) {
					t.Errorf("not a whole question in Japanese: %q", said)
				}
			}
		}
	}
	// One word of three is not near.
	_, far, _ := p.with(guessing, "ask", "how are the vacation days approved")
	if at(far, "suggestions.near") != false {
		t.Errorf("offered as near: %v", at(far, "suggestions"))
	}
	_, text := p.withText(guessing, "ask", "how are the vacation days approved")
	for _, want := range []string{
		"Nothing recorded is near the question. Writing the reason into a decision record (ADR) or a comment next to the setting would let it be answered.",
		"Not connected: GitHub, Jira, Confluence, Google Drive (atlas doctor says how to connect them)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	_, japanese := p.withText(guessing, "--lang", "ja", "ask", "how are the vacation days approved")
	for _, want := range []string{"理由を ADR（設計の記録）か設定のコメントに書くと答えられます。", "未接続：GitHub、Jira、Confluence、Google Drive（atlas doctor で接続方法）"} {
		if !strings.Contains(japanese, want) {
			t.Errorf("%q is not in\n%s", want, japanese)
		}
	}
	// Two words of three are.
	_, near, _ := p.with(guessing, "ask", "why does search find japanese words")
	if at(near, "suggestions.near") != true {
		t.Errorf("not offered as near: %v", at(near, "suggestions"))
	}
}

// Each sentence of an answer is apart from the next, after the marks of its citations: Japanese
// runs on after a full stop, and "[2]提案中" reads as one word (ADR 0085).
func TestTheSentencesOfAnAnswerAreApart(t *testing.T) {
	p := searchAskProject(t)
	p.with(nil, "index")
	twice := &agent.Fake{ID: "fake:two", Answer: func(agent.Request) (string, error) {
		return `{"sentences":[{"text":"検索は ` + "`Japanese`" + ` を探す。","citations":[{"excerpt":"e1","start":7,"end":7}]},{"text":"記録は ` + "`English`" + ` で書く。","citations":[{"excerpt":"e1","start":7,"end":7}]}]}`, nil
	}}
	_, text := p.withText(twice, "--lang", "ja", "ask", "search japanese english")
	if !strings.Contains(text, "を探す。 [1] 記録は") {
		t.Errorf("the sentences run on:\n%s", text)
	}
}

// The labels of a line of the quiz are said in Japanese: the levels, the gaps and why a question
// is asked (ADR 0085). An ID stays as it is.
func TestTheLabelsOfTheQuizInJapanese(t *testing.T) {
	for line, want := range map[string]string{
		"1. q:conflict-subject:fa9a  [new, rationale, difficulty 4]":    "1. q:conflict-subject:fa9a  [新しい問題、理由、難しさ 4]",
		"Question 2 of 10  [due, impact, difficulty 2]":                 "問題 2／10  [復習の時期、影響、難しさ 2]",
		"  unseen         recognition    component:a/api  (1 question)": "  まだ出題されていない  識別  component:a/api  （1 問）",
	} {
		if got := japaneseLine(line); got != want {
			t.Errorf("%q:\n got %q\nwant %q", line, got, want)
		}
	}
	if got := japaneseLine("recognition    0         0         0       0        52    52"); !strings.HasPrefix(got, "識別 ") || !strings.HasSuffix(got, " 52    52") {
		t.Errorf("a row of the levels: %q", got)
	}
}
