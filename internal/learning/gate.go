package learning

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// What a question is worth asking about, and the gate every question passes (ADR 0086).

const (
	// The fewest characters (UTF-16 code units) of a text worth offering as an option.
	minOptionLength = 12
	// How many times longer or shorter than the right answer a wrong one may be.
	lengthBand = 2
)

// separatorMarks are the characters a separator line or a heading of a comment is drawn with.
const separatorMarks = "-=#*~_/"

// reasonWords are words by which a text says why, or what must and must not be, in English and
// in Japanese. A comment with none of them is a name, a heading or a remark, not a reason.
var reasonWords = []string{
	"because", "so that", "so the", "since ", "due to", "in order to", "to avoid", "to prevent", "to keep",
	"otherwise", "instead", "must", "never", "only", "required", "requires", "until",
	"ため", "ので", "から", "防", "避け", "よう", "だけ", "必要", "禁止", "ない", "要件", "規約", "まで",
}

// causeWords are the words by which a statement of a decision says why, not only what.
var causeWords = []string{"because", "so that", "due to", "in order to", "to avoid", "to prevent", "ため", "ので", "理由"}

// saysWhy says whether a statement gives a cause in so many words.
func saysWhy(text string) bool {
	lower := jstext.ToLower(text)
	for _, word := range causeWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// isSeparator says whether a text is drawn with a run of four of one mark: a separator line, or
// a heading between such runs.
func isSeparator(text string) bool {
	run, last := 0, rune(0)
	for _, r := range text {
		if r == last && strings.ContainsRune(separatorMarks, r) {
			run++
			if run >= 4 {
				return true
			}
			continue
		}
		last, run = r, 1
	}
	return false
}

// offerable says whether a text is worth reading as an option: long enough to say something,
// and not a separator or a heading.
func offerable(text string) bool {
	text = jstext.Trim(text)
	return jstext.Len16(text) >= minOptionLength && !isSeparator(text)
}

// withinBand says whether an option's length gives nothing away next to the right answer.
func withinBand(right, other string) bool {
	a, b := jstext.Len16(jstext.Trim(right)), jstext.Len16(jstext.Trim(other))
	return lengthBand*b >= a && b <= lengthBand*a
}

// givesAReason says whether a comment says why something is as it is.
func givesAReason(text string) bool {
	if !offerable(text) {
		return false
	}
	lower := jstext.ToLower(text)
	for _, word := range reasonWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// admissible returns why a question is not to be asked, or "" when it is (ADR 0086, decision 5).
func (g *generator) admissible(question Question) string {
	switch {
	case question.Objective == "":
		return "it has no learning objective"
	case question.Matters == "":
		return "it does not say why it matters"
	case question.Importance <= 0:
		return "what it asks about does not matter to a newcomer"
	case len(question.Options) < 1+minDistractors:
		return "it has too few wrong answers"
	}
	var right *Option
	for i := range question.Options {
		if question.Options[i].ID == question.Answer {
			right = &question.Options[i]
		}
	}
	if right == nil {
		return "its answer is not one of its options"
	}
	kind := ""
	texts := map[string]bool{}
	for _, option := range question.Options {
		if texts[option.Text] {
			return "two options read the same"
		}
		texts[option.Text] = true
		if option.EntityID == "" {
			if !offerable(option.Text) {
				return "an option is a separator, a heading or too short"
			}
			if !withinBand(right.Text, option.Text) {
				return "an option is far longer or shorter than the answer"
			}
			continue
		}
		entity := g.graph.Entity(option.EntityID)
		if entity == nil {
			return "an option names no entity"
		}
		if kind == "" {
			kind = g.kindOf(entity)
		} else if g.kindOf(entity) != kind {
			return "the options are of different kinds"
		}
	}
	if reason := g.givesItsNameAway(question, right); reason != "" {
		return reason
	}
	return ""
}

// wordsOf is the words of a name: what lies between the marks a name of code or of a resource is
// joined with, lower-cased, of three characters or more.
func wordsOf(name string) map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(jstext.ToLower(name), func(r rune) bool {
		return strings.ContainsRune(" ._-/:()[]{}<>\"'`,;=", r)
	}) {
		if jstext.Len16(word) >= 3 {
			words[word] = true
		}
	}
	return words
}

// A word is rare when at most this share, in percent, of the names of the parts of a kind hold
// it, or at most rareAtLeast of them: among resources "azurerm" or "main" tell nothing apart,
// "servicebus" does.
const (
	rareShare   = 20
	rareAtLeast = 3
	// The share, in percent, for a word of a name shown next to options of text.
	commonShare = 50
)

// givesItsNameAway returns why a question is not to be asked when the right answer alone holds a
// rare word of the name shown first: "if the service bus namespace changes, which is reached?",
// and only one option says "servicebus"; a comment on `role_assignment.vault_reader` that alone
// says "Key Vault"; "what does atlas mcp do?", and only one option says "mcp".
//
// Of options that are entities, a word is rare among the names of the parts of the answer's kind.
// Of options that are text, a word of the name shown is rare when at most half the names of its
// kind hold it: a text shares a word of a name less often than another name does.
func (g *generator) givesItsNameAway(question Question, right *Option) string {
	if len(question.Given) == 0 || question.Given[0].Text == "" {
		return ""
	}
	var kind string
	share := rareShare
	switch {
	case right.EntityID != "":
		answer := g.graph.Entity(right.EntityID)
		if answer == nil {
			return ""
		}
		kind = g.kindOf(answer)
	case question.Given[0].EntityID != "":
		shownEntity := g.graph.Entity(question.Given[0].EntityID)
		if shownEntity == nil {
			return ""
		}
		kind, share = g.kindOf(shownEntity), commonShare
	default:
		return ""
	}
	shown := g.rareWordsOf(question.Given[0].Text, kind, share)
	// The rare words of the name shown that the answer holds and no other option does.
	alone := map[string]bool{}
	for word := range wordsOf(right.Text) {
		if shown[word] {
			alone[word] = true
		}
	}
	for _, option := range question.Options {
		if option.ID != right.ID {
			for word := range wordsOf(option.Text) {
				delete(alone, word)
			}
		}
	}
	if len(alone) == 0 {
		return ""
	}
	return "the name of the answer gives it away"
}

// rareWordsOf is the words of a name that at most a share, in percent, of the names of the parts of
// a kind hold, or at most rareAtLeast of them: the words of it that would give an answer away.
func (g *generator) rareWordsOf(name, kind string, share int) map[string]bool {
	limit := max(rareAtLeast, len(g.byKind[kind])*share/100)
	rare := map[string]bool{}
	for word := range wordsOf(name) {
		if g.nameWords[kind][word] <= limit {
			rare[word] = true
		}
	}
	return rare
}

// The most readable evidence pieces that add to how much an entity weighs (ADR 0153).
const mostEvidenceWeight = 3

// The weight a confirmed risk or constraint edge adds to what it names (ops / security impact).
const impactEdgeWeight = 3

// weigh works out how much each usable entity matters to someone new to the project: what is a
// decision, a requirement, a risk or a constraint; what a decision is about, a comment gives a
// reason for, or a proposal or a disagreement names; a part that confirmed relationships tie to
// others by what they do; what a risk or constraint affects; and how much readable evidence it
// has. A directory, a document that only cites, and a setting nothing says anything about weigh
// nothing, and nothing is asked about them (ADR 0086, ADR 0153).
func (g *generator) weigh(claims []*core.Claim) {
	for _, entity := range g.entities {
		switch g.coreOf[entity.ID] {
		case "decision":
			g.importance[entity.ID] += 5
		case "requirement", "risk", "constraint":
			g.importance[entity.ID] += 4
		}
		if n := g.readableEvidence(entity); n > 1 {
			g.importance[entity.ID] += min(n-1, mostEvidenceWeight)
		}
	}
	links := map[string]int{}
	for _, edge := range g.relationships {
		if placeTypes[edge.Type] {
			continue
		}
		for _, end := range []string{edge.From, edge.To} {
			if g.coreOf[end] != "configuration" {
				links[end]++
			}
		}
		// A confirmed risk or constraint that names a part is an ops / security signal.
		switch g.coreOf[edge.From] {
		case "risk", "constraint":
			if g.usable[edge.To] && g.coreOf[edge.To] != "configuration" {
				g.importance[edge.To] += impactEdgeWeight
			}
		}
		switch g.coreOf[edge.To] {
		case "risk", "constraint":
			if g.usable[edge.From] && g.coreOf[edge.From] != "configuration" {
				g.importance[edge.From] += impactEdgeWeight
			}
		}
	}
	for id, count := range links {
		g.importance[id] += min(count, 10)
	}
	for _, about := range g.decidedAbout {
		for _, claim := range about {
			for _, subject := range claim.SubjectIDs {
				if !g.decisions[subject] {
					g.importance[subject] += 3
				}
			}
		}
	}
	for _, comment := range g.comments {
		g.importance[comment.SubjectIDs[0]] += 2
	}
	for _, claim := range claims {
		if claim.Status == core.Proposal || claim.Status == core.Conflict {
			for _, subject := range claim.SubjectIDs {
				if g.usable[subject] {
					g.importance[subject] += 2
				}
			}
		}
	}
}

// readableEvidence is how many pieces of an entity's evidence can be read now.
func (g *generator) readableEvidence(entity *core.Entity) int {
	count := 0
	for _, id := range entity.EvidenceIDs {
		if resolved := g.graph.Evidence(id); resolved != nil && resolved.Record.Availability == "available" {
			count++
		}
	}
	return count
}

// designOrOps says whether a configuration is named by something that makes a comment about it
// worth teaching: a decision, a proposal, a disagreement, or a risk or constraint (ADR 0153).
func (g *generator) designOrOps(id string) bool {
	for _, about := range g.decidedAbout {
		for _, claim := range about {
			for _, subject := range claim.SubjectIDs {
				if subject == id {
					return true
				}
			}
		}
	}
	for _, edge := range g.relationships {
		if edge.From != id && edge.To != id {
			continue
		}
		other := edge.To
		if edge.To == id {
			other = edge.From
		}
		switch g.coreOf[other] {
		case "risk", "constraint", "decision", "requirement":
			return true
		}
	}
	for _, claim := range g.claims {
		if claim.Status != core.Proposal && claim.Status != core.Conflict {
			continue
		}
		for _, subject := range claim.SubjectIDs {
			if subject == id {
				return true
			}
		}
	}
	return false
}
