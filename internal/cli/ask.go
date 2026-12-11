package cli

import (
	"bufio"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
)

// ---------------------------------------------------------------------------------------------
// ask (ADR 0048)
// ---------------------------------------------------------------------------------------------

const (
	// Seeds a question finds by its own words, and those the question before it adds.
	askSeeds = 5
	// Entities that implement a thing a question names, at most, for each.
	askImplementing   = 2
	askEarlierSeeds   = 2
	defaultAskTimeout = 120
	// Records of the walk a model is told of, by name and type.
	askFacts = 30
	// Lines that give a setting its value, sent besides the excerpts, at most; and how far what
	// sets a setting is followed from it (ADR 0050).
	askValues     = 12
	askValueSteps = 4
)

// What a setting refers to and depends on: the way to what gives it its value.
var valueEdges = map[string]bool{"references": true, "depends_on": true}

var askCommand = command{
	name:    "ask",
	summary: "Ask a question about the project: a model answers from the lines search finds, every sentence cited and checked",
	usage:   "atlas ask [<question>] [--provider command|anthropic|openai|azure-openai|fake] [--command <program>] [--allow-network] [--dry-run [--report <file>]] [--timeout <seconds>]",
	options: map[string]option{
		"provider": {takesValue: true}, "command": {takesValue: true}, "allow-network": {}, "timeout": {takesValue: true},
		"dry-run": {}, "report": {takesValue: true},
	},
	run: runAsk,
}

// asker answers the questions of one project, with one provider.
type asker struct {
	project *project
	// The build that asks: what an index run remembered is of one build (remembered).
	build        string
	opened       *openedIndex
	provider     agent.Provider
	allowNetwork bool
	// Only what would be sent is worked out; the provider is not asked (ADR 0072).
	dryRun   bool
	timeout  time.Duration
	language string
	allowed  map[string]bool
}

// asked is an answer and what it was made from.
type asked struct {
	reply    *agent.Reply
	excerpts []agent.Excerpt
	// Excerpts not sent because their source did not opt in, by source.
	notOptedIn map[string]int
	// The lines of evidence left out and why, as the sheet of a dry run names them (ADR 0109).
	leftOut []leftOutLines
	// Why the provider gave no answer that could be read, or empty.
	failed string
	// What to try, when nothing was found (ADR 0076).
	suggested *suggestions
	// The kinds of source none of which is connected, as positions of consultable.
	notConnected []int
	// The words of the question searched for through the vocabulary, as "term → word".
	through []string
	// How many records the index holds of each kind the question asks for every one of.
	whole []wholeCount
	// What a change the question asks about reaches, as atlas impact says it (the eighth
	// interviews), or nil.
	change *query.ChangeImpact
	// Where that change starts and why, in a line.
	start string
}

// newAsker reads what every question of a run needs: the provider, the index and the sources
// that may be sent. The failures are those of providerFor, no_source_opted_in and the index.
// noSourceOptedIn is the failure of a project none of whose sources may be sent to a model.
const noSourceOptedIn = "no_source_opted_in"

func newAsker(in input) (*asker, *core.Failure) {
	provider, failure := providerFor(in, providerCommand)
	if failure != nil {
		return nil, failure
	}
	timeout, failure := positiveOption(in, "timeout", defaultAskTimeout, 3600)
	if failure != nil {
		return nil, failure
	}
	allowed := map[string]bool{}
	for _, id := range in.project.agentExtraction {
		allowed[id] = true
	}
	if len(allowed) == 0 {
		return nil, fail(noSourceOptedIn, `No source may be sent to a model. Set "agentExtraction": true on the sources whose text may be sent, in `+configFile+`.`)
	}
	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	language := languageNamed(in.io.Locale, "en")
	if lang, given := in.arguments.value("lang"); given {
		language = languageNamed(lang, "en")
	}
	return &asker{
		project: in.project, build: in.io.build(), opened: opened, provider: provider, allowNetwork: in.arguments.flags["allow-network"],
		timeout: time.Duration(timeout) * time.Second, language: language, allowed: allowed,
	}, nil
}

// refusal says why the provider may not be asked, or is empty.
func (a *asker) refusal() string { return agent.Refusal(a.provider, a.allowNetwork) }

// seeds are the entities a question starts from: what its words find, then what the question
// before it finds.
func (a *asker) seeds(question string, history []agent.Turn) ([]string, []string) {
	var out, through []string
	documents := map[string]bool{}
	find := func(text string, most int) {
		limit := float64(askSeeds)
		// A question that asks several things is searched for each, and the hits of its parts
		// taken in turn (ADR 0161).
		var ranked [][]string
		for _, part := range query.QuestionParts(text) {
			// By the words of the question, as search finds them (ADR 0085). Not as for a reader:
			// a section is sent by its own lines.
			found, failure := query.SearchIndex(a.opened.index, query.SearchRequest{Query: jstext.Slice16(query.QuestionQuery(part), 200), Limit: &limit, Words: a.opened.words})
			if failure != nil {
				continue
			}
			for _, pair := range throughTheVocabulary(found) {
				if !slices.Contains(through, pair) {
					through = append(through, pair)
				}
			}
			ids := make([]string, len(found.Hits))
			for i, hit := range found.Hits {
				ids[i] = hit.Entity.ID
			}
			ranked = append(ranked, ids)
		}
		added := 0
		for at := 0; added < most; at++ {
			more := false
			for _, ids := range ranked {
				if at >= len(ids) {
					continue
				}
				more = true
				// A record drawn from a document already taken says nothing more of it: the file
				// of a decision after the decision (ADR 0161).
				document := a.documentOf(ids[at])
				if added < most && !slices.Contains(out, ids[at]) && (document == "" || !documents[document]) {
					out = append(out, ids[at])
					added++
					if document != "" {
						documents[document] = true
					}
				}
			}
			if !more {
				break
			}
		}
	}
	find(question, askSeeds)
	if len(history) > 0 {
		find(history[len(history)-1].Question, askEarlierSeeds)
	}
	return out, through
}

