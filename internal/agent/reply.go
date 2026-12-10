package agent

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
)

// ---------------------------------------------------------------------------------------------
// Answers to a question (ADR 0048)
//
// A question is answered as an explanation is written: a model is shown the excerpts retrieval
// found and the conversation so far, and a sentence of its answer is kept only when the check of
// VerifySentences finds what it quotes in the lines it cites. When there is nothing to show it,
// or nothing it wrote passes, no record answers the question. An answer is an inference, never
// a record and never evidence, and nothing of it is kept.
// ---------------------------------------------------------------------------------------------

// TaskAnswer is what a provider is asked for an answer to a question.
const TaskAnswer = "answer"

const (
	// Excerpts a question is answered from, at most.
	MaxAnswerExcerpts = 12
	// Turns before a question that its prompt holds, at most.
	MaxAnswerTurns = 4
	// The longest question.
	MaxQuestionCharacters = 1_000
)

// Turn is a question asked before, and the sentences of its answer that were kept.
type Turn struct {
	Question  string
	Sentences []string
}

// Asked is a question and the conversation it is asked in.
type Asked struct {
	Text    string
	History []Turn
	// What the records say of the entities retrieval walked: names, types, statuses. No text
	// of a document.
	Facts jsonx.Object
	// The names of records the question holds whole (ADR 0098): an answer is shown only when
	// what it cites names every one of them.
	Subjects []string
	// Whether a record of the facts is a decision another supersedes (`replacedBy`): the model
	// is then told that it is not the rule now (ADR 0187).
	Replaced bool
}

// ReplacedRule is the rule a prompt holds when a record of its facts is a decision another
// supersedes (ADR 0187).
const ReplacedRule = "A record of `facts` with `replacedBy` is a decision that another supersedes: it is not the rule now. Do not answer with what it decided as the rule; say that it was replaced, and by which record (`current`)."

// Reply is what became of a question after the check.
type Reply struct {
	Question, Language, Provider string
	// False when no record answers the question: nothing was found to show a model, or nothing
	// it wrote passed the check.
	Found     bool
	Sentences []Sentence
	// Sentences proposed, and those dropped by why.
	Proposed int
	Dropped  map[string]int
	// True when a sentence was dropped even after the answer was written again: only a part of
	// what the model wrote could be checked.
	Partial bool
	// True when excerpts were sent and no sentence written from them passed the check: nothing
	// could be checked, which is not the same as no record (ADR 0051).
	Unverified bool
	// What the document of each excerpt is (DocumentKind), by evidence ID, where it is known.
	Kinds map[string]string
	// The subjects of the question that nothing the answer cites names, when the answer was not
	// shown for it (ADR 0098).
	OffSubject []string
}

// ReplyNotice travels with every answer.
const ReplyNotice = "Written by a model from the excerpts each sentence cites, and shown only where a check found what the sentence quotes in those lines. An inference, not a record."

var answerRules = []string{
	"Answer the question in `question` from the excerpts only, in at most " + "6 sentences. Each sentence says one thing.",
	"If the excerpts do not answer the question, answer an empty list. Do not answer from what you know of other systems.",
	"`conversation` holds the questions asked before and what was answered; use it to understand the question. It is not evidence: cite an excerpt for every sentence.",
	"Every number, identifier and term in backticks a sentence writes must be in the lines it cites. The `path` and `of` of an excerpt are not among its lines: to name a document, a file or a decision record (`ADR 0002`, `main.tf`), cite also the line that holds it, such as its title, or leave the name out.",
	"Every sentence must make sense on its own, as if the others were left out: a sentence that cannot be checked is removed. Do not begin a sentence with \"also\", \"too\" or も, and do not refer back to another sentence; when you list things, name what the list is of in each sentence.",
	"Make the thing the lines are about the subject of a sentence, never the heading of the section they stand under: not \"Context says\" or \"Decision は\", but what the decision or the setting is.",
	"An excerpt's `kind` says what its document is, read from its folders, its name and its headings: `research` is a study made before a decision, and what it recommends may not have been decided; `requirement`, `design` and `operation` are documents of the system as it is specified, designed and run. Prefer what a `requirement` or a `design` says. When a sentence rests on a `research` excerpt, say that the study says it (\"the preliminary study recommends\"), never that the system does it.",
}

