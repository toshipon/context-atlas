package cli

import (
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/cloudformation"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/terms"
	"github.com/toshipon/context-atlas/internal/terraform"
)

// sourceTokensOf estimates what reading every document the index was built from costs: their
// sizes, as the last run that wrote this index remembers them, in bytes divided by four. False
// when the state next to the index is missing or is of another index (ADR 0075).
func sourceTokensOf(p *project) (int, bool) {
	text, found := storage.LoadState(p.atlasDirectory)
	if !found {
		return 0, false
	}
	header, rest, ok := readState(text)
	if !ok {
		return 0, false
	}
	if hash, present := hashOfIndexFile(p); !present || hash != header.index {
		return 0, false
	}
	memory, ok := pipeline.ParseMemory(rest)
	if !ok {
		return 0, false
	}
	var bytes int64
	for _, item := range memory.Items() {
		// As wholeDocuments: no one is sent to read a document with a secret whole.
		if !item.Withheld {
			bytes += item.SizeBytes
		}
	}
	return int((bytes + 3) / 4), true
}

// leaveOutCoverage takes out of a context the unknowns a domain writes about what it did not
// analyse (ADR 0085): "the imports of a file were not analysed" is not something a record can
// answer, and a reader of a question has nothing to do with it. Their gaps go with them.
func leaveOutCoverage(found *query.GroundedContext) {
	left := map[string]bool{}
	claims := found.Claims[:0]
	for _, claim := range found.Claims {
		if domaincode.AboutCoverage(claim) {
			left[claim.ID] = true
			continue
		}
		claims = append(claims, claim)
	}
	found.Claims = claims
	gaps := found.Gaps[:0]
	for _, gap := range found.Gaps {
		if !left[gap.RecordID] {
			gaps = append(gaps, gap)
		}
	}
	found.Gaps = gaps
}

// withholdsIn says whether a claim stands in place of what the lines it cites hold (ADR 0099), as
// the readers of Terraform and CloudFormation say: the summary of a context says such a value is
// withheld, not that it is the answer (ADR 0105).
func withholdsIn(graph *core.Graph) func(*core.Claim) bool {
	return func(claim *core.Claim) bool {
		var about []*core.Claim
		for _, subject := range claim.SubjectIDs {
			about = append(about, graph.ClaimsAbout(subject)...)
		}
		if cloudformation.Withholds(*claim, about) {
			return true
		}
		for _, id := range claim.EvidenceIDs {
			if cited := graph.Evidence(id); cited != nil && terraform.Withholds(*claim, cited.Record.Locator.Path) {
				return true
			}
		}
		return false
	}
}

// wholeDocuments are the documents the index was built from, as the state of the last run that
// wrote it remembers them, each with what reading it costs; nil when that is not known. One in
// which a secret was detected is not among them: the context to read instead has it redacted.
func wholeDocuments(p *project) []any {
	text, found := storage.LoadState(p.atlasDirectory)
	if !found {
		return nil
	}
	_, rest, ok := readState(text)
	if !ok {
		return nil
	}
	memory, ok := pipeline.ParseMemory(rest)
	if !ok {
		return nil
	}
	out := []any{}
	for _, item := range memory.Items() {
		if item.Withheld {
			continue
		}
		out = append(out, jsonx.Object{
			{Key: "sourceId", Value: item.Locator.SourceID}, {Key: "path", Value: item.Locator.Path},
			{Key: "estimatedTokens", Value: int((item.SizeBytes + 3) / 4)},
		})
	}
	return out
}