// ask answers one question in its conversation. The caller has asked refusal first. With
// written, each sentence the check keeps is handed to it as soon as the model has written it,
// as the answer will give it (ADR 0052).
func (a *asker) ask(question string, history []agent.Turn, written func(sentence jsonx.Object)) *asked {
	return a.askTelling(question, history, written, func(string) {})
}

// The steps of an answer a reader waiting for it is told of (ADR 0076).
const (
	stepSearching = "searching"
	stepReading   = "reading"
	stepAsking    = "asking"
)

// askTelling is ask, telling progress each step as it begins.
func (a *asker) askTelling(question string, history []agent.Turn, written func(sentence jsonx.Object), progress func(step string)) *asked {
	// Nothing is sent of an index written by other rules for secrets (ADR 0099, decision 9): a
	// server may have been started before the rules changed.
	if refused := rulesRefusal(a.project); refused != nil {
		return &asked{notOptedIn: map[string]int{}, failed: refused.Code,
			reply: &agent.Reply{Question: question, Language: a.language, Provider: a.provider.ProviderID(), Sentences: []agent.Sentence{}, Dropped: map[string]int{}}}
	}
	graph := a.opened.graph
	progress(stepSearching)
	out := &asked{notOptedIn: map[string]int{}}
	out.whole = wholeOf(question, query.CardsOf(a.opened.index, graph, auditRules, nil), func() int {
		document, failure := featuresDocument(a.opened, "")
		if failure != nil {
			return 0
		}
		count, _ := document.Get("count")
		number, _ := count.(int)
		return number
	})
	var wanted []agent.Wanted
	valueCount := 0
	facts := []any{}
	anyReplaced := false
	var impactFact any
	// What the question names comes first, then what its words find (ADR 0098).
	subjects := a.subjectsOf(question)
	found, through := a.seeds(question, history)
	out.through = through
	var seeds []string
	for _, entity := range subjectEntities(subjects, found) {
		if len(seeds) < askSubjectSeeds && !slices.Contains(seeds, entity.ID) {
			seeds = append(seeds, entity.ID)
		}
	}
	// What implements a thing the question names holds what it is set to: the code of a command
	// (ADR 0161).
	for _, id := range slices.Clone(seeds) {
		taken := 0
		for _, edge := range graph.RelationshipsOf(id) {
			if edge.Type == "implements" && edge.To == id && taken < askImplementing && !slices.Contains(seeds, edge.From) {
				seeds = append(seeds, edge.From)
				taken++
			}
		}
	}
	for _, id := range found {
		if !slices.Contains(seeds, id) {
			seeds = append(seeds, id)
		}
	}
	if len(seeds) > 0 {
		found, failure := query.GroundContext(a.opened.index, graph, query.ContextRequest{Question: question, SeedIDs: seeds, Words: a.opened.words})
		// A question that asks what a change breaks is answered with what atlas impact says of
		// where it starts (the eighth interviews): the model is handed it when the start may be
		// named to it.
		if failure == nil && query.AsksImpact(question) {
			if change := query.ChangeImpactOf(a.opened.index, graph, found, testReading(a.project, graph, nil)); change != nil {
				out.change, out.start = change, startLine(graph, change)
				if fact := changeFact(change, func(id string) bool {
					entity := graph.Entity(id)
					return entity != nil && a.nameOf(entity) != ""
				}); fact != nil {
					impactFact = fact
				}
			}
		}
		if failure == nil {
			// The seeds first, in the order search ranked them, then the rest of the walk.
			entities := slices.Clone(found.Entities)
			slices.SortStableFunc(entities, func(x, y *core.Entity) int {
				rank := func(entity *core.Entity) int {
					if at := slices.Index(seeds, entity.ID); at >= 0 {
						return at
					}
					return len(seeds)
				}
				return rank(x) - rank(y)
			})
			seen := map[string]bool{}
			// The lines that give a setting of the walk its value, following what sets it: a
			// declaration to the arguments of each call, an argument to the variable it reads, a
			// variable to the line of a variable file (ADR 0050).
			var values []agent.Wanted
			reached := map[string]bool{}
			var follow func(id string, steps int)
			follow = func(id string, steps int) {
				entity := graph.Entity(id)
				if entity == nil || entity.Type != "configuration" || reached[id] || len(values) >= askValues {
					return
				}
				reached[id] = true
				label := a.nameOf(entity)
				for _, claim := range graph.ClaimsAbout(id) {
					if claim.Status != core.ConfirmedFact {
						continue
					}
					for _, evidenceID := range claim.EvidenceIDs {
						resolved := graph.Evidence(evidenceID)
						if resolved == nil || seen[evidenceID] || len(values) >= askValues {
							continue
						}
						seen[evidenceID] = true
						if !a.allowed[resolved.Record.Locator.SourceID] {
							out.notOptedIn[resolved.Record.Locator.SourceID]++
							out.leftOut = append(out.leftOut, leftOutOf(resolved.Record.Locator, leftOutNotOptedIn))
							continue
						}
						values = append(values, agent.Wanted{EvidenceID: evidenceID, Label: label})
					}
				}
				if steps == 0 {
					return
				}
				for _, edge := range graph.RelationshipsOf(id) {
					if edge.From == id && valueEdges[edge.Type] {
						follow(edge.To, steps-1)
					}
				}
			}
			for _, entity := range entities {
				follow(entity.ID, askValueSteps)
			}
			for _, entity := range entities {
				label := a.nameOf(entity)
				if len(facts) < askFacts && label != "" {
					fact := jsonx.Object{{Key: "id", Value: entity.ID}, {Key: "type", Value: entity.Type}, {Key: "name", Value: entity.Name}, {Key: "status", Value: entity.Status}}
					// A decision another supersedes says so, and what is the rule now (ADR 0187).
					if replaced := query.Replaced(graph, []string{entity.ID}); len(replaced) > 0 {
						fact = append(fact, jsonx.Member{Key: "replacedBy", Value: replaced[0].SupersededBy})
						if replaced[0].Current != "" {
							fact = append(fact, jsonx.Member{Key: "current", Value: replaced[0].Current})
						}
						anyReplaced = true
					}
					facts = append(facts, fact)
				}
				// What a decision decided, by the lines it cites, before the whole text the record
				// is drawn from (ADR 0161): the lines of the decision, not the first lines of its
				// document.
				for _, id := range append(statedLines(graph, entity.ID), entity.EvidenceIDs...) {
					resolved := graph.Evidence(id)
					if resolved == nil || seen[id] {
						continue
					}
					seen[id] = true
					if !a.allowed[resolved.Record.Locator.SourceID] {
						out.notOptedIn[resolved.Record.Locator.SourceID]++
						out.leftOut = append(out.leftOut, leftOutOf(resolved.Record.Locator, leftOutNotOptedIn))
						continue
					}
					if len(wanted) < 2*agent.MaxAnswerExcerpts {
						wanted = append(wanted, agent.Wanted{EvidenceID: id, Label: label})
					}
				}
			}
			// What was decided before a study made before the decision (ADR 0050).
			slices.SortStableFunc(wanted, func(x, y agent.Wanted) int {
				return b2i(a.kindOf(x) == agent.KindResearch) - b2i(a.kindOf(y) == agent.KindResearch)
			})
			wanted = append(values, wanted...)
			valueCount = len(values)
		}
	}
	texts := map[string]string{}
	if len(wanted) > 0 {
		progress(stepReading)
		withheldAt := withheldLinesMeeting(graph)
		ids := []string{}
		for _, piece := range wanted {
			resolved := graph.Evidence(piece.EvidenceID)
			if resolved == nil {
				continue
			}
			locator := resolved.Record.Locator
			at := withheldAt(locator.SourceID, locator.Path, locator.Lines)
			if len(at) == 0 {
				ids = append(ids, piece.EvidenceID)
				continue
			}
			left := leftOutOf(locator, leftOutWithheld)
			for _, lines := range at {
				if lines != nil {
					left.withheldAt = append(left.withheldAt, [2]int{lines.Start, lines.End})
				}
			}
			out.leftOut = append(out.leftOut, left)
		}
		fetched, _ := core.FetchEvidence(context.Background(), graph, ids, a.project.adapters, core.FetchOptions{
			Limits: jsonx.Object{{Key: "maxDocuments", Value: float64(quoteBatch)}, readAgain},
		})
		var unchanged func(core.Locator) bool
		for _, outcome := range fetched {
			// Text that changed since the index was written is not what the records point at.
			// Nor is a text that reads as an instruction to a model sent (ADR 0109, decision 6).
			if outcome.Outcome != core.OutcomeFetched && outcome.Outcome != core.OutcomeUnverifiable {
				continue
			}
			resolved := graph.Evidence(outcome.EvidenceID)
			if resolved == nil {
				continue
			}
			// Of a text with a detected secret no hash says whether it changed: the size and the time
			// its document was last written do, and it is sent without the lines of its secrets (ADR
			// 0189).
			read, secret := string(outcome.Text), map[int]bool(nil)
			if outcome.Outcome == core.OutcomeUnverifiable {
				if unchanged == nil {
					unchanged = unchangedSince(a.project, a.build)
				}
				if !unchanged(resolved.Record.Locator) {
					continue
				}
				if read, secret = secretLinesNow(a.project, resolved.Record.Locator); secret == nil {
					out.leftOut = append(out.leftOut, leftOutOf(resolved.Record.Locator, leftOutSecretWord))
					continue
				}
			}
			if agent.ReadsAsInstruction(read) {
				out.leftOut = append(out.leftOut, leftOutOf(resolved.Record.Locator, leftOutInstruction))
				continue
			}
			// A line that suggests a secret is left out, and the rest is sent, each line in its
			// place (ADR 0099, ADR 0161).
			text, held := withoutHeldLines(read, secret)
			first := 1
			if resolved.Record.Locator.Lines != nil {
				first = resolved.Record.Locator.Lines.Start
			}
			for _, line := range held {
				left := leftOutOf(resolved.Record.Locator, leftOutSecretWord)
				if line.Review {
					left.reason = leftOutReview
				}
				left.start, left.end, left.word = first+line.Line-1, first+line.Line-1, line.Word
				out.leftOut = append(out.leftOut, left)
			}
			// What a person said, quoted in a record, is not evidence of the system (the ninth
			// interviews).
			text, remarks := withoutRemarks(text)
			for _, n := range remarks {
				left := leftOutOf(resolved.Record.Locator, leftOutRemark)
				left.start, left.end = first+n-1, first+n-1
				out.leftOut = append(out.leftOut, left)
			}
			texts[outcome.EvidenceID] = text
		}
	}
	wanted = a.pointed(question, subjects, wanted, valueCount, texts)
	excerpts, _ := agent.Excerpts(agent.ExplanationTask{Kind: agent.TaskAnswer, Evidence: wanted}, graph, func(id string) (string, bool) {
		text, found := texts[id]
		return text, found
	})
	out.excerpts = excerpts[:min(len(excerpts), agent.MaxAnswerExcerpts+valueCount)]
	if a.dryRun {
		// What would be sent is known; nothing is (ADR 0072).
		out.reply = &agent.Reply{Question: question, Language: a.language, Provider: a.provider.ProviderID(), Sentences: []agent.Sentence{}, Dropped: map[string]int{}}
		return out
	}
	options := agent.ExplainOptions{Language: a.language, AllowNetwork: a.allowNetwork, Timeout: a.timeout}
	if written != nil {
		options.Checked = func(sentence agent.Sentence, shown string) {
			written(agent.SentenceJSON(sentence, shown, out.excerpts))
		}
	}
	if len(out.excerpts) > 0 {
		progress(stepAsking)
	}
	given := jsonx.Object{{Key: "records", Value: facts}}
	if impactFact != nil {
		given = append(given, jsonx.Member{Key: "impact", Value: impactFact})
	}
	reply, outcome := agent.Answer(context.Background(), a.provider, agent.Asked{Text: question, History: history, Facts: given, Subjects: subjectTexts(subjects), Replaced: anyReplaced}, out.excerpts, options)
	if reply == nil {
		// The provider failed, or what it answered could not be read: nothing is shown.
		reply = &agent.Reply{Question: question, Language: a.language, Provider: a.provider.ProviderID(), Sentences: []agent.Sentence{}, Dropped: map[string]int{}}
		out.failed = outcome.Why
	}
	out.reply = reply
	if !reply.Found {
		out.suggested = a.suggest(question, subjects)
		if query.AsksWhy(question) {
			// Where a reason would be written, as the Deep Dive says (ADR 0098).
			settings := subjectEntities(subjects, seeds)
			if len(subjects) == 0 {
				for _, id := range seeds {
					if entity := graph.Entity(id); entity != nil {
						settings = append(settings, entity)
					}
				}
			}
			out.suggested.writeIn = a.whereToWrite(settings)
		}
	}
	out.notConnected = a.notConnected()
	return out
}