// AnswerPrompt is what a model is asked for a question.
func AnswerPrompt(asked Asked, excerpts []Excerpt, language string) string {
	return answerPrompt(asked, excerpts, language, nil, nil)
}

// answerPrompt is the prompt of a question; with dropped sentences, the prompt that asks for
// them again, which holds them and the sentences that were kept, as all a model wrote, inside
// the data block.
func answerPrompt(asked Asked, excerpts []Excerpt, language string, dropped [][2]string, kept []string) string {
	parts := []string{
		"# Context Atlas: answer a question about a project",
		"",
		"Someone is asking about this project. Answer them from the lines of its documents in the data.",
		"Write in " + languageNames[language] + ". Keep the quoted terms as the excerpts write them.",
		"",
		dataRule,
		"",
		"Rules:",
	}
	rules := append(append([]string{}, answerRules...), explanationRules[1:]...)
	if asked.Replaced {
		rules = append(rules, ReplacedRule)
	}
	parts = append(parts, numbered(rules)...)
	history := asked.History[max(0, len(asked.History)-MaxAnswerTurns):]
	conversation := make([]any, len(history))
	for i, turn := range history {
		said := make([]any, len(turn.Sentences))
		for n, sentence := range turn.Sentences {
			said[n] = sentence
		}
		conversation[i] = jsonx.Object{{Key: "question", Value: turn.Question}, {Key: "answer", Value: said}}
	}
	facts := asked.Facts
	if facts == nil {
		facts = jsonx.Object{}
	}
	data := jsonx.Object{
		{Key: "task", Value: jsonx.Object{{Key: "kind", Value: TaskAnswer}}},
		{Key: "question", Value: asked.Text},
		{Key: "conversation", Value: conversation},
		{Key: "facts", Value: facts},
		{Key: "excerpts", Value: excerptsJSON(excerpts)},
	}
	if dropped != nil {
		listed := make([]any, len(dropped))
		for i, sentence := range dropped {
			listed[i] = jsonx.Object{{Key: "sentence", Value: sentence[0]}, {Key: "why", Value: sentence[1]}}
		}
		said := make([]any, len(kept))
		for i, sentence := range kept {
			said[i] = sentence
		}
		data = append(data, jsonx.Member{Key: "kept", Value: said}, jsonx.Member{Key: "dropped", Value: listed})
	}
	parts = append(parts,
		"",
		"Answer with one JSON object and nothing else, in this form:",
		`{"sentences":[{"text":"...","citations":[{"excerpt":"e1","start":3,"end":5,"quote":"..."}]}]}`,
		"",
		query.DataBlock(data),
		"",
		"The data ends here.",
	)
	if dropped != nil {
		parts = append(parts, "", rewriteHeading, "", rewriteInstruction)
	}
	return strings.Join(parts, "\n") + "\n"
}

// excerptsJSON is the excerpts as a prompt lists them.
func excerptsJSON(excerpts []Excerpt) []any {
	listed := make([]any, len(excerpts))
	for i, excerpt := range excerpts {
		lines := make([]any, len(excerpt.Lines))
		for n, line := range excerpt.Lines {
			lines[n] = jsonx.Object{{Key: "n", Value: excerpt.Start + n}, {Key: "text", Value: line}}
		}
		listed[i] = jsonx.Object{
			{Key: "id", Value: excerpt.ID},
			{Key: "sourceId", Value: excerpt.SourceID},
			{Key: "path", Value: excerpt.Path},
			{Key: "of", Value: excerpt.Label},
		}
		if kind := DocumentKind(excerpt.Path, excerpt.Label); kind != "" {
			listed[i] = append(listed[i].(jsonx.Object), jsonx.Member{Key: "kind", Value: kind})
		}
		listed[i] = append(listed[i].(jsonx.Object), jsonx.Member{Key: "lines", Value: lines})
	}
	return listed
}