// readWholeInstead is what a context is when reading the indexed sources whole costs less
// (ADR 0085): in JSON, what it comes to and the documents to read, with what each costs, the
// records left out unless --full asks for them; as text, the context with its lists, as a reader
// still wants them (the eighth interviews), then the documents to read instead. Nil when the
// context costs less, or that is not known.
func readWholeInstead(p *project, graph *core.Graph, words recordWords, found *query.GroundedContext, summary query.ContextSummary) (jsonx.Object, []string) {
	tokens, known := sourceTokensOf(p)
	documents := wholeDocuments(p)
	if !known || tokens >= found.Usage.EstimatedTokens || documents == nil {
		return nil, nil
	}
	data := jsonx.Object{
		{Key: "question", Value: found.Question},
		{Key: "summary", Value: summary.JSON()},
		{Key: "wholeSources", Value: jsonx.Object{
			{Key: "estimatedTokens", Value: tokens}, {Key: "cheaperToReadWhole", Value: true}, {Key: "documents", Value: documents},
		}},
		{Key: "leftOut", Value: jsonx.Object{{Key: "estimatedTokens", Value: found.Usage.EstimatedTokens}, {Key: "askWith", Value: "--full"}}},
	}
	lines := summarizeContext(p, graph, words, found, summary)
	lines = append(lines, "Documents to read instead ("+number(len(documents))+"):")
	for _, document := range documents {
		object := document.(jsonx.Object)
		source, _ := object.Get("sourceId")
		path, _ := object.Get("path")
		cost, _ := object.Get("estimatedTokens")
		lines = append(lines, "  "+source.(string)+" "+path.(string)+"  (about "+number(cost.(int))+" tokens)")
	}
	return data, lines
}

// sourcesJSON says what the indexed sources cost to read whole, and whether that is less than
// what was retrieved. Nil when it is not known.
func sourcesJSON(p *project, retrieved int) (jsonx.Object, int, bool) {
	tokens, known := sourceTokensOf(p)
	if !known {
		return nil, 0, false
	}
	out := jsonx.Object{{Key: "estimatedTokens", Value: tokens}}
	if retrieved >= 0 {
		out = append(out, jsonx.Member{Key: "cheaperToReadWhole", Value: tokens < retrieved})
	}
	return out, tokens, true
}

// withSummary puts what a context comes to first: the summary after the question, and what the
// sources cost after it.
func withSummary(p *project, found *query.GroundedContext, summary query.ContextSummary) jsonx.Object {
	data := found.JSON().(jsonx.Object)
	out := jsonx.Object{data[0], {Key: "summary", Value: summary.JSON()}}
	if sources, _, known := sourcesJSON(p, found.Usage.EstimatedTokens); known {
		out = append(out, jsonx.Member{Key: "wholeSources", Value: sources})
	}
	return append(out, data[1:]...)
}