// nameOf is the name of a record as a model may be told it: only when all its evidence is of a
// source that opted in, as a feature is named (ADR 0029); empty otherwise. In the facts, and as
// what an excerpt is of, whichever way the excerpt was reached.
func (a *asker) nameOf(entity *core.Entity) string {
	if len(entity.EvidenceIDs) == 0 || slices.ContainsFunc(entity.EvidenceIDs, func(id string) bool {
		resolved := a.opened.graph.Evidence(id)
		return resolved == nil || !a.allowed[resolved.Record.Locator.SourceID]
	}) {
		return ""
	}
	return entity.Name
}

// kindOf is what the document of a piece of evidence is, from its path and the headings of the
// record it is wanted for.
func (a *asker) kindOf(wanted agent.Wanted) string {
	resolved := a.opened.graph.Evidence(wanted.EvidenceID)
	if resolved == nil {
		return ""
	}
	return agent.DocumentKind(resolved.Record.Locator.Path, wanted.Label)
}

func count(dropped map[string]int) int {
	total := 0
	for _, n := range dropped {
		total += n
	}
	return total
}

func b2i(value bool) int {
	if value {
		return 1
	}
	return 0
}

// JSON is the answer and what it was made from.
func (a *asked) JSON() jsonx.Object {
	excerpts := []any{}
	for _, excerpt := range a.excerpts {
		entry := jsonx.Object{
			{Key: "sourceId", Value: excerpt.SourceID}, {Key: "path", Value: excerpt.Path},
			{Key: "lines", Value: jsonx.Object{{Key: "start", Value: excerpt.Start}, {Key: "end", Value: excerpt.End}}},
		}
		if kind := agent.DocumentKind(excerpt.Path, excerpt.Label); kind != "" {
			entry = append(entry, jsonx.Member{Key: "kind", Value: kind})
		}
		excerpts = append(excerpts, entry)
	}
	notSent := jsonx.Object{}
	for _, source := range sortedKeys(a.notOptedIn) {
		notSent = append(notSent, jsonx.Member{Key: source, Value: a.notOptedIn[source]})
	}
	out := append(a.reply.JSON(), jsonx.Member{Key: "excerpts", Value: excerpts}, jsonx.Member{Key: "notOptedIn", Value: notSent})
	if a.failed != "" {
		out = append(out, jsonx.Member{Key: "failed", Value: a.failed})
	}
	if a.suggested != nil {
		out = append(out, jsonx.Member{Key: "suggestions", Value: a.suggested.JSON()})
	}
	if len(a.through) > 0 {
		out = append(out, jsonx.Member{Key: "throughVocabulary", Value: a.through})
	}
	if len(a.whole) > 0 {
		out = append(out, jsonx.Member{Key: "whole", Value: wholeJSON(a.whole)})
	}
	if a.change != nil {
		out = append(out, jsonx.Member{Key: "changeImpact", Value: a.change.JSON()})
	}
	return append(out, jsonx.Member{Key: "notConnected", Value: notConnectedJSON(a.notConnected, a.reply.Language)})
}

