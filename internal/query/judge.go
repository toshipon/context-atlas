package query

import (
	pathpkg "path"
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// wholeBudget is the budget a context is judged with (ADR 0151): the hard maximum of a walk.
const wholeBudget = 200_000.0

// JudgeContext says what a context holds for its question, judged on the walk the budget did not
// cut (ADR 0151): whether there is a conflict about what was asked, what its value is and whether
// its reason is recorded (by the one rule of ADR 0171) do not depend on how many tokens the reader
// gave. The records the
// summary names are then taken into the context while the budget holds them, conflicts first;
// those it cannot hold are named in LeftOut. prepare is what the caller does to a context before
// it is summarized; withholds is as for SummarizeContext.
func JudgeContext(index *core.Index, graph *core.Graph, request ContextRequest, found *GroundedContext, prepare func(*GroundedContext), withholds func(*core.Claim) bool) ContextSummary {
	summary := judgeContext(index, graph, request, found, prepare, withholds)
	leaveOutNotes(index, graph, &summary)
	// A question that asks how long or how many is answered by the value (ADR 0176).
	if claims := valuesAnswering(index, graph, found.Question); len(claims) > 0 {
		// The values first, then what answered before about the same settings (a decision of
		// the value).
		earlier, about := summary.AnswerClaimIDs, map[string]bool{}
		summary.AnswerClaimIDs = []string{}
		for _, claim := range claims {
			summary.AnswerClaimIDs = append(summary.AnswerClaimIDs, claim.ID)
			summary.Statements[claim.ID] = claim.Statement
			summary.Claims[claim.ID] = claim
			about[claim.SubjectIDs[0]] = true
		}
		for i := range index.Claims {
			claim := &index.Claims[i]
			if slices.Contains(earlier, claim.ID) && !slices.Contains(summary.AnswerClaimIDs, claim.ID) && slices.ContainsFunc(claim.SubjectIDs, func(id string) bool { return about[id] }) {
				claims = append(claims, claim)
				summary.AnswerClaimIDs = append(summary.AnswerClaimIDs, claim.ID)
			}
		}
		summary.Answer, summary.Reason, summary.NearClaimIDs = "found", "", nil
		summary.LeftOut = append(summary.LeftOut, found.takeIn(graph, &GroundedContext{Claims: claims}, summary.AnswerClaimIDs)...)
	}
	// A question that asks what a change breaks is answered by what depends on it (ADR 0151),
	// from a start that is certain, or asks where to start (ADR 0176).
	if AsksImpact(found.Question) {
		if change := ChangeImpactOf(index, graph, found, TestReading{Declared: request.Declared, Text: request.TestText}); change != nil {
			summary.Change = change
			summary.Answer, summary.Reason, summary.NearClaimIDs = "found", "", nil
		} else {
			summary.Answer, summary.Reason, summary.NearClaimIDs, summary.AnswerClaimIDs = "not_found", "start_not_found", nil, []string{}
		}
	}
	return summary
}

// notesPath is a folder of notes of measurements, of evaluations or of what was learned
// (ADR 0176): what such a note says of a change is about the run it measured, not about the
// project, and is never the answer to a question or where a change starts.
var notesPath = regexp.MustCompile(`(?i)(^|/)(measurements?|evaluations?|benchmarks?|notes|測定|計測|評価)(/|$)`)

// inNotes says whether an entity is drawn from a note (notesPath).
func inNotes(graph *core.Graph, entity *core.Entity) bool {
	for _, id := range entity.EvidenceIDs {
		if cited := graph.Evidence(id); cited != nil {
			return notesPath.MatchString(cited.Record.Locator.Path)
		}
	}
	return false
}

// leaveOutNotes takes out of the answer of a summary the claims about entities of notes only.
func leaveOutNotes(index *core.Index, graph *core.Graph, summary *ContextSummary) {
	answers := map[string]bool{}
	for _, id := range summary.AnswerClaimIDs {
		answers[id] = true
	}
	notes := map[string]bool{}
	for i := range index.Claims {
		claim := &index.Claims[i]
		if answers[claim.ID] && !slices.ContainsFunc(claim.SubjectIDs, func(subject string) bool {
			entity := graph.Entity(subject)
			return entity == nil || !inNotes(graph, entity)
		}) {
			notes[claim.ID] = true
		}
	}
	if len(notes) == 0 {
		return
	}
	summary.AnswerClaimIDs = slices.DeleteFunc(summary.AnswerClaimIDs, func(id string) bool { return notes[id] })
	if len(summary.AnswerClaimIDs) == 0 && summary.Answer == "found" {
		summary.Answer, summary.Reason = "not_found", "nothing_confirmed"
	}
}

// Words of a question that ask for an amount: how long, how many, how much (ADR 0176).
var asksAmount = regexp.MustCompile(`(?i)何(秒|分|日|時間|件|個|回|台|本|人|割|倍|バイト|ミリ秒)|いくつ|いくら|どのくらい|どれくらい|\bhow (long|many|much|often)\b`)

// valuesAnswering are the confirmed facts that say the value a question that asks for an amount
// asks about (ADR 0176): of the constants and the settings search finds by the words that name
// what is asked, those whose name, ID and description hold every one of them. A document that
// quotes the question holds its words too, and says no value. Nil for any other question.
func valuesAnswering(index *core.Index, graph *core.Graph, question string) []*core.Claim {
	// A question that asks why has its value apart from its reason already (ADR 0105).
	if !asksAmount.MatchString(question) || AsksWhy(question) {
		return nil
	}
	units := topicUnits(question)
	var words []string
	for _, unit := range units {
		words = append(words, unit...)
	}
	if len(words) == 0 {
		return nil
	}
	limit := 20.0
	found, failure := SearchIndex(index, SearchRequest{Query: strings.Join(words, " "), Limit: &limit})
	if failure != nil {
		return nil
	}
	var out []*core.Claim
	for _, hit := range found.Hits {
		entity := hit.Entity
		if entity.Type != constantType && graph.CoreTypeOf(entity.Type) != "configuration" {
			continue
		}
		if slices.Contains(heldBy(units, append(nameWords(entity), wordSet(entity.ID+" "+entity.Description)...)), false) {
			continue
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if claim.Status == core.ConfirmedFact && claim.SubjectIDs[0] == entity.ID && !slices.Contains(out, claim) {
				out = append(out, claim)
			}
		}
	}
	return out
}

// Words of a question that ask what a change does, not what is changed.
var changeWords = map[string]bool{"change": true, "changes": true, "changed": true, "changing": true, "break": true, "breaks": true,
	"impact": true, "affect": true, "affects": true, "影響": true, "変更": true, "壊れ": true}

// How the start of a change was chosen (the eighth interviews): named by a word of the question
// (a path, an ID), a resource of the kind the question names, a value whose name holds its words,
// the file of such a constant, or the first record search found that holds them.
const (
	StartNamed    = "named"
	StartKind     = "kind"
	StartValue    = "value"
	StartConstant = "constant"
	StartFound    = "found"
	// The file whose text holds most often a word of the question that names no record (the
	// ninth interviews); the word is said as the constant is.
	StartLiteral = "literal"
)

// changeStart is where a question that asks what a change breaks starts (ADR 0176): an entity a
// word of the question names (a path, an ID); else, of the entities search found, the first
// whose name, ID and description hold every word that names what is changed: a resource of the
// kind those words name before anything else (the eighth interviews: the security group, not a
// setting of the database that refers to one), then a value (a constant, a setting), and a test
// last. A constant starts from the file it is declared in: a change of it is a change of that
// file. A section of a document and what a note says (notesPath) are not where a change starts.
// Empty when nothing is certain; else with how it was chosen and, for a constant, the constant.
func changeStart(index *core.Index, graph *core.Graph, found *GroundedContext, text func(string) (string, bool)) (string, string, string) {
	fields := strings.Fields(QuestionQuery(found.Question))
	for i, field := range fields {
		// A path is the path whatever stands around it: `ask.go?` (the ninth interviews).
		fields[i] = strings.TrimRight(strings.TrimLeft(field, `"'(（「『`+"`"), `"'?？!！,，.。;:)）」』`+"`")
	}
	for _, field := range fields {
		if !strings.ContainsAny(field, "/.:_") {
			continue
		}
		if id, failure := ResolveEntity(index, field); failure == nil && graph.Entity(id) != nil {
			return id, StartNamed, ""
		}
	}
	var units [][]string
	for _, unit := range topicUnits(found.Question) {
		if len(unit) != 1 || !changeWords[unit[0]] {
			units = append(units, unit)
		}
	}
	if len(units) == 0 {
		return "", "", ""
	}
	start, rank := "", 4
	for _, seed := range found.Seeds {
		entity := graph.Entity(seed.ID)
		if entity == nil || (seed.Origin != "search" && seed.Origin != "given") || entity.Type == "sections:section" || inNotes(graph, entity) {
			continue
		}
		words := append(nameWords(entity), wordSet(entity.ID+" "+entity.Description)...)
		if slices.Contains(heldBy(units, words), false) {
			continue
		}
		place := 2
		switch {
		case graph.CoreTypeOf(entity.Type) == "resource" && !slices.Contains(heldBy(units, kindWords(entity)), false):
			place = 0
		case entity.Type == constantType || graph.CoreTypeOf(entity.Type) == "configuration":
			place = 1
		case isTest(entity.Name):
			place = 3
		}
		if place < rank {
			start, rank = entity.ID, place
		}
	}
	entity := graph.Entity(start)
	if entity == nil {
		return literalStart(graph, fields, text)
	}
	if entity.Type == constantType {
		for _, edge := range graph.RelationshipsOf(start) {
			if edge.Type == "part_of" && edge.From == start {
				return edge.To, StartConstant, entity.Name
			}
		}
	}
	return start, []string{StartKind, StartValue, StartFound, StartFound}[rank], ""
}

// literalStart is the file of code, not a test, whose text holds most often a word of the question
// that is written as code writes a name (with a hyphen or an underscore, or in camel case) and names
// no record: `index-secrets` of a check of doctor (the ninth interviews). The text is read to
// count, never said. Empty when no file holds one.
func literalStart(graph *core.Graph, fields []string, text func(string) (string, bool)) (string, string, string) {
	if text == nil {
		return "", "", ""
	}
	for _, field := range fields {
		if len(field) < minUsedName || !(strings.ContainsAny(field, "-_") || camelCase.MatchString(field)) {
			continue
		}
		best, most := "", 0
		for _, entity := range graph.Entities() {
			if entity.Type != "code:file" || isTest(entity.Name) || documentPath.MatchString(entity.Name) {
				continue
			}
			content, read := text(entity.ID)
			if !read {
				continue
			}
			if count := literalCount(content, field); count > most {
				best, most = entity.ID, count
			}
		}
		if best != "" {
			return best, StartLiteral, field
		}
	}
	return "", "", ""
}

var camelCase = regexp.MustCompile(`[a-z][A-Z]`)

// literalCount is how often a text holds a word, whole: not as a part of a longer name.
func literalCount(text, word string) int {
	part := func(b byte) bool {
		return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	count := 0
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return count
		}
		at += from
		end := at + len(word)
		if (at == 0 || !part(text[at-1])) && (end == len(text) || !part(text[end])) {
			count++
		}
		from = at + 1
	}
}

