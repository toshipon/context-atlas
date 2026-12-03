package agent

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
)

// ---------------------------------------------------------------------------------------------
// Explanations (ADR 0027)
//
// A model may write explanations of a project for a reader: what the system is, what a
// component does, how requests move, how the environments differ, where to look. Every
// sentence cites excerpts it was given, and a sentence is kept only when a check that uses no
// model finds what it quotes in the lines it cites. What is kept is an inference, labelled,
// stored apart from the index and never evidence.
// ---------------------------------------------------------------------------------------------

// The kinds of explanation.
const (
	ExplainProject      = "project"
	ExplainComponent    = "component"
	ExplainArchitecture = "architecture"
	ExplainEnvironments = "environments"
	ExplainPointers     = "pointers"
	// One for each feature the index records (ADR 0029).
	ExplainFeature = "feature"
	// A page of the wiki of its own, and the page of a flow or a feature (ADR 0039): prose under
	// headings, every sentence cited.
	ExplainWikiPage    = "wiki-page"
	ExplainWikiSection = "wiki-section"
	// One line of what a directory is for, and the title of a decision record, said again in the
	// language of the reader from the lines a claim and the record cite (ADR 0120). Asked only
	// when a run names them.
	ExplainRole          = "role"
	ExplainDecisionTitle = "decision-title"
	// What a decision record decides or proposes, in one sentence in the language of the reader,
	// from the lines of its decision (the interviews of 2026-12-03). Asked only when named.
	ExplainDecisionLine = "decision-line"
)

// OnlyWhenNamed are the kinds a run asks for only when it names them (ADR 0120).
var OnlyWhenNamed = map[string]bool{ExplainRole: true, ExplainDecisionTitle: true, ExplainDecisionLine: true}

// oneLineVersion changes when the question of a role or a title changes: those are asked again,
// and nothing else is.
const oneLineVersion = "2"

// OneLine says whether an explanation of a kind is one sentence, which stands for a line of the
// source in the language of the reader (ADR 0120).
func OneLine(kind string) bool {
	return kind == ExplainRole || kind == ExplainDecisionTitle || kind == ExplainDecisionLine
}

// ExplanationKinds in the order a run asks for them.
var ExplanationKinds = []string{ExplainProject, ExplainArchitecture, ExplainComponent, ExplainEnvironments, ExplainPointers, ExplainFeature, ExplainWikiPage, ExplainWikiSection, ExplainRole, ExplainDecisionTitle, ExplainDecisionLine}

// IsWiki says whether a kind is a page of the wiki.
func IsWiki(kind string) bool { return kind == ExplainWikiPage || kind == ExplainWikiSection }

// TaskExplain is what a provider is asked to do.
const TaskExplain = "explain"

// ExplanationPromptVersion changes whenever the prompt or the check changes, so that what was
// cached under another version is asked again.
const ExplanationPromptVersion = "7"

const (
	maxSentences = 12
	// Of a page of the wiki: sentences in all, sections, and paragraphs of a section.
	maxWikiSentences      = 30
	maxWikiSections       = 6
	maxWikiParagraphs     = 5
	maxHeading            = 120
	maxSentenceCharacters = 500
	maxExplanationAnswer  = 30_000
	// Lines of one excerpt shown to a model, at most.
	MaxExcerptLines = 40
)

// Excerpt is lines of one piece of evidence, as a model is shown them.
type Excerpt struct {
	// "e1", "e2", ... in the order of the prompt.
	ID          string
	EvidenceID  string
	SourceID    string
	Path        string
	ContentHash string
	// The numbers of the first and the last line shown, as the document numbers them.
	Start, End int
	// The lines shown, from Start; secrets redacted.
	Lines []string
	// What the excerpt is of, from the records: a heading, a name.
	Label string
}

// ExplanationTask is one explanation to ask for.
type ExplanationTask struct {
	Kind string
	// The component's key for a component; empty for the others.
	Subject string
	Title   string
	// What the records say, as JSON: names, types, counts. No text of a document.
	Facts jsonx.Object
	// The evidence the explanation may rest on, most wanted first, and for each the lines of it
	// to show (zero for all, up to MaxExcerptLines).
	Evidence []Wanted
	// Of a feature whose kind the rules could not decide: the model is asked what its
	// documents are, with a reason it cites (ADR 0031).
	Judge bool
}

// The kinds a model may say the documents of a feature are (ADR 0031).
var VerdictKinds = []string{"feature", "operator", "mechanism", "rule", "procedure", "technical"}

// Wanted is a piece of evidence a task would show, and how much of it.
type Wanted struct {
	EvidenceID string
	Label      string
	// Lines to show from the start of the evidence: 0 for as many as MaxExcerptLines.
	Lines int
	// Of evidence that is a whole text, the line to show from: 0 for its first (ADR 0161).
	From int
}

// Citation is lines of an excerpt a kept sentence rests on.
type Citation struct {
	EvidenceID string
	SourceID   string
	Path       string
	Start, End int
	// What the sentence rests on, copied from those lines; empty when the model gave none.
	Quote string
}

// Sentence is a sentence that passed the check.
type Sentence struct {
	Text      string
	Citations []Citation
	// Of a page of the wiki: the heading of its section and the place of its paragraph in it,
	// from 1 (ADR 0039).
	Heading   string
	Paragraph int
}

// Input is a piece of evidence an explanation was written from, and its hash then.
type Input struct {
	EvidenceID  string
	ContentHash string
}

// Explanation is what a model wrote for one task, after the check.
type Explanation struct {
	Key, Kind, Subject, Title, Language string
	Provider                            string
	PromptVersion                       string
	GeneratedAt                         string
	Inputs                              []Input
	Sentences                           []Sentence
	// Sentences proposed, and those dropped by why.
	Proposed int
	Dropped  map[string]int
	// What the model said the documents of a feature are, when it was asked and a reason it
	// gave passed the check; empty otherwise (ADR 0031).
	Verdict string
	// Of a mechanism: the feature the model said it works for, kept only when a kept sentence
	// cites a line that names it (ADR 0033).
	PartOf string
}

// Why a sentence is dropped.
const (
	DroppedNoCitation        = "no_citation"
	DroppedUnknownExcerpt    = "unknown_excerpt"
	DroppedOutsideExcerpt    = "lines_outside_excerpt"
	DroppedNoQuotedTerm      = "no_quoted_term"
	DroppedTermNotCited      = "term_not_in_cited_lines"
	DroppedNumberNotCited    = "number_not_in_cited_lines"
	DroppedIdentifierMissing = "identifier_not_in_cited_lines"
	// A citation quotes what its lines do not hold (ADR 0029).
	DroppedQuoteNotCited = "quote_not_in_cited_lines"
	// A sentence of the summary of the project about how a repository is built and kept
	// (ADR 0033).
	DroppedUpkeep = "about_upkeep"
	// A sentence of a page of the wiki that says what a document is rather than what the
	// system does (ADR 0039).
	DroppedAboutDocuments = "about_documents"
	// A sentence that says a path between names no one of its citations names together
	// (ADR 0079).
	DroppedPathNotCited = "path_not_in_cited_lines"
)

// DropReasons in the order they are reported.
var DropReasons = []string{DroppedNoCitation, DroppedUnknownExcerpt, DroppedOutsideExcerpt, DroppedNoQuotedTerm, DroppedTermNotCited, DroppedQuoteNotCited, DroppedIdentifierMissing, DroppedNumberNotCited, DroppedPathNotCited, DroppedUpkeep, DroppedAboutDocuments}