// text is the answer for a reader: each sentence with the numbers of its citations, then the
// citations.
func (a *asked) text() []string {
	reply := a.reply
	lines := []string{"Question: " + reply.Question}
	if a.change != nil {
		// What a change breaks is answered first by what atlas impact counts, whatever a model
		// answers (the ninth interviews).
		lines = append(lines, impactAnswer(a.change), a.start)
	}
	switch {
	case a.change != nil && a.failed == "" && (!reply.Found || reply.Unverified || len(reply.OffSubject) > 0):
		// The impact answers; nothing a model wrote is added to it.
	case a.change != nil && a.failed == "":
		lines = append(lines, "Besides, inferred by "+reply.Provider+" from the lines it cites; not a record:")
		lines = append(lines, a.paragraph()...)
	case a.failed != "":
		lines = append(lines, "No answer: the model failed ("+a.failed+").")
	case reply.Unverified:
		lines = append(lines, "No sentence of the answer could be checked: "+number(count(reply.Dropped))+" sentences were dropped, as none was found in the lines it cites. The excerpts sent are in --json.")
	case len(reply.OffSubject) > 0:
		lines = append(lines, "No record answers this question: nothing the answer cites names "+strings.Join(reply.OffSubject, ", ")+".")
	case !reply.Found:
		lines = append(lines, "No record answers this question.")
	default:
		lines = append(lines, "Answer, inferred by "+reply.Provider+" from the lines it cites; not a record:")
		lines = append(lines, a.paragraph()...)
	}
	dropped := 0
	for _, count := range reply.Dropped {
		dropped += count
	}
	if dropped > 0 {
		lines = append(lines, "Not shown: "+number(dropped)+" sentences the check did not find in the lines they cite")
	}
	if reply.Partial {
		lines = append(lines, "Only part of the answer could be checked: what is shown may leave out what the dropped sentences said.")
	}
	if len(a.whole) > 0 {
		lines = append(lines, wholeSentence(a.whole, reply.Language, reply.Found && !reply.Unverified && a.failed == ""))
	}
	for _, source := range sortedKeys(a.notOptedIn) {
		lines = append(lines, "Not sent, its source did not opt in: "+number(a.notOptedIn[source])+" excerpts of "+source)
	}
	if len(a.through) > 0 {
		lines = append(lines, "Searched through the vocabulary: "+strings.Join(a.through, ", "))
	}
	if a.suggested != nil && a.suggested.writeIn != nil {
		lines = append(lines, a.suggested.writeIn.sentence())
	}
	if a.suggested != nil {
		// A question that lists is pointed to where every one is listed, above, not to write a
		// reason (the eighth interviews).
		if !a.suggested.near && a.suggested.writeIn == nil && len(a.whole) == 0 {
			// Where to write what would answer it (ADR 0085).
			lines = append(lines, "Nothing recorded is near the question. Writing the reason into a decision record (ADR) or a comment next to the setting would let it be answered.")
		}
		if len(a.suggested.rephrasings) > 0 {
			lines = append(lines, "You could ask:")
			for _, question := range a.suggested.rephrasings {
				lines = append(lines, "  "+question)
			}
		}
		if len(a.suggested.documents) > 0 {
			lines = append(lines, "Documents near the question:")
			for _, ref := range a.suggested.documents {
				lines = append(lines, "  "+ref.sourceID+" "+ref.path)
			}
		}
	}
	lines = append(lines, notConnectedLines(a.notConnected, reply.Question)...)
	return lines
}