// kindWords are the words of the kind of a resource: `security group` of `aws:security_group`, or
// of the type its name begins with (`aws_security_group.db`).
func kindWords(entity *core.Entity) []string {
	kind := entity.Type
	if _, after, found := strings.Cut(kind, ":"); found {
		kind = after
	} else if at := strings.Index(entity.Name, "."); at > 0 {
		kind = strings.TrimPrefix(entity.Name[:at], "data.")
	} else {
		return nil
	}
	return wordSet(strings.ReplaceAll(kind, "_", " "))
}

// constantType is the type of a constant of the code (ADR 0176).
const constantType = "code:constant"

func judgeContext(index *core.Index, graph *core.Graph, request ContextRequest, found *GroundedContext, prepare func(*GroundedContext), withholds func(*core.Claim) bool) ContextSummary {
	if !slices.Contains(found.Truncation.LimitsHit, "maxTokens") {
		summary := SummarizeContext(found, withholds)
		withReasons(&summary, graph, found)
		return summary
	}
	limits := jsonx.Object{}
	for _, member := range request.Limits {
		if member.Key != "maxTokens" {
			limits = append(limits, member)
		}
	}
	request.Limits = append(limits, jsonx.Member{Key: "maxTokens", Value: wholeBudget})
	whole, failure := GroundContext(index, graph, request)
	if failure != nil {
		summary := SummarizeContext(found, withholds)
		withReasons(&summary, graph, found)
		return summary
	}
	prepare(whole)
	summary := SummarizeContext(whole, withholds)
	withReasons(&summary, graph, whole)
	if slices.Contains(whole.Truncation.LimitsHit, "maxTokens") {
		// Not even the largest budget holds the walk: what it did not reach is not known.
		summary.ConflictsUnverified = true
	}
	named := append(append(slices.Clone(summary.Conflicts), summary.AnswerClaimIDs...), summary.ValueClaimIDs...)
	for _, reason := range summary.Reasons {
		named = append(named, reason.Records...)
	}
	summary.LeftOut = found.takeIn(graph, whole, named)
	return summary
}