// summaryLines are the lines a context begins with.
func summaryLines(p *project, graph *core.Graph, ja bool, found *query.GroundedContext, summary query.ContextSummary) []string {
	var lines []string
	switch {
	case len(found.Parts) > 0:
		// A question about the structure: what each directory is for comes first, every one,
		// the most depended on first, whatever the budget cut (ADR 0081, 0115).
		lines = append(lines, "Direct answer: yes (what each directory is for, below)", "Roles ("+number(len(found.Parts))+", the most depended on first):")
		for _, part := range found.Parts {
			name := part.Name
			switch part.Dependents {
			case 0:
			case 1:
				name += " (1 depends on it)"
			default:
				name += " (" + number(part.Dependents) + " depend on it)"
			}
			lines = append(lines, "  "+name+": "+part.Statement)
		}
	case summary.Change != nil:
		// A question that asks what a change breaks: what depends on it (ADR 0151).
		change := summary.Change
		// How the start was chosen, first (the eighth interviews).
		lines = append(lines, startLine(graph, change))
		lines = append(lines, "Direct answer: changing "+change.TargetName+" affects "+number(change.Code)+" of code, "+number(change.Tests)+" tests and "+number(change.Documents)+" documents (atlas impact "+change.TargetID+" lists them)")
		if len(change.FirstCode) > 0 {
			lines = append(lines, "  Code, nearest first: "+strings.Join(change.FirstCode, ", "))
		}
		lines = append(lines, firstTestsLine(change)...)
		if !change.Complete {
			lines = append(lines, "  Not complete: the counts are a lower bound (atlas impact says why)")
		}
	case summary.Reason == "start_not_found":
		// A question that asks what a change breaks and names nothing that was found (ADR 0176).
		lines = append(lines, startNotFoundLine)
	case summary.Value != "":
		// A question that asks why: the value, then the reason (ADR 0105).
		lines = append(lines, valueLines(graph, ja, summary)...)
		lines = append(lines, reasonLines(graph, ja, found, summary)...)
	case summary.Answer == "withheld":
		lines = append(lines, "Direct answer: the value is withheld ("+withheldBecause(found, summary.AnswerClaimIDs)+")")
	case summary.Answer == "found":
		// What answers, in sentences; the IDs are for --json (ADR 0176).
		lines = append(lines, "Direct answer: yes")
		lines = append(lines, recordLines(graph, ja, summary, summary.AnswerClaimIDs)...)
	case summary.Reason == "over_budget":
		lines = append(lines, overBudgetLine)
	case summary.Reason == "not_the_answer":
		lines = append(lines, "Direct answer: no (records are near it, but none says what it asks: "+strings.Join(summary.NearClaimIDs, ", ")+")")
	case summary.Reason == "no_rationale_recorded":
		lines = append(lines, "Direct answer: no (no reason is recorded)")
	default:
		lines = append(lines, "Direct answer: no (nothing confirmed about it)")
	}
	switch {
	case len(summary.Conflicts) == 0 && summary.ConflictsUnverified:
		lines = append(lines, conflictsUnverifiedLine)
	case len(summary.Conflicts) == 0:
		lines = append(lines, "Conflicts about it: none")
	default:
		said := conflictsSaid(summary)
		lines = append(lines, "Conflicts about it ("+number(len(said))+"):")
		lines = append(lines, recordLines(graph, ja, summary, said)...)
	}
	if change := summary.Change; change != nil && len(found.Parts) == 0 {
		ahead := slices.DeleteFunc(slices.Clone(change.Conflicts), func(id string) bool { return slices.Contains(summary.Conflicts, id) })
		lines = append(lines, conflictsAheadLine(graph, ja, change.TargetID, ahead)...)
	}
	if len(summary.LeftOut) > 0 {
		lines = append(lines, "Named above and not held by the budget ("+number(len(summary.LeftOut))+"): ask again with a larger --max-tokens to read their records")
	}
	if len(summary.Impact) == 0 {
		lines = append(lines, "What refers to it: nothing recorded")
	} else {
		lines = append(lines, "What refers to it: "+strings.Join(summary.Impact, ", "))
	}
	if _, tokens, known := sourcesJSON(p, -1); known && tokens < found.Usage.EstimatedTokens {
		lines = append(lines, "Reading the indexed sources whole costs about "+number(tokens)+" tokens, less than this context ("+number(found.Usage.EstimatedTokens)+"): read them instead.")
	}
	return lines
}

// conflictsAheadLine counts the disagreements the impact of a change reaches, which a context
// does not hold when they are about what depends on its start, and says the first (the ninth
// interviews).
func conflictsAheadLine(graph *core.Graph, ja bool, target string, conflicts []string) []string {
	if len(conflicts) == 0 {
		return nil
	}
	words := recordWords{japanese: ja, graph: graph}
	said := ""
	for _, entity := range graph.Entities() {
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if said == "" && claim.ID == conflicts[0] {
				said = strings.Join(strings.Fields(words.claim(claim)), " ")
			}
		}
	}
	if said == "" {
		said = conflicts[0]
	}
	said = strings.TrimRight(said, "。.")
	if jstext.Len16(said) > maxSaid {
		said = jstext.Slice16(said, maxSaid) + "…"
	}
	return []string{"Conflicts in what it affects (" + number(len(conflicts)) + "): " + said + "; atlas impact " + target + " lists them"}
}

