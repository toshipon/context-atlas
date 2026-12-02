package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/query"
)

// shownWhileWritten keeps the sentences an answer hands over while it is being written.
type shownWhileWritten struct {
	texts, shown []string
}

func (s *shownWhileWritten) checked(sentence Sentence, shown string) {
	s.texts = append(s.texts, sentence.Text)
	s.shown = append(s.shown, shown)
}

// A sentence is handed over as soon as the model has written it and the check kept it, before
// the answer ends (ADR 0052); one the check drops never is.
func TestTheSentencesOfAnAnswerAreHandedOverAsTheyAreChecked(t *testing.T) {
	provider := answers(`Here it is: {"sentences":[` + goodSentence + `,` + badSentence + `,` + retryLimit + `]}`)
	provider.Pieces = 7
	var seen shownWhileWritten
	var atFirst int
	reply, outcome := Answer(context.Background(), provider, Asked{Text: "Who sends invoices?"}, replyExcerpts(), ExplainOptions{Language: "en", Checked: func(sentence Sentence, shown string) {
		if len(seen.texts) == 0 {
			atFirst = provider.Written()
		}
		seen.checked(sentence, shown)
	}})
	if outcome.Why != "" || reply == nil {
		t.Fatalf("no reply: %+v", outcome)
	}
	if strings.Join(seen.texts, "|") != "Invoices are sent by `invoice-mailer`.|The retry limit is 3." {
		t.Fatalf("handed over %q", seen.texts)
	}
	// The first sentence was handed over before the model had written the second.
	if whole := len(provider.Requests[0].Prompt); atFirst == 0 || atFirst > len(`Here it is: {"sentences":[`+goodSentence+`,`)+7 {
		t.Errorf("the first sentence was handed over after %d bytes of the answer (prompt %d)", atFirst, whole)
	}
	// Written again, the dropped sentence is dropped again: nothing more is handed over.
	if len(reply.Sentences) != 2 || !reply.Partial || len(seen.texts) != 2 {
		t.Errorf("kept %d sentences in the end, partial %v", len(reply.Sentences), reply.Partial)
	}
}

// What a reader is shown of a sentence handed over says its subject once, as the whole answer
// does (ADR 0051).
func TestASentenceHandedOverIsShownAsTheWholeAnswerShowsIt(t *testing.T) {
	first := `{"text":"The retry limit is 3.","citations":[{"excerpt":"e1","start":5,"end":5,"quote":"retry limit is 3"}]}`
	second := `{"text":"The retry limit is set in ` + "`invoice-mailer`" + `.","citations":[{"excerpt":"e1","start":4,"end":5,"quote":"retry limit is 3"}]}`
	provider := answers(`{"sentences":[` + first + `,` + second + `]}`)
	provider.Pieces = 5
	var seen shownWhileWritten
	reply, _ := Answer(context.Background(), provider, Asked{Text: "q"}, replyExcerpts(), ExplainOptions{Language: "en", Checked: seen.checked})
	if len(seen.shown) != 2 || seen.shown[1] != "It is set in `invoice-mailer`." {
		t.Fatalf("shown %q", seen.shown)
	}
	if got := ShownSentences([]string{reply.Sentences[0].Text, reply.Sentences[1].Text}); got[1] != seen.shown[1] {
		t.Errorf("the answer shows %q, the stream %q", got[1], seen.shown[1])
	}
}

// Only the sentences the check dropped are written again (ADR 0052): the model is told the ones
// that were kept, which stay as they were, and what it writes again is added after them.
func TestOnlyTheDroppedSentencesAreWrittenAgain(t *testing.T) {
	provider := answers(`{"sentences":[`+badSentence+`,`+alsoSentence+`]}`, `{"sentences":[`+goodSentence+`,`+retryLimit+`]}`)
	provider.Pieces = 9
	var seen shownWhileWritten
	reply, outcome := Answer(context.Background(), provider, Asked{Text: "What can admins not do?"}, replyExcerpts(), ExplainOptions{Language: "en", Checked: seen.checked})
	if outcome.Why != "" || reply == nil || len(provider.Requests) != 2 {
		t.Fatalf("reply %+v, outcome %+v, %d requests", reply, outcome, len(provider.Requests))
	}
	again := provider.Requests[1].Prompt
	block := again[strings.Index(again, query.DataOpen):strings.LastIndex(again, query.DataClose)]
	if !strings.Contains(block, `"kept"`) || !strings.Contains(block, "billing-events") {
		t.Error("the prompt asked again does not hold, as data, the sentences that were kept")
	}
	if !strings.Contains(again, "Write again only the sentences listed in `dropped`") {
		t.Error("the prompt asked again asks for the whole answer")
	}
	var texts []string
	for _, sentence := range reply.Sentences {
		texts = append(texts, sentence.Text)
	}
	want := "The queue `billing-events` too.|Invoices are sent by `invoice-mailer`.|The retry limit is 3."
	if strings.Join(texts, "|") != want || strings.Join(seen.texts, "|") != want {
		t.Errorf("kept %q, handed over %q", texts, seen.texts)
	}
	if reply.Proposed != 3 || reply.Partial {
		t.Errorf("proposed %d, partial %v", reply.Proposed, reply.Partial)
	}
}

// A sentence written again that repeats one that was kept is not shown twice.
func TestASentenceWrittenAgainThatRepeatsOneKeptIsNotShownTwice(t *testing.T) {
	provider := answers(`{"sentences":[`+goodSentence+`,`+badSentence+`]}`, `{"sentences":[`+goodSentence+`,`+retryLimit+`]}`)
	reply, _ := Answer(context.Background(), provider, Asked{Text: "q"}, replyExcerpts(), ExplainOptions{Language: "en"})
	if reply == nil || len(reply.Sentences) != 2 || reply.Sentences[1].Text != "The retry limit is 3." {
		t.Fatalf("reply %+v", reply)
	}
}

// What the check drops most is a sentence that names its document, a file or a decision record,
// by a name or a number its cited lines do not hold: the path of an excerpt is not one of its
// lines. The model is told so before it writes, so that the answer is not written twice
// (ADR 0052).
func TestTheModelIsToldThatTheNameOfADocumentIsNotInItsLines(t *testing.T) {
	prompt := AnswerPrompt(Asked{Text: "q"}, replyExcerpts(), "ja")
	for _, want := range []string{"`path` and `of` of an excerpt are not among its lines", "cite also the line that holds it"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not say %q", want)
		}
	}
}