// rewriteHeading opens what is added to the prompt of an answer that lost a sentence to the check.
const rewriteHeading = "# Some of your sentences could not be checked"

// Why a sentence was dropped, as the model is told it.
var droppedWhy = map[string]string{
	DroppedNoCitation:        "it cites no excerpt",
	DroppedUnknownExcerpt:    "it cites an excerpt that is not in the data",
	DroppedOutsideExcerpt:    "it cites lines outside the excerpt",
	DroppedNoQuotedTerm:      "it has no quote and no term in backticks",
	DroppedTermNotCited:      "a term in backticks is not in the lines it cites",
	DroppedNumberNotCited:    "a number is not in the lines it cites",
	DroppedIdentifierMissing: "an identifier is not in the lines it cites",
	DroppedQuoteNotCited:     "its quote is not, character for character, in the lines it cites",
	DroppedPathNotCited:      "it says a path between two names that no one citation names together",
}

// droppedSentences are the sentences of an answer the check drops, each with why.
func droppedSentences(answer jsonx.Object, excerpts []Excerpt) [][2]string {
	listed, _ := answer.Get("sentences")
	var out [][2]string
	for _, item := range listed.([]any) {
		kept, _, dropped := VerifySentences(jsonx.Object{{Key: "sentences", Value: []any{item}}}, excerpts)
		if len(kept) > 0 {
			continue
		}
		for reason := range dropped {
			out = append(out, [2]string{text(item.(jsonx.Object), "text"), droppedWhy[reason]})
		}
	}
	return out
}

// rewriteInstruction is how an answer that lost sentences is asked for again.
const rewriteInstruction = "`dropped` in the data lists sentences of your answer that the check removed, each with `why`; `kept` lists the sentences of it that passed, which are shown as they are. Write again only the sentences listed in `dropped`, in the same form: correct each so that its quote is copied exactly from the lines it cites and every term, identifier and number it writes is in them, or leave it out. Do not repeat a sentence of `kept`. Every sentence must make sense on its own."

// watcher hands over each sentence of an answer that the check keeps while the answer is being
// written (ExplainOptions.Checked), once, in the order the answer will hold it.
type watcher struct {
	excerpts []Excerpt
	checked  func(Sentence, string)
	// What the question names, and the sentences held until what they cite names it all
	// (ADR 0098).
	subjects []string
	held     []Sentence
	named    bool
	// The whole sentences of the answer being written that were looked at, and the text of
	// every sentence handed over.
	seen   int
	handed []string
}

// generate asks the provider, streaming when someone waits for the sentences and the provider
// can.
func (w *watcher) generate(ctx context.Context, provider Provider, timeout time.Duration, request Request) (string, error) {
	streamer, streams := provider.(Streamer)
	if w.checked == nil || !streams {
		return generate(ctx, provider, timeout, request)
	}
	w.seen = 0
	return generateStreamed(ctx, streamer, timeout, request, w.look)
}

// look checks the sentences written so far that it has not looked at.
func (w *watcher) look(sofar string) {
	written := wholeSentences(sofar)
	for ; w.seen < len(written); w.seen++ {
		kept, _, _ := VerifySentences(jsonx.Object{{Key: "sentences", Value: []any{written[w.seen]}}}, w.excerpts)
		if len(kept) == 0 || slices.Contains(w.handed, kept[0].Text) {
			continue
		}
		w.handed = append(w.handed, kept[0].Text)
		w.held = append(w.held, kept[0])
		if !w.named && len(Unnamed(w.subjects, w.held, w.excerpts)) > 0 {
			continue
		}
		w.named = true
		for _, sentence := range w.held {
			texts := w.handed[:slices.Index(w.handed, sentence.Text)+1]
			shown := ShownSentences(texts)
			w.checked(withWholeQuotes([]Sentence{sentence}, w.excerpts)[0], shown[len(shown)-1])
		}
		w.held = nil
	}
}