// firstTestsLine names the tests to look at first, and how they were chosen (the eighth
// interviews).
func firstTestsLine(change *query.ChangeImpact) []string {
	if len(change.FirstTests) == 0 {
		return nil
	}
	if change.FirstTestsBy == "" {
		return []string{"  Tests, nearest first: " + strings.Join(change.FirstTests, ", ")}
	}
	// Those that name the change in their text, then the nearest by what they use, each with why
	// (the ninth interviews).
	var inText, nearest []string
	for i, name := range change.FirstTests {
		if i < len(change.FirstTestDetails) && change.FirstTestDetails[i].Why != query.TestsByText {
			nearest = append(nearest, name+" ("+firstTestWhy(change.FirstTestDetails[i])+")")
		} else {
			inText = append(inText, name)
		}
	}
	var lines []string
	if len(inText) > 0 {
		lines = append(lines, "  Tests that name it in their text: "+strings.Join(inText, ", "))
	}
	if len(nearest) > 0 {
		lines = append(lines, "  Tests to look at first, the nearest by what they use: "+strings.Join(nearest, ", "))
	}
	return lines
}

// startLine says where a change starts and how that was chosen.
func startLine(graph *core.Graph, change *query.ChangeImpact) string {
	why := map[string]string{
		query.StartNamed: "named in the question",
		query.StartKind:  "a resource of the kind the question names",
		query.StartValue: "a value whose name holds every word of the question",
		query.StartFound: "the first record search found whose name holds every word of the question",
	}[change.Start]
	if change.Start == query.StartLiteral {
		why = "the file that holds " + change.Constant + ", a word of the question that names no record, most often"
	}
	if change.Start == query.StartConstant {
		why = "the file that declares the constant " + change.Constant + ", whose name holds every word of the question"
	}
	return "Start: " + impactLabel(graph, change.TargetID) + " (" + why + ")"
}

// What a summary says when a question asks what a change breaks and nothing it names was found
// (ADR 0176): no count is said of a start that is not certain.
const startNotFoundLine = "Direct answer: name where to start (no file, setting or feature has every word of the question; put its path or ID in the question, or run atlas impact <id>)"

// What a summary says of conflicts when not even the largest budget held the walk (ADR 0151).
const conflictsUnverifiedLine = "Conflicts about it: not checked (the budget did not hold the walk)"

// What a summary says when the budget left out a seed and nothing answers (ADR 0105).
const overBudgetLine = "Direct answer: not included (the budget did not hold it; ask again with a larger --max-tokens)"

// valueLines say the value a question that asks why asks about: whether the records say it, and
// the claims that do, each with its statement (ADR 0105).
func valueLines(graph *core.Graph, ja bool, summary query.ContextSummary) []string {
	switch summary.Value {
	case "over_budget":
		return []string{"Value (fact): not included (the budget did not hold it; ask again with a larger --max-tokens)"}
	case "not_found":
		return []string{"Value (fact): no (nothing confirmed about it)"}
	}
	return append([]string{"Value (fact): yes"}, recordLines(graph, ja, summary, summary.ValueClaimIDs)...)
}

// The longest a sentence of a record is said in a summary, in UTF-16 code units.
const maxSaid = 240