// changeFact is what a model is handed of what a change reaches: only what may be named to it
// (ADR 0029), the code and the tests of a source that did not opt in left out; nil when the start
// may not be named.
func changeFact(change *query.ChangeImpact, named func(id string) bool) jsonx.Object {
	if !named(change.TargetID) {
		return nil
	}
	shown := *change
	keep := func(names, ids []string) []string {
		out := []string{}
		for i, id := range ids {
			if i < len(names) && named(id) {
				out = append(out, names[i])
			}
		}
		return out
	}
	shown.FirstCode = keep(change.FirstCode, change.FirstCodeIDs)
	inText := keep(change.FirstTests[:min(change.FirstTestsInText, len(change.FirstTests))], change.FirstTestIDs)
	shown.FirstTests = keep(change.FirstTests, change.FirstTestIDs)
	shown.FirstTestsInText = len(inText)
	shown.FirstTestDetails = nil
	for i, test := range change.FirstTestDetails {
		if i < len(change.FirstTests) && named(test.ID) && (test.Through == "" || named(test.Through)) {
			shown.FirstTestDetails = append(shown.FirstTestDetails, test)
		}
	}
	return shown.JSON().(jsonx.Object)
}

// paragraph is the answer of a model as one paragraph, each sentence with the numbers of its
// citations, then the citations.
func (a *asked) paragraph() []string {
	reply := a.reply
	var lines []string
	var cited []agent.Citation
	// One paragraph, as a person reads it: each sentence as it is shown (ADR 0051).
	texts := make([]string, len(reply.Sentences))
	for i, sentence := range reply.Sentences {
		texts[i] = sentence.Text
	}
	shown := agent.ShownSentences(texts)
	paragraph := ""
	for i, sentence := range reply.Sentences {
		marks := ""
		for _, citation := range sentence.Citations {
			at := slices.IndexFunc(cited, func(known agent.Citation) bool {
				return known.EvidenceID == citation.EvidenceID && known.Start == citation.Start && known.End == citation.End
			})
			if at < 0 {
				cited = append(cited, citation)
				at = len(cited) - 1
			}
			marks += "[" + number(at+1) + "]"
		}
		// The marks of a sentence end it: the next one, in either language, begins after a
		// space (ADR 0085).
		if i > 0 {
			paragraph += " "
		}
		// A terminal draws no backquote: a name in them is shown as it is (the interviews
		// of 2026-11-30). --json keeps the sentence as it was written.
		paragraph += strings.ReplaceAll(shown[i], "`", "") + " " + marks
	}
	lines = append(lines, "  "+paragraph)
	lines = append(lines, "Citations:")
	for i, citation := range cited {
		line := "  [" + number(i+1) + "] " + citation.SourceID + " " + citation.Path + ":" + number(citation.Start) + "-" + number(citation.End)
		if kind := reply.Kinds[citation.EvidenceID]; kind != "" {
			line += " [" + kind + "]"
		}
		if citation.Quote != "" {
			line += ` "` + citation.Quote + `"`
		}
		lines = append(lines, line)
	}
	return lines
}

