package domaindocs

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const settingsLinkerID = "settings-linker"

// Confidences of what the settings linker infers (ADR 0057). Each reads a mention by a rule;
// none is a reading a source states.
const (
	confidenceDecided    = 0.8
	confidenceJustified  = 0.8
	confidenceSatisfies  = 0.7
	confidenceAffects    = 0.7
	confidenceImplements = 0.7
	confidenceConstraint = 0.7
	// An issue and a decision that name the same setting and the same value, neither citing the
	// other.
	confidenceSameChange = 0.5
)

var (
	// A word of a text, for naming: letters and digits.
	wordRun = regexp.MustCompile(`[A-Za-z0-9]+`)
	// A number and the word after it.
	numberWithWord = regexp.MustCompile(`(?:^|[^A-Za-z0-9.])([0-9]+(?:\.[0-9]+)?)\s*([A-Za-z]+)?`)
	// What a configuration extractor states of a value, and of the default of a variable.
	valueStatement   = regexp.MustCompile(`^.+ is (.+)\.$`)
	defaultStatement = regexp.MustCompile(`^.+ defaults to (.+)\.$`)
	// A requirement names what constrains it: a policy, a regulation or a standard, and where
	// it is kept, in backticks.
	constraintWord  = regexp.MustCompile(`(?i)\b(policy|regulation|standard)\b`)
	constraintPlace = regexp.MustCompile("`([^`\\s]{1,120})`")
	// A numbered key, such as REQ-001.
	numberedKey = regexp.MustCompile(`^([A-Z]{2,10})[ -]?([0-9]{1,6})(?:[^A-Za-z0-9]|$)`)
)

// Units a setting may be in, by the last word of its name or of its variable's name, and how a
// sentence writes a number of them.
var units = map[string]string{
	"second": "seconds", "minute": "minutes", "hour": "hours", "day": "days", "week": "weeks",
	"month": "months", "year": "years", "ms": "ms", "kb": "KB", "mb": "MB", "gb": "GB", "tb": "TB",
	"kib": "KiB", "mib": "MiB", "gib": "GiB",
}

// Words of four letters or more that say nothing of what a text is about.
var commonWords = map[string]bool{}

func init() {
	for _, word := range strings.Fields("that this with from must when into than have been were what which will would should their there these those then also only each such more most other some over under after before about") {
		commonWords[normalWord(word)] = true
	}
}

// normalWord is a word as names are compared: lower case, a final s dropped from a word of more
// than three letters.
func normalWord(word string) string {
	word = jstext.ToLower(word)
	if len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		word = word[:len(word)-1]
	}
	return word
}

func wordsOf(text string) []string {
	var out []string
	for _, word := range wordRun.FindAllString(text, -1) {
		out = append(out, normalWord(word))
	}
	return out
}

func wordHash(word string) string { return core.ContentHashOf(word)[7:23] }

func hashesOf(words []string) []string {
	out := make([]string, len(words))
	for i, word := range words {
		out[i] = wordHash(word)
	}
	return out
}

// quantity is a number a text states, with the hash of the word after it.
type quantity struct {
	number, unit string
}

func quantitiesOf(text string) []quantity {
	var out []quantity
	for _, found := range numberWithWord.FindAllStringSubmatch(text, -1) {
		unit := ""
		if found[2] != "" {
			unit = wordHash(normalWord(found[2]))
		}
		out = append(out, quantity{found[1], unit})
	}
	return out
}