// Unnamed are the subjects that no excerpt a sentence cites names, in its cited lines or its
// path; compared as the check compares terms, without spaces and without regard to case.
func Unnamed(subjects []string, sentences []Sentence, excerpts []Excerpt) []string {
	byID := map[string]*Excerpt{}
	for i := range excerpts {
		byID[excerpts[i].EvidenceID] = &excerpts[i]
	}
	var cited strings.Builder
	for _, sentence := range sentences {
		for _, citation := range sentence.Citations {
			excerpt := byID[citation.EvidenceID]
			if excerpt == nil {
				continue
			}
			cited.WriteString(unspacedLower(excerpt.Path) + "\n")
			for number := max(citation.Start, excerpt.Start); number <= min(citation.End, excerpt.End); number++ {
				cited.WriteString(unspacedLower(excerpt.Lines[number-excerpt.Start]) + "\n")
			}
		}
	}
	out := []string{}
	for _, subject := range subjects {
		if !strings.Contains(cited.String(), unspacedLower(subject)) {
			out = append(out, subject)
		}
	}
	return out
}

func unspacedLower(text string) string {
	return strings.Join(strings.Fields(jstext.ToLower(text)), "")
}

// wholeSentences are the sentences of an answer being written that are whole so far, each in
// the form of a sentence; one that is not stands for nothing, so that the count of them stays
// the position in the list.
func wholeSentences(sofar string) []any {
	key := strings.Index(sofar, `"sentences"`)
	if key < 0 {
		return nil
	}
	open := strings.IndexByte(sofar[key:], '[')
	if open < 0 {
		return nil
	}
	var out []any
	for at := key + open + 1; at < len(sofar); {
		switch sofar[at] {
		case ' ', '\n', '\r', '\t', ',':
			at++
			continue
		case '{':
			end := objectEnd(sofar, at)
			if end < 0 {
				return out
			}
			parsed, err := jsonx.Parse(sofar[at:end])
			valid, issues := schema.Parse(sentenceSchema, parsed)
			if err != nil || len(issues) > 0 {
				valid = jsonx.Object{{Key: "text", Value: ""}, {Key: "citations", Value: []any{}}}
			}
			out = append(out, valid)
			at = end
		default:
			return out
		}
	}
	return out
}