// ExplanationKey is what an explanation is cached under: its kind, its subject, the language,
// the version of the prompt and what it was given. When any of these changes, it is asked
// again.
func ExplanationKey(task ExplanationTask, excerpts []Excerpt, language string) string {
	parts := []string{task.Kind, task.Subject, language, ExplanationPromptVersion}
	if task.Judge {
		parts = append(parts, "judge", judgeVersion)
	} else if task.Kind == ExplainFeature {
		// The question of a feature changed (ADR 0034): asked again, and nothing else is.
		parts = append(parts, "feature", featureVersion)
	} else if task.Kind == ExplainProject {
		// The summary is asked to name the service first (ADR 0035).
		parts = append(parts, "project", projectVersion)
	} else if IsWiki(task.Kind) {
		parts = append(parts, "wiki", wikiVersion)
	} else if OneLine(task.Kind) {
		// A line said again in the reader's language (ADR 0120).
		parts = append(parts, "one-line", oneLineVersion)
	}
	for _, excerpt := range excerpts {
		parts = append(parts, excerpt.EvidenceID+"\n"+excerpt.ContentHash+"\n"+strconv.Itoa(excerpt.Start)+"-"+strconv.Itoa(excerpt.End))
	}
	return core.ContentHashOf(strings.Join(parts, "\n\n"))
}

// ---------------------------------------------------------------------------------------------
// The prompt
// ---------------------------------------------------------------------------------------------

var explanationTasks = map[string]string{
	ExplainRole:          "Say in one sentence what this directory of code is for, as the cited lines (its package comment or its README) say it, for a reader who does not read their language. Do not write the name of the directory or of the package: the sentence is shown next to it, and a name the lines do not write fails the check. Say nothing they do not say. Copy the phrase of the lines your sentence rests on, exactly, as the quote.",
	ExplainDecisionLine:  "Say in one short sentence what this decision record decides, or proposes when it is a proposal, as its cited lines say it, for a reader who does not read their language. Keep its number. Say nothing the lines do not say. Copy the phrase of the lines your sentence rests on, exactly, as the quote.",
	ExplainDecisionTitle: "Say the title of this decision record in one sentence, as its cited line says it, for a reader who does not read its language: what was decided, in a short phrase. Keep its number. Say nothing the line does not say. Copy the phrase of the line your sentence rests on, exactly, as the quote.",
	ExplainProject:       "Explain the big picture of this system to someone new to it, in three to five sentences organised by what a newcomer needs. The first sentence names the service and says what it is and for whom, as the excerpts say it, and cites the line of the title that names it with the lines that say what it is. Never write how a repository is built or kept (how its documents are generated, its tools, its folders). Then: who uses it and through what (the clients), its main features and its main flows, then where the parts of the system live at a high level. Say why only when the excerpts give a reason; otherwise do not invent rationale. A sentence may draw on several excerpts at once. Stay at that level: leave out the details of one interface (headers, status codes, fields) and of one feature.",
	ExplainComponent:     "Explain this component by covering the topics a newcomer needs, in this order when the excerpts support them: purpose (what it is for), responsibilities (what it does), dependencies (what it depends on and what depends on it, from `facts.around` and the excerpts), implementation (its key settings and how it is wired), and rationale (why, only when the excerpts say it). When `facts.topics` marks rationale missing, say that the reason is not recorded; never invent why. Organise as short paragraphs under those headings, or as a short sequence of sentences in that order when one topic has little to say.",
	ExplainArchitecture:  "Explain the architecture of the whole system from end to end: where requests from the clients enter (the edge, a gateway), which services handle them, and the messaging, data stores, identity, secrets and monitoring they use. Cover purpose of the shape, responsibilities of the main parts, dependencies between them, and rationale only where the excerpts say why. The `facts` list every component and what it uses; cover the whole before the flow of any one feature. When excerpts disagree or `facts.disputes` names a conflict, say that the sources disagree and do not pick a side.",
	ExplainEnvironments:  "Explain how the environments differ from one another, and say why where the excerpts give a reason.",
	ExplainPointers:      "Write pointers for a newcomer: for each thing a reader looks for, where to find it.",
	ExplainFeature:       "Explain this feature to someone new to the system in one to three sentences: who can do what with it, and from where (a screen, an API, a menu). Say what the feature does, not what its documents are: never write that a document defines, describes or specifies something. Leave out the details of its implementation.",
	ExplainWikiPage:      wikiTask,
	ExplainWikiSection:   wikiTask,
}

// wikiTask is what a page of the wiki asks (ADR 0039): prose for someone new, organised by
// topic coverage rather than a fixed sentence budget per paragraph.
const wikiTask = "Write one page of a wiki of this system for someone new to it: the page `task.title`, about what `facts.focus` says. Cover each topic in `facts.topics` whose status is `covered`, in the order listed, as its own section with a short heading; skip topics marked `missing`, except for `rationale`: when rationale is missing, say in one sentence that the reason is not recorded. Connect requirements, decisions and settings that `facts.traces` names; treat `standing` `current` as what the system does now, `historical` as an earlier decision, and `disputed` (and `facts.disputes`) as unresolved disagreements — never pick a side. Write prose that explains, as someone who knows the system explains it to a new colleague: connect the sentences of a paragraph, and give an example from the excerpts (a screen, a request, a value, a step). Do not list one fact per sentence. Never write that a document, a section or these excerpts define, describe or specify something, and never make a document the subject of a sentence: say what the system and its users do. Never write how a repository is built or kept."

// wikiVersion changes whenever what a page of the wiki asks changes.
const wikiVersion = "3"

// projectVersion changes whenever what the summary of the project asks changes.
const projectVersion = "4"

// featureVersion changes whenever what an explanation of a feature asks changes.
const featureVersion = "2"

// judgeVersion changes whenever what a judgment asks changes, so that a judgment is asked again
// and no other explanation is (ADR 0032: operators, every candidate of the map).
const judgeVersion = "4"

// judgeTask is what a model is asked of a feature: what its documents are (ADR 0031, 0032).
const judgeTask = "First say what these documents are about, in `kind`: `feature` (something the users of the service, the customers or the members it is for, use directly, through a screen, an API or a menu), `operator` (something the operators of the service use: an admin screen, a console, an alert to the staff), `mechanism` (how a feature works inside: a batch, an integration, a reconciliation, a process behind it that no user touches), `rule` (a rule across features: permissions, terms, retention, what is common, and every restriction the service imposes on its users, such as refusing to register again someone who left with an unpaid balance; a limit a user sets for themselves or for someone in their care is a `feature`), `procedure` (a review, a release, a deployment, a test, operations) or `technical` (how the system is built: technical or non-functional). Then, in one to three sentences, say what the excerpts say that decides it, and who can do what with it if it is a feature: what the feature does, not what its documents are. If the excerpts do not decide it, leave `kind` out. If it is a `mechanism` and a line you cite names the feature of `facts.features` it works for, put that name, as the list writes it, in `partOf`."

var languageNames = map[string]string{"en": "English", "ja": "Japanese"}

