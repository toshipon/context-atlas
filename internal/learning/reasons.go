package learning

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Why, from what a project decides, proposes and disputes (ADR 0097): the reason a decision record
// gives, why a record that is still proposed is proposed, and which of the values records name for
// a setting it is set to now.

// The importance of a decision record to a newcomer, as weigh gives it.
const decisionImportance = 5

// How many sentences of a context are looked at for the one that tells the record apart.
const reasonSentences = 3

// The words a sentence that points back to the one before it opens with: it says nothing alone.
var pointsBack = map[string]bool{"this": true, "these": true, "those": true, "they": true, "then": true, "it": true, "both": true}

// sentencesOfText is a text cut into its sentences, by the ends brief knows.
func sentencesOfText(text string) []string {
	var sentences []string
	for text = plain(text); text != ""; text = plain(text) {
		first := firstSentence(text)
		sentences = append(sentences, cutLong(first))
		text = text[len(first):]
	}
	return sentences
}

// openingOf is how a sentence opens: its first four words, lower-cased, numbers aside.
func openingOf(sentence string) string {
	words := strings.Fields(jstext.ToLower(digits.ReplaceAllString(sentence, "#")))
	return strings.Join(words[:min(4, len(words))], " ")
}

// The fewest words of letters a reason in a language written with spaces has, and the fewest of
// one that says enough to be asked before another: "Reads were slow." says why when nothing else
// does; "The context was good." should not come before a sentence that says what was wrong.
const (
	fewestReasonWords = 3
	fullReasonWords   = 6
)

// wordsOfLetters is how many words of letters alone a sentence has, or, in a language written
// without spaces, as many as a full reason.
func wordsOfLetters(sentence string) int {
	for _, r := range sentence {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) {
			return fullReasonWords
		}
	}
	words := 0
	for _, field := range strings.Fields(sentence) {
		letters := true
		for _, r := range strings.Trim(field, ".,;:!?()[]\"'`") {
			letters = letters && unicode.IsLetter(r)
		}
		if letters {
			words++
		}
	}
	return words
}

// closes says whether a sentence closes what it opens: a sentence cut inside a quote or a
// parenthesis ("The owner: 「構成図が…。") is a piece of one.
func closes(sentence string) bool {
	return strings.Count(sentence, "(") == strings.Count(sentence, ")") && strings.Count(sentence, "「") == strings.Count(sentence, "」") &&
		strings.Count(sentence, "\"")%2 == 0
}

// reasonsOfRecords is the reasons each decision record with a context gives, the one to ask first
// first: the first sentences of its context that do not open as a sentence of another record's
// context does, do not point back to a sentence before them, do not open with a quote, do not lead
// into a list, say enough and close what they open, the short ones last (ADR 0097, decision 1). The first is offered as a wrong reason next to
// other records; a question takes the first that passes the gate.
func (g *generator) reasonsOfRecords() map[string][]string {
	contexts := map[string][]string{}
	for _, byDecision := range []map[string]*core.Claim{g.contexts, g.proposedContexts} {
		for id, context := range byDecision {
			sentences := sentencesOfText(strings.TrimPrefix(context.Statement, contextOpening))
			contexts[id] = sentences[:min(reasonSentences, len(sentences))]
		}
	}
	openings := map[string]map[string]bool{}
	for id, sentences := range contexts {
		for _, sentence := range sentences {
			if openings[openingOf(sentence)] == nil {
				openings[openingOf(sentence)] = map[string]bool{}
			}
			openings[openingOf(sentence)][id] = true
		}
	}
	reasons := map[string][]string{}
	for id, sentences := range contexts {
		for _, sentence := range sentences {
			words := strings.Fields(jstext.ToLower(sentence))
			if len(openings[openingOf(sentence)]) > 1 || (len(words) > 0 && pointsBack[words[0]]) || strings.HasPrefix(sentence, "\"") ||
				strings.HasSuffix(sentence, ":") || !offerable(sentence) || wordsOfLetters(sentence) < fewestReasonWords || !closes(sentence) {
				continue
			}
			reasons[id] = append(reasons[id], sentence)
		}
		// A short sentence is asked only after the ones that say more.
		sort.SliceStable(reasons[id], func(i, j int) bool {
			return wordsOfLetters(reasons[id][i]) >= fullReasonWords && wordsOfLetters(reasons[id][j]) < fullReasonWords
		})
	}
	return reasons
}