// impactAnswer is the first sentence of the answer to what a change breaks (the ninth
// interviews): what atlas impact counts, the tests to look at first with why, and why the counts
// are a lower bound. It is atlas's count, not what a model inferred.
func impactAnswer(change *query.ChangeImpact) string {
	line := "Answer: changing " + change.TargetName + " affects " + number(change.Code) + " of code, " + number(change.Tests) + " tests and " + number(change.Documents) + " documents, as atlas impact counts them."
	if len(change.FirstTests) > 0 {
		var tests []string
		for i, name := range change.FirstTests[:min(len(change.FirstTests), maxTestsNamed)] {
			if i < len(change.FirstTestDetails) {
				name += " (" + firstTestWhy(change.FirstTestDetails[i]) + ")"
			}
			tests = append(tests, name)
		}
		line += " Look first at " + strings.Join(tests, ", ") + "."
	}
	if change.Complete {
		return line + " The counts are complete."
	}
	var why []string
	for _, reason := range change.Incomplete {
		said, known := incompleteWords[reason.Reason]
		if !known {
			said = incompleteWords[""]
		}
		if !slices.Contains(why, said) {
			why = append(why, said)
		}
	}
	if len(why) == 0 {
		why = append(why, incompleteWords[""])
	}
	return line + " The counts are a lower bound: " + strings.Join(why, "; ") + " (atlas impact " + change.TargetID + ")."
}

// incompleteWords say why the counts of an impact are a lower bound, by the reason it gives.
var incompleteWords = map[string]string{
	"limit":              "the walk stopped at its limits",
	"gap":                "some of what it reaches is unknown, disputed or not analysed",
	"not_analysed":       "entities of its kind with something unknown may depend on it too",
	"usage_not_analysed": "where the constant is used outside its file is not analysed",
	"variable_not_found": "the variable it sets is not found",
	"":                   "something of it is not analysed",
}

// refusedMessage says why a provider was not asked, and what to do.
func refusedMessage(provider agent.Provider) string {
	return "The provider " + provider.ProviderID() + " sends what it is given off this machine. Run again with --allow-network, or name a model of this machine in the environment: " +
		envModelProvider + "=command " + envModelCommand + `="<program>" ` + envModelLocal + "=1."
}

func runAsk(in input) (*output, *core.Failure) {
	asker, failure := newAsker(in)
	if failure != nil {
		return nil, failure
	}
	if failure := rulesRefusal(in.project); failure != nil {
		return nil, failure
	}
	dryRun := in.arguments.flags["dry-run"]
	report, failure := reportOption(in, dryRun)
	if failure != nil {
		return nil, failure
	}
	question := strings.Join(in.positionals, " ")
	if dryRun {
		if question == "" {
			return nil, fail(usage, "ask --dry-run needs a question")
		}
		return askDryRun(in, asker, question, report)
	}
	if why := asker.refusal(); why != "" {
		return nil, fail(why, refusedMessage(asker.provider))
	}
	if question != "" {
		if jstext.Len16(question) > agent.MaxQuestionCharacters {
			return nil, fail(usage, "A question is at most 1000 characters")
		}
		// What it is doing, while it does it, for a person at the terminal; not with --json.
		progress := func(string) {}
		if !in.arguments.flags["json"] {
			progress = func(step string) { in.io.Stderr(progressLine(step, asker.provider.ProviderID()) + "\n") }
		}
		answer := asker.askTelling(question, nil, nil, progress)
		return &output{data: answer.JSON(), text: answer.text()}, nil
	}
	// Questions one a line, a conversation, until the input ends. Nothing of it is kept.
	reader := in.io.Stdin
	if reader == nil {
		reader = strings.NewReader("")
	}
	var history []agent.Turn
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
	for scanner.Scan() {
		question := jstext.Trim(scanner.Text())
		if question == "" {
			continue
		}
		question = jstext.Slice16(question, agent.MaxQuestionCharacters)
		answer := asker.ask(question, history, nil)
		if in.arguments.flags["json"] {
			in.io.Stdout(jsonx.Stringify(answer.JSON(), 0) + "\n")
		} else {
			in.io.Stdout(strings.Join(answer.text(), "\n") + "\n\n")
		}
		history = append(history, answer.reply.Turn())
	}
	return nil, nil
}