// Answer asks a model for the answer to a question, from the excerpts, and checks every sentence
// of it. With no excerpt, nothing is asked: no record answers the question. An answer that
// cannot be used is asked for once more, as an explanation is.
func Answer(ctx context.Context, provider Provider, asked Asked, excerpts []Excerpt, options ExplainOptions) (*Reply, Outcome) {
	if why := Refusal(provider, options.AllowNetwork); why != "" {
		return nil, Outcome{Why: why}
	}
	reply := &Reply{Question: asked.Text, Language: options.Language, Provider: provider.ProviderID(), Sentences: []Sentence{}, Dropped: map[string]int{}}
	if len(excerpts) == 0 {
		return reply, Outcome{}
	}
	watching := &watcher{excerpts: excerpts, checked: options.Checked, subjects: asked.Subjects}
	var outcome Outcome
	var answer jsonx.Object
	for attempt := 0; attempt < 2; attempt++ {
		prompt := AnswerPrompt(asked, excerpts, options.Language)
		if attempt > 0 && outcome.Why == "invalid_response" {
			prompt = retryPrompt(prompt, outcome.Reason)
		}
		text, err := watching.generate(ctx, provider, options.Timeout, Request{Task: TaskAnswer, Prompt: prompt, MaxOutputCharacters: maxExplanationAnswer})
		if err != nil {
			detail := providerDetail(err)
			outcome.Attempts = append(outcome.Attempts, Attempt{Prompt: prompt, Reason: detail, Error: err.Error()})
			outcome.Why, outcome.Reason = "provider_error", detail
			continue
		}
		var reason string
		answer, reason = ParseAnswer(text, maxExplanationAnswer, explanationSchema)
		outcome.Attempts = append(outcome.Attempts, Attempt{Prompt: prompt, Answer: text, Answered: true, Reason: reason})
		if reason == "" {
			outcome.Why, outcome.Reason = "", ""
			break
		}
		outcome.Why, outcome.Reason = "invalid_response", reason
	}
	if outcome.Why != "" {
		return nil, outcome
	}
	reply.Sentences, reply.Proposed, reply.Dropped = VerifySentences(answer, excerpts)
	// A sentence the check dropped is written again once, told why, and only it: the sentences
	// that passed stay as they are, and what passes of those written again is added after them
	// (ADR 0050, 0052).
	if dropped := droppedSentences(answer, excerpts); len(dropped) > 0 {
		kept := make([]string, len(reply.Sentences))
		for i, sentence := range reply.Sentences {
			kept[i] = sentence.Text
		}
		prompt := answerPrompt(asked, excerpts, options.Language, dropped, kept)
		text, err := watching.generate(ctx, provider, options.Timeout, Request{Task: TaskAnswer, Prompt: prompt, MaxOutputCharacters: maxExplanationAnswer})
		attempt := Attempt{Prompt: prompt}
		if err == nil {
			again, reason := ParseAnswer(text, maxExplanationAnswer, explanationSchema)
			attempt.Answer, attempt.Answered, attempt.Reason = text, true, reason
			if reason == "" {
				written, proposed, lost := VerifySentences(again, excerpts)
				// What was kept, and what was proposed again but for the repeats of it.
				reply.Proposed = len(kept) + proposed
				for _, sentence := range written {
					if slices.Contains(kept, sentence.Text) {
						reply.Proposed--
						continue
					}
					kept = append(kept, sentence.Text)
					reply.Sentences = append(reply.Sentences, sentence)
				}
				reply.Dropped = lost
			}
		}
		outcome.Attempts = append(outcome.Attempts, attempt)
	}
	reply.Sentences = withWholeQuotes(reply.Sentences, excerpts)
	reply.Found = len(reply.Sentences) > 0
	reply.Partial = reply.Found && count(reply.Dropped) > 0
	reply.Unverified = !reply.Found && count(reply.Dropped) > 0
	reply.Kinds = kindsOf(excerpts)
	// An answer that does not cite what was asked is not shown, however well its lines hold
	// what it says (ADR 0098).
	if unnamed := Unnamed(asked.Subjects, reply.Sentences, excerpts); reply.Found && len(unnamed) > 0 {
		reply.Sentences, reply.OffSubject = []Sentence{}, unnamed
		reply.Found, reply.Partial, reply.Unverified = false, false, false
	}
	return reply, outcome
}

// kindsOf is what the document of each excerpt is, by evidence ID, where it is known.
func kindsOf(excerpts []Excerpt) map[string]string {
	kinds := map[string]string{}
	for _, excerpt := range excerpts {
		if kind := DocumentKind(excerpt.Path, excerpt.Label); kind != "" {
			kinds[excerpt.EvidenceID] = kind
		}
	}
	return kinds
}

// SentenceJSON is a sentence handed over before its answer ended (ExplainOptions.Checked) as the
// answer will give it: its citations, what their documents are, and how it is shown.
func SentenceJSON(sentence Sentence, shown string, excerpts []Excerpt) jsonx.Object {
	reply := &Reply{Sentences: []Sentence{sentence}, Kinds: kindsOf(excerpts)}
	out := reply.sentencesJSON()[0].(jsonx.Object)
	if shown != sentence.Text {
		out = append(out, jsonx.Member{Key: "shown", Value: shown})
	}
	return out
}

func count(dropped map[string]int) int {
	total := 0
	for _, n := range dropped {
		total += n
	}
	return total
}