// keepProposed keeps, of a decision record that is proposed and whose evidence can be read, the
// confirmed claim that states its context and the claim that states what it proposes.
func (g *generator) keepProposed(claim *core.Claim) {
	if len(claim.SubjectIDs) != 1 || !g.decisions[claim.SubjectIDs[0]] || !g.readable(&claim.Assertion) {
		return
	}
	subject := claim.SubjectIDs[0]
	decision := g.graph.Entity(subject)
	if decision == nil || decision.Status != core.Proposal || !g.readable(&decision.Assertion) {
		return
	}
	switch {
	case claim.Status == core.ConfirmedFact && strings.HasPrefix(claim.Statement, contextOpening) && g.proposedContexts[subject] == nil:
		g.proposedContexts[subject] = claim
	case claim.Status == core.Proposal && g.proposedStatements[subject] == nil:
		g.proposedStatements[subject] = claim
	}
}

// reasonOptions is the reason of a record and up to maxDistractors reasons of the others, none of
// a record tied to it or to what it is about.
func (g *generator) reasonOptions(seed, reason string, near []string, ownStatements ...string) []Option {
	own := map[string]bool{}
	for _, statement := range ownStatements {
		own[brief(statement)] = true
	}
	chosen := pickTexts(seed, reason, g.reasonPool(), func(candidate reasonText) bool {
		if own[candidate.text] {
			return false
		}
		for _, owner := range candidate.owners {
			if entity := g.graph.Entity(owner); entity == nil || !g.apart(entity, near...) {
				return false
			}
		}
		return true
	})
	options := []Option{{Text: reason}}
	for _, text := range chosen {
		options = append(options, Option{Text: text})
	}
	return options
}

// proposalReason asks why a decision record that is still proposed is proposed, as its context
// gives the reason, saying that it is not decided (ADR 0097, decision 3). It rests on the context,
// which is confirmed, and on what the record proposes, with its standing.
func (g *generator) proposalReason(decision *core.Entity) {
	context, proposed := g.proposedContexts[decision.ID], g.proposedStatements[decision.ID]
	if context == nil || proposed == nil || g.unknownAbout[decision.ID] {
		return
	}
	given := []Given{givenEntity("Proposed record", decision)}
	if statement := brief(proposed.Statement); offerable(statement) && !strings.HasSuffix(statement, ":") {
		given = append(given, Given{Label: "Proposed", Text: statement})
	}
	for _, reason := range g.reasons[decision.ID] {
		if g.askProposalReason(decision, context, proposed, given, reason) {
			return
		}
	}
}

// askProposalReason writes the question of why a record is proposed, with one of its reasons as the
// answer.
func (g *generator) askProposalReason(decision *core.Entity, context, proposed *core.Claim, given []Given, reason string) bool {
	return g.finish(Question{
		Level: LevelRationale, Kind: KindMultipleChoice, Template: "proposal-reason",
		Objective:   "Explain why a record of the project proposes what it proposes, as it gives the reason, and that it is not decided.",
		Matters:     "Knowing why it is proposed, you can tell whether a change answers the same need, and you do not take the proposal for a decision.",
		Prompt:      "This record is still a proposal: it is not decided. Why does it propose this? Which is the reason it gives?",
		Given:       given,
		Explanation: "The record states this as its context, as a confirmed record. What it proposes is recorded as a proposal, not as a decision: it may never be accepted. The other options are reasons the project gives for other things. The records and their evidence are listed below.",
		Difficulty:  3,
		Importance:  decisionImportance,
	}, decision.ID, basis{
		records:   []core.Record{context, proposed},
		entityIDs: []string{decision.ID},
		said:      []string{decision.ID, decision.Name, context.ID, context.Statement, proposed.ID, proposed.Statement},
	}, g.reasonOptions("proposal-distractors\x00"+context.ID, reason, []string{decision.ID}, proposed.Statement), answerOf(Option{Text: reason}))
}

// The sentences the linker of settings writes of another value (`internal/domaindocs`, ADR 0057):
// an issue that asks for one and is not closed, a document that says one, a decision that decides
// one. Each ends with what the configuration sets.
var (
	asksAnother    = regexp.MustCompile(`^(.+) asks for (\S+) (\S+) and is not closed; the configuration sets (.+)\.$`)
	saysAnother    = regexp.MustCompile(`^(\S+) says (\S+) (\S+) at line \d+; the configuration sets (.+)\.$`)
	decidesAnother = regexp.MustCompile(`^(.+) decides (\S+) (\S+); the configuration sets (.+)\.$`)
)