// askDryRun says what one question would send, where to and when, and asks nothing.
func askDryRun(in input, a *asker, question string, report bool) (*output, *core.Failure) {
	if jstext.Len16(question) > agent.MaxQuestionCharacters {
		return nil, fail(usage, "A question is at most 1000 characters")
	}
	a.dryRun = true
	answer := a.ask(question, nil, nil)
	lines := []string{"Question: " + question, "Excerpts that would be sent: " + number(len(answer.excerpts))}
	for _, excerpt := range answer.excerpts {
		lines = append(lines, "    "+excerpt.SourceID+" "+excerpt.Path+" lines "+number(excerpt.Start)+"-"+number(excerpt.End))
	}
	for _, source := range sortedKeys(answer.notOptedIn) {
		lines = append(lines, "Not sent, its source did not opt in: "+number(answer.notOptedIn[source])+" excerpts of "+source)
	}
	leftOut := mergedLeftOut(answer.leftOut)
	for _, left := range leftOut {
		lines = append(lines, "Left out: "+left.source+" "+left.path+" "+left.lines("en")+" ("+left.why("en")+")")
	}
	lines = append(lines, "Dry run: nothing was sent.", "Sent to: "+destinationOf(a.provider), "Planned at: "+in.io.Now())
	shown := ""
	if report {
		tokens := 0
		for _, excerpt := range answer.excerpts {
			tokens += (jstext.Len16(strings.Join(excerpt.Lines, "\n")) + 3) / 4
		}
		sheet := approvalSheet(a.language, "atlas ask --dry-run", in.io.Now(), a.provider, question, in.project.agentExtraction, answer.excerpts, answer.notOptedIn, leftOut, tokens, in.project.isLocal)
		var failure *core.Failure
		if shown, failure = writeReport(in, sheet); failure != nil {
			return nil, failure
		}
		lines = append(lines, "Wrote the sheet of what would be sent: "+shown)
	}
	excerpts := []any{}
	for _, excerpt := range answer.excerpts {
		excerpts = append(excerpts, jsonx.Object{
			{Key: "sourceId", Value: excerpt.SourceID}, {Key: "path", Value: excerpt.Path},
			{Key: "lines", Value: jsonx.Object{{Key: "start", Value: excerpt.Start}, {Key: "end", Value: excerpt.End}}},
		})
	}
	notSent := jsonx.Object{}
	for _, source := range sortedKeys(answer.notOptedIn) {
		notSent = append(notSent, jsonx.Member{Key: source, Value: answer.notOptedIn[source]})
	}
	data := jsonx.Object{
		{Key: "question", Value: question}, {Key: "dryRun", Value: true}, {Key: "provider", Value: a.provider.ProviderID()},
		{Key: "destination", Value: destinationOf(a.provider)}, {Key: "plannedAt", Value: in.io.Now()},
		{Key: "excerpts", Value: excerpts}, {Key: "notOptedIn", Value: notSent}, {Key: "leftOut", Value: leftOutJSON(leftOut)},
		{Key: "report", Value: nilIfEmpty(shown)},
	}
	return &output{data: data, text: lines}, nil
}

// progressLine says a step of an answer as it begins.
func progressLine(step, provider string) string {
	switch step {
	case stepSearching:
		return "Searching the index..."
	case stepReading:
		return "Reading the lines it found..."
	}
	return "Asking " + provider + "; each sentence is checked against the lines it cites..."
}

// statedLines are the evidence of what the records about an entity state that cites lines of a
// text (ADR 0161): what was decided or proposed, then the facts, such as the context of a
// decision. A line alone (the status of a decision) is left to the whole text.
func statedLines(graph *core.Graph, id string) []string {
	var out []string
	for _, statuses := range [][]string{{core.ConfirmedDecision, core.Proposal}, {core.ConfirmedFact}} {
		for _, claim := range graph.ClaimsAbout(id) {
			if !slices.Contains(statuses, claim.Status) {
				continue
			}
			for _, evidenceID := range claim.EvidenceIDs {
				resolved := graph.Evidence(evidenceID)
				if resolved == nil || resolved.Record.Locator.Lines == nil || resolved.Record.Locator.Lines.End <= resolved.Record.Locator.Lines.Start || slices.Contains(out, evidenceID) {
					continue
				}
				out = append(out, evidenceID)
			}
		}
	}
	return out
}