// takeIn adds to a context the records of another context of the same question that it lacks,
// each with the evidence it cites, in order, while its budget holds them; it returns the IDs
// of those it could not hold.
func (c *GroundedContext) takeIn(graph *core.Graph, whole *GroundedContext, ids []string) []string {
	records := map[string]core.Record{}
	for _, claim := range whole.Claims {
		records[claim.ID] = claim
	}
	for _, edge := range whole.Relationships {
		records[edge.ID] = edge
	}
	present := map[string]bool{}
	for _, claim := range c.Claims {
		present[claim.ID] = true
	}
	for _, edge := range c.Relationships {
		present[edge.ID] = true
	}
	cited := map[string]bool{}
	for _, reference := range c.Evidence {
		cited[reference.ID] = true
	}
	leftOut := []string{}
	for _, id := range ids {
		record := records[id]
		if present[id] || record == nil {
			continue
		}
		present[id] = true
		cost := core.EstimateTokens(record)
		var evidence []*core.ResolvedEvidence
		for _, evidenceID := range record.Asserted().EvidenceIDs {
			if resolved := graph.Evidence(evidenceID); resolved != nil && !cited[evidenceID] && len(c.Evidence)+len(evidence) < c.Limits.MaxEvidence {
				evidence = append(evidence, resolved)
				cost += core.EstimateTokens(resolved.Record)
			}
		}
		if c.Usage.EstimatedTokens+cost > c.Limits.MaxTokens {
			leftOut = append(leftOut, id)
			continue
		}
		switch typed := record.(type) {
		case *core.Claim:
			c.Claims = append(c.Claims, typed)
		case *core.Relationship:
			c.Relationships = append(c.Relationships, typed)
		}
		for _, resolved := range evidence {
			cited[resolved.Record.ID] = true
			c.Evidence = append(c.Evidence, ReferenceOf(resolved))
		}
		for _, gap := range core.GapsOf(graph, []core.Record{record}) {
			if !slices.Contains(c.Gaps, gap) {
				c.Gaps = append(c.Gaps, gap)
			}
		}
		c.Usage.Evidence = len(c.Evidence)
		c.Usage.EstimatedTokens += cost
	}
	return leftOut
}

