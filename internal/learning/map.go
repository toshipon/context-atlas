package learning

import (
	"math/bits"
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// The map of a project, asked first (ADR 0090): what its commands and features do, what each part
// of it is for, how a process of the service goes step by step, and what the words of the service
// mean. Each is what a document of the project says, recorded as a confirmed record.

// mapTemplates are the templates that ask about the map.
var mapTemplates = map[string]bool{"command-does": true, "part-role": true, "role-part": true, "flow-step": true, "term-meaning": true}

// The importance of what the map asks about: the first thing a newcomer reads.
const mapImportance = 6

// How much earlier steps of a flow weigh above later ones: the first steps are prerequisites
// (ADR 0153). Position 0 gets this much extra; each later step one less, down to zero.
const earlyStepBoost = 3

// The longest an option of text is shown, in UTF-16 code units: past it, the first sentence is cut.
const briefLength = 140

// The types of the guide of `internal/domaindocs` (ADR 0037): a flow and its steps as a document
// lists them, and a term its list of terms defines.
const (
	flowType = "guide:flow"
	stepType = "guide:step"
	termType = "guide:term"
)

// What `internal/domaincode` writes before what a README or a package comment says a directory
// is for (ADR 0065).
var roleOpenings = []string{"Its README says: ", "Its package comment says: "}

// A package comment names its package first ("Package agent is …"): the name would give the
// answer away.
var packageNamed = regexp.MustCompile(`^Package \S+ `)

// Digits, which a step numbered like the others differs from them by.
var digits = regexp.MustCompile(`[0-9０-９]+`)

// The marks a Markdown line opens with, and the marks of emphasis: not words a reader reads.
var (
	listMark     = regexp.MustCompile(`^(?:\d{1,3}[.)]|[-*+])\s+`)
	emphasisMark = regexp.MustCompile(`\*\*|__`)
)

// The fewest characters before the end of a first sentence, by how it ends: in English "1. " or
// "e.g. " ends none; a Japanese sentence says much in few characters.
var shortestSentence = map[string]int{". ": 20, "。": 6}

// brief is a text as an option shows it: its first sentence, without the marks of Markdown, cut
// at a word when it is still long.
func brief(text string) string {
	return cutLong(firstSentence(plain(text)))
}

// plain is a text without the marks of Markdown: a list number it opens with, emphasis.
func plain(text string) string {
	return emphasisMark.ReplaceAllString(listMark.ReplaceAllString(jstext.Trim(text), ""), "")
}

// firstSentence is the first sentence of a text, by the ends a sentence has.
func firstSentence(text string) string {
	for _, end := range []string{". ", "。"} {
		from := 0
		for {
			at := strings.Index(text[from:], end)
			if at < 0 {
				break
			}
			at += from
			if jstext.Len16(text[:at]) >= shortestSentence[end] && at+len(end) < len(text) {
				text = text[:at+len(strings.TrimSpace(end))]
				break
			}
			from = at + len(end)
		}
	}
	return text
}

// cutLong is a text cut at a word when it is longer than an option is shown.
func cutLong(text string) string {
	if jstext.Len16(text) <= briefLength {
		return text
	}
	cut := jstext.Slice16(text, briefLength)
	if space := strings.LastIndexByte(cut, ' '); space > briefLength/2 {
		cut = cut[:space]
	}
	return strings.TrimRight(cut, " ,;:、") + "…"
}

// roleOf returns what a README or a package comment says a directory is for, when the claim
// reports it, without the name of the package.
func roleOf(claim *core.Claim) (string, bool) {
	if len(claim.SubjectIDs) != 1 {
		return "", false
	}
	for _, opening := range roleOpenings {
		if text, found := strings.CutPrefix(claim.Statement, opening); found {
			text = packageNamed.ReplaceAllString(text, "This package ")
			return brief(text), offerable(text) && !isSeparator(text)
		}
	}
	return "", false
}

// askMap writes the questions of the map.
func (g *generator) askMap() {
	g.commandsDo()
	g.partsFor()
	g.flowSteps()
	g.termsMean()
}

// textOption is an option of text that an entity owns, and the entity.
type textOption struct {
	text   string
	entity *core.Entity
}

// pickOwned chooses up to maxDistractors texts of other entities to offer next to the right one:
// worth reading, of a length that gives nothing away, each once, never one of an entity named
// like the one asked about.
func pickOwned(seed string, right textOption, pool []textOption) []Option {
	var chosen []Option
	if len(pool) == 0 {
		return nil
	}
	taken := map[string]bool{right.text: true}
	start := placeOf(len(pool), seed)
	for step := 0; step < len(pool) && len(chosen) < maxDistractors && step < maxCandidates; step++ {
		candidate := pool[(start+step)%len(pool)]
		if candidate.entity.ID == right.entity.ID || candidate.entity.Name == right.entity.Name || taken[candidate.text] ||
			shortName(candidate.entity.Name) != shortName(right.entity.Name) ||
			!offerable(candidate.text) || !withinBand(right.text, candidate.text) {
			continue
		}
		taken[candidate.text] = true
		chosen = append(chosen, Option{Text: candidate.text})
	}
	return chosen
}

// The most words of a short name, as a command's: a feature named by a sentence is another kind
// of thing, and is not offered next to one.
const shortNameWords = 4

// shortName says whether a name is short, as a command's or a part's is.
func shortName(name string) bool { return len(strings.Fields(name)) <= shortNameWords }

// commandsDo asks what a command or a feature does, as the README says, among what the others do.
// A description that more than one says (the words of a list, not of the feature) tells nothing.
func (g *generator) commandsDo() {
	counts := map[string]int{}
	var features []*core.Entity
	for _, entity := range g.entities {
		if g.coreOf[entity.ID] == "capability" && !g.unknownAbout[entity.ID] {
			features = append(features, entity)
			counts[entity.Description]++
		}
	}
	var pool []textOption
	for _, entity := range features {
		name, said := jstext.ToLower(entity.Name), jstext.ToLower(entity.Description)
		// A feature named by what it does says its own answer.
		if counts[entity.Description] == 1 && offerable(entity.Description) && !strings.HasPrefix(said, name) && !strings.HasPrefix(name, said) {
			pool = append(pool, textOption{brief(entity.Description), entity})
		}
	}
	for _, right := range pool {
		options := append([]Option{{Text: right.text}}, pickOwned("command\x00"+right.entity.ID, right, pool)...)
		g.finish(Question{
			Level: LevelRecognition, Kind: KindMultipleChoice, Template: "command-does",
			Objective:   "Say what a command or a feature of the project does.",
			Matters:     "Knowing what each one does, you know which to use, and where a question about it belongs.",
			Prompt:      "What does this do, as the documents of the project say?",
			Given:       []Given{givenEntity("Feature", right.entity)},
			Explanation: "A document of the project says this of it, as a confirmed record. The other options are what it says of other commands and features. The record and its evidence are listed below.",
			Difficulty:  1,
			Importance:  mapImportance,
		}, right.entity.ID, basis{
			records:   []core.Record{right.entity},
			entityIDs: []string{right.entity.ID},
			said:      []string{right.entity.ID, right.entity.Name, right.entity.Description},
		}, options, answerOf(Option{Text: right.text}))
	}
}

// partsFor asks what a part of the code is for, as its README or its package comment says, or,
// the other way round, which part does what one says. Each part is asked one way, which its ID
// decides; the other way when the first does not pass the gate.
func (g *generator) partsFor() {
	var roles []textOption
	claimOf := map[string]*core.Claim{}
	said := map[string]bool{}
	// What other things lie in first: a file that says what its package says is asked once, as
	// the package.
	var found []*core.Claim
	for _, claim := range g.claims {
		if _, ok := roleOf(claim); ok {
			found = append(found, claim)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		return g.holds[found[i].SubjectIDs[0]] && !g.holds[found[j].SubjectIDs[0]]
	})
	for _, claim := range found {
		text, _ := roleOf(claim)
		entity := g.graph.Entity(claim.SubjectIDs[0])
		if claimOf[entity.ID] == nil && !said[text] && !g.unknownAbout[entity.ID] {
			claimOf[entity.ID] = claim
			said[text] = true
			roles = append(roles, textOption{text, entity})
		}
	}
	for _, right := range roles {
		claim := claimOf[right.entity.ID]
		importance := mapImportance + g.uses(right.entity.ID)
		rests := basis{
			records:   []core.Record{claim},
			entityIDs: []string{right.entity.ID},
			said:      []string{claim.ID, claim.Statement, right.entity.ID, right.entity.Name},
		}
		forward := func() bool {
			options := append([]Option{{Text: right.text}}, pickOwned("role\x00"+right.entity.ID, right, roles)...)
			return g.finish(Question{
				Level: LevelRecognition, Kind: KindMultipleChoice, Template: "part-role",
				Objective:   "Say what a part of the project is for.",
				Matters:     "Knowing what each part is for, you know where a change or a question belongs.",
				Prompt:      "What is this part of the project for, as its README or its package comment says?",
				Given:       []Given{givenEntity("Part", right.entity)},
				Explanation: "Its README or its package comment says this, as a confirmed record. The other options are what other parts say they are for. The record and its evidence are listed below.",
				Difficulty:  1,
				Importance:  importance,
			}, right.entity.ID, rests, options, answerOf(Option{Text: right.text}))
		}
		backward := func() bool {
			options := []Option{entityOption(right.entity)}
			taken := map[string]bool{right.entity.Name: true}
			start := placeOf(len(roles), "part", right.entity.ID)
			for step := 0; step < len(roles) && len(options) <= maxDistractors; step++ {
				candidate := roles[(start+step)%len(roles)].entity
				if !taken[candidate.Name] && g.kindOf(candidate) == g.kindOf(right.entity) {
					taken[candidate.Name] = true
					options = append(options, entityOption(candidate))
				}
			}
			return g.finish(Question{
				Level: LevelRelationships, Kind: KindMultipleChoice, Template: "role-part",
				Objective:   "Say which part of the project does a job.",
				Matters:     "When you have to change how the project does something, you know where to start.",
				Prompt:      "Which part of the project does this, as its README or its package comment says?",
				Given:       []Given{{Label: "What it does", Text: right.text}},
				Explanation: "Its README or its package comment says this, as a confirmed record. The other options say they do other things. The record and its evidence are listed below.",
				Difficulty:  2,
				Importance:  importance,
			}, right.entity.ID, rests, options, answerOf(entityOption(right.entity)))
		}
		if placeOf(2, "part-or-role", right.entity.ID) == 0 {
			_ = forward() || backward()
		} else {
			_ = backward() || forward()
		}
	}
}

// The most that what uses a part adds to its importance.
const mostUses = 30

// uses is how much a part is used, by the records that lead to it other than what lies in it: a
// decision, a feature or a requirement that cites it counts three times, so that what the
// project's documents speak of comes first; the parts of code that import it count by the number
// of binary digits of how many they are, so that a helper everything imports does not crowd them
// out. A helper few use, as one of mathematics, comes last (ADR 0090).
func (g *generator) uses(id string) int {
	cited, imported := 0, 0
	for _, edge := range g.incoming[id] {
		if edge.Type == "part_of" || !g.usable[edge.ID] {
			continue
		}
		switch g.coreOf[edge.From] {
		case "decision", "capability", "requirement":
			cited++
		default:
			imported++
		}
	}
	return min(3*cited+bits.Len(uint(imported)), mostUses)
}

// lineOf is where an entity's first piece of evidence starts: a file, then a line.
func (g *generator) lineOf(entity *core.Entity) (string, int) {
	for _, id := range entity.EvidenceIDs {
		if resolved := g.graph.Evidence(id); resolved != nil {
			start := 0
			if resolved.Record.Locator.Lines != nil {
				start = resolved.Record.Locator.Lines.Start
			}
			return resolved.Record.Locator.Path, start
		}
	}
	return "", 0
}

// flowSteps asks, of a flow a document lists step by step, what comes after a step. The wrong
// answers are the other steps of the flow, then steps of other flows.
func (g *generator) flowSteps() {
	type flow struct {
		entity *core.Entity
		steps  []*core.Entity
		edges  map[string]*core.Relationship
	}
	var flows []flow
	var everyStep []*core.Entity
	for _, entity := range g.entities {
		if entity.Type != flowType || g.unknownAbout[entity.ID] {
			continue
		}
		f := flow{entity: entity, edges: map[string]*core.Relationship{}}
		for _, edge := range g.incoming[entity.ID] {
			step := g.graph.Entity(edge.From)
			if edge.Type == "part_of" && g.usable[edge.ID] && step.Type == stepType {
				f.steps = append(f.steps, step)
				f.edges[step.ID] = edge
			}
		}
		sort.SliceStable(f.steps, func(i, j int) bool {
			pathI, lineI := g.lineOf(f.steps[i])
			pathJ, lineJ := g.lineOf(f.steps[j])
			if pathI != pathJ {
				return jstext.Less(pathI, pathJ)
			}
			return lineI < lineJ
		})
		flows = append(flows, f)
		everyStep = append(everyStep, f.steps...)
	}
	for _, f := range flows {
		for position := 0; position+1 < len(f.steps); position++ {
			step, next := f.steps[position], f.steps[position+1]
			// Steps that differ only by their numbers are counted, not understood.
			if digits.ReplaceAllString(step.Name, "") == digits.ReplaceAllString(next.Name, "") {
				continue
			}
			options := []Option{entityOption(next)}
			taken := map[string]bool{step.Name: true, next.Name: true}
			pools := [][]*core.Entity{f.steps, everyStep}
			for _, pool := range pools {
				start := placeOf(len(pool), "step", step.ID)
				for at := 0; at < len(pool) && len(options) <= maxDistractors; at++ {
					candidate := pool[(start+at)%len(pool)]
					if !taken[candidate.Name] {
						taken[candidate.Name] = true
						options = append(options, entityOption(candidate))
					}
				}
			}
			g.finish(Question{
				Level: LevelRelationships, Kind: KindMultipleChoice, Template: "flow-step",
				Objective:   "Follow a process of the service step by step, as its documents list it.",
				Matters:     "Knowing the order, you can tell where a request or a job is when something goes wrong.",
				Prompt:      "In this flow, which step comes right after this one?",
				Given:       []Given{givenEntity("Flow", f.entity), givenEntity("Step", step)},
				Explanation: "The document lists the steps of this flow in this order, as confirmed records. The other options are other steps. The records and their evidence are listed below.",
				Difficulty:  2,
				Importance:  mapImportance + max(0, earlyStepBoost-position),
			}, step.ID, basis{
				records:   []core.Record{f.edges[step.ID], f.edges[next.ID]},
				entityIDs: []string{next.ID, f.entity.ID, step.ID},
				said:      []string{f.entity.ID, f.entity.Name, step.ID, step.Name, next.ID, next.Name},
			}, options, answerOf(entityOption(next)))
		}
	}
}

// termsMean asks what a word of the service means, as its list of terms defines it.
func (g *generator) termsMean() {
	var pool []textOption
	for _, entity := range g.entities {
		if entity.Type == termType && !g.unknownAbout[entity.ID] && offerable(entity.Description) {
			pool = append(pool, textOption{brief(entity.Description), entity})
		}
	}
	for _, right := range pool {
		options := append([]Option{{Text: right.text}}, pickOwned("term\x00"+right.entity.ID, right, pool)...)
		g.finish(Question{
			Level: LevelRecognition, Kind: KindMultipleChoice, Template: "term-meaning",
			Objective:   "Say what a word of the service means, as its list of terms defines it.",
			Matters:     "With the words of the service, you read its documents and talk to its people without guessing.",
			Prompt:      "What does this word mean in this project?",
			Given:       []Given{givenEntity("Term", right.entity)},
			Explanation: "The list of terms defines it so, as a confirmed record. The other options define other words. The record and its evidence are listed below.",
			Difficulty:  1,
			Importance:  mapImportance,
		}, right.entity.ID, basis{
			records:   []core.Record{right.entity},
			entityIDs: []string{right.entity.ID},
			said:      []string{right.entity.ID, right.entity.Name, right.entity.Description},
		}, options, answerOf(Option{Text: right.text}))
	}
}