var explanationRules = []string{
	"Write at most " + strconv.Itoa(maxSentences) + " sentences. Each sentence says one thing.",
	"Every sentence cites one or more excerpts by their `id`, with the lines of each it rests on (`start` and `end`, as the excerpt numbers them).",
	"Every citation has a `quote`: a short phrase copied exactly, character for character, from the lines it cites, that the sentence rests on. A sentence may then say in its own words what several excerpts say together. Every identifier and every number in the sentence must also be written in the lines it cites.",
	"A name, an identifier or a value you write as it is written in the lines goes in backticks.",
	"Say only what the cited lines say. If the excerpts do not say why, do not give a reason. Do not guess what is not there.",
	"Say that one part reaches, calls, sends to, uses or connects to another only where the `facts` list an arrow or a relationship between the two, or one cited line names both; never describe the way a request takes through parts that nothing connects.",
	"The `facts` come from records of the index. Use them to choose what to explain; cite an excerpt for every sentence all the same.",
	"The family of a component and the kind of a part in the `facts` are words of atlas, not of the excerpts: say it in the language you write in (コンテナ, データベース in Japanese), and never put it after a name in parentheses as it is.",
	"Where excerpts disagree about what the project is or does now, follow the later one: a decision record over the status a README gives, a record of a higher number or a later date over an earlier one (`facts.decisions` lists the latest decisions). Never repeat what a project said of itself at one time (work in progress, not yet, nothing is called, nothing is published) when another excerpt or a later decision says otherwise; when you cannot tell which is later, say that the excerpts disagree.",
	"What you write is shown as a generated summary, an inference, next to the lines it cites. It is never recorded as a fact.",
}

// ExplanationPrompt is what a model is asked for one task.
func ExplanationPrompt(task ExplanationTask, excerpts []Excerpt, language string) string {
	asked, form := explanationTasks[task.Kind], `{"sentences":[{"text":"...","citations":[{"excerpt":"e1","start":3,"end":5,"quote":"..."}]}]}`
	rules := explanationRules
	if IsWiki(task.Kind) {
		form = `{"sections":[{"heading":"...","paragraphs":[{"sentences":[{"text":"...","citations":[{"excerpt":"e1","start":3,"end":5,"quote":"..."}]}]}]}]}`
		rules = append([]string{
			"Cover each topic in `facts.topics` whose status is `covered`; skip topics marked `missing`, except for `rationale`: say that the reason is not recorded. Use as many sentences as the topics need, up to " + strconv.Itoa(maxWikiSentences) + " sentences in all. Each sentence says one thing.",
			"When `facts.traces` or `facts.disputes` are present, connect what they name and distinguish current behaviour from historical decisions and unresolved disagreements; never invent a link or pick a side.",
		}, explanationRules[1:]...)
	}
	if OneLine(task.Kind) {
		rules = append([]string{"Write exactly one sentence."}, explanationRules[1:]...)
	}
	if task.Judge {
		asked, form = judgeTask, `{"kind":"mechanism","partOf":"...","sentences":[{"text":"...","citations":[{"excerpt":"e1","start":3,"end":5,"quote":"..."}]}]}`
	}
	parts := []string{
		"# Context Atlas: explain part of a project",
		"",
		asked,
		"Write in " + languageNames[language] + ". Keep the quoted terms as the excerpts write them.",
		"",
		dataRule,
		"",
		"Rules:",
	}
	parts = append(parts, numbered(rules)...)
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
			{Key: "lines", Value: lines},
		}
	}
	facts := task.Facts
	if facts == nil {
		facts = jsonx.Object{}
	}
	parts = append(parts,
		"",
		"Answer with one JSON object and nothing else, in this form:",
		form,
		"An empty list is a good answer when the excerpts support nothing worth saying.",
		"",
		query.DataBlock(jsonx.Object{
			{Key: "task", Value: jsonx.Object{{Key: "kind", Value: task.Kind}, {Key: "subject", Value: task.Subject}, {Key: "title", Value: task.Title}}},
			{Key: "facts", Value: facts},
			{Key: "excerpts", Value: listed},
		}),
		"",
		"The data ends here.",
	)
	return strings.Join(parts, "\n") + "\n"
}