// Words of a question that ask what a change reaches (ADR 0151).
var asksImpact = []string{"壊れ", "影響", "impact", "break", "affect"}

// AsksImpact says whether a question asks what a change of something breaks or reaches.
func AsksImpact(question string) bool {
	lower := jstext.ToLower(question)
	return slices.ContainsFunc(asksImpact, func(word string) bool { return strings.Contains(lower, word) })
}

// How many dependents of each kind a summary names (ADR 0151).
const changeFirst = 3

// ChangeImpact is what a summary says of a question that asks what a change breaks: what
// depends on the thing it names, counted by kind, the nearest of the code and of the tests
// named, as atlas impact says it (ADR 0151).
type ChangeImpact struct {
	TargetID, TargetName string
	// How the start was chosen (StartNamed, …), and the constant a start that is its file is of.
	Start, Constant        string
	Code, Tests, Documents int
	FirstCode, FirstTests  []string
	// The entities they name, in their order: what may be named to a model is decided by them.
	FirstCodeIDs, FirstTestIDs []string
	// How the first tests were chosen: TestsByText, TestsByReason, or "" for the nearest; and of
	// them, how many name the change in their text (the first ones).
	FirstTestsBy     string
	FirstTestsInText int
	// Why each of the first tests is among them, in their order: TestsByText, or what FirstTests says.
	FirstTestDetails []FirstTest
	Complete         bool
	// The disagreements among what it reaches (the ninth interviews).
	Conflicts []string
	// Why the counts are a lower bound, as atlas impact says it (the ninth interviews).
	Incomplete []Reason
}

// How the tests to look at first were chosen (the eighth and ninth interviews): those that name
// the change in their text first, else the nearest by what they use, each with why.
const (
	TestsByText   = "text"
	TestsByReason = "reason"
)

// testsNaming are the tests of an impact whose text names what a question changes: the constant
// it names, or every word of the question that the name of the start holds. Nil when no text is
// read.
func testsNaming(graph *core.Graph, impact *Impact, question, constant string, testText func(string) (string, bool)) []string {
	if testText == nil {
		return nil
	}
	var units [][]string
	for _, unit := range topicUnits(question) {
		if len(unit) != 1 || !changeWords[unit[0]] {
			units = append(units, unit)
		}
	}
	// The words of the name of what is changed that the question names, as a test would write
	// them.
	name := constant
	if target := graph.Entity(impact.TargetID); name == "" && target != nil {
		name = pathpkg.Base(target.Name)
	}
	var words []string
	for _, word := range nameWordsOf(strings.TrimSuffix(name, pathpkg.Ext(name))) {
		if len(word) >= 3 && !commonNameWords[word] && slices.Contains(heldBy(units, []string{word}), true) && !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	var out []string
	for _, id := range impact.Groups[GroupTest] {
		text, read := testText(id)
		if !read {
			continue
		}
		lower := jstext.ToLower(text)
		holds := constant != "" && strings.Contains(text, constant)
		if !holds && len(words) > 0 {
			holds = !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(lower, word) })
		}
		if holds {
			out = append(out, id)
		}
	}
	return out
}