// documentOf is the one document all the evidence of an entity is the whole of, or empty.
func (a *asker) documentOf(id string) string {
	entity := a.opened.graph.Entity(id)
	if entity == nil || len(entity.EvidenceIDs) == 0 {
		return ""
	}
	document := ""
	for _, evidenceID := range entity.EvidenceIDs {
		resolved := a.opened.graph.Evidence(evidenceID)
		if resolved == nil || resolved.Record.Locator.Lines != nil {
			return ""
		}
		path := resolved.Record.Locator.SourceID + " " + resolved.Record.Locator.Path
		if document != "" && document != path {
			return ""
		}
		document = path
	}
	return document
}

// Lines shown before the line of a whole text that holds a word of the question.
const askLinesBefore = 3

// proseFile is the path of a document of prose, which its sections and its records cite by
// their lines; what is shown of a file of code is found by its lines.
var proseFile = jstext.MustCompile(`\.(md|markdown|txt|adoc|rst)$`, "i")

// pointed are the evidence wanted for a question with each whole text of code shown from its first line
// that holds a word of the question, other than the names it is about and the words of the path
// of the text, and those texts first after the values (ADR 0161): the line of a code file that
// sets a constant, not its first 40 lines.
func (a *asker) pointed(question string, subjects []subject, wanted []agent.Wanted, values int, texts map[string]string) []agent.Wanted {
	named := jstext.ToLower(strings.Join(subjectTexts(subjects), " "))
	var words []string
	for _, word := range query.QuestionWords(question) {
		if !strings.Contains(named, word) {
			words = append(words, word)
		}
	}
	var held, rest []agent.Wanted
	for _, piece := range wanted[values:] {
		resolved := a.opened.graph.Evidence(piece.EvidenceID)
		text, found := texts[piece.EvidenceID]
		if resolved == nil || !found || resolved.Record.Locator.Lines != nil || proseFile.MatchString(resolved.Record.Locator.Path) {
			rest = append(rest, piece)
			continue
		}
		path := jstext.ToLower(resolved.Record.Locator.Path)
		line := 0
		for n, said := range strings.Split(text, "\n") {
			lower := jstext.ToLower(said)
			if slices.ContainsFunc(words, func(word string) bool {
				return jstext.Len16(word) >= minSubject && !strings.Contains(path, word) && strings.Contains(lower, word)
			}) {
				line = n + 1
				break
			}
		}
		if line == 0 {
			rest = append(rest, piece)
			continue
		}
		piece.From = max(1, line-askLinesBefore)
		held = append(held, piece)
	}
	return append(append(slices.Clone(wanted[:values]), held...), rest...)
}

// remark is a line that quotes what a person said and names them after it: 「…」 (中村), "…" (Tanaka).
var remark = regexp.MustCompile(`[」”"][^「」“”"]*[（(][^()（）\s\d][^()（）\s]{0,19}[)）]`)

// withoutRemarks leaves out the lines of a text that quote what a person said (remark), each line
// in its place, and says which lines they are.
func withoutRemarks(text string) (string, []int) {
	lines := strings.Split(text, "\n")
	var left []int
	for i, line := range lines {
		if remark.MatchString(line) {
			lines[i] = ""
			left = append(left, i+1)
		}
	}
	if left == nil {
		return text, nil
	}
	return strings.Join(lines, "\n"), left
}

// secretLinesNow is the text behind evidence the index holds no hash of, as it reads now, and the
// lines of it, from 1, that a secret stands on. They are found in the whole document, as they were
// when it was indexed: the cited lines alone may not show that they are of a key, or that a value is
// the password another line names. Nil when the document cannot be read again, or when nothing is
// found on the lines now: what was detected there is then not known, and the text is not sent.
func secretLinesNow(p *project, locator core.Locator) (string, map[int]bool) {
	adapter, known := p.adapters[locator.SourceID]
	if !known {
		return "", nil
	}
	whole, reason := core.FetchWithin(context.Background(), adapter, core.Locator{SourceID: locator.SourceID, Path: locator.Path}, pipeline.MaxBytesPerDocument, changesTimeout)
	if reason != "" {
		return "", nil
	}
	first, last := 1, strings.Count(whole.Text, "\n")+1
	if locator.Lines != nil {
		first, last = locator.Lines.Start, min(last, locator.Lines.End)
	}
	var out map[int]bool
	for line := range pipeline.SecretLines(whole.Text, locator.Path) {
		if line >= first && line <= last {
			if out == nil {
				out = map[int]bool{}
			}
			out[line-first+1] = true
		}
	}
	return core.SelectLines(whole.Text, locator.Lines), out
}

// withoutHeldLines is a text with every line made empty that pipeline.HeldLines holds, the one
// judgment every output that quotes a text asks (ADR 0099, decision 9), and those lines: the line,
// not the whole text, is left out (ADR 0161). secret are lines of it, from 1, that are held besides.
func withoutHeldLines(text string, secret map[int]bool) (string, []pipeline.HeldLine) {
	held := pipeline.HeldLines(text)
	for line := range secret {
		if !slices.ContainsFunc(held, func(known pipeline.HeldLine) bool { return known.Line == line }) {
			held = append(held, pipeline.HeldLine{Line: line})
		}
	}
	slices.SortFunc(held, func(x, y pipeline.HeldLine) int { return x.Line - y.Line })
	if held == nil {
		return text, nil
	}
	lines := strings.Split(text, "\n")
	for _, line := range held {
		lines[line.Line-1] = ""
	}
	return strings.Join(lines, "\n"), held
}