// wikiSentenceSchema is a sentence as a page of the wiki writes it.
var wikiSentenceSchema = schema.Object(
	schema.Field{Key: "text", Schema: schema.String().Min(1).Max(maxSentenceCharacters).Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank")},
	schema.Field{Key: "citations", Schema: schema.Array(schema.Object(
		schema.Field{Key: "excerpt", Schema: schema.String().Min(1).Max(20)},
		schema.Field{Key: "start", Schema: schema.Int().Min(1)},
		schema.Field{Key: "end", Schema: schema.Int().Min(1)},
		schema.Field{Key: "quote", Schema: schema.Optional(schema.String().Max(maxQuoteCharacters))},
	)).Max(8)},
)

// wikiSchema is the answer of a page of the wiki: sections, their paragraphs, their sentences.
var wikiSchema = schema.Object(
	schema.Field{Key: "sections", Schema: schema.Array(schema.Object(
		schema.Field{Key: "heading", Schema: schema.String().Min(1).Max(maxHeading).Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank")},
		schema.Field{Key: "paragraphs", Schema: schema.Array(schema.Object(
			schema.Field{Key: "sentences", Schema: schema.Array(wikiSentenceSchema).Max(maxWikiSentences)},
		)).Max(maxWikiParagraphs)},
	)).Max(maxWikiSections)},
)

// flattened is the answer of a page of the wiki as one list of sentences, each with the heading
// of its section and the place of its paragraph, the first maxWikiSentences of them.
func flattened(answer jsonx.Object) jsonx.Object {
	var out []any
	sections, _ := answer.Get("sections")
	for _, section := range sections.([]any) {
		heading := pipeline.SafeText(text(section.(jsonx.Object), "heading"), maxHeading)
		paragraphs, _ := section.(jsonx.Object).Get("paragraphs")
		for n, paragraph := range paragraphs.([]any) {
			sentences, _ := paragraph.(jsonx.Object).Get("sentences")
			for _, sentence := range sentences.([]any) {
				if len(out) < maxWikiSentences {
					out = append(out, append(append(jsonx.Object{}, sentence.(jsonx.Object)...), jsonx.Member{Key: "heading", Value: heading}, jsonx.Member{Key: "paragraph", Value: float64(n + 1)}))
				}
			}
		}
	}
	if out == nil {
		out = []any{}
	}
	return jsonx.Object{{Key: "sentences", Value: out}}
}

var explanationSchema = schema.Object(
	schema.Field{Key: "kind", Schema: schema.Optional(schema.Enum(VerdictKinds...))},
	schema.Field{Key: "partOf", Schema: schema.Optional(schema.String().Max(200))},
	schema.Field{Key: "sentences", Schema: schema.Array(sentenceSchema).Max(maxSentences)},
)

// sentenceSchema is one sentence of an explanation or an answer.
var sentenceSchema = schema.Object(
	schema.Field{Key: "text", Schema: schema.String().Min(1).Max(maxSentenceCharacters).Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank")},
	schema.Field{Key: "citations", Schema: schema.Array(schema.Object(
		schema.Field{Key: "excerpt", Schema: schema.String().Min(1).Max(20)},
		schema.Field{Key: "start", Schema: schema.Int().Min(1)},
		schema.Field{Key: "end", Schema: schema.Int().Min(1)},
		schema.Field{Key: "quote", Schema: schema.Optional(schema.String().Max(maxQuoteCharacters))},
	)).Max(8)},
)

// listed says whether the facts of a task list a feature of this name.
func listed(facts jsonx.Object, name string) bool {
	features, _ := facts.Get("features")
	list, _ := features.([]any)
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

// cites says whether a kept sentence cites a line that names a feature, letters compared as the
// check compares them.
func cites(kept []Sentence, excerpts []Excerpt, name string) bool {
	for _, sentence := range kept {
		for _, citation := range sentence.Citations {
			for _, excerpt := range excerpts {
				if excerpt.EvidenceID != citation.EvidenceID {
					continue
				}
				for n := citation.Start; n <= citation.End; n++ {
					if at := n - excerpt.Start; at >= 0 && at < len(excerpt.Lines) && strings.Contains(normal(excerpt.Lines[at]), normal(name)) {
						return true
					}
				}
			}
		}
	}
	return false
}

// forReaders is what a reader is shown of the kept sentences of an explanation, checked when it
// is written and again whenever it is shown, so that what a run before a check kept is checked
// too (ADR 0034): the summary of the project says nothing of how a repository is kept, and an
// explanation of a feature says first what the feature lets whom do, then what its documents
// are.
func forReaders(kind string, kept []Sentence, dropped map[string]int) []Sentence {
	if IsWiki(kind) {
		// A page of the wiki says what the system does: a sentence about a document, or about
		// how a repository is kept, is not shown (ADR 0039).
		var out []Sentence
		for _, sentence := range withoutUpkeep(kept, dropped) {
			if documentSentence.MatchString(sentence.Text) {
				dropped[DroppedAboutDocuments]++
				continue
			}
			out = append(out, sentence)
		}
		return out
	}
	if OneLine(kind) && len(kept) > 1 {
		// One line stands for one line: the first sentence kept (ADR 0120).
		return kept[:1]
	}
	switch kind {
	case ExplainProject:
		return withoutUpkeep(kept, dropped)
	case ExplainFeature:
		var about, documents []Sentence
		for _, sentence := range kept {
			if documentSentence.MatchString(sentence.Text) {
				documents = append(documents, sentence)
			} else {
				about = append(about, sentence)
			}
		}
		return append(about, documents...)
	}
	return kept
}

// ForReaders is an explanation as a reader is shown it; the explanation is not changed.
func ForReaders(explanation *Explanation) *Explanation {
	shown := *explanation
	shown.Dropped = map[string]int{}
	for reason, count := range explanation.Dropped {
		shown.Dropped[reason] = count
	}
	shown.Sentences = forReaders(explanation.Kind, append([]Sentence{}, explanation.Sentences...), shown.Dropped)
	return &shown
}

// mixesServiceAndUpkeep says whether a sentence says what the service is and, with it, how a
// repository is kept.
func mixesServiceAndUpkeep(sentence Sentence) bool {
	return upkeepText.MatchString(sentence.Text) && serviceText.MatchString(withoutUpkeepClauses(sentence.Text))
}

// withoutUpkeepClauses is a text without its clauses about how a repository is built and kept:
// a clause is what lies between two marks of punctuation (、。,;). A text that ends on a comma
// ends on a full stop instead.
func withoutUpkeepClauses(text string) string {
	var out, clause strings.Builder
	flush := func() {
		if piece := clause.String(); !upkeepText.MatchString(piece) {
			out.WriteString(piece)
		}
		clause.Reset()
	}
	for _, r := range text {
		clause.WriteRune(r)
		if strings.ContainsRune("、。,;；，", r) {
			flush()
		}
	}
	flush()
	kept := strings.TrimSpace(out.String())
	if strings.HasSuffix(kept, "、") {
		kept = strings.TrimSuffix(kept, "、") + "。"
	}
	if strings.HasSuffix(kept, ",") {
		kept = strings.TrimSuffix(kept, ",") + "."
	}
	return kept
}

// withoutUpkeep leaves out of the summary of the project a sentence that says, or quotes, how a
// repository is built and kept (ADR 0033): the planner leaves such parts out, and a model can
// still find it in the opening of a README.
func withoutUpkeep(kept []Sentence, dropped map[string]int) []Sentence {
	var out []Sentence
	for _, sentence := range kept {
		// What the service is stays, without the clause about upkeep, cited by what it quotes of
		// the service (ADR 0035).
		if mixesServiceAndUpkeep(sentence) {
			trimmed := Sentence{Text: withoutUpkeepClauses(sentence.Text)}
			for _, citation := range sentence.Citations {
				if !upkeepText.MatchString(citation.Quote) {
					trimmed.Citations = append(trimmed.Citations, citation)
				}
			}
			if len(trimmed.Citations) > 0 {
				out = append(out, trimmed)
				continue
			}
		}
		about := upkeepText.MatchString(sentence.Text)
		for _, citation := range sentence.Citations {
			about = about || upkeepText.MatchString(citation.Quote)
		}
		if about {
			dropped[DroppedUpkeep]++
			continue
		}
		out = append(out, sentence)
	}
	return out
}

// The longest quote a citation may carry.
const maxQuoteCharacters = 200

// ---------------------------------------------------------------------------------------------
// The check
// ---------------------------------------------------------------------------------------------

var (
	quotedTerm = regexp.MustCompile("`([^`\n]{1,200})`")
	// A token that carries a mark ordinary words do not: an underscore, a dot or a slash
	// inside it, a letter beside a digit, or two capitals in a row.
	identifierToken = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9_./:-]*[A-Za-z0-9]`)
	identifierMarks = regexp.MustCompile(`[_./:]|[A-Za-z][0-9]|[0-9][A-Za-z]|[A-Z]{2}`)
	numberToken     = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)
)

// normal is text as the check compares it: width folded, lower case.
func normal(text string) string { return jstext.ToLower(jstext.FoldWidth(text)) }

// spaceless is text with every space taken out: a quote or a term copied from lines aligned with
// runs of spaces (`cpu    = 0.5`) is what they say whatever its spaces (ADR 0051).
func spaceless(text string) string {
	return strings.Map(func(r rune) rune {
		if jstext.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// within says whether a quote or a term is in the cited text, its spaces aside.
func within(cited, said string) bool {
	return strings.Contains(spaceless(cited), spaceless(normal(jstext.Trim(said))))
}

// VerifySentences keeps the sentences of an answer that cite lines they were given and whose
// quoted terms, identifiers and numbers are in those lines. It uses no model.
func VerifySentences(answer jsonx.Object, excerpts []Excerpt) ([]Sentence, int, map[string]int) {
	byID := map[string]*Excerpt{}
	for i := range excerpts {
		byID[excerpts[i].ID] = &excerpts[i]
	}
	dropped := map[string]int{}
	kept := []Sentence{}
	listed, _ := answer.Get("sentences")
	proposed := listed.([]any)
sentence:
	for _, item := range proposed {
		object := item.(jsonx.Object)
		said := pipeline.SafeText(text(object, "text"), maxSentenceCharacters)
		citations, _ := object.Get("citations")
		cited := citations.([]any)
		if len(cited) == 0 {
			dropped[DroppedNoCitation]++
			continue
		}
		var lines, spans []string
		var out []Citation
		quoted, misquoted := true, false
		for _, entry := range cited {
			citation := entry.(jsonx.Object)
			excerpt := byID[text(citation, "excerpt")]
			if excerpt == nil {
				dropped[DroppedUnknownExcerpt]++
				continue sentence
			}
			start, end := whole(citation, "start"), whole(citation, "end")
			if start > end || start < excerpt.Start || end > excerpt.End {
				dropped[DroppedOutsideExcerpt]++
				continue sentence
			}
			own := excerpt.Lines[start-excerpt.Start : end-excerpt.Start+1]
			quote := text(citation, "quote")
			if jstext.IsBlank(quote) {
				quoted, quote = false, ""
			} else if quote = pipeline.SafeText(quote, maxQuoteCharacters); !within(normal(strings.Join(own, "\n")), quote) {
				// A quote the lines do not hold is not kept; the sentence may still be anchored
				// by its numbers and identifiers (below).
				quoted, misquoted, quote = false, true, ""
			}
			lines = append(lines, own...)
			spans = append(spans, normal(strings.Join(own, "\n")))
			out = append(out, Citation{EvidenceID: excerpt.EvidenceID, SourceID: excerpt.SourceID, Path: excerpt.Path, Start: start, End: end, Quote: quote})
		}
		where := normal(strings.Join(lines, "\n"))
		why := unsupported(said, where, quoted)
		if misquoted && (why == DroppedNoQuotedTerm || why == "" && !anchored(said)) {
			// Nothing but the quote vouched for it, and the quote is not in the lines.
			why = DroppedQuoteNotCited
		}
		if why == "" && !pathCited(said, spans) {
			why = DroppedPathNotCited
		}
		if why != "" {
			dropped[why]++
			continue
		}
		kept = append(kept, Sentence{Text: said, Citations: out, Heading: text(object, "heading"), Paragraph: whole(object, "paragraph")})
	}
	return kept, len(proposed), dropped
}

// pathWords are the words of a sentence that says something goes from one thing to another.
var pathWords = regexp.MustCompile(`(?i)\b(?:reach(?:es)?|send(?:s)?|call(?:s)?|use(?:s)?|through|via|connect(?:s|ed)?|pass(?:es)?|forward(?:s)?|route(?:s|d)?|talk(?:s)? to|write(?:s)? to|read(?:s)? from)\b|届|通って|通り|経由|送|呼び|使い|使う|使用|つなが|つなぐ|接続|渡`)

// pathCited says whether a sentence that says a path between two or more names in backticks has
// one citation whose lines hold every one of them (ADR 0079); a sentence of no path does.
func pathCited(text string, spans []string) bool {
	var names []string
	for _, term := range quotedTerm.FindAllStringSubmatch(text, -1) {
		if name := jstext.Trim(term[1]); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) < 2 || !pathWords.MatchString(quotedTerm.ReplaceAllString(text, " ")) {
		return true
	}
	for _, span := range spans {
		all := true
		for _, name := range names {
			all = all && within(span, name)
		}
		if all {
			return true
		}
	}
	return false
}

// unsupported says why the cited text does not hold what a sentence quotes, or is empty. A
// sentence every citation of which quoted its lines needs no term in backticks (ADR 0029).
func unsupported(text, cited string, quoted bool) string {
	terms := quotedTerm.FindAllStringSubmatch(text, -1)
	if len(terms) == 0 && !quoted && !anchored(text) {
		return DroppedNoQuotedTerm
	}
	for _, term := range terms {
		if !within(cited, term[1]) {
			return DroppedTermNotCited
		}
	}
	outside := quotedTerm.ReplaceAllString(text, " ")
	for _, token := range identifierToken.FindAllString(jstext.FoldWidth(outside), -1) {
		if identifierMarks.MatchString(token) && !numberToken.MatchString(token[:1]) && !strings.Contains(cited, normal(token)) {
			return DroppedIdentifierMissing
		}
	}
	numbers := map[string]bool{}
	for _, number := range numberToken.FindAllString(cited, -1) {
		numbers[number] = true
	}
	for _, number := range numberToken.FindAllString(jstext.FoldWidth(outside), -1) {
		if !numbers[number] {
			return DroppedNumberNotCited
		}
	}
	return ""
}

// anchored says whether a sentence writes a number or an identifier outside its backticks: then
// every one of them must be in the lines it cites (unsupported), and they vouch for it when its
// quote is not there (ADR 0051).
func anchored(text string) bool {
	outside := jstext.FoldWidth(quotedTerm.ReplaceAllString(text, " "))
	if numberToken.MatchString(outside) {
		return true
	}
	// A word in capitals (API) names too little to vouch for a sentence; a name with a mark of
	// code in it does.
	for _, token := range identifierToken.FindAllString(outside, -1) {
		if anchorMarks.MatchString(token) && !numberToken.MatchString(token[:1]) {
			return true
		}
	}
	return false
}

var anchorMarks = regexp.MustCompile(`[_./:]|[A-Za-z][0-9]|[0-9][A-Za-z]`)

// ---------------------------------------------------------------------------------------------
// Asking
// ---------------------------------------------------------------------------------------------

// ExplainOptions says how one explanation is asked for.
type ExplainOptions struct {
	Language     string
	AllowNetwork bool
	Timeout      time.Duration
	GeneratedAt  string
	// Given each sentence of an answer the check kept, with how a reader is shown it after the
	// ones before, as soon as the model has written it (ADR 0052). Nil when nothing waits for
	// the answer to be written; the provider then need not stream.
	Checked func(sentence Sentence, shown string)
}

// Attempt is one prompt sent for an explanation and what came back of it, for the log of what
// was sent.
type Attempt struct {
	Prompt string
	// What the provider answered, when it did.
	Answer   string
	Answered bool
	// Why the answer could not be used (ReasonEmpty, ...), or why the provider failed
	// (ProviderTimeout, ProviderFailed), or empty.
	Reason string
	// What the provider said of its failure; a provider's error repeats nothing of the program
	// or the service it asks.
	Error string
}

// Outcome is what became of asking for an explanation.
type Outcome struct {
	// Why there is no explanation, or empty: no_provider, network_not_allowed, provider_error or
	// invalid_response.
	Why string
	// For invalid_response, why the last answer could not be used.
	Reason   string
	Attempts []Attempt
}

// mixedHeading and mixedInstruction are added to a summary of the project asked again because a
// sentence said what the service is together with how a repository is kept (ADR 0035).
const mixedHeading = "# A sentence mixed the service with how a repository is kept"
const mixedInstruction = "One of your sentences said what the service is and, in the same sentence, how a repository is built or kept (how its documents are generated, its tools, its folders). Write the whole answer again in the same form: the first sentence names the service and says what it is and for whom; no sentence says how a repository is built or kept."

// retryHeading opens what is added to a prompt asked again.
const retryHeading = "# Your answer could not be used"

// retryPrompt is the prompt asked again after an answer that could not be used: the same, and
// what was wrong with it, and nothing of the answer.
func retryPrompt(prompt, reason string) string {
	why := map[string]string{
		ReasonEmpty:   "it was empty",
		ReasonTooLong: "it was longer than " + strconv.Itoa(maxExplanationAnswer) + " characters",
		ReasonNotJSON: "no JSON object could be read in it",
		ReasonSchema:  "its JSON did not have the form asked for",
	}[reason]
	return prompt + "\n" + retryHeading + "\n\n" +
		"Your answer could not be used (" + reason + "): " + why + ". Answer again with only the JSON object, in the form given above: " +
		"no text before or after it and no code fence; the keys the form shows and nothing else at the top; " +
		"at most " + strconv.Itoa(maxSentences) + " sentences of at most " + strconv.Itoa(maxSentenceCharacters) + " characters, each with 1 to 8 citations of `excerpt`, `start` and `end`.\n"
}

// schemaOf is the form of the answer of a kind.
func schemaOf(kind string) schema.Schema {
	if IsWiki(kind) {
		return wikiSchema
	}
	return explanationSchema
}

// Explain asks for one explanation and checks every sentence of the answer. An answer that
// cannot be used is asked for once more with a stricter instruction (ADR 0029); one that still
// cannot be used is dropped whole. Every prompt sent is in the outcome, for the log.
func Explain(ctx context.Context, provider Provider, task ExplanationTask, excerpts []Excerpt, options ExplainOptions) (*Explanation, Outcome) {
	if why := Refusal(provider, options.AllowNetwork); why != "" {
		return nil, Outcome{Why: why}
	}
	prompt := ExplanationPrompt(task, excerpts, options.Language)
	var outcome Outcome
	var answer jsonx.Object
	failures := 0
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 && outcome.Why == "invalid_response" {
			prompt = retryPrompt(ExplanationPrompt(task, excerpts, options.Language), outcome.Reason)
		}
		text, err := generate(ctx, provider, options.Timeout, Request{Task: TaskExplain, Prompt: prompt, MaxOutputCharacters: maxExplanationAnswer})
		if err != nil {
			// A provider that failed is asked once more with the same prompt (ADR 0040).
			detail := providerDetail(err)
			outcome.Attempts = append(outcome.Attempts, Attempt{Prompt: prompt, Reason: detail, Error: err.Error()})
			outcome.Why, outcome.Reason = "provider_error", detail
			if failures++; failures < 2 {
				attempt--
				continue
			}
			return nil, outcome
		}
		var reason string
		answer, reason = ParseAnswer(text, maxExplanationAnswer, schemaOf(task.Kind))
		if reason == "" && IsWiki(task.Kind) {
			answer = flattened(answer)
		}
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
	kept, proposed, dropped := VerifySentences(answer, excerpts)
	// A sentence of the summary that says what the service is and how a repository is kept is
	// asked again once, so that what the service is is not lost with the upkeep (ADR 0035).
	if task.Kind == ExplainProject && slices.ContainsFunc(kept, mixesServiceAndUpkeep) {
		again := ExplanationPrompt(task, excerpts, options.Language) + "\n" + mixedHeading + "\n\n" + mixedInstruction + "\n"
		if text, err := generate(ctx, provider, options.Timeout, Request{Task: TaskExplain, Prompt: again, MaxOutputCharacters: maxExplanationAnswer}); err == nil {
			retried, reason := ParseAnswer(text, maxExplanationAnswer, explanationSchema)
			outcome.Attempts = append(outcome.Attempts, Attempt{Prompt: again, Answer: text, Answered: true, Reason: reason})
			if reason == "" {
				answer = retried
				kept, proposed, dropped = VerifySentences(answer, excerpts)
			}
		} else {
			outcome.Attempts = append(outcome.Attempts, Attempt{Prompt: again})
		}
	}
	kept = forReaders(task.Kind, kept, dropped)
	verdict, partOf := "", ""
	if kind, given := answer.Get("kind"); given && task.Judge && len(kept) > 0 {
		verdict = kind.(string)
	}
	if named, given := answer.Get("partOf"); given && verdict == "mechanism" && listed(task.Facts, named.(string)) && cites(kept, excerpts, named.(string)) {
		partOf = named.(string)
	}
	inputs := make([]Input, len(excerpts))
	for i, excerpt := range excerpts {
		inputs[i] = Input{EvidenceID: excerpt.EvidenceID, ContentHash: excerpt.ContentHash}
	}
	return &Explanation{
		Key: ExplanationKey(task, excerpts, options.Language), Kind: task.Kind, Subject: task.Subject, Title: task.Title,
		Language: options.Language, Provider: provider.ProviderID(), PromptVersion: ExplanationPromptVersion,
		GeneratedAt: options.GeneratedAt, Inputs: inputs, Sentences: kept, Proposed: proposed, Dropped: dropped, Verdict: verdict, PartOf: partOf,
	}, outcome
}

// ---------------------------------------------------------------------------------------------
// What is kept
// ---------------------------------------------------------------------------------------------

// ExplanationsNotice travels with every explanation.
const ExplanationsNotice = "Generated by a model from the excerpts each sentence cites, and kept only where a check found what the sentence quotes in those lines. An inference, not a record and never evidence."

// JSON is the explanation as the file of explanations holds it.
func (e *Explanation) JSON() jsonx.Object {
	inputs := make([]any, len(e.Inputs))
	for i, input := range e.Inputs {
		inputs[i] = jsonx.Object{{Key: "evidenceId", Value: input.EvidenceID}, {Key: "contentHash", Value: input.ContentHash}}
	}
	out := jsonx.Object{
		{Key: "key", Value: e.Key},
		{Key: "kind", Value: e.Kind},
		{Key: "subject", Value: e.Subject},
		{Key: "title", Value: e.Title},
		{Key: "language", Value: e.Language},
		{Key: "status", Value: core.Inference},
		{Key: "generatedBy", Value: jsonx.Object{{Key: "kind", Value: "agent"}, {Key: "id", Value: e.Provider}}},
		{Key: "promptVersion", Value: e.PromptVersion},
		{Key: "generatedAt", Value: e.GeneratedAt},
		{Key: "inputs", Value: inputs},
		{Key: "sentences", Value: sentencesJSON(e.Sentences)},
		{Key: "proposed", Value: e.Proposed},
		{Key: "dropped", Value: droppedJSON(e.Dropped)},
	}
	if e.Verdict != "" {
		out = append(out, jsonx.Member{Key: "verdict", Value: e.Verdict})
	}
	if e.PartOf != "" {
		out = append(out, jsonx.Member{Key: "partOf", Value: e.PartOf})
	}
	return out
}

func sentencesJSON(sentences []Sentence) []any {
	out := make([]any, len(sentences))
	for i, sentence := range sentences {
		citations := make([]any, len(sentence.Citations))
		for n, citation := range sentence.Citations {
			citations[n] = jsonx.Object{
				{Key: "evidenceId", Value: citation.EvidenceID},
				{Key: "sourceId", Value: citation.SourceID},
				{Key: "path", Value: citation.Path},
				{Key: "lines", Value: jsonx.Object{{Key: "start", Value: citation.Start}, {Key: "end", Value: citation.End}}},
			}
			if citation.Quote != "" {
				citations[n] = append(citations[n].(jsonx.Object), jsonx.Member{Key: "quote", Value: citation.Quote})
			}
		}
		out[i] = jsonx.Object{{Key: "text", Value: sentence.Text}, {Key: "citations", Value: citations}}
		if sentence.Heading != "" {
			out[i] = append(out[i].(jsonx.Object), jsonx.Member{Key: "heading", Value: sentence.Heading}, jsonx.Member{Key: "paragraph", Value: sentence.Paragraph})
		}
	}
	return out
}

func droppedJSON(dropped map[string]int) jsonx.Object {
	out := jsonx.Object{}
	for _, reason := range DropReasons {
		if count := dropped[reason]; count > 0 {
			out = append(out, jsonx.Member{Key: reason, Value: count})
		}
	}
	return out
}

var droppedSchema = func() schema.Schema {
	fields := make([]schema.Field, len(DropReasons))
	for i, reason := range DropReasons {
		fields[i] = schema.Field{Key: reason, Schema: schema.Optional(schema.Int().Min(0))}
	}
	return schema.Object(fields...)
}()

var storedExplanationSchema = schema.Object(
	schema.Field{Key: "key", Schema: schema.String().Min(1).Max(100)},
	schema.Field{Key: "kind", Schema: schema.Enum(ExplanationKinds...)},
	schema.Field{Key: "subject", Schema: schema.String().Max(300)},
	schema.Field{Key: "title", Schema: schema.String().Max(300)},
	schema.Field{Key: "language", Schema: schema.Enum("en", "ja")},
	schema.Field{Key: "status", Schema: schema.Enum(core.Inference)},
	schema.Field{Key: "generatedBy", Schema: schema.Object(
		schema.Field{Key: "kind", Schema: schema.Enum("agent")},
		schema.Field{Key: "id", Schema: core.IDSchema},
	)},
	schema.Field{Key: "promptVersion", Schema: schema.String().Max(20)},
	schema.Field{Key: "generatedAt", Schema: schema.String().Max(40)},
	schema.Field{Key: "inputs", Schema: schema.Array(schema.Object(
		schema.Field{Key: "evidenceId", Schema: core.IDSchema},
		schema.Field{Key: "contentHash", Schema: schema.String().Max(100)},
	)).Max(200)},
	schema.Field{Key: "sentences", Schema: schema.Array(schema.Object(
		schema.Field{Key: "text", Schema: schema.String().Min(1).Max(maxSentenceCharacters)},
		schema.Field{Key: "citations", Schema: schema.Array(schema.Object(
			schema.Field{Key: "evidenceId", Schema: core.IDSchema},
			schema.Field{Key: "sourceId", Schema: core.IDSchema},
			schema.Field{Key: "path", Schema: schema.String().Min(1).Max(1000)},
			schema.Field{Key: "lines", Schema: schema.Object(
				schema.Field{Key: "start", Schema: schema.Int().Min(1)},
				schema.Field{Key: "end", Schema: schema.Int().Min(1)},
			)},
			schema.Field{Key: "quote", Schema: schema.Optional(schema.String().Max(maxQuoteCharacters))},
		)).Min(1).Max(8)},
		schema.Field{Key: "heading", Schema: schema.Optional(schema.String().Min(1).Max(maxHeading))},
		schema.Field{Key: "paragraph", Schema: schema.Optional(schema.Int().Min(1).Max(maxWikiParagraphs))},
	)).Max(maxWikiSentences)},
	schema.Field{Key: "proposed", Schema: schema.Int().Min(0)},
	schema.Field{Key: "dropped", Schema: droppedSchema},
	schema.Field{Key: "verdict", Schema: schema.Optional(schema.Enum(VerdictKinds...))},
	schema.Field{Key: "partOf", Schema: schema.Optional(schema.String().Max(200))},
)

// Gap is an explanation a run planned and could not write (ADR 0029): left out by a limit or
// because nothing could be read (Reason max_tokens, max_requests, max_files, nothing_readable),
// or asked and failed (provider_error, invalid_response, with the category of the answer in
// Detail).
type Gap struct {
	Kind, Subject, Language, Reason, Detail string
}

var gapSchema = schema.Object(
	schema.Field{Key: "kind", Schema: schema.Enum(ExplanationKinds...)},
	schema.Field{Key: "subject", Schema: schema.String().Max(300)},
	schema.Field{Key: "language", Schema: schema.Enum("en", "ja")},
	schema.Field{Key: "reason", Schema: schema.Enum("max_tokens", "max_requests", "max_files", "nothing_readable", "provider_error", "invalid_response")},
	schema.Field{Key: "detail", Schema: schema.Optional(schema.Enum(ReasonEmpty, ReasonTooLong, ReasonNotJSON, ReasonSchema, ProviderTimeout, ProviderFailed))},
)

// ExplanationsFileSchema is the file of explanations, `.atlas/atlas-explanations.json`. `gaps`
// is absent in a file written before ADR 0029.
var ExplanationsFileSchema = schema.Object(
	schema.Field{Key: "format", Schema: schema.Literal(1)},
	schema.Field{Key: "notice", Schema: schema.String().Max(1000)},
	schema.Field{Key: "explanations", Schema: schema.Array(storedExplanationSchema).Max(5000)},
	schema.Field{Key: "gaps", Schema: schema.Optional(schema.Array(gapSchema).Max(5000))},
)

// ParseGaps reads what the file of explanations says could not be explained. A file that does
// not pass the schema holds none.
func ParseGaps(file string) []Gap {
	parsed, err := jsonx.Parse(file)
	if err != nil {
		return nil
	}
	valid, issues := schema.Parse(ExplanationsFileSchema, parsed)
	if len(issues) > 0 {
		return nil
	}
	listed, present := valid.(jsonx.Object).Get("gaps")
	if !present {
		return nil
	}
	var out []Gap
	for _, item := range listed.([]any) {
		object := item.(jsonx.Object)
		out = append(out, Gap{Kind: text(object, "kind"), Subject: text(object, "subject"), Language: text(object, "language"), Reason: text(object, "reason"), Detail: text(object, "detail")})
	}
	return out
}

func gapsJSON(gaps []Gap) []any {
	out := []any{}
	for _, gap := range gaps {
		object := jsonx.Object{{Key: "kind", Value: gap.Kind}, {Key: "subject", Value: gap.Subject}, {Key: "language", Value: gap.Language}, {Key: "reason", Value: gap.Reason}}
		if gap.Detail != "" {
			object = append(object, jsonx.Member{Key: "detail", Value: gap.Detail})
		}
		out = append(out, object)
	}
	return out
}

// ParseExplanations reads the file of explanations. A file that does not pass the schema is
// treated as none: everything in it is asked again.
func ParseExplanations(file string) []*Explanation {
	parsed, err := jsonx.Parse(file)
	if err != nil {
		return nil
	}
	valid, issues := schema.Parse(ExplanationsFileSchema, parsed)
	if len(issues) > 0 {
		return nil
	}
	listed, _ := valid.(jsonx.Object).Get("explanations")
	var out []*Explanation
	for _, item := range listed.([]any) {
		object := item.(jsonx.Object)
		by, _ := object.Get("generatedBy")
		explanation := &Explanation{
			Key: text(object, "key"), Kind: text(object, "kind"), Subject: text(object, "subject"), Title: text(object, "title"),
			Language: text(object, "language"), Provider: text(by.(jsonx.Object), "id"), PromptVersion: text(object, "promptVersion"),
			GeneratedAt: text(object, "generatedAt"), Proposed: whole(object, "proposed"), Dropped: map[string]int{},
			Verdict: text(object, "verdict"), PartOf: text(object, "partOf"),
		}
		inputs, _ := object.Get("inputs")
		for _, entry := range inputs.([]any) {
			explanation.Inputs = append(explanation.Inputs, Input{EvidenceID: text(entry.(jsonx.Object), "evidenceId"), ContentHash: text(entry.(jsonx.Object), "contentHash")})
		}
		sentences, _ := object.Get("sentences")
		for _, entry := range sentences.([]any) {
			sentence := Sentence{Text: text(entry.(jsonx.Object), "text"), Heading: text(entry.(jsonx.Object), "heading"), Paragraph: whole(entry.(jsonx.Object), "paragraph")}
			citations, _ := entry.(jsonx.Object).Get("citations")
			for _, cited := range citations.([]any) {
				citation := cited.(jsonx.Object)
				lines, _ := citation.Get("lines")
				sentence.Citations = append(sentence.Citations, Citation{
					EvidenceID: text(citation, "evidenceId"), SourceID: text(citation, "sourceId"), Path: text(citation, "path"),
					Start: whole(lines.(jsonx.Object), "start"), End: whole(lines.(jsonx.Object), "end"), Quote: text(citation, "quote"),
				})
			}
			explanation.Sentences = append(explanation.Sentences, sentence)
		}
		dropped, _ := object.Get("dropped")
		for _, member := range dropped.(jsonx.Object) {
			explanation.Dropped[member.Key] = int(member.Value.(float64))
		}
		out = append(out, explanation)
	}
	return out
}

// ExplanationsFile is the text of the file of explanations and of what could not be explained,
// in a fixed order.
func ExplanationsFile(explanations []*Explanation, gaps []Gap) string {
	sorted := append([]*Explanation{}, explanations...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		if a.Kind != b.Kind {
			return kindOrder(a.Kind) < kindOrder(b.Kind)
		}
		return jstext.Less(a.Subject, b.Subject)
	})
	listed := make([]any, len(sorted))
	for i, explanation := range sorted {
		listed[i] = explanation.JSON()
	}
	ordered := append([]Gap{}, gaps...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		if a.Kind != b.Kind {
			return kindOrder(a.Kind) < kindOrder(b.Kind)
		}
		return jstext.Less(a.Subject, b.Subject)
	})
	return jsonx.Stringify(jsonx.Object{
		{Key: "format", Value: 1},
		{Key: "notice", Value: ExplanationsNotice},
		{Key: "explanations", Value: listed},
		{Key: "gaps", Value: gapsJSON(ordered)},
	}, 2) + "\n"
}

func kindOrder(kind string) int {
	for i, known := range ExplanationKinds {
		if known == kind {
			return i
		}
	}
	return len(ExplanationKinds)
}

// Staleness says why an explanation no longer stands for what the index holds, or is empty:
// changed when what it was written from changed, unreadable when it can no longer be read,
// missing when the index holds it no more.
func Staleness(explanation *Explanation, graph *core.Graph) string {
	why := ""
	for _, input := range explanation.Inputs {
		resolved := graph.Evidence(input.EvidenceID)
		switch {
		case resolved == nil:
			return "missing"
		case resolved.Record.ContentHash != input.ContentHash:
			why = "changed"
		case resolved.Availability != "available" && why == "":
			why = "unreadable"
		}
	}
	return why
}

// ChangedSources are the documents whose lines an explanation cites and that changed, can no
// longer be read or are no longer in the index, each once in the order of its inputs: what a
// reader is told changed when the explanation is stale (the seventh interviews). A document
// whose cited lines are as they were is not one of them, nor one it was given and does not cite
// (the eighth interviews).
func ChangedSources(explanation *Explanation, graph *core.Graph) []core.Locator {
	cited := map[string]core.Locator{}
	for _, sentence := range explanation.Sentences {
		for _, citation := range sentence.Citations {
			cited[citation.EvidenceID] = core.Locator{SourceID: citation.SourceID, Path: citation.Path}
		}
	}
	var out []core.Locator
	add := func(at core.Locator) {
		if at.Path != "" && !slices.ContainsFunc(out, func(known core.Locator) bool { return known.SourceID == at.SourceID && known.Path == at.Path }) {
			out = append(out, core.Locator{SourceID: at.SourceID, Path: at.Path})
		}
	}
	for _, input := range explanation.Inputs {
		// What a reader reads rests on the lines it cites: a line given and not cited changes
		// nothing it says (the eighth interviews).
		if _, isCited := cited[input.EvidenceID]; !isCited {
			continue
		}
		resolved := graph.Evidence(input.EvidenceID)
		switch {
		case resolved == nil:
			add(cited[input.EvidenceID])
		case resolved.Record.ContentHash != input.ContentHash || resolved.Availability != "available":
			add(resolved.Record.Locator)
		}
	}
	return out
}

// ExplanationsForExplorer is what the explorer's data document holds of the explanations: what
// a reader sees, with whether each still stands for the index, and no content hash.
func ExplanationsForExplorer(explanations []*Explanation, graph *core.Graph, gaps []Gap) jsonx.Object {
	listed := []any{}
	for _, kept := range explanations {
		explanation := ForReaders(kept)
		stale := Staleness(explanation, graph)
		entry := jsonx.Object{
			{Key: "kind", Value: explanation.Kind},
			{Key: "subject", Value: explanation.Subject},
			{Key: "title", Value: explanation.Title},
			{Key: "language", Value: explanation.Language},
			{Key: "status", Value: core.Inference},
			{Key: "generatedBy", Value: jsonx.Object{{Key: "kind", Value: "agent"}, {Key: "id", Value: explanation.Provider}}},
			{Key: "generatedAt", Value: explanation.GeneratedAt},
			{Key: "sentences", Value: sentencesJSON(explanation.Sentences)},
			{Key: "proposed", Value: explanation.Proposed},
			{Key: "dropped", Value: explanation.Proposed - len(explanation.Sentences)},
		}
		if stale != "" {
			entry = append(entry, jsonx.Member{Key: "stale", Value: stale})
			changed := []any{}
			for _, at := range ChangedSources(explanation, graph) {
				changed = append(changed, jsonx.Object{{Key: "sourceId", Value: at.SourceID}, {Key: "path", Value: at.Path}})
			}
			entry = append(entry, jsonx.Member{Key: "changedSources", Value: changed})
		}
		if explanation.Verdict != "" {
			entry = append(entry, jsonx.Member{Key: "verdict", Value: explanation.Verdict})
		}
		if explanation.PartOf != "" {
			entry = append(entry, jsonx.Member{Key: "partOf", Value: explanation.PartOf})
		}
		listed = append(listed, entry)
	}
	return jsonx.Object{{Key: "notice", Value: ExplanationsNotice}, {Key: "items", Value: listed}, {Key: "gaps", Value: gapsJSON(gaps)}}
}

// Excerpts turns the evidence a task wants into what a model is shown: the lines of each, as
// the source holds them now, from the first line of the evidence. A piece whose text is not
// there (it could not be read, or its source did not opt in) is left out and counted. Detected
// secrets are redacted.
func Excerpts(task ExplanationTask, graph *core.Graph, textOf func(evidenceID string) (string, bool)) ([]Excerpt, int) {
	var out []Excerpt
	left := 0
	for _, wanted := range task.Evidence {
		resolved := graph.Evidence(wanted.EvidenceID)
		content, found := textOf(wanted.EvidenceID)
		if resolved == nil || !found {
			left++
			continue
		}
		// Redacted here, whoever fetched the text: a secret never reaches a prompt.
		redacted, _ := pipeline.RedactText(content)
		label, _ := pipeline.RedactText(wanted.Label)
		lines := strings.Split(redacted, "\n")
		start := 1
		if resolved.Record.Locator.Lines != nil {
			start = resolved.Record.Locator.Lines.Start
		} else if wanted.From > 1 && wanted.From <= len(lines) {
			lines, start = lines[wanted.From-1:], wanted.From
		}
		shown := MaxExcerptLines
		if wanted.Lines > 0 {
			shown = min(shown, wanted.Lines)
		}
		lines = lines[:min(len(lines), shown)]
		if task.Kind == ExplainProject {
			// A line about how a repository is built and kept is shown empty: the summary of
			// the project has no use for it, and the lines keep their numbers (ADR 0033).
			lines = append([]string{}, lines...)
			for n, line := range lines {
				if upkeepText.MatchString(line) {
					// Only the clauses about upkeep: what the service is stays (ADR 0035).
					lines[n] = withoutUpkeepClauses(line)
				}
			}
		}
		// Lines another excerpt of the task already shows are not shown twice.
		if within := slices.ContainsFunc(out, func(other Excerpt) bool {
			return other.SourceID == resolved.Record.Locator.SourceID && other.Path == resolved.Record.Locator.Path &&
				other.Start <= start && start+len(lines)-1 <= other.End
		}); within {
			continue
		}
		out = append(out, Excerpt{
			ID: "e" + strconv.Itoa(len(out)+1), EvidenceID: wanted.EvidenceID,
			SourceID: resolved.Record.Locator.SourceID, Path: resolved.Record.Locator.Path, ContentHash: resolved.Record.ContentHash,
			Start: start, End: start + len(lines) - 1, Lines: lines, Label: pipeline.SafeText(label, 300),
		})
	}
	return out, left
}