// JSON is the answer as `atlas ask --json` and the server give it.
func (r *Reply) JSON() jsonx.Object {
	out := jsonx.Object{
		{Key: "question", Value: r.Question},
		{Key: "found", Value: r.Found},
		{Key: "status", Value: core.Inference},
		{Key: "generatedBy", Value: jsonx.Object{{Key: "kind", Value: "agent"}, {Key: "id", Value: r.Provider}}},
		{Key: "language", Value: r.Language},
		{Key: "sentences", Value: r.sentencesJSON()},
		{Key: "proposed", Value: r.Proposed},
		{Key: "dropped", Value: droppedJSON(r.Dropped)},
		{Key: "partial", Value: r.Partial},
		{Key: "unverified", Value: r.Unverified},
		{Key: "notice", Value: ReplyNotice},
	}
	if len(r.OffSubject) > 0 {
		out = append(out, jsonx.Member{Key: "offSubject", Value: r.OffSubject})
	}
	return out
}

// sentencesJSON is the sentences as an explanation gives them, each citation with what its
// document is where it is known.
func (r *Reply) sentencesJSON() []any {
	out := sentencesJSON(r.Sentences)
	texts := make([]string, len(r.Sentences))
	for i, sentence := range r.Sentences {
		texts[i] = sentence.Text
	}
	shown := ShownSentences(texts)
	for i := range out {
		if shown[i] != texts[i] {
			out[i] = append(out[i].(jsonx.Object), jsonx.Member{Key: "shown", Value: shown[i]})
		}
	}
	for _, sentence := range out {
		citations, _ := sentence.(jsonx.Object).Get("citations")
		for n, citation := range citations.([]any) {
			id, _ := citation.(jsonx.Object).Get("evidenceId")
			if kind := r.Kinds[id.(string)]; kind != "" {
				citations.([]any)[n] = append(citation.(jsonx.Object), jsonx.Member{Key: "kind", Value: kind})
			}
		}
	}
	return out
}

// Turn is the answer as the next question of its conversation is given it.
func (r *Reply) Turn() Turn {
	said := make([]string, len(r.Sentences))
	for i, sentence := range r.Sentences {
		said[i] = sentence.Text
	}
	return Turn{Question: r.Question, Sentences: said}
}

// Where a sentence says what it is about: a Japanese topic before は, or an English subject
// before its verb.
var (
	japaneseTopic  = regexp.MustCompile("^([^。、`]{2,40}?)は、?")
	englishSubject = regexp.MustCompile("^((?:The|This|That|These|Those) [^,.;`]{1,60}?) (is|are|was|were|has|have|runs|sends|uses|reads|writes|keeps|stores|calls|starts|stops|retries|can|cannot|must|should|does|recommends|will) ")
)

// ShownSentences is the sentences of an answer as a reader is shown them (ADR 0051). Each was
// written to stand on its own so that it could be checked alone; read one after another, a
// subject said again in every sentence is said once: a Japanese topic the sentence before has
// is left out, and an English subject the sentence before has becomes "It" or "They". Nothing
// else of a sentence changes, and no word is added that a sentence did not say but a pronoun.
func ShownSentences(texts []string) []string {
	shown := make([]string, len(texts))
	previous := ""
	for i, text := range texts {
		shown[i] = text
		subject := ""
		if found := japaneseTopic.FindStringSubmatch(text); found != nil {
			subject = "ja:" + found[1]
			if subject == previous && len(text) > len(found[0]) {
				shown[i] = text[len(found[0]):]
			}
		} else if found := englishSubject.FindStringSubmatch(text); found != nil {
			subject = "en:" + found[1]
			if subject == previous {
				pronoun := "It"
				if found[2] == "are" || found[2] == "were" || found[2] == "have" {
					pronoun = "They"
				}
				shown[i] = pronoun + text[len(found[1]):]
			}
		}
		previous = subject
	}
	return shown
}