// recordLines say what some records a summary names say, a line each with where its lines are
// (ADR 0176): "  - docs/runbook.md says 7 days at line 5; the configuration sets 14. (source
// docs/runbook.md:5, infra/main.tf:22)". What an extractor wrote is said in Japanese by its
// pattern when ja; what a source says is not translated. An edge is said by what it joins.
func recordLines(graph *core.Graph, ja bool, summary query.ContextSummary, ids []string) []string {
	words := recordWords{japanese: ja, graph: graph}
	var lines []string
	for _, id := range ids {
		text, evidence := summary.Statements[id], []string(nil)
		if claim := summary.Claims[id]; claim != nil {
			text, evidence = words.claim(claim), claim.EvidenceIDs
		} else if edge := summary.Edges[id]; edge != nil {
			text, evidence = nameOf(graph, edge.From)+" and "+nameOf(graph, edge.To)+" disagree ("+edge.Type+")", edge.EvidenceIDs
		}
		if text == "" {
			continue
		}
		if jstext.Len16(text) > maxSaid {
			text = jstext.Slice16(text, maxSaid) + "…"
		}
		line := "  - " + strings.Join(strings.Fields(text), " ")
		var at []string
		for _, evidenceID := range evidence {
			if cited := graph.Evidence(evidenceID); cited != nil && !slices.Contains(at, locatorText(cited.Record.Locator)) && len(at) < maxSources {
				at = append(at, locatorText(cited.Record.Locator))
			}
		}
		if len(at) > 0 {
			line += " (source " + strings.Join(at, ", ") + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

// The most lines of evidence a record is said with.
const maxSources = 3

// nameOf is the name of an entity, or its ID when it is not in the graph.
func nameOf(graph *core.Graph, id string) string {
	if entity := graph.Entity(id); entity != nil {
		return entity.Name
	}
	return id
}

// conflictsSaid are the conflicts of a summary a reader is told of: an edge that disputes what a
// claim among them already says is about is one disagreement, the claim's (ADR 0084).
func conflictsSaid(summary query.ContextSummary) []string {
	claimed := map[string]bool{}
	for _, id := range summary.Conflicts {
		if claim := summary.Claims[id]; claim != nil {
			for _, subject := range claim.SubjectIDs {
				claimed[subject] = true
			}
		}
	}
	var out []string
	for _, id := range summary.Conflicts {
		if edge := summary.Edges[id]; edge != nil && claimed[edge.To] {
			continue
		}
		out = append(out, id)
	}
	return out
}

// reasonLines say whether the reason of a question that asks why is recorded (ADR 0105): a
// decision, or every record of the reasons with its status and its line (ADR 0171). When none
// is, where to write one.
func reasonLines(graph *core.Graph, ja bool, found *query.GroundedContext, summary query.ContextSummary) []string {
	switch {
	case summary.Answer == "found":
		return append([]string{"Reason: yes"}, recordLines(graph, ja, summary, summary.AnswerClaimIDs)...)
	case len(summary.Reasons) > 0:
		return reasonsSaid(graph, ja, summary.Reasons, summary.Stale)
	case summary.Reason == "over_budget":
		return []string{"Reason: not included (the budget did not hold it; ask again with a larger --max-tokens)"}
	}
	var lines []string
	for _, id := range summary.ValueClaimIDs {
		for _, claim := range found.Claims {
			if claim.ID == id {
				lines = append(lines, settersOf(graph, claim.SubjectIDs...)...)
			}
		}
	}
	return append([]string{"Reason: no (no reason is recorded)"}, whereToWriteAReason(graph, lines)...)
}

// reasonsSaid is a line for every record of the reasons: its status, what it says and where its
// line is. A comment is said in its own words, never translated; what an extractor or a linker
// wrote in its own voice is said in Japanese by its pattern (ADR 0106) when ja.
func reasonsSaid(graph *core.Graph, ja bool, reasons []core.Reason, stale []query.ValueChange) []string {
	var lines []string
	for _, reason := range reasons {
		for _, id := range reason.Records {
			text, evidence := id, []string(nil)
			for _, claim := range graph.ClaimsAbout(reason.Entity) {
				if claim.ID == id {
					text, evidence = claim.Statement, claim.EvidenceIDs
					if at := strings.Index(text, " says: "); strings.HasPrefix(text, core.CommentOpening) && at >= 0 {
						text = text[at+len(" says: "):]
					} else if ja && claim.AssertedBy.Kind == "extractor" {
						about := terms.SentenceOf{Record: "claim", ID: claim.ID}
						if subject := graph.Entity(reason.Entity); subject != nil && slices.Contains(claim.SubjectIDs, subject.ID) && claim.SubjectIDs[0] == subject.ID {
							about.Type, about.CoreType = subject.Type, graph.CoreTypeOf(subject.Type)
						} else if subject := graph.Entity(claim.SubjectIDs[0]); subject != nil {
							about.Type, about.CoreType = subject.Type, graph.CoreTypeOf(subject.Type)
						}
						text = terms.SentenceInJapanese(about, text)
					}
				}
			}
			for _, edge := range graph.RelationshipsOf(reason.Entity) {
				if edge.ID == id {
					evidence = edge.EvidenceIDs
					if entity := graph.Entity(reason.Entity); entity != nil {
						text = entity.Name + " (" + entity.ID + ")"
					}
				}
			}
			line := "Reason (" + reason.Status + "): " + text
			if at := firstLine(graph, evidence); at != "" {
				line += " (source " + at + ")"
			}
			// A reason whose value changed while it did not (ADR 0176).
			for _, change := range stale {
				if change.ClaimID == id {
					line += " (may be out of date: the value changed " + change.From + " → " + change.To + ")"
				}
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// firstLine is where the first of some evidence is, `path:line`; "" when none resolves.
func firstLine(graph *core.Graph, evidence []string) string {
	for _, id := range evidence {
		if cited := graph.Evidence(id); cited != nil {
			return locatorText(cited.Record.Locator)
		}
	}
	return ""
}

// settersOf are the lines that set the value of some settings: where a comment is a reason.
func settersOf(graph *core.Graph, ids ...string) []string {
	var lines []string
	for _, id := range ids {
		_, setters := core.SettingChain(graph, id)
		for _, setter := range setters {
			if entity := graph.Entity(setter); entity != nil {
				if at := firstLine(graph, entity.EvidenceIDs); at != "" && !slices.Contains(lines, at) {
					lines = append(lines, at)
				}
			}
		}
	}
	return lines
}

// whereToWriteAReason is what the wiki says of a row whose reason is none (ADR 0060), at the
// lines that set the value; nothing when no line sets it.
func whereToWriteAReason(graph *core.Graph, lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	return []string{"Write a comment on the line before the value (" + strings.Join(lines, ", ") + "), for example # Reason: …: the next atlas index shows it as a reason, an inference."}
}

// withheldBecause is why a value that answers is withheld, in the words of the claims (ADR 0099):
// declared sensitive, declared NoEcho, or a name that suggests a secret.
func withheldBecause(found *query.GroundedContext, ids []string) string {
	text := ""
	for _, claim := range found.Claims {
		if slices.Contains(ids, claim.ID) {
			text += claim.Statement + " "
		}
	}
	switch {
	case strings.Contains(text, "sensitive"):
		return "declared sensitive"
	case strings.Contains(text, "NoEcho"):
		return "declared NoEcho"
	}
	return "it may be a secret"
}

// referenceOnly says which entities and gaps of a context are for reference only.
func referenceOnly(summary query.ContextSummary) map[string]bool {
	out := map[string]bool{}
	for _, id := range summary.Reference {
		out[id] = true
	}
	for _, id := range summary.ReferenceConflicts {
		out[id] = true
	}
	return out
}

// splitByReference returns the entities and gaps that are about the question, then those for
// reference.
func splitByReference(found *query.GroundedContext, summary query.ContextSummary) ([]*core.Entity, []*core.Entity, []core.Gap, []core.Gap) {
	reference := referenceOnly(summary)
	var entities, referenceEntities []*core.Entity
	for _, entity := range found.Entities {
		if reference[entity.ID] {
			referenceEntities = append(referenceEntities, entity)
		} else {
			entities = append(entities, entity)
		}
	}
	var gaps, referenceGaps []core.Gap
	for _, gap := range found.Gaps {
		if reference[gap.RecordID] {
			referenceGaps = append(referenceGaps, gap)
		} else {
			gaps = append(gaps, gap)
		}
	}
	return entities, referenceEntities, gaps, referenceGaps
}

// staleReasonsOf are the reasons that may be out of date, as the state of the run that wrote the
// index says (ADR 0176); none when the state is not that of the index.
func staleReasonsOf(p *project) []query.ValueChange {
	if last := lastRunOf(p); last != nil {
		return last.StaleReasons
	}
	return nil
}

// withStale gives a summary the reasons among its own that may be out of date (ADR 0176).
func withStale(p *project, summary *query.ContextSummary) {
	for _, change := range staleReasonsOf(p) {
		for _, reason := range summary.Reasons {
			if slices.Contains(reason.Records, change.ClaimID) {
				summary.Stale = append(summary.Stale, change)
			}
		}
	}
}