// containsRun says whether a run of words holds a phrase, word after word.
func containsRun(words, phrase []string) bool {
	for start := 0; start+len(phrase) <= len(words); start++ {
		all := true
		for i := range phrase {
			if words[start+i] != phrase[i] {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// setting is a configuration entity that is part of something else, with what names it and what
// it is set to.
type setting struct {
	id string
	// The resource it is part of.
	owner string
	// Phrases, as hashes of words, that name it.
	phrases [][]string
	// Hashes of the words of the descriptions of the variables it reads, other than its unit.
	described map[string]bool
	// The hash of its unit's word, and how a sentence writes it; empty when it has none.
	unit, unitWord string
	// The file it is set in.
	path string
	// What it is set to, and the evidence of that.
	value         string
	valueEvidence []core.Evidence
}

// settingsLinker writes what decision records, requirements, issues and the documents that say
// how things are say of the settings of a project (ADR 0057).
type settingsLinker struct {
	// Words of the description of each entity type, from every domain's definition.
	typeWords map[string]map[string]bool
}

// NewSettingsLinker returns the linker of ADR 0057. It is handed the definitions of every domain
// of the run, to read what a type of resource is.
func NewSettingsLinker(definitions []*core.DomainDefinition) pipeline.Linker {
	typeWords := map[string]map[string]bool{}
	for _, definition := range definitions {
		for _, entityType := range definition.EntityTypes {
			words := map[string]bool{}
			for _, word := range wordsOf(entityType.Description) {
				if len(word) >= 4 && !commonWords[word] {
					words[word] = true
				}
			}
			typeWords[definition.ID+":"+entityType.Name] = words
			typeWords[entityType.Name] = words
		}
	}
	return &settingsLinker{typeWords: typeWords}
}

// LinkerID returns "settings-linker".
func (l *settingsLinker) LinkerID() string { return settingsLinkerID }

// numberedKeys are the ways a key such as REQ-001 is written.
func numberedKeys(name string) []string {
	found := numberedKey.FindStringSubmatch(name)
	if found == nil {
		return nil
	}
	plain, _ := strconv.Atoi(found[2])
	var out []string
	for _, number := range []string{found[2], strconv.Itoa(plain)} {
		out = append(out, found[1]+"-"+number, found[1]+" "+number)
	}
	return out
}

func mentionsKey(text string, keys []string) bool {
	for _, key := range keys {
		for at := strings.Index(text, key); at >= 0; {
			end := at + len(key)
			before := at == 0 || !isWordByte(text[at-1])
			after := end == len(text) || !isWordByte(text[end])
			if before && after {
				return true
			}
			next := strings.Index(text[at+1:], key)
			if next < 0 {
				break
			}
			at += 1 + next
		}
	}
	return false
}

func isWordByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// A line of a document that says how things are, as the linker keeps it: where it is, its hash,
// the hashes of its words and the numbers on it.
type statedLine struct {
	line       int
	hash       string
	words      []string
	quantities []quantity
}

// scanStated keeps of a document the lines that state a number, which are all a conflict can
// rest on. What a reader of Markdown cannot see states nothing.
func scanStated(path string) func(text core.UntrustedText) any {
	return func(text core.UntrustedText) any {
		content := string(text)
		raw := strings.Split(content, "\n")
		visible := raw
		if pipeline.IsMarkdown(path) {
			visible = pipeline.WithoutComments(content)
		}
		lines := []any{}
		for position, line := range visible {
			quantities := quantitiesOf(line)
			if len(quantities) == 0 {
				continue
			}
			words := []any{}
			for _, hash := range hashesOf(wordsOf(line)) {
				words = append(words, hash)
			}
			numbers := []any{}
			for _, found := range quantities {
				numbers = append(numbers, []any{found.number, found.unit})
			}
			lines = append(lines, []any{position + 1, core.ContentHashOf(raw[position]), words, numbers})
		}
		return jsonx.Object{{Key: "lines", Value: lines}}
	}
}

func statedFrom(value any) (out []statedLine, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = nil, false
		}
	}()
	lines, _ := value.(jsonx.Object).Get("lines")
	for _, entry := range lines.([]any) {
		fields := entry.([]any)
		found := statedLine{line: int(fields[0].(float64)), hash: fields[1].(string)}
		for _, word := range fields[2].([]any) {
			found.words = append(found.words, word.(string))
		}
		for _, pair := range fields[3].([]any) {
			number := pair.([]any)
			found.quantities = append(found.quantities, quantity{number[0].(string), number[1].(string)})
		}
		out = append(out, found)
	}
	return out, true
}

var documentPath = jstext.MustCompile(`\.(?:md|markdown|txt|rst|adoc)$`, "i")

// Link writes the records of ADR 0057.
func (l *settingsLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	records := input.Records
	if len(input.Items) == 0 {
		return core.ExtractionResult{}, nil
	}
	entities := map[string]*core.Entity{}
	for i := range records.Entities {
		entities[records.Entities[i].ID] = &records.Entities[i]
	}
	evidenceByID := map[string]core.Evidence{}
	for _, evidence := range records.Evidence {
		evidenceByID[evidence.ID] = evidence
	}
	evidenceOf := func(assertion core.Assertion) []core.Evidence {
		var out []core.Evidence
		for _, id := range assertion.EvidenceIDs {
			if evidence, ok := evidenceByID[id]; ok {
				out = append(out, evidence)
			}
		}
		return out
	}
	claims := map[string]*core.Claim{}
	for i := range records.Claims {
		claims[records.Claims[i].ID] = &records.Claims[i]
	}

	settings := l.settingsOf(records, entities, claims, evidenceOf)
	if len(settings) == 0 && len(records.Entities) == 0 {
		return core.ExtractionResult{}, nil
	}
	out := newLinked(input.Items[0])

	// What names which setting. A phrase two settings answer to names neither.
	byPhrase := map[string][]*setting{}
	for _, one := range settings {
		for _, phrase := range one.phrases {
			key := strings.Join(phrase, " ")
			if list := byPhrase[key]; len(list) == 0 || list[len(list)-1] != one {
				byPhrase[key] = append(list, one)
			}
		}
	}
	named := func(words []string) []*setting {
		var found []*setting
		for key, list := range byPhrase {
			if len(list) != 1 || !containsRun(words, strings.Split(key, " ")) {
				continue
			}
			already := false
			for _, known := range found {
				already = already || known == list[0]
			}
			if !already {
				found = append(found, list[0])
			}
		}
		if len(found) != 1 {
			return nil
		}
		return found
	}
	// What an issue names: the one setting named, or else every setting a phrase of its words
	// is the name of, when two or more answer to it (the ninth interviews): a second setting of
	// the same name, such as the argument of a module call, must not untie a ticket silently.
	namedByIssue := func(words []string) []*setting {
		if found := named(words); found != nil {
			return found
		}
		var found []*setting
		for _, one := range settings {
			for _, phrase := range one.phrases {
				if containsRun(words, phrase) {
					found = append(found, one)
					break
				}
			}
		}
		return found
	}
	inUnit := func(one *setting, quantities []quantity) []string {
		var out []string
		for _, found := range quantities {
			if one.unit != "" && found.unit == one.unit {
				out = append(out, found.number)
			}
		}
		return out
	}

	// Decisions, and what they decided.
	type decided struct {
		decision *core.Entity
		values   []string
		evidence []core.Evidence
	}
	decisionsOf := map[string][]decided{}
	documentsBacking := map[string]bool{}
	for i := range records.Entities {
		entity := &records.Entities[i]
		switch entity.Type {
		case "decision", "requirement", "issue":
			for _, evidence := range evidenceOf(entity.Assertion) {
				documentsBacking[evidence.Locator.SourceID+"\n"+evidence.Locator.Path] = true
			}
		}
	}
	var requirements []*core.Entity
	for i := range records.Entities {
		if records.Entities[i].Type == "requirement" {
			requirements = append(requirements, &records.Entities[i])
		}
	}
	for i := range records.Entities {
		decision := &records.Entities[i]
		if decision.Type != "decision" {
			continue
		}
		section := claims["claim:"+decision.ID+"/decision"]
		context := claims["claim:"+decision.ID+"/context"]
		var justifiedBy []*core.Entity
		var justifyingEvidence []core.Evidence
		for _, requirement := range requirements {
			keys := numberedKeys(requirement.Name)
			for _, part := range []*core.Claim{context, section} {
				if part != nil && mentionsKey(part.Statement, keys) {
					out.edge("justified_by", decision.ID, requirement.ID, pipeline.Asserted{Evidence: evidenceOf(part.Assertion), Status: core.Inference, Confidence: confidenceJustified})
					justifiedBy = append(justifiedBy, requirement)
					justifyingEvidence = append(justifyingEvidence, evidenceOf(part.Assertion)...)
					break
				}
			}
		}
		if section == nil {
			continue
		}
		for _, one := range named(hashesOf(wordsOf(section.Statement))) {
			evidence := evidenceOf(section.Assertion)
			out.edge("decided_by", one.id, decision.ID, pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: confidenceDecided})
			for _, requirement := range justifiedBy {
				out.edge("satisfies", one.id, requirement.ID, pipeline.Asserted{Evidence: append(append([]core.Evidence{}, evidence...), justifyingEvidence...), Status: core.Inference, Confidence: confidenceSatisfies})
			}
			values := inUnit(one, quantitiesOf(section.Statement))
			decisionsOf[one.id] = append(decisionsOf[one.id], decided{decision, values, evidence})
			for _, value := range values {
				switch {
				case one.value == "":
				case value == one.value && decision.Status == core.ConfirmedDecision:
					out.claim("claim:"+one.id+"/decided/"+pipeline.RecordKey(decision.ID), []string{one.id, decision.ID},
						pipeline.SafeText(decision.Name+" decided: "+section.Statement, 1000), pipeline.Asserted{Evidence: evidence, Status: core.ConfirmedDecision})
				case value != one.value:
					l.conflict(out, entities, one, decision.ID, value, decision.Name+" decides "+value+" "+one.unitWord, evidence)
				}
			}
		}
	}

	// A decision of a meeting that decides another value of a setting than another decision
	// did: the two disagree, each cited, and neither is called right (ADR 0078).
	for _, one := range settings {
		list := decisionsOf[one.id]
		for i, meeting := range list {
			if !strings.HasPrefix(meeting.decision.ID, minutesDecision) || meeting.decision.Status != core.ConfirmedDecision || len(meeting.values) == 0 {
				continue
			}
			for j, other := range list {
				// Of two meetings, the later says what it decides: their names start with their dates.
				fromMinutes := strings.HasPrefix(other.decision.ID, minutesDecision)
				later := jstext.Less(other.decision.Name, meeting.decision.Name) || (other.decision.Name == meeting.decision.Name && i < j)
				if i == j || (fromMinutes && !later) || other.decision.Status != core.ConfirmedDecision || len(other.values) == 0 || other.values[0] == meeting.values[0] {
					continue
				}
				out.claim("claim:"+one.id+"/disagree/"+pipeline.RecordKey(meeting.decision.ID+"/"+other.decision.ID), []string{one.id, meeting.decision.ID, other.decision.ID},
					pipeline.SafeText(meeting.decision.Name+" decides "+meeting.values[0]+" "+one.unitWord+"; "+other.decision.Name+" decided "+other.values[0]+" "+one.unitWord+".", 1000),
					pipeline.Asserted{Evidence: append(append([]core.Evidence{}, meeting.evidence...), other.evidence...), Status: core.Conflict})
			}
		}
	}

	// Documents that say how things are. They are read only when a setting has a unit a number
	// on a line could be in.
	measured := false
	for _, one := range settings {
		measured = measured || (one.unit != "" && one.value != "")
	}
	for _, item := range input.Items {
		path := item.Locator.Path
		if !measured || !documentPath.MatchString(path) || documentsBacking[item.Locator.SourceID+"\n"+path] {
			continue
		}
		value, ok := input.Facts(item.Locator, scanStated(path))
		if !ok {
			continue
		}
		lines, ok := statedFrom(value)
		if !ok {
			continue
		}
		builder := pipeline.NewRecordBuilder(settingsLinkerID, item, "")
		for _, line := range lines {
			candidates := named(line.words)
			if candidates == nil {
				candidates = describedIn(settings, line)
			}
			for _, one := range candidates {
				for _, number := range inUnit(one, line.quantities) {
					if one.value == "" || number == one.value {
						continue
					}
					cited := builder.EvidenceAt(&core.Lines{Start: line.line, End: line.line}, line.hash, "")
					out.evidence = append(out.evidence, cited)
					l.conflict(out, entities, one, "file:"+path, number, path+" says "+number+" "+one.unitWord+" at line "+strconv.Itoa(line.line), []core.Evidence{cited})
				}
			}
		}
	}

	// Issues.
	for i := range records.Entities {
		issue := &records.Entities[i]
		if issue.Type != "issue" {
			continue
		}
		words := hashesOf(wordsOf(issue.Description))
		quantities := quantitiesOf(issue.Description)
		evidence := evidenceOf(issue.Assertion)
		open := true
		if recorded := claims["claim:"+issue.ID+"/state"]; recorded != nil {
			open = IssueOpen([]*core.Claim{recorded})
		}
		candidates := namedByIssue(words)
		// Of two or more settings its words name, what it proposes is one proposal, which says
		// the value of each where it is set; no one of them is chosen.
		several := len(candidates) > 1
		var asks string
		var set []string
		proposed := append([]core.Evidence{}, evidence...)
		for _, one := range candidates {
			values := inUnit(one, quantities)
			status := core.Inference
			for _, value := range values {
				if open && one.value != "" && value != one.value {
					if several {
						asks = value + " " + one.unitWord
						continue
					}
					status = core.Proposal
					out.claim("claim:"+one.id+"/proposal/"+pipeline.RecordKey(issue.ID), []string{one.id, issue.ID},
						pipeline.SafeText(issue.Name+" asks for "+value+" "+one.unitWord+" and is not closed; the configuration sets "+one.value+".", 1000),
						pipeline.Asserted{Evidence: append(append([]core.Evidence{}, evidence...), one.valueEvidence...), Status: core.Proposal})
				}
			}
			if several && one.value != "" {
				set = append(set, one.value+" ("+one.path+")")
				proposed = append(proposed, one.valueEvidence...)
			}
			out.edge("affects", issue.ID, one.id, pipeline.Asserted{Evidence: evidence, Status: status, Confidence: confidenceAffects})
			for _, decision := range decisionsOf[one.id] {
				for _, asked := range values {
					same := false
					for _, value := range decision.values {
						same = same || value == asked
					}
					if same {
						out.edge("references", issue.ID, decision.decision.ID, pipeline.Asserted{Evidence: append(append([]core.Evidence{}, decision.evidence...), evidence...), Status: core.Inference, Confidence: confidenceSameChange})
					}
				}
			}
		}
		if asks != "" {
			subjects := make([]string, 0, len(candidates)+1)
			for _, one := range candidates {
				subjects = append(subjects, one.id)
			}
			out.claim("claim:"+candidates[0].id+"/proposal/"+pipeline.RecordKey(issue.ID), append(subjects, issue.ID),
				pipeline.SafeText(issue.Name+" asks for "+asks+" and is not closed; "+strconv.Itoa(len(candidates))+" settings answer to its words: "+strings.Join(set, ", ")+".", 1000),
				pipeline.Asserted{Evidence: proposed, Status: core.Proposal})
		}
	}

	l.risks(out, records, evidenceOf)
	l.components(out, records, entities, settings, evidenceOf)
	l.constraints(out, requirements, claims, evidenceOf)
	return out.result(), nil
}

// IssueOpen says whether an issue is still open, from the claims about it: open unless its
// recorded state (`claim:<issue>/state`, as the issue extractors write it) is one of the closed
// states. The audit of the explorer asks the same (ADR 0077).
func IssueOpen(claims []*core.Claim) bool {
	for _, claim := range claims {
		if len(claim.SubjectIDs) == 1 && claim.ID == "claim:"+claim.SubjectIDs[0]+"/state" {
			state := jstext.ToLower(strings.TrimSuffix(strings.TrimPrefix(claim.Statement, "Recorded state: "), "."))
			return !closedStates[state]
		}
	}
	return true
}

// States of an issue that say it is no longer open, in a tracker's words.
var closedStates = map[string]bool{
	"done": true, "closed": true, "resolved": true, "fixed": true, "merged": true, "complete": true,
	"completed": true, "rejected": true, "cancelled": true, "canceled": true, "won't do": true, "wontfix": true,
}

// describedIn returns the setting a line describes without naming it: two words of the
// description of a variable it reads, and a number in its unit (ADR 0057). A line two settings
// answer to describes neither.
func describedIn(settings []*setting, line statedLine) []*setting {
	present := map[string]bool{}
	for _, word := range line.words {
		present[word] = true
	}
	var found []*setting
	for _, one := range settings {
		if one.unit == "" || len(one.described) < 2 {
			continue
		}
		shared := 0
		for word := range one.described {
			if present[word] {
				shared++
			}
		}
		inUnit := false
		for _, quantity := range line.quantities {
			inUnit = inUnit || quantity.unit == one.unit
		}
		if shared >= 2 && inUnit {
			found = append(found, one)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return found
}

// conflict writes that a source says another value of a setting than the one it is set to.
func (l *settingsLinker) conflict(out *linked, entities map[string]*core.Entity, one *setting, from, value, says string, cited []core.Evidence) {
	evidence := append(append([]core.Evidence{}, cited...), one.valueEvidence...)
	out.claim("claim:"+one.id+"/conflict/"+pipeline.RecordKey(from+"/"+value), []string{one.id},
		pipeline.SafeText(says+"; the configuration sets "+one.value+".", 1000), pipeline.Asserted{Evidence: evidence, Status: core.Conflict})
	if entities[from] != nil {
		out.edge("contradicts", from, one.id, pipeline.Asserted{Evidence: evidence, Status: core.Conflict})
	}
}

// settingsOf finds the settings of a project: the configuration entities that are part of
// something that is not a configuration, with the variables they read.
func (l *settingsLinker) settingsOf(records core.ExtractionResult, entities map[string]*core.Entity, claims map[string]*core.Claim, evidenceOf func(core.Assertion) []core.Evidence) []*setting {
	reads := map[string][]string{}
	owners := map[string]string{}
	for _, edge := range records.Relationships {
		from, to := entities[edge.From], entities[edge.To]
		if from == nil || to == nil || from.Type != "configuration" {
			continue
		}
		switch {
		case edge.Type == "part_of" && to.Type != "configuration":
			owners[from.ID] = to.ID
		case edge.Type == "references" && to.Type == "configuration":
			reads[from.ID] = append(reads[from.ID], to.ID)
		}
	}
	var out []*setting
	for i := range records.Entities {
		entity := &records.Entities[i]
		owner, ok := owners[entity.ID]
		if entity.Type != "configuration" || !ok {
			continue
		}
		one := &setting{id: entity.ID, owner: owner, described: map[string]bool{}}
		if cited := evidenceOf(entity.Assertion); len(cited) > 0 {
			one.path = cited[0].Locator.Path
		}
		names := []string{entity.Name}
		for _, variable := range reads[entity.ID] {
			names = append(names, strings.TrimPrefix(entities[variable].Name, "var."))
		}
		for _, name := range names {
			words := wordsOf(strings.ReplaceAll(name, "_", " "))
			// One word, such as `engine` or `name`, is a word of many texts and names nothing.
			if len(words) < 2 {
				continue
			}
			one.phrases = append(one.phrases, hashesOf(words))
			if len(words) >= 3 {
				one.phrases = append(one.phrases, hashesOf(words[:len(words)-1]))
			}
			if written, isUnit := units[words[len(words)-1]]; isUnit && one.unit == "" {
				one.unit, one.unitWord = wordHash(words[len(words)-1]), written
			}
		}
		for _, variable := range reads[entity.ID] {
			for _, word := range wordsOf(entities[variable].Description) {
				if len(word) >= 4 && !commonWords[word] && wordHash(word) != one.unit {
					one.described[wordHash(word)] = true
				}
			}
		}
		// What it is set to: its value, or the default of the variable it is.
		if stated := claims["claim:"+entity.ID+"/value"]; stated != nil {
			if found := valueStatement.FindStringSubmatch(stated.Statement); found != nil {
				one.value, one.valueEvidence = found[1], evidenceOf(stated.Assertion)
				for _, variable := range reads[entity.ID] {
					if found[1] != entities[variable].Name {
						continue
					}
					one.value = ""
					if fallback := claims["claim:"+variable+"/default"]; fallback != nil {
						if value := defaultStatement.FindStringSubmatch(fallback.Statement); value != nil {
							one.value = value[1]
							one.valueEvidence = append(one.valueEvidence, evidenceOf(fallback.Assertion)...)
						}
					}
				}
			}
		}
		out = append(out, one)
	}
	return out
}

// components writes which resource implements which component a README names.
func (l *settingsLinker) components(out *linked, records core.ExtractionResult, entities map[string]*core.Entity, settings []*setting, evidenceOf func(core.Assertion) []core.Evidence) {
	resources := map[string]bool{}
	var order []string
	for _, one := range settings {
		if !resources[one.owner] {
			resources[one.owner] = true
			order = append(order, one.owner)
		}
	}
	for i := range records.Entities {
		component := &records.Entities[i]
		// Only the components a README names: a call of a module is a component too, and is
		// what it calls, not what implements it.
		if component.Type != "component" || !strings.HasPrefix(component.ID, "component:") {
			continue
		}
		described := map[string]bool{}
		for _, word := range wordsOf(component.Description) {
			described[word] = true
		}
		nameWords := wordsOf(component.Name)
		for _, id := range order {
			resource := entities[id]
			kind := false
			for word := range l.typeWords[resource.Type] {
				kind = kind || described[word]
			}
			address := id[strings.LastIndex(id, "/")+1:]
			shares := false
			for _, word := range wordsOf(strings.ReplaceAll(address, "_", " ")) {
				for _, named := range nameWords {
					shares = shares || word == named
				}
			}
			if kind && shares {
				out.edge("implements", id, component.ID, pipeline.Asserted{
					Evidence: append(evidenceOf(component.Assertion), evidenceOf(resource.Assertion)...), Status: core.Inference, Confidence: confidenceImplements})
			}
		}
	}
}

// The columns of a table of risks that say what a risk affects, and what mitigates it
// (ADR 0059), by their headers without case.
var (
	affectsColumns   = map[string]bool{"affects": true, "affected": true, "component": true, "resource": true, "target": true, "影響範囲": true, "対象": true}
	mitigatesColumns = map[string]bool{"mitigation": true, "mitigations": true, "mitigated by": true, "対策": true, "緩和策": true}
	backticked       = regexp.MustCompile("`([^`]{1,200})`")
)

// risks writes what a table of risks says a risk affects and what mitigates it: the entities a
// cell names by their identifier or by a numbered key, when one entity answers to it. A section is
// the part of a document that says it, not a thing it names: the heading "ADR 3: ..." is not a
// second answer to "ADR 3" (ADR 0095).
func (l *settingsLinker) risks(out *linked, records core.ExtractionResult, evidenceOf func(core.Assertion) []core.Evidence) {
	byName := map[string][]string{}
	var numbered []*core.Entity
	for i := range records.Entities {
		entity := &records.Entities[i]
		if entity.Type == "risk" || entity.Type == SectionType {
			continue
		}
		byName[entity.Name] = append(byName[entity.Name], entity.ID)
		if len(numberedKeys(entity.Name)) > 0 {
			numbered = append(numbered, entity)
		}
	}
	namedIn := func(cell string) []string {
		var out []string
		for _, found := range backticked.FindAllStringSubmatch(cell, -1) {
			if ids := byName[found[1]]; len(ids) == 1 {
				out = append(out, ids[0])
			}
		}
		var matched []string
		for _, entity := range numbered {
			if mentionsKey(cell, numberedKeys(entity.Name)) {
				matched = append(matched, entity.ID)
			}
		}
		// A key two entities answer to names neither.
		if len(matched) == 1 {
			out = append(out, matched[0])
		}
		return out
	}
	for i := range records.Entities {
		risk := &records.Entities[i]
		if risk.Type != "risk" || risk.AssertedBy.ID != riskExtractorID {
			continue
		}
		for _, claim := range records.Claims {
			if len(claim.SubjectIDs) != 1 || claim.SubjectIDs[0] != risk.ID || claim.AssertedBy.ID != riskExtractorID {
				continue
			}
			column, cell, found := strings.Cut(claim.Statement, ": ")
			if !found {
				continue
			}
			column = jstext.ToLower(column)
			asserted := pipeline.Asserted{Evidence: evidenceOf(claim.Assertion)}
			for _, id := range namedIn(cell) {
				switch {
				case affectsColumns[column]:
					out.edge("affects", risk.ID, id, asserted)
				case mitigatesColumns[column]:
					out.edge("mitigates", id, risk.ID, asserted)
				}
			}
		}
	}
}

// constraints writes what a requirement says it comes from.
func (l *settingsLinker) constraints(out *linked, requirements []*core.Entity, claims map[string]*core.Claim, evidenceOf func(core.Assertion) []core.Evidence) {
	for _, requirement := range requirements {
		text := claims["claim:"+requirement.ID+"/text"]
		if text == nil {
			continue
		}
		for _, sentence := range strings.SplitAfter(text.Statement, ". ") {
			word := constraintWord.FindStringIndex(sentence)
			place := constraintPlace.FindStringSubmatch(sentence)
			if word == nil || place == nil {
				continue
			}
			id := "constraint:" + pipeline.RecordKey(place[1])
			name := namedBefore(sentence[:word[1]])
			evidence := evidenceOf(text.Assertion)
			out.entity(id, "constraint", pipeline.SafeText(name, 200), pipeline.SafeText(jstext.Trim(sentence), 500),
				pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: confidenceConstraint})
			out.edge("constrained_by", requirement.ID, id, pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: confidenceConstraint})
		}
	}
}

// namedBefore is the name of what a sentence ends with: the last word and up to four words
// before it, back to an article or a preposition.
func namedBefore(text string) string {
	words := strings.Fields(text)
	start := len(words) - 1
	for start > 0 && len(words)-start < 5 {
		previous := jstext.ToLower(strings.Trim(words[start-1], "(),;:"))
		if previous == "the" || previous == "a" || previous == "an" || previous == "from" || previous == "of" || previous == "by" || previous == "our" || previous == "its" || wordRun.FindString(previous) != previous {
			break
		}
		start--
	}
	return strings.Join(words[start:], " ")
}

// linked collects the records of a linker, once each.
type linked struct {
	builder  *pipeline.RecordBuilder
	seen     map[string]bool
	evidence []core.Evidence
}

func newLinked(item core.SourceItem) *linked {
	return &linked{builder: pipeline.NewRecordBuilder(settingsLinkerID, item, ""), seen: map[string]bool{}}
}

func (o *linked) edge(relationshipType, from, to string, asserted pipeline.Asserted) {
	key := relationshipType + "\n" + from + "\n" + to
	if from == to || o.seen[key] {
		return
	}
	o.seen[key] = true
	o.builder.Relationship(relationshipType, from, to, asserted)
}

func (o *linked) claim(id string, subjects []string, statement string, asserted pipeline.Asserted) {
	if o.seen[id] {
		return
	}
	o.seen[id] = true
	o.builder.Claim(id, subjects, statement, asserted)
}

func (o *linked) entity(id, entityType, name, description string, asserted pipeline.Asserted) {
	if o.seen[id] {
		return
	}
	o.seen[id] = true
	o.builder.Entity(id, entityType, name, description, "", asserted)
}

func (o *linked) result() core.ExtractionResult {
	result := o.builder.Result()
	result.Evidence = append(result.Evidence, o.evidence...)
	return result
}