// otherValue is what a record of another standing names for a setting: who names it, the value
// and its unit, and what it says the configuration sets.
type otherValue struct {
	claim             *core.Claim
	who, value, unit  string
	configurationSets string
}

func otherValueOf(claim *core.Claim) (otherValue, bool) {
	var found []string
	switch claim.Status {
	case core.Proposal:
		found = asksAnother.FindStringSubmatch(claim.Statement)
	case core.Conflict:
		if found = saysAnother.FindStringSubmatch(claim.Statement); found == nil {
			found = decidesAnother.FindStringSubmatch(claim.Statement)
		}
	}
	if found == nil {
		return otherValue{}, false
	}
	return otherValue{claim: claim, who: found[1], value: found[2], unit: found[3], configurationSets: found[4]}, true
}

// nameBeforeColon is a name up to its first colon: "ADR 0003" of "ADR 0003: Database backup retention".
func nameBeforeColon(name string) string {
	if before, _, found := strings.Cut(name, ":"); found && jstext.Trim(before) != "" {
		return jstext.Trim(before)
	}
	return name
}

// settingSource asks which of the values records name for a setting it is set to now: the one a
// confirmed decision decided, or one a proposal asks for or a document says (ADR 0097, decision 4).
// The others are offered with their standing said in the explanation; neither side of a
// disagreement is called right.
func (g *generator) settingSource(setting *core.Entity, claims []*core.Claim) {
	if g.coreOf[setting.ID] != "configuration" || g.unknownAbout[setting.ID] || g.importance[setting.ID] == 0 {
		return
	}
	var decided *core.Claim
	var decision *core.Entity
	var others []otherValue
	for _, claim := range claims {
		if !slices.Contains(claim.SubjectIDs, setting.ID) {
			continue
		}
		if claim.Status == core.ConfirmedDecision && g.usable[claim.ID] && decided == nil {
			for _, subject := range claim.SubjectIDs {
				if g.decisions[subject] && g.usable[subject] {
					decided, decision = claim, g.graph.Entity(subject)
				}
			}
			continue
		}
		if other, ok := otherValueOf(claim); ok && claim.SubjectIDs[0] == setting.ID && g.readable(&claim.Assertion) {
			others = append(others, other)
		}
	}
	if decided == nil || len(others) < minDistractors {
		return
	}
	// One unit, and one value the configuration sets, by every record that names another.
	unit, value := others[0].unit, others[0].configurationSets
	for _, other := range others {
		if other.unit != unit || other.configurationSets != value {
			return
		}
	}
	right := Option{Text: value + " " + unit + " (" + nameBeforeColon(decision.Name) + ")"}
	options := []Option{right}
	rests := basis{
		records:   []core.Record{decided},
		entityIDs: []string{setting.ID, decision.ID},
		said:      []string{setting.ID, setting.Name, decided.ID, decided.Statement},
	}
	sort.SliceStable(others, func(i, j int) bool { return jstext.Less(others[i].claim.ID, others[j].claim.ID) })
	for _, other := range others[:min(maxDistractors, len(others))] {
		options = append(options, Option{Text: other.value + " " + other.unit + " (" + other.who + ")"})
		rests.records = append(rests.records, other.claim)
		rests.said = append(rests.said, other.claim.ID, other.claim.Statement)
	}
	g.finish(Question{
		Level: LevelRationale, Kind: KindMultipleChoice, Template: "setting-source",
		Objective:   "Say which of the values the records name for a setting it is set to now, and what the others are.",
		Matters:     "Someone new who reads an open issue or an old document first takes its value for the setting; knowing which one is set, and why, you check before you rely on it.",
		Prompt:      "Records of the project name different values for this setting. Which one is it set to now?",
		Given:       []Given{givenEntity("Setting", setting)},
		Explanation: "The configuration sets the value a confirmed decision decided. A proposal that asks for another is not decided: it may never be accepted. Where a document says another, the records say they disagree. Neither side is called right; what is asked is only what is set now. The records are listed below with their status, and the lines they cite.",
		Difficulty:  3,
		Importance:  g.importance[setting.ID],
	}, setting.ID, rests, options, answerOf(right))
}
