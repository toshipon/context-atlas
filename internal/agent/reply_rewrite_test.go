package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// answers is a provider that gives its answers in turn, the last one again when they run out.
func answers(texts ...string) *Fake {
	asked := 0
	return &Fake{ID: "fake:turns", Answer: func(Request) (string, error) {
		text := texts[min(asked, len(texts)-1)]
		asked++
		return text, nil
	}}
}

const (
	goodSentence = `{"text":"Invoices are sent by ` + "`invoice-mailer`" + `.","citations":[{"excerpt":"e1","start":4,"end":4,"quote":"sent by"}]}`
	// The body of a list whose quote its lines do not hold: dropped.
	badSentence = `{"text":"Admins cannot delete invoices.","citations":[{"excerpt":"e1","start":4,"end":4,"quote":"cannot delete"}]}`
	// What is left of the list when its body is dropped: a fragment.
	alsoSentence = `{"text":"The queue ` + "`billing-events`" + ` too.","citations":[{"excerpt":"e2","start":2,"end":2,"quote":"holds what the mailer reads"}]}`
	retryLimit   = `{"text":"The retry limit is 3.","citations":[{"excerpt":"e1","start":5,"end":5,"quote":"retry limit is 3"}]}`
)

// A sentence the check dropped is sent back once with why, and the answer written again is
// shown when it keeps more.
func TestAnAnswerWithADroppedSentenceIsWrittenAgainOnce(t *testing.T) {
	provider := answers(`{"sentences":[`+badSentence+`,`+alsoSentence+`]}`, `{"sentences":[`+goodSentence+`,`+retryLimit+`,`+alsoSentence+`]}`)
	reply, outcome := Answer(context.Background(), provider, Asked{Text: "What can admins not do?"}, replyExcerpts(), ExplainOptions{Language: "en"})
	if outcome.Why != "" || reply == nil || len(provider.Requests) != 2 {
		t.Fatalf("reply %+v, outcome %+v, %d requests", reply, outcome, len(provider.Requests))
	}
	again := provider.Requests[1].Prompt
	for _, want := range []string{rewriteHeading, "Admins cannot delete invoices.", "is not, character for character, in the lines it cites"} {
		if !strings.Contains(again, want) {
			t.Errorf("%q is not in the prompt asked again", want)
		}
	}
	// What the model wrote is data: the dropped sentence stands inside the data block only.
	block := again[strings.Index(again, query.DataOpen):strings.LastIndex(again, query.DataClose)]
	if !strings.Contains(block, "Admins cannot delete invoices.") || strings.Count(again, "Admins cannot delete invoices.") != 1 {
		t.Error("a dropped sentence is outside the data block")
	}
	if len(reply.Sentences) != 3 || reply.Partial || reply.Proposed != 3 {
		t.Errorf("kept %d of %d, partial %v", len(reply.Sentences), reply.Proposed, reply.Partial)
	}
}

// An answer that still loses a sentence after it was written again says that only a part of it
// could be checked; the better of the two is shown.
func TestAnAnswerThatStillLosesASentenceIsPartial(t *testing.T) {
	provider := answers(`{"sentences":[`+goodSentence+`,`+badSentence+`,`+alsoSentence+`]}`, `{"sentences":[`+badSentence+`,`+alsoSentence+`]}`)
	reply, _ := Answer(context.Background(), provider, Asked{Text: "What can admins not do?"}, replyExcerpts(), ExplainOptions{Language: "en"})
	if reply == nil || len(provider.Requests) != 2 || !reply.Found || !reply.Partial || len(reply.Sentences) != 2 {
		t.Fatalf("reply %+v, %d requests", reply, len(provider.Requests))
	}
	if got := jsonx.Stringify(reply.JSON(), 0); !strings.Contains(got, `"partial":true`) {
		t.Errorf("JSON %s", got)
	}
}

// An answer every sentence of which passes is not asked again.
func TestAnAnswerThatPassesIsAskedOnce(t *testing.T) {
	provider := answers(`{"sentences":[` + goodSentence + `]}`)
	reply, _ := Answer(context.Background(), provider, Asked{Text: "Who sends invoices?"}, replyExcerpts(), ExplainOptions{Language: "en"})
	if reply == nil || len(provider.Requests) != 1 || reply.Partial {
		t.Fatalf("reply %+v, %d requests", reply, len(provider.Requests))
	}
}

// Every sentence is asked to stand on its own, so that a sentence the check drops leaves no
// fragment behind.
func TestAnAnswerIsAskedForSentencesThatStandAlone(t *testing.T) {
	prompt := AnswerPrompt(Asked{Text: "q"}, replyExcerpts(), "ja")
	if !strings.Contains(prompt, "must make sense on its own") {
		t.Error("the prompt does not ask for sentences that stand alone")
	}
}

// What a document is, from its folders, its name and its headings: a study made before a
// decision is told apart from what was decided.
func TestTheKindOfADocument(t *testing.T) {
	for path, want := range map[string]string{
		"docs/事前調査/権限の比較.md":              KindResearch,
		"docs/research/auth-options.md":   KindResearch,
		"docs/設計/事前調査/キュー.md":             KindResearch,
		"docs/要件定義/権限.md":                 KindRequirement,
		"specs/requirements.md":           KindRequirement,
		"docs/設計/基本設計.md":                 KindDesign,
		"docs/adr/0003-queue.md":          KindDesign,
		"docs/運用/障害対応手順.md":               KindOperation,
		"runbooks/restart.md":             KindOperation,
		"README.md":                       "",
		"infra/env/prod/terraform.tfvars": "",
	} {
		if got := DocumentKind(path, ""); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	if got := DocumentKind("docs/notes.md", "ノート › 事前調査の結果"); got != KindResearch {
		t.Errorf("a heading: %q", got)
	}
}

// The model is told what each excerpt's document is, and that a study recommends rather than
// decides; an answer says it of each citation.
func TestAnAnswerSaysWhatTheDocumentOfACitationIs(t *testing.T) {
	excerpts := replyExcerpts()
	excerpts[0].Path = "docs/事前調査/billing.md"
	prompt := AnswerPrompt(Asked{Text: "q"}, excerpts, "en")
	if !strings.Contains(prompt, `"kind":"research"`) || !strings.Contains(prompt, "a study made before a decision") {
		t.Error("the prompt does not say what the documents are")
	}
	reply, _ := Answer(context.Background(), answers(`{"sentences":[`+goodSentence+`]}`), Asked{Text: "q"}, excerpts, ExplainOptions{Language: "en"})
	if got := jsonx.Stringify(reply.JSON(), 0); !strings.Contains(got, `"kind":"research"`) {
		t.Errorf("JSON %s", got)
	}
}