// ChangeImpactOf is what a change of the thing a question names reaches (ADR 0151, 0176): the
// first word of the question that names an entity (a path, an ID), else what changeStart finds.
// Nil when the question does not ask it, or when nothing it names is found: a count of what a
// change reaches is said only of a start that is certain.
func ChangeImpactOf(index *core.Index, graph *core.Graph, found *GroundedContext, reading TestReading) *ChangeImpact {
	target, how, constant := changeStart(index, graph, found, reading.Text)
	if target == "" {
		return nil
	}
	impact, failure := ImpactOf(index, graph, ImpactRequest{EntityID: target})
	if failure != nil {
		return nil
	}
	names := map[string]string{}
	for _, dependent := range impact.Dependents {
		names[dependent.ID] = dependent.Name
	}
	firstIDs := func(kind string) []string {
		return slices.Clone(impact.Groups[kind][:min(len(impact.Groups[kind]), changeFirst)])
	}
	namesOf := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			out = append(out, names[id])
		}
		return out
	}
	first := func(kind string) []string { return namesOf(firstIDs(kind)) }
	counts := impact.Counts()
	// The tests to look at first: those whose text names what is changed (the eighth interviews),
	// then the nearest by what they use, each with why (the ninth interviews).
	tests, by := first(GroupTest), ""
	nearest := FirstTests(graph, impact, reading)
	var details []FirstTest
	if len(nearest) > 0 {
		by = TestsByReason
	}
	inText := testsNaming(graph, impact, found.Question, constant, reading.Text)
	for _, id := range inText {
		details = append(details, FirstTest{ID: id, Why: TestsByText})
	}
	if len(inText) > 0 {
		by = TestsByText
	}
	// The nearest fill what a summary names, after every test that names the change.
	for _, test := range nearest {
		if !slices.Contains(inText, test.ID) && len(details) < changeFirst {
			details = append(details, test)
		}
	}
	details = details[:min(len(details), maxFirstTests)]
	testIDs := firstIDs(GroupTest)
	if len(details) > 0 {
		testIDs = FirstTestIDs(details)
		tests = namesOf(testIDs)
	}
	return &ChangeImpact{
		TargetID: impact.TargetID, TargetName: impact.TargetName, Start: how, Constant: constant,
		Code: counts[GroupCode], Tests: counts[GroupTest], Documents: counts[GroupDocument],
		FirstCode: first(GroupCode), FirstTests: tests, FirstCodeIDs: firstIDs(GroupCode), FirstTestIDs: testIDs, FirstTestDetails: details, FirstTestsBy: by, FirstTestsInText: min(len(inText), len(tests)), Complete: impact.Complete,
		Conflicts: append([]string{}, impact.Conflicts...), Incomplete: impact.Incomplete(),
	}
}

// incompleteJSON are the reasons the counts are a lower bound, each with what resolves it.
func (c *ChangeImpact) incompleteJSON() []any {
	out := []any{}
	for _, reason := range c.Incomplete {
		out = append(out, jsonx.Object{{Key: "reason", Value: reason.Reason}, {Key: "resolve", Value: reason.Resolve}})
	}
	return out
}

// firstTestReasons say why each of the first tests is among them, in their order.
func (c *ChangeImpact) firstTestReasons() []any {
	out := []any{}
	for _, test := range c.FirstTestDetails {
		out = append(out, test.JSON())
	}
	return out
}

// JSON returns what a change reaches as a JSON object.
func (c *ChangeImpact) JSON() any {
	return jsonx.Object{
		{Key: "targetId", Value: c.TargetID}, {Key: "start", Value: c.Start}, {Key: "code", Value: c.Code}, {Key: "tests", Value: c.Tests},
		{Key: "documents", Value: c.Documents}, {Key: "firstCode", Value: c.FirstCode}, {Key: "firstTests", Value: c.FirstTests}, {Key: "firstTestsBy", Value: c.FirstTestsBy}, {Key: "firstTestsInText", Value: c.FirstTestsInText},
		{Key: "firstTestReasons", Value: c.firstTestReasons()},
		{Key: "complete", Value: c.Complete}, {Key: "incomplete", Value: c.incompleteJSON()}, {Key: "conflicts", Value: append([]string{}, c.Conflicts...)},
	}
}
