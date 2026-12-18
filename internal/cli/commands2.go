package cli

import (
	"context"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// ---------------------------------------------------------------------------------------------
// context
// ---------------------------------------------------------------------------------------------

// Evidence texts quoted in one call. The rest is reported as skipped.
const maxQuoted = 20

func summarizeContext(p *project, graph *core.Graph, words recordWords, found *query.GroundedContext, summary query.ContextSummary) []string {
	ja := words.japanese
	if len(found.Parts) > 0 {
		return summarizeParts(p, graph, ja, found, summary)
	}
	seeds := make([]string, len(found.Seeds))
	for i, seed := range found.Seeds {
		seeds[i] = seed.ID + " (" + seed.Origin + ")"
	}
	entities, referenceEntities, gaps, referenceGaps := splitByReference(found, summary)
	lines := append([]string{"Question: " + found.Question}, summaryLines(p, graph, ja, found, summary)...)
	// A question that asks what a change breaks has said its start; its other seeds are not the
	// ground of the answer (the eighth interviews).
	if summary.Change == nil {
		lines = append(lines, "Seeds: "+strings.Join(seeds, ", "))
	}
	lines = append(lines, "Entities ("+number(len(entities))+"):")
	for _, entity := range entities {
		lines = append(lines, "  "+entity.ID+"  "+entity.Name+"  ["+entity.Status+"]")
	}
	if len(found.Replaced) > 0 {
		lines = append(lines, "Replaced, not the rule now ("+number(len(found.Replaced))+"):")
		for _, entry := range found.Replaced {
			line := "  " + entry.Entity.ID + " is replaced by " + strings.Join(entry.SupersededBy, ", ")
			if entry.Current != "" {
				line += "; the rule now is " + entry.Current
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, foldedLines(found)...)
	lines = append(lines, "Relationships ("+number(len(found.Relationships))+"):")
	for _, edge := range found.Relationships {
		lines = append(lines, "  "+edge.From+" -"+edge.Type+"-> "+edge.To+"  ["+edge.Status+"]")
	}
	lines = append(lines, "Claims ("+number(len(found.Claims))+"):")
	for _, claim := range found.Claims {
		lines = append(lines, "  "+claim.ID+" ["+claim.Status+"] "+words.claim(claim))
	}
	said := gapsSaid(graph, words, found, gaps)
	lines = append(lines, "Gaps ("+number(len(said))+"):")
	lines = append(lines, said...)
	if len(referenceEntities)+len(referenceGaps) > 0 {
		lines = append(lines, "For reference, further than one step from the question ("+number(len(referenceEntities))+" entities, "+number(len(referenceGaps))+" gaps):")
		for _, entity := range referenceEntities {
			lines = append(lines, "  "+entity.ID+"  "+entity.Name+"  ["+entity.Status+"]")
		}
		for _, gap := range referenceGaps {
			lines = append(lines, "  "+gap.Kind+" "+gap.RecordID)
		}
	}
	if len(found.Truncation.LimitsHit) == 0 {
		lines = append(lines, "Complete for the reachable neighbourhood.")
	} else {
		// The first few of where the walk would go on; --json lists them all (the eighth interviews).
		next := found.Truncation.Frontier
		said := strings.Join(next[:min(len(next), maxNextNamed)], ", ")
		if len(next) > maxNextNamed {
			said += " and " + number(len(next)-maxNextNamed) + " more (--json lists them under truncation.frontier)"
		}
		lines = append(lines, "Partial: cut by "+strings.Join(found.Truncation.LimitsHit, ", ")+". Next: "+said)
	}
	if least := found.Truncation.MinimumTokens; least > 0 {
		lines = append(lines, "A budget of "+number(found.Limits.MaxTokens)+" tokens holds nothing: the first seed with its evidence needs at least "+number(least)+" (--max-tokens "+strconv.Itoa(least)+").")
	}
	return append(lines, "About "+number(found.Usage.EstimatedTokens)+" tokens. Use --json for evidence locators and the answering rules.")
}

// How many of the places a cut walk would go on from the text of a context names.
const maxNextNamed = 5

// foldedLines say what the settled records folded out of a context stand for (ADR 0190).
func foldedLines(found *query.GroundedContext) []string {
	if found.Folded == nil {
		return nil
	}
	covered := 0
	for _, summary := range found.Folded {
		covered += len(summary.Covers)
	}
	lines := []string{"Folded, settled and reached by nothing current (" + number(covered) + " records in " + number(len(found.Folded)) + " summaries):"}
	for _, summary := range found.Folded {
		names := make([]string, len(summary.Settled))
		for i, entry := range summary.Settled {
			names[i] = entry.ID
			if entry.Current != "" {
				names[i] += " → " + entry.Current
			} else if entry.State != "" {
				names[i] += " (" + entry.State + ")"
			}
		}
		line := "  " + summary.ID + " stands for " + number(len(summary.Covers)) + " records: " + strings.Join(names, ", ")
		if summary.MoreSettled > 0 {
			line += " and " + number(summary.MoreSettled) + " more"
		}
		lines = append(lines, line)
	}
	return lines
}

// gapsSaid are the gaps of a context, a line each: a disagreement by what its claim says, or by
// the relationship that draws it, with its lines (the eighth interviews); any other by its kind and
// its record. The IDs of the disagreements are in --json.
func gapsSaid(graph *core.Graph, words recordWords, found *query.GroundedContext, gaps []core.Gap) []string {
	claims := map[string]*core.Claim{}
	for _, claim := range found.Claims {
		claims[claim.ID] = claim
	}
	edges := map[string]*core.Relationship{}
	for _, edge := range found.Relationships {
		edges[edge.ID] = edge
	}
	// An edge that disputes what a conflicting claim is about is the same disagreement, said once
	// by the claim (ADR 0084).
	disputed := map[string]bool{}
	for _, gap := range gaps {
		if claim := claims[gap.RecordID]; gap.Kind == core.Conflict && claim != nil {
			for _, subject := range claim.SubjectIDs {
				disputed[subject] = true
			}
		}
	}
	var lines []string
	for _, gap := range gaps {
		claim, edge := claims[gap.RecordID], edges[gap.RecordID]
		if gap.Kind == core.Conflict && edge != nil && (disputed[edge.To] || disputed[edge.From]) {
			continue
		}
		switch {
		case gap.Kind == core.Conflict && claim != nil:
			lines = append(lines, "  conflict: "+words.claim(claim)+linesOf(graph, claim.EvidenceIDs))
		case gap.Kind == core.Conflict && edge != nil:
			lines = append(lines, "  conflict: "+impactLabel(graph, edge.From)+" "+relationshipWords(edge.Type)+" "+impactLabel(graph, edge.To)+linesOf(graph, edge.EvidenceIDs))
		default:
			lines = append(lines, "  "+gap.Kind+" "+gap.RecordID)
		}
	}
	return lines
}

// summarizeParts is the text of a context of a question about the structure (ADR 0115): every
// part with what it is for, and the rest of the context counted by kind, not listed.
func summarizeParts(p *project, graph *core.Graph, ja bool, found *query.GroundedContext, summary query.ContextSummary) []string {
	lines := []string{"Question: " + found.Question}
	for _, line := range summaryLines(p, graph, ja, found, summary) {
		if strings.HasPrefix(line, "What refers to it: ") && len(summary.Impact) > 0 {
			line = "What refers to it (--json lists them under summary.impact): " + countedByKind(graph, summary.Impact) + "."
		}
		lines = append(lines, line)
	}
	parts := map[string]bool{}
	for _, part := range found.Parts {
		parts[part.ID] = true
	}
	searched := 0
	for _, seed := range found.Seeds {
		if seed.Origin != "role" {
			searched++
		}
	}
	lines = append(lines, "Seeds: the parts above, and "+number(searched)+" records search found")
	var others []string
	for _, entity := range found.Entities {
		if !parts[entity.ID] {
			others = append(others, entity.ID)
		}
	}
	lines = append(lines, "Also in the context (--json lists them): "+countedByKind(graph, others)+".")
	_, _, gaps, _ := splitByReference(found, summary)
	lines = append(lines, "Gaps ("+number(len(gaps))+"):")
	for _, gap := range gaps {
		lines = append(lines, "  "+gap.Kind+" "+gap.RecordID)
	}
	if len(found.Truncation.LimitsHit) == 0 {
		lines = append(lines, "Complete for the reachable neighbourhood.")
	} else {
		var left []string
		for _, id := range found.Truncation.Frontier {
			if !parts[id] {
				left = append(left, id)
			}
		}
		lines = append(lines, "Partial: cut by "+strings.Join(found.Truncation.LimitsHit, ", ")+". Left out (--json lists them under truncation.frontier): "+countedByKind(graph, left)+".")
	}
	return append(lines, "About "+number(found.Usage.EstimatedTokens)+" tokens. Use --json for evidence locators and the answering rules.")
}

// countedByKind says how many of some records are directories, files, sections of documents,
// decision records and other records.
func countedByKind(graph *core.Graph, ids []string) string {
	counts := map[string]int{}
	for _, id := range ids {
		kind := "other"
		if entity := graph.Entity(id); entity != nil {
			switch entity.Type {
			case "code:directory", "code:file", "sections:section", "decision":
				kind = entity.Type
			}
		}
		counts[kind]++
	}
	return "directories " + number(counts["code:directory"]) + ", files " + number(counts["code:file"]) +
		", sections of documents " + number(counts["sections:section"]) + ", decision records " + number(counts["decision"]) +
		", others " + number(counts["other"])
}

type limitOption struct{ option, limit string }

// limitsFrom reads the limits a command line gives. The second result names an option whose
// value is not a whole number.
func limitsFrom(arguments *parsed, options []limitOption) (jsonx.Object, string) {
	limits := jsonx.Object{}
	for _, entry := range options {
		value, valid := integerOption(arguments, entry.option)
		if !valid {
			return nil, entry.option
		}
		if value != nil {
			limits = append(limits, jsonx.Member{Key: entry.limit, Value: *value})
		}
	}
	return limits, ""
}

var contextCommand = command{
	name:    "context",
	summary: "Bounded, evidence-backed context for a question, with its gaps and answering rules",
	usage:   "atlas context <question> [--seed <id>]... [--depth <n>] [--max-entities <n>] [--max-evidence <n>] [--max-tokens <n>] [--evidence-text] [--full] [--fold-settled]",
	options: map[string]option{
		"full":          {},
		"fold-settled":  {},
		"seed":          {takesValue: true, multiple: true},
		"max-seeds":     {takesValue: true},
		"depth":         {takesValue: true},
		"max-entities":  {takesValue: true},
		"max-evidence":  {takesValue: true},
		"max-tokens":    {takesValue: true},
		"evidence-text": {},
	},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) == 0 {
			return nil, fail(usage, "context needs a question")
		}
		limits, invalid := limitsFrom(in.arguments, []limitOption{
			{"depth", "maxDepth"}, {"max-entities", "maxEntities"}, {"max-evidence", "maxEvidence"}, {"max-tokens", "maxTokens"},
		})
		if invalid != "" {
			return nil, fail(usage, "--"+invalid+" must be a whole number")
		}
		maxSeeds, valid := integerOption(in.arguments, "max-seeds")
		if !valid {
			return nil, fail(usage, "--max-seeds must be a whole number")
		}

		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		request := query.ContextRequest{
			Question:    strings.Join(in.positionals, " "),
			SeedIDs:     in.arguments.lists["seed"],
			MaxSeeds:    maxSeeds,
			Limits:      limits,
			Words:       opened.words,
			FoldSettled: in.arguments.flags["fold-settled"],
			TestText:    readableText(in.project, opened.graph, nil), Declared: declaredBy(in.project, opened.graph, nil),
		}
		found, failure := query.GroundContext(opened.index, opened.graph, request)
		if failure != nil {
			return nil, failure
		}
		leaveOutCoverage(found)
		summary := query.JudgeContext(opened.index, opened.graph, request, found, leaveOutCoverage, withholdsIn(opened.graph))
		withStale(in.project, &summary)
		// When the sources cost less than the context, where to read them instead (ADR 0085). A
		// reader who asks for the quotes of the records asks for the records.
		if !in.arguments.flags["full"] && !in.arguments.flags["evidence-text"] {
			if data, lines := readWholeInstead(in.project, opened.graph, recordWordsOf(in, opened.graph), found, summary); data != nil {
				return &output{data: data, text: lines}, nil
			}
		}
		data := withSummary(in.project, found, summary)
		if in.arguments.flags["evidence-text"] {
			evidence := make([]cited, len(found.Evidence))
			for i, item := range found.Evidence {
				evidence[i] = cited{item.ID, item.Locator.SourceID}
			}
			data = append(data, jsonx.Member{Key: "evidenceText", Value: quoteEvidence(in.project, opened.graph, evidence, quoteLimits{maxQuoted: maxQuoted}).JSON()})
		}
		return &output{data: data, text: summarizeContext(in.project, opened.graph, recordWordsOf(in, opened.graph), found, summary)}, nil
	},
}

// ---------------------------------------------------------------------------------------------
// impact
// ---------------------------------------------------------------------------------------------

var impactCommand = command{
	name:    "impact",
	summary: "What depends on an entity, transitively, and what makes that answer incomplete",
	usage:   "atlas impact <entity-id or path> [--depth <n>] [--max-entities <n>] [--max-tokens <n>] [--full]",
	options: map[string]option{"depth": {takesValue: true}, "max-entities": {takesValue: true}, "max-tokens": {takesValue: true}, "full": {}},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) != 1 {
			return nil, fail(usage, "impact needs exactly one entity ID")
		}
		limits, invalid := limitsFrom(in.arguments, []limitOption{{"depth", "maxDepth"}, {"max-entities", "maxEntities"}, {"max-tokens", "maxTokens"}})
		if invalid != "" {
			return nil, fail(usage, "--"+invalid+" must be a whole number")
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		id, failure := query.ResolveEntity(opened.index, in.positionals[0])
		if failure != nil {
			return nil, failure
		}
		impact, uses, failure := analysedImpact(in.project, opened, query.ImpactRequest{EntityID: id, Limits: limits}, nil)
		if failure != nil {
			return nil, failure
		}

		first := query.FirstTests(opened.graph, impact, testReading(in.project, opened.graph, nil))
		text := impactText(impact, uses, first, opened.index, opened.graph, recordWordsOf(in, opened.graph), in.arguments.flags["full"])
		text = withValuesSaid(text, bearingOf(impact, opened.index, opened.graph, false), valuesSetAgainst(opened, impact, environmentsReached(opened, impact).names))
		// What a limit cut is counted first with the limits at their most (the ninth interviews).
		if most, options := atMostOf(opened, impact); most != nil {
			counts := most.Counts()
			text = append(text[:1:1], append([]string{"With the limits at their most it affects " + number(counts[query.GroupCode]) + " of code, " +
				number(counts[query.GroupTest]) + " tests and " + number(counts[query.GroupDocument]) + " documents (atlas impact " + impact.TargetID + " " + options + ")."}, text[1:]...)...)
		}
		return &output{data: impactJSON(opened, impact, uses, first), text: append(impactEnvironmentLines(opened, impact), text...)}, nil
	},
}

// impactGapsSaid is the JSON of an impact with what each of its gaps is said in a sentence, in the
// words given, beside the ID of its record.
func impactGapsSaid(data jsonx.Object, opened *openedIndex, words recordWords) jsonx.Object {
	gaps, _ := data.Get("gaps")
	list, _ := gaps.([]any)
	if len(list) == 0 {
		return data
	}
	claims := map[string]*core.Claim{}
	for i := range opened.index.Claims {
		claims[opened.index.Claims[i].ID] = &opened.index.Claims[i]
	}
	edges := map[string]*core.Relationship{}
	for i := range opened.index.Relationships {
		edges[opened.index.Relationships[i].ID] = &opened.index.Relationships[i]
	}
	said := make([]any, len(list))
	for i, item := range list {
		gap, _ := item.(jsonx.Object)
		if record, ok := item.(core.Gap); ok {
			gap, _ = record.JSON().(jsonx.Object)
		}
		id, _ := gap.Get("recordId")
		text := ""
		switch recordID, _ := id.(string); {
		case claims[recordID] != nil:
			text = words.claim(claims[recordID])
		case edges[recordID] != nil:
			edge := edges[recordID]
			text = impactLabel(opened.graph, edge.From) + " " + relationshipWords(edge.Type) + " " + impactLabel(opened.graph, edge.To)
			if words.japanese {
				text = japaneseLine(text)
			}
		case opened.graph.Entity(recordID) != nil:
			text = impactLabel(opened.graph, recordID)
		}
		out := slices.Clone(gap)
		if text != "" {
			if at := slices.IndexFunc(out, func(member jsonx.Member) bool { return member.Key == "said" }); at >= 0 {
				out[at].Value = text
			} else {
				out = append(out, jsonx.Member{Key: "said", Value: text})
			}
		}
		said[i] = out
	}
	out := slices.Clone(data)
	for i := range out {
		if out[i].Key == "gaps" {
			out[i].Value = said
		}
	}
	return out
}

// impactInJapanese is the JSON of an impact as a server started with --lang ja returns it: what
// to run to resolve each reason, and what each gap is, in Japanese (the ninth interviews).
func impactInJapanese(data jsonx.Object, opened *openedIndex) jsonx.Object {
	out := impactGapsSaid(data, opened, recordWords{japanese: true, graph: opened.graph})
	for i := range out {
		if out[i].Key != "incomplete" {
			continue
		}
		reasons, _ := out[i].Value.([]any)
		said := make([]any, len(reasons))
		for j, item := range reasons {
			reason := slices.Clone(item.(jsonx.Object))
			for k := range reason {
				if text, ok := reason[k].Value.(string); ok && reason[k].Key == "resolve" {
					reason[k].Value = strings.TrimPrefix(japaneseLine("    To resolve: "+text), "    解消するには：")
				}
			}
			said[j] = reason
		}
		out[i].Value = said
	}
	return out
}

// atMostOf is the impact with the limits it hit at their most, and the options that ask for it;
// nil when no limit cut it that can be raised (the ninth interviews).
func atMostOf(opened *openedIndex, impact *query.Impact) (*query.Impact, string) {
	request, options, raised := impact.AtMost()
	if !raised {
		return nil, ""
	}
	most, failure := query.ImpactOf(opened.index, opened.graph, request)
	if failure != nil {
		return nil, ""
	}
	return most, options
}

// analysedImpact is what depends on an entity, with what of the entity itself is not analysed
// left on it, and the lines of its file that name it when it is a constant.
// With readable, a file is read only of the sources it holds (the server, ADR 0102).
func analysedImpact(p *project, opened *openedIndex, request query.ImpactRequest, readable map[string]bool) (*query.Impact, []constantUse, *core.Failure) {
	impact, failure := query.ImpactOf(opened.index, opened.graph, request)
	if failure != nil {
		return nil, nil, failure
	}
	uses := leftOf(p, opened.graph, impact, readable)
	countValues(opened, impact, valuesByEnvironment(opened, impact.TargetID, environmentsReached(opened, impact).names))
	return impact, uses, nil
}

// impactJSON is what impact and the tool of the server return: with the environments the change
// reaches, when it reaches one (ADR 0173), and those it does not reach because they call the
// module from a remote repository.
func impactJSON(opened *openedIndex, impact *query.Impact, uses []constantUse, first []query.FirstTest) jsonx.Object {
	data := impact.JSON().(jsonx.Object)
	// What each gap is, in a sentence, beside its ID (the ninth interviews).
	data = impactGapsSaid(data, opened, recordWords{graph: opened.graph})
	// The lines of its file that name a constant (the eighth interviews).
	if uses != nil {
		data = append(data, jsonx.Member{Key: "usedAt", Value: usagesJSON(uses)})
	}
	// The tests to look at first, when some are (ADR 0176).
	if len(first) > 0 {
		tests := make([]any, len(first))
		for i, test := range first {
			tests[i] = test.JSON()
		}
		data = append(data, jsonx.Member{Key: "firstTests", Value: tests})
	}
	if most, options := atMostOf(opened, impact); most != nil {
		counts := most.Counts()
		data = append(data, jsonx.Member{Key: "atMost", Value: jsonx.Object{
			{Key: "counts", Value: jsonx.Object{{Key: "code", Value: counts[query.GroupCode]}, {Key: "test", Value: counts[query.GroupTest]}, {Key: "document", Value: counts[query.GroupDocument]}}},
			{Key: "complete", Value: most.Complete}, {Key: "options", Value: options},
		}})
	}
	// What bears on the change: the decisions, open tickets, proposals and disagreements a path of
	// dependencies leads to (the eighth interviews).
	data = append(data, jsonx.Member{Key: "bearing", Value: bearingOf(impact, opened.index, opened.graph, false).JSON()})
	if reached := environmentsReached(opened, impact); len(reached.names) > 0 || len(reached.notReached) > 0 {
		environments := jsonx.Object{{Key: "names", Value: reached.names}, {Key: "callers", Value: reached.callers}}
		if len(reached.notReached) > 0 {
			groups := make([]any, len(reached.notReached))
			for i, group := range reached.notReached {
				groups[i] = group.JSON()
			}
			environments = append(environments, jsonx.Member{Key: "notReached", Value: groups})
		}
		data = append(data, jsonx.Member{Key: "environments", Value: environments})
	}
	// The other environments of the source of a module called with git::, and the value of a
	// variable in each environment (the eighth interviews).
	if source, remote := remoteSourceOf(opened.graph, impact.TargetID); remote {
		data = append(data, jsonx.Member{Key: "fetchedFrom", Value: jsonx.Object{
			{Key: "repository", Value: source.Repository}, {Key: "path", Value: source.Path}, {Key: "ref", Value: source.Ref},
		}})
	}
	if same, found := sameSourceOf(opened, impact.TargetID); found {
		data = append(data, jsonx.Member{Key: "sameSource", Value: same.JSON()})
	}
	if values := valuesByEnvironment(opened, impact.TargetID, environmentsReached(opened, impact).names); len(values) > 0 {
		data = append(data, jsonx.Member{Key: "values", Value: valuesJSON(values)})
	}
	return data
}

// impactEnvironmentLines are what the text of an impact says first of the environments.
func impactEnvironmentLines(opened *openedIndex, impact *query.Impact) []string {
	reached := environmentsReached(opened, impact)
	lines := reached.lines()
	// Where the module of a call is fetched from, the repository and the version (the ninth
	// interviews).
	if source, remote := remoteSourceOf(opened.graph, impact.TargetID); remote {
		lines = append(lines, fetchedFrom(source))
	}
	if same, found := sameSourceOf(opened, impact.TargetID); found {
		lines = append(lines, same.line())
	}
	if values := valuesByEnvironment(opened, impact.TargetID, reached.names); len(values) > 0 {
		lines = append(lines, valuesLine(values))
	}
	return lines
}

// reachedEnvironments are what an impact says first of the environments.
type reachedEnvironments struct {
	names      []string
	callers    int
	notReached []notReached
}

func (r reachedEnvironments) lines() []string {
	var out []string
	switch {
	case len(r.names) > 0 && r.callers > 0:
		out = append(out, "Environments it reaches: "+strings.Join(r.names, ", ")+" ("+countOf(r.callers, "caller", "callers")+")")
	case len(r.names) > 0:
		// The target, or a setting, is in it, and nothing there calls it (ADR 0176).
		out = append(out, "Environments it reaches: "+strings.Join(r.names, ", "))
	}
	for _, group := range r.notReached {
		out = append(out, group.line())
	}
	return out
}

// environmentsReached are the environments page 6 names (wiki.EnvironmentsOf) that hold what
// depends on the target, stages in the order a change goes through them, and the callers there: what depends on it in them that is
// not a setting, a file or a folder, such as the call of a module (ADR 0173). Those that call the
// module of the target from a remote repository are said apart, with the version they call. The
// target and a setting reach the environment they are in without being callers, and a change of
// which nothing is in an environment reaches the environments whose calls lead into the modules
// it lies in (ADR 0176): a variable of a module reaches every environment that calls the module.
func environmentsReached(opened *openedIndex, impact *query.Impact) reachedEnvironments {
	environments := wiki.EnvironmentsOf(opened.index, opened.graph, wiki.Options{})
	var out reachedEnvironments
	reached := map[string]bool{}
	caller := func(entity *core.Entity) bool {
		return opened.graph.CoreTypeOf(entity.Type) != "configuration" && !strings.HasPrefix(entity.Type, "code:")
	}
	places := []string{impact.TargetID}
	for _, dependent := range impact.Dependents {
		// What sets a variable in an environment is not reached by a change of it.
		if len(dependent.Via) == 1 && dependent.Via[0].Type == query.ViaSets {
			continue
		}
		places = append(places, dependent.ID)
	}
	modules := map[string]bool{}
	for _, id := range places {
		entity := opened.graph.Entity(id)
		if entity == nil {
			continue
		}
		if name := environmentOfEntity(opened.graph, entity, environments); name != "" {
			switch {
			case id != impact.TargetID && caller(entity):
				out.callers++
				reached[name] = true
			case id == impact.TargetID || opened.graph.CoreTypeOf(entity.Type) == "configuration":
				reached[name] = true
			}
			continue
		}
		if at, ok := firstLocator(opened.graph, entity); ok {
			modules[at.SourceID+"\x00"+pathpkg.Dir(at.Path)] = true
		}
	}
	// When nothing it reaches is in an environment, the calls in an environment that lead into a
	// module the change lies in.
	if len(reached) == 0 && len(modules) > 0 {
		for _, entity := range opened.graph.Entities() {
			name := environmentOfEntity(opened.graph, entity, environments)
			if name == "" || !caller(entity) || slices.Contains(places, entity.ID) {
				continue
			}
			for _, edge := range opened.graph.RelationshipsOf(entity.ID) {
				to := opened.graph.Entity(edge.To)
				if edge.From != entity.ID || to == nil || environmentOfEntity(opened.graph, to, environments) != "" {
					continue
				}
				if at, ok := firstLocator(opened.graph, to); ok && modules[at.SourceID+"\x00"+pathpkg.Dir(at.Path)] {
					out.callers++
					reached[name] = true
					break
				}
			}
		}
	}
	for _, environment := range environments {
		if reached[environment.Name] && !slices.Contains(out.names, environment.Name) {
			out.names = append(out.names, environment.Name)
		}
	}
	// In the order a change goes through them: dev, stg, prod.
	slices.SortStableFunc(out.names, func(a, b string) int { return wiki.StageRank(a) - wiki.StageRank(b) })
	out.notReached = environmentsNotReached(opened.graph, impact.TargetID, environments, out.names)
	return out
}

// firstLocator is where the first evidence of an entity is.
func firstLocator(graph *core.Graph, entity *core.Entity) (core.Locator, bool) {
	if len(entity.EvidenceIDs) == 0 {
		return core.Locator{}, false
	}
	cited := graph.Evidence(entity.EvidenceIDs[0])
	if cited == nil {
		return core.Locator{}, false
	}
	return cited.Record.Locator, true
}

// How many gaps the text of an impact lists; the JSON holds all of them.
const maxGapsShown = 10

// How many documents and decisions the text of an impact names without --full, how many names
// of settings a folded line says, and how many places the walk would go on from it names; the
// JSON holds all of them (ADR 0107).
const (
	maxDocumentsShown = 3
	maxDecisionsShown = 3
	maxSettingsNamed  = 6
	maxFrontierNamed  = 5
)

// impactText is the answer as text to paste (ADR 0063, ADR 0084, ADR 0107): a sentence of the
// counts, whether a test is recorded, the decisions, open tickets and disagreements that bear on
// the change, the code and the tests whole with the settings of a resource folded into it, the
// documents counted and the first named, and each reason it is incomplete with what to run about
// it. Everything is named by its path, its number and title or its name: identifiers are in
// --json only.
func impactText(impact *query.Impact, uses []constantUse, first []query.FirstTest, index *core.Index, graph *core.Graph, words recordWords, full bool) []string {
	counts := impact.Counts()
	text := []string{"Changing " + impactLabel(graph, impact.TargetID) + " affects " + number(counts[query.GroupCode]) + " of code, " +
		number(counts[query.GroupTest]) + " tests and " + number(counts[query.GroupDocument]) + " documents."}
	constant := slices.ContainsFunc(impact.Unanalysed, func(reason query.Reason) bool { return reason.Reason == "usage_not_analysed" })
	switch {
	case constant:
		// What uses a constant is not what depends on it in the index (the eighth interviews).
		text = []string{"Changing " + impactLabel(graph, impact.TargetID) + " changes the lines that use it.", usageLine(uses, strings.TrimPrefix(impact.Unanalysed[0].Detail, "file:"))}
	case counts[query.GroupTest] == 0:
		text = append(text, "No test is recorded for it.")
	}
	if len(impact.Conflicts) > 0 {
		text = append(text, number(len(impact.Conflicts))+" conflicts are recorded among them.")
	}
	text = append(text, bearingOnTheChange(impact, index, graph, words, full)...)
	if len(impact.Dependents) == 0 && !constant {
		text = append(text, "  nothing recorded")
	}
	byID := map[string]query.Dependent{}
	for _, dependent := range impact.Dependents {
		byID[dependent.ID] = dependent
	}
	headings := map[string]string{query.GroupCode: "Code and configuration", query.GroupTest: "Tests", query.GroupDocument: "Documents"}
	for _, kind := range query.GroupOrder {
		ids := impact.Groups[kind]
		if len(ids) == 0 {
			continue
		}
		text = append(text, headings[kind]+" ("+number(len(ids))+"):")
		if kind == query.GroupDocument {
			ids = byWhatTheyName(graph, impact.TargetID, ids)
		}
		if kind == query.GroupTest {
			if len(first) > 0 {
				text = append(text, testsSplit(graph, impact, ids, first, full)...)
				continue
			}
		}
		if kind == query.GroupTest && !full && len(ids) > maxTestsListed {
			text = append(text, testsByDirectory(ids, graph)...)
			text = append(text, "  --full lists every test")
			continue
		}
		lines := dependentLines(ids, byID, graph)
		if kind == query.GroupDocument && !full && len(lines) > maxDocumentsShown {
			text = append(text, lines[:maxDocumentsShown]...)
			text = append(text, "  and "+number(len(lines)-maxDocumentsShown)+" more documents; --full lists them")
			continue
		}
		text = append(text, lines...)
	}
	if impact.Complete {
		return append(text, "Complete: nothing was cut, nothing is in doubt, and nothing of this kind is unanalysed.")
	}
	text = append(text, "Not complete. The list above is a lower bound, because:")
	claims := map[string]*core.Claim{}
	for i := range index.Claims {
		claims[index.Claims[i].ID] = &index.Claims[i]
	}
	for _, reason := range impact.Incomplete() {
		switch reason.Reason {
		case "limit":
			text = append(text, "  the walk was cut by "+strings.Join(impact.LimitsHit, ", ")+"; next: "+labelsOf(graph, impact.Frontier, maxFrontierNamed))
		case "gap":
			text = append(text, gapLines(impact, claims, index, graph)...)
		case "usage_not_analysed", "variable_not_found", "variables_not_found":
			text = append(text, leftLines(reason)...)
		case "remote_versions_not_read":
			text = append(text, remoteVersionsLine(reason))
		case "not_analysed":
			text = append(text, "  "+number(impact.NotAnalysedTotal)+" entities of this kind have something recorded as unknown and may depend on it too:")
			coverage := 0
			for _, item := range impact.NotAnalysedListed {
				if claim := claims[item.ClaimID]; claim != nil && auditRules.AboutCoverage(claim) {
					coverage++
					continue
				}
				text = append(text, "    about “"+labelsOf(graph, item.SubjectIDs, len(item.SubjectIDs))+"”: "+item.Statement)
			}
			if coverage > 0 {
				text = append(text, "    the imports of "+number(coverage)+" of them were not analysed: no import extractor covers them")
			}
		}
		resolve := reason.Resolve
		if reason.Reason == "not_analysed" {
			resolve = strings.ReplaceAll(resolve, impact.TargetID, impactLabel(graph, impact.TargetID))
		}
		text = append(text, "    To resolve: "+resolve)
	}
	return text
}

// gapLines are the gaps of an impact in sentences: the imports that were not analysed in one
// line, a disagreement said above by its count, and every other gap by what it is about.
func gapLines(impact *query.Impact, claims map[string]*core.Claim, index *core.Index, graph *core.Graph) []string {
	edges := map[string]*core.Relationship{}
	for i := range index.Relationships {
		edges[index.Relationships[i].ID] = &index.Relationships[i]
	}
	var lines []string
	coverage, conflicts := 0, 0
	for _, gap := range impact.Gaps {
		claim := claims[gap.RecordID]
		switch {
		case claim != nil && auditRules.AboutCoverage(claim):
			coverage++
			continue
		case gap.Kind == core.Conflict:
			conflicts++
			continue
		}
		var said string
		switch {
		case claim != nil:
			said = claim.Statement
		case graph.Entity(gap.RecordID) != nil:
			said = impactLabel(graph, gap.RecordID)
		case edges[gap.RecordID] != nil:
			edge := edges[gap.RecordID]
			said = impactLabel(graph, edge.From) + " " + relationshipWords(edge.Type) + " " + impactLabel(graph, edge.To)
		default:
			said = linesOf(graph, []string{gap.RecordID})
			said = strings.TrimSuffix(strings.TrimPrefix(said, " ["), "]")
		}
		lines = append(lines, "  "+gap.Kind+": "+said)
	}
	if len(lines) > maxGapsShown {
		more := len(lines) - maxGapsShown
		lines = append(lines[:maxGapsShown], "  and "+number(more)+" more gaps; --json lists them")
	}
	if conflicts > 0 {
		lines = append([]string{"  " + number(conflicts) + " disagreements above are not settled"}, lines...)
	}
	if coverage > 0 {
		lines = append(lines, "  the imports of "+number(coverage)+" files were not analysed: no import extractor covers them")
	}
	return lines
}

// impactLabel is how the text of an impact names an entity: a file or a directory by its path, a
// ticket by its number and title, what a file declares by its name and that file, anything else
// by its name.
func impactLabel(graph *core.Graph, id string) string {
	entity := graph.Entity(id)
	if entity == nil {
		return id
	}
	name := entity.Name
	if name == "" {
		name = id
	}
	path := ""
	if len(entity.EvidenceIDs) > 0 {
		if resolved := graph.Evidence(entity.EvidenceIDs[0]); resolved != nil {
			path = resolved.Record.Locator.Path
		}
	}
	switch graph.CoreTypeOf(entity.Type) {
	case "issue":
		if entity.Description != "" && entity.Description != name {
			return name + ": " + entity.Description
		}
	case "resource", "configuration", "component":
		if path != "" && !strings.Contains(name, path) {
			return name + " (" + path + ")"
		}
	}
	return name
}

// labelsOf names some entities, at most `most` of them, and counts the rest.
func labelsOf(graph *core.Graph, ids []string, most int) string {
	names := []string{}
	for _, id := range ids[:min(len(ids), most)] {
		names = append(names, impactLabel(graph, id))
	}
	if len(ids) > most {
		names = append(names, "and "+number(len(ids)-most)+" more")
	}
	return strings.Join(names, ", ")
}

// dependentLines is a line per dependent, nearest first, with the settings that are part of one
// resource folded into one line at the place of the nearest of them.
func dependentLines(ids []string, byID map[string]query.Dependent, graph *core.Graph) []string {
	settingsOf := map[string][]query.Dependent{}
	parentOf := map[string]string{}
	for _, id := range ids {
		if parent := settingParent(graph, id); parent != "" {
			parentOf[id] = parent
			settingsOf[parent] = append(settingsOf[parent], byID[id])
		}
	}
	var lines []string
	folded := map[string]bool{}
	for _, id := range ids {
		dependent := byID[id]
		parent, isSetting := parentOf[id]
		if !isSetting {
			lead := "  " + number(dependent.Distance) + "  " + impactLabel(graph, dependent.ID) + "  "
			if len(dependent.Via) > 0 && dependent.Via[0].Type == query.ViaDeclared {
				lines = append(lines, lead+"declared in it")
				continue
			}
			via := []string{}
			said := map[string]bool{}
			for _, edge := range dependent.Via {
				words := relationshipWords(edge.Type)
				if words += " (" + strings.ReplaceAll(edge.Status, "_", " ") + ")"; !said[words] {
					said[words] = true
					via = append(via, words)
				}
			}
			lines = append(lines, lead+"via "+strings.Join(via, "; "))
			continue
		}
		if folded[parent] {
			continue
		}
		folded[parent] = true
		settings := settingsOf[parent]
		names := []string{}
		for _, setting := range settings[:min(len(settings), maxSettingsNamed)] {
			names = append(names, setting.Name)
		}
		if len(settings) > maxSettingsNamed {
			names = append(names, "…")
		}
		lines = append(lines, "  "+number(dependent.Distance)+"  "+impactLabel(graph, parent)+": "+number(len(settings))+" settings ("+strings.Join(names, ", ")+")")
	}
	return lines
}

// byWhatTheyName orders records so that the ones whose references are most of all to the target
// or to a part of it come first (the interviews of 2026-11-30): a decision about two files of a
// package before one that lists every package, and one that names only another decision last.
// Records that reference nothing keep their place after them, in the order given.
func byWhatTheyName(graph *core.Graph, target string, ids []string) []string {
	share := namingShare(graph, target)
	ordered := slices.Clone(ids)
	slices.SortStableFunc(ordered, func(a, b string) int {
		shareA, shareB := share(a), share(b)
		switch {
		case shareA > shareB:
			return -1
		case shareA < shareB:
			return 1
		}
		return 0
	})
	return ordered
}

// namingShare is, for a record, the share of its references that are to the target or to a part
// of it, and -1 for a record that references nothing. The target, a part of it, and a record read
// from a file that is a part of it come before every other: 2.
func namingShare(graph *core.Graph, target string) func(id string) float64 {
	parts := map[string]bool{target: true}
	for queue := []string{target}; len(queue) > 0; queue = queue[1:] {
		for _, edge := range graph.RelationshipsOf(queue[0]) {
			if edge.Type == "part_of" && edge.To == queue[0] && !parts[edge.From] {
				parts[edge.From] = true
				queue = append(queue, edge.From)
			}
		}
	}
	return func(id string) float64 {
		if parts[id] {
			return 2
		}
		if entity := graph.Entity(id); entity != nil {
			for _, evidenceID := range entity.EvidenceIDs {
				if resolved := graph.Evidence(evidenceID); resolved != nil && parts["file:"+resolved.Record.Locator.Path] {
					return 2
				}
			}
		}
		inside, all := 0, 0
		for _, edge := range graph.RelationshipsOf(id) {
			if edge.From == id && edge.Type == "references" {
				all++
				if parts[edge.To] {
					inside++
				}
			}
		}
		if all == 0 {
			return -1
		}
		return float64(inside) / float64(all)
	}
}

// oneLine is the first sentence of what a source says, without the marks of Markdown, cut short.
func oneLine(text string) string {
	text = strings.Join(strings.Fields(strings.NewReplacer("**", "", "__", "", "`", "").Replace(text)), " ")
	text = leadingNumber.ReplaceAllString(text, "")
	if end := sentenceEnd.FindStringIndex(text); end != nil {
		text = text[:end[0]+1]
	}
	if jstext.Len16(text) > maxOneLine {
		cut := jstext.Slice16(text, maxOneLine)
		if space := strings.LastIndexByte(cut, ' '); space > maxOneLine/2 {
			cut = cut[:space]
		}
		text = strings.TrimRight(cut, " ,;:") + "…"
	}
	return text
}

var (
	leadingNumber = regexp.MustCompile(`^\d+\.\s+`)
	// The end of a sentence: a full stop that a space and a capital letter or a digit follow.
	sentenceEnd = regexp.MustCompile(`[.。](\s+[A-Z0-9]|$)`)
)

// How long one line of a decision is, in UTF-16 code units, and how many tests an impact lists
// before it counts them by directory.
const (
	maxOneLine     = 160
	maxTestsListed = 3
	maxTestsNamed  = 3
)

// testsSplit are the tests of an impact in three parts (ADR 0176): those to look at first, each
// named; the others of the package of the target; those elsewhere. A part of more than
// maxTestsListed tests is counted by directory unless full.
func testsSplit(graph *core.Graph, impact *query.Impact, ids []string, first []query.FirstTest, full bool) []string {
	directory := ""
	if target := graph.Entity(impact.TargetID); target != nil {
		directory = pathpkg.Dir(target.Name)
		if strings.HasPrefix(target.ID, "dir:") {
			directory = target.Name
		}
	}
	var same, elsewhere []string
	for _, id := range ids {
		if slices.Contains(query.FirstTestIDs(first), id) {
			continue
		}
		if pathpkg.Dir(strings.TrimPrefix(strings.TrimPrefix(id, "file:"), "dir:")) == directory {
			same = append(same, id)
		} else {
			elsewhere = append(elsewhere, id)
		}
	}
	// The nearest by what they use, each with why (the ninth interviews).
	lines := []string{"  Look at first (" + number(len(first)) + "), the nearest by what they use:"}
	for _, test := range first {
		lines = append(lines, "    "+nameOf(graph, test.ID)+"  ("+firstTestWhy(test)+")")
	}
	folded := false
	for _, part := range []struct {
		heading string
		ids     []string
	}{{"  In the same package (", same}, {"  Elsewhere (", elsewhere}} {
		if len(part.ids) == 0 {
			continue
		}
		lines = append(lines, part.heading+number(len(part.ids))+"):")
		if full || len(part.ids) <= maxTestsListed {
			for _, id := range part.ids {
				lines = append(lines, "    "+nameOf(graph, id))
			}
			continue
		}
		folded = true
		for _, line := range testsByDirectory(part.ids, graph) {
			lines = append(lines, "  "+line)
		}
	}
	if folded {
		lines = append(lines, "  --full lists every test")
	}
	return lines
}

// firstTestWhy says why a test is among those to look at first.
func firstTestWhy(test query.FirstTest) string {
	switch test.Why {
	case query.TestsByText:
		return "names it in its text"
	case query.TestUses:
		return "uses " + test.Uses + ", which it declares"
	case query.TestImports:
		return "uses it directly"
	case query.TestSamePackage:
		return "in the same package"
	case query.TestName:
		return "its name is close"
	}
	if test.Through == "" {
		return countOf(test.Distance, "step", "steps") + " away"
	}
	return countOf(test.Distance, "step", "steps") + " away, through " + test.ThroughName
}

// testsByDirectory is the tests of an impact counted by the directory they are in, with the
// names of the first files of each.
func testsByDirectory(ids []string, graph *core.Graph) []string {
	var order []string
	files := map[string][]string{}
	for _, id := range ids {
		entity := graph.Entity(id)
		if entity == nil {
			continue
		}
		// A file or a directory of tests is counted in the directory it is in.
		path := strings.TrimPrefix(strings.TrimPrefix(id, "file:"), "dir:")
		name := pathpkg.Base(path)
		if strings.HasPrefix(id, "dir:") {
			name += "/"
		}
		directory := pathpkg.Dir(path)
		if _, seen := files[directory]; !seen {
			order = append(order, directory)
		}
		files[directory] = append(files[directory], name)
	}
	var lines []string
	for _, directory := range order {
		names := files[directory]
		shown := strings.Join(names[:min(len(names), maxTestsNamed)], ", ")
		if len(names) > maxTestsNamed {
			shown += ", …"
		}
		unit := " tests ("
		if len(names) == 1 {
			unit = " test ("
		}
		lines = append(lines, "  "+directory+"/: "+number(len(names))+unit+shown+")")
	}
	return lines
}

// settingParent is the resource or the component a setting is part of, or "" for what is not a
// setting.
func settingParent(graph *core.Graph, id string) string {
	entity := graph.Entity(id)
	if entity == nil || graph.CoreTypeOf(entity.Type) != "configuration" {
		return ""
	}
	for _, edge := range graph.RelationshipsOf(id) {
		if edge.Type == "part_of" && edge.From == id {
			if parent := graph.Entity(edge.To); parent != nil {
				if coreType := graph.CoreTypeOf(parent.Type); coreType == "resource" || coreType == "component" {
					return parent.ID
				}
			}
		}
	}
	return ""
}

// relationshipWords is the name of a relationship type in words: without the domain that
// defines it, its parts apart (`aws:attached_to` is "attached to").
func relationshipWords(relationshipType string) string {
	if colon := strings.IndexByte(relationshipType, ':'); colon >= 0 {
		relationshipType = relationshipType[colon+1:]
	}
	return strings.ReplaceAll(relationshipType, "_", " ")
}

// groundOf is what a path of dependencies of the code leads to from the target (the eighth
// interviews): the target, the settings that are part of it, and each dependent of the code that
// an edge takes to one of them. A setting of another resource is not reached through the resource
// it is part of: the backups of a database do not depend on the security group the database
// depends on. A document, a decision, a ticket or a risk is never part of it.
func groundOf(graph *core.Graph, impact *query.Impact) map[string]bool {
	ground := map[string]bool{impact.TargetID: true}
	// The target, what it implements or is part of, and what a file declares: their settings are
	// theirs.
	own := map[string]bool{impact.TargetID: true}
	for _, dependent := range impact.Dependents {
		entity := graph.Entity(dependent.ID)
		if entity == nil || slices.Contains(impact.Groups[query.GroupDocument], dependent.ID) {
			continue
		}
		for _, via := range dependent.Via {
			switch {
			case via.To == dependent.ID, via.Type == query.ViaDeclared:
				ground[dependent.ID], own[dependent.ID] = true, true
			case !ground[via.To]:
			case via.Type == "part_of" && !own[via.To] && settingParent(graph, dependent.ID) == via.To:
			default:
				ground[dependent.ID] = true
			}
		}
	}
	return ground
}

// bearing is what bears on a change: the decisions, the open tickets and proposals, and the
// disagreements a path of dependencies leads to.
type bearing struct {
	decided, proposedDecisions []string
	// Of the decisions, how many there are in all, which --full lists.
	decisions int
	tickets   []string
	proposals []string
	conflicts []string
	// The decisions another supersedes, with what replaced them (ADR 0187).
	replaced []query.DecisionEntry
	// The way to what bears on the change only through what depends on it: the dependents between
	// the target and it, nearest first (the ninth interviews).
	through map[string][]string
}

// waysOf is, for each dependent of an impact, the dependents on a shortest path from the target
// to it, the target and the dependent left out, nearest first.
func waysOf(impact *query.Impact) func(id string) []string {
	distance := map[string]int{impact.TargetID: 0}
	vias := map[string][]query.Via{}
	for _, dependent := range impact.Dependents {
		distance[dependent.ID], vias[dependent.ID] = dependent.Distance, dependent.Via
	}
	return func(id string) []string {
		var way []string
		for at := id; at != impact.TargetID; {
			next := ""
			for _, via := range vias[at] {
				if d, known := distance[via.To]; known && via.To != at && d < distance[at] {
					next = via.To
					break
				}
			}
			if next == "" || slices.Contains(way, next) {
				return way
			}
			if next != impact.TargetID {
				way = append([]string{next}, way...)
			}
			at = next
		}
		return way
	}
}

// bearingOf is what bears on the change (the eighth interviews): each confirmed decision, then
// each proposed one, that names the target or a part of it or that an edge ties to what a path of
// dependencies leads to (groundOf), the first three of each without --full; then each ticket
// still open that is tied to it, those that propose a value said as proposals; then each
// disagreement about it (ADR 0084).
func bearingOf(impact *query.Impact, index *core.Index, graph *core.Graph, full bool) bearing {
	var out bearing
	consider := append([]string{impact.TargetID}, func() []string {
		ids := make([]string, len(impact.Dependents))
		for i, dependent := range impact.Dependents {
			ids[i] = dependent.ID
		}
		return ids
	}()...)
	ground := groundOf(graph, impact)
	tied := func(id string) bool {
		for _, edge := range graph.RelationshipsOf(id) {
			if edge.Type == "references" {
				continue
			}
			if (edge.From == id && ground[edge.To]) || (edge.To == id && ground[edge.From]) {
				return true
			}
		}
		return false
	}
	// A decision a setting of the target is decided by is not what depends on it, and bears on it.
	for _, id := range sortedKeys(ground) {
		for _, edge := range graph.RelationshipsOf(id) {
			other := edge.To
			if other == id {
				other = edge.From
			}
			if entity := graph.Entity(other); entity != nil && edge.Type != "references" && !slices.Contains(consider, other) {
				if coreType := graph.CoreTypeOf(entity.Type); coreType == "decision" || coreType == "issue" {
					consider = append(consider, other)
				}
			}
		}
	}
	share := namingShare(graph, impact.TargetID)
	// What a path of dependencies other than a mention leads to bears on the change through what
	// lies between, which is said with it (the ninth interviews).
	reached := map[string]bool{}
	for _, dependent := range impact.Dependents {
		if slices.ContainsFunc(dependent.Via, func(via query.Via) bool { return via.Type != "references" }) {
			reached[dependent.ID] = true
		}
	}
	way := waysOf(impact)
	out.through = map[string][]string{}
	bears := func(id string) bool { return share(id) > 0 || tied(id) }
	// What bears on it directly comes before what bears on it through something else.
	ordered := byWhatTheyName(graph, impact.TargetID, consider)
	slices.SortStableFunc(ordered, func(a, b string) int {
		switch {
		case bears(a) && !bears(b):
			return -1
		case !bears(a) && bears(b):
			return 1
		}
		return 0
	})
	mark := func(id string) {
		if !bears(id) {
			if path := way(id); len(path) > 0 {
				out.through[id] = path
			}
		}
	}
	for _, id := range ordered {
		entity := graph.Entity(id)
		if entity == nil {
			continue
		}
		switch graph.CoreTypeOf(entity.Type) {
		case "decision":
			shown := bears(id) || reached[id]
			// A decision another supersedes is not the rule now: it bears on the change as
			// replaced, with what replaced it (ADR 0187).
			if entry := query.DecisionOf(graph, entity); len(entry.SupersededBy) > 0 {
				if shown && (full || len(out.replaced) < maxDecisionsShown) {
					out.replaced = append(out.replaced, entry)
					mark(id)
				}
				continue
			}
			switch entity.Status {
			case core.ConfirmedDecision:
				out.decisions++
				if full || (len(out.decided) < maxDecisionsShown && shown) {
					out.decided = append(out.decided, id)
					mark(id)
				}
			case core.Proposal:
				out.decisions++
				if full || (len(out.proposedDecisions) < maxDecisionsShown && shown) {
					out.proposedDecisions = append(out.proposedDecisions, id)
					mark(id)
				}
			}
		case "issue":
			if !auditRules.IssueOpen(graph, entity.ID) || !(bears(id) || reached[id]) {
				continue
			}
			if proposalOf(graph, id) != nil {
				out.proposals = append(out.proposals, id)
			} else {
				out.tickets = append(out.tickets, id)
			}
			mark(id)
		}
	}
	claims := map[string]*core.Claim{}
	for i := range index.Claims {
		claims[index.Claims[i].ID] = &index.Claims[i]
	}
	edges := map[string]*core.Relationship{}
	for i := range index.Relationships {
		edges[index.Relationships[i].ID] = &index.Relationships[i]
	}
	var direct, indirect []string
	for _, id := range impact.Conflicts {
		var about []string
		switch {
		case claims[id] != nil:
			about = claims[id].SubjectIDs
		case edges[id] != nil:
			about = []string{edges[id].From, edges[id].To}
		}
		if slices.ContainsFunc(about, func(subject string) bool { return ground[subject] }) {
			direct = append(direct, id)
			continue
		}
		indirect = append(indirect, id)
		// The way to a disagreement is the way to what it is about, and that too.
		for _, subject := range about {
			if path := way(subject); slices.ContainsFunc(impact.Dependents, func(d query.Dependent) bool { return d.ID == subject }) {
				out.through[id] = append(path, subject)
				break
			}
		}
	}
	out.conflicts = append(direct, indirect...)
	return out
}

// proposalOf is the claim of an open ticket that proposes a value, or nil: what the ticket asks
// for against what the configuration sets.
func proposalOf(graph *core.Graph, issueID string) *core.Claim {
	for _, claim := range graph.ClaimsAbout(issueID) {
		if claim.Status == core.Proposal && strings.HasSuffix(claim.ID, "/proposal/"+issueID) {
			return claim
		}
	}
	return nil
}

func (b bearing) JSON() jsonx.Object {
	out := jsonx.Object{
		{Key: "decisions", Value: append(append([]string{}, b.decided...), b.proposedDecisions...)},
		{Key: "tickets", Value: append([]string{}, b.tickets...)},
		{Key: "proposals", Value: append([]string{}, b.proposals...)},
		{Key: "conflicts", Value: append([]string{}, b.conflicts...)},
	}
	if len(b.replaced) > 0 {
		replaced := make([]any, len(b.replaced))
		for i, entry := range b.replaced {
			replaced[i] = entry.JSON()
		}
		out = append(out, jsonx.Member{Key: "replaced", Value: replaced})
	}
	if through := b.throughJSON(); len(through) > 0 {
		out = append(out, jsonx.Member{Key: "through", Value: through})
	}
	return out
}

// throughJSON is the way to each record that bears on the change only through what depends on it,
// by the record, in the order the lists name them.
func (b bearing) throughJSON() jsonx.Object {
	out := jsonx.Object{}
	var replaced []string
	for _, entry := range b.replaced {
		replaced = append(replaced, entry.Entity.ID)
	}
	for _, list := range [][]string{b.decided, b.proposedDecisions, replaced, b.tickets, b.proposals, b.conflicts} {
		for _, id := range list {
			if path, found := b.through[id]; found {
				out = append(out, jsonx.Member{Key: id, Value: append([]string{}, path...)})
			}
		}
	}
	return out
}

// throughLead is what a line of something that bears on the change only through what depends on
// it says first: the way to it.
func (b bearing) throughLead(graph *core.Graph, id string) string {
	path, found := b.through[id]
	if !found {
		return ""
	}
	labels := make([]string, len(path))
	for i, step := range path {
		labels[i] = impactLabel(graph, step)
	}
	return "Through " + strings.Join(labels, " → ") + ": "
}

// bearingOnTheChange is what bears on the change, in sentences with their lines (bearingOf).
func bearingOnTheChange(impact *query.Impact, index *core.Index, graph *core.Graph, words recordWords, full bool) []string {
	found := bearingOf(impact, index, graph, full)
	var lines []string
	decision := func(lead, id string) string {
		entity := graph.Entity(id)
		return "  " + found.throughLead(graph, id) + lead + " “" + impactLabel(graph, entity.ID) + "”: " + oneLine(entity.Description) + linesOf(graph, entity.EvidenceIDs)
	}
	for _, id := range found.decided {
		lines = append(lines, decision("Decided in", id))
	}
	for _, id := range found.proposedDecisions {
		lines = append(lines, decision("Proposed in", id))
	}
	for _, entry := range found.replaced {
		line := "  " + found.throughLead(graph, entry.Entity.ID) + "Replaced “" + impactLabel(graph, entry.Entity.ID) + "”"
		if entry.Current != "" {
			line += ": the rule now is “" + impactLabel(graph, entry.Current) + "”"
		}
		lines = append(lines, line+linesOf(graph, entry.Entity.EvidenceIDs))
	}
	for _, id := range found.tickets {
		entity := graph.Entity(id)
		lines = append(lines, "  "+found.throughLead(graph, id)+"Open ticket “"+entity.Name+"”: "+entity.Description+linesOf(graph, entity.EvidenceIDs))
	}
	for _, id := range found.proposals {
		entity, claim := graph.Entity(id), proposalOf(graph, id)
		lines = append(lines, "  "+found.throughLead(graph, id)+"Open proposal “"+entity.Name+"”: "+words.claim(claim)+linesOf(graph, entity.EvidenceIDs))
	}
	shown := len(found.decided) + len(found.proposedDecisions)
	if !full && found.decisions > shown {
		lines = append(lines, "  and "+number(found.decisions-shown)+" more decision records; --full lists them")
	}
	disagreements := map[string]string{}
	for i := range index.Claims {
		claim := &index.Claims[i]
		disagreements[claim.ID] = words.claim(claim) + linesOf(graph, claim.EvidenceIDs)
	}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		disagreements[edge.ID] = impactLabel(graph, edge.From) + " " + relationshipWords(edge.Type) + " " + impactLabel(graph, edge.To) + linesOf(graph, edge.EvidenceIDs)
	}
	for _, id := range found.conflicts {
		if said, known := disagreements[id]; known {
			lines = append(lines, "  "+found.throughLead(graph, id)+"Disagreement: "+said)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return append([]string{"What bears on the change:"}, lines...)
}

// linesOf is where the evidence is, `path:line`, in brackets after a sentence.
func linesOf(graph *core.Graph, evidenceIDs []string) string {
	var at []string
	for _, id := range evidenceIDs {
		resolved := graph.Evidence(id)
		if resolved == nil {
			continue
		}
		locator := resolved.Record.Locator
		place := locator.Path
		if locator.Lines != nil {
			place += ":" + number(locator.Lines.Start)
		}
		at = append(at, place)
	}
	if len(at) == 0 {
		return ""
	}
	return " [" + strings.Join(at, ", ") + "]"
}

// ---------------------------------------------------------------------------------------------
// doctor
// ---------------------------------------------------------------------------------------------

type check struct {
	id     string
	status string
	// In this command's own words. Never a path of this machine or the text of an error.
	message string
	// Where a prompt of each command goes, for the line of the model (ADR 0108).
	sendsTo jsonx.Object
}

// ignoredByGit reports whether Git ignores the index. The second result is false when the
// project is not in a repository.
func ignoredByGit(directory string) (bool, bool) {
	git := func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-C", directory}, args...)...).Run()
	}
	if git("rev-parse", "--is-inside-work-tree") != nil {
		return false, false
	}
	return git("check-ignore", "--quiet", indexFile) == nil, true
}

// probe lists a source until the first document, to see that it can be listed at all.
func probe(adapter core.SourceAdapter) string {
	found := false
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := adapter.Discover(ctx, func(item core.SourceItem) bool {
		// A place that could not be listed is not a document.
		found = item.Unlisted == ""
		return !found
	})
	switch {
	case found:
		return "readable"
	case err != nil:
		return "unreadable"
	}
	return "empty"
}

var doctorCommand = command{
	name:       "doctor",
	standalone: true,
	summary:    "Check the configuration, the sources and the index",
	usage:      "atlas doctor [--verify-build <SHA256SUMS> [--snapshot <file>]] [--scan <file|directory>]",
	options:    map[string]option{"verify-build": {takesValue: true}, "snapshot": {takesValue: true}, "scan": {takesValue: true}},
	run: func(in input) (*output, *core.Failure) {
		sums, _ := in.arguments.value("verify-build")
		snapshotFile, _ := in.arguments.value("snapshot")
		if snapshotFile != "" && sums == "" {
			return nil, fail(usage, "--snapshot is for --verify-build: the build it records is looked for in that file")
		}
		// What an export wrote, read by the judgment the index is written with (ADR 0099, decision
		// 7): a snapshot, a page or a pack an earlier version wrote may hold what is now withheld.
		var scanned *check
		if target, given := in.arguments.value("scan"); given {
			places, count, err := scanSecretPlaces(resolve(in.io.Cwd, target), target)
			switch {
			case err != nil:
				return nil, fail(usage, "--scan names a file or a directory that could not be read: "+target)
			case count == 0:
				scanned = &check{id: "export-secrets", status: "ok", message: nothingFound(target)}
			default:
				scanned = &check{id: "export-secrets", status: "failed", message: "Text that reads as a secret, in " + number(count) + " places: " + strings.Join(places, "; ") + `. Write it again with "atlas export" and delete the copy an earlier version wrote.`}
			}
		}
		var checks []check
		done := func() (*output, *core.Failure) {
			failed := false
			listed := make([]any, len(checks))
			var text []string
			for i, c := range checks {
				failed = failed || c.status == "failed"
				scope := scopeOf(c.id)
				line := c.status + strings.Repeat(" ", max(0, 8-len(c.status))) + c.id + "  " + c.message
				// What a person reads is in the language of the run, as the text says it; the
				// ID, the grade and where a prompt goes stay as they are (ADR 0141).
				message, assures, doesNotAssure := c.message, scope[0], scope[1]
				if languageOfRun(in) == "ja" {
					if _, said, found := strings.Cut(newJapanese().say(line), " "+c.id+"  "); found {
						message = said
					}
					assures, doesNotAssure = scopeJa(assures), scopeJa(doesNotAssure)
				}
				entry := jsonx.Object{{Key: "id", Value: c.id}, {Key: "status", Value: c.status}, {Key: "message", Value: message},
					{Key: "assures", Value: assures}, {Key: "doesNotAssure", Value: doesNotAssure}}
				if c.sendsTo != nil {
					entry = append(entry, jsonx.Member{Key: "sendsTo", Value: c.sendsTo})
				}
				// What each rule looks for, with an example (ADR 0099, decision 9).
				if c.id == "index-secrets" || c.id == "export-secrets" {
					entry = append(entry, jsonx.Member{Key: "rules", Value: secretRulesJSON()})
				}
				listed[i] = entry
				text = append(text, line, strings.Repeat(" ", 8)+"Shows: "+scope[0]+" Does not show: "+scope[1])
			}
			return &output{data: jsonx.Object{{Key: "checks", Value: listed}}, text: text, failed: failed}, nil
		}
		add := func(id, status, message string) {
			checks = append(checks, check{id: id, status: status, message: message})
		}

		// A single binary needs nothing installed to run. The check says what it was built with.
		add("runtime", "ok", "Go "+strings.TrimPrefix(runtime.Version(), "go"))
		if sums != "" {
			checks = append(checks, buildChecks(in.io.Cwd, sums, snapshotFile, in.io.build())...)
		}

		// What may leave this machine, and on whose word (ADR 0071). Variables are named, and
		// no value but the name of a provider is shown.
		getenv := in.io.Getenv
		if getenv == nil {
			getenv = func(string) string { return "" }
		}
		if offline(in.io) {
			add("offline", "ok", envOffline+"=1: no command connects to a service or sends anything to a model, whatever its command line says.")
		} else {
			add("offline", "warning", "Not offline: a command given --allow-network may read a remote source or ask a model off this machine. Set "+envOffline+"=1 to forbid both.")
		}
		grade, said, sendsTo := whereAPromptGoes(getenv, offline(in.io))
		checks = append(checks, check{id: "model", status: grade, message: said, sendsTo: sendsTo})

		loaded, failure := loadConfig(in.directory)
		if failure != nil {
			add("config", "failed", failure.Message)
			return done()
		}
		add("config", "ok", number(len(loaded.sources))+" source(s) configured")
		// Said first: a value compared as "not set" may be set in a file no source reads
		// (ADR 0084). A source outside the project is not looked at.
		if unread := unreadValueFiles(in.directory, loaded.sources, in.io); len(unread) > 0 {
			checks = append([]check{{id: "value-files", status: "warning", message: valueFilesLine(unread)}}, checks...)
		}

		// A source elsewhere on the machine is refused by every command. Say which and why,
		// and read nothing of it.
		if outside := sourcesOutside(in.directory, loaded.sources); len(outside) > 0 {
			for _, source := range loaded.sources {
				if !slices.Contains(outside, source.id) {
					continue
				}
				message := "Its root is not the project directory or a directory in it, so every command refuses this configuration. " +
					whyOutsideIsRefused + " The configuration is a file in the project; it must not be able to point atlas at the rest of the machine."
				if source.agentAccess {
					message += " With agentAccess, the text of that place could be quoted to an agent."
				}
				add("source-root:"+source.id, "failed", message)
			}
			return done()
		}

		opened, failure := openProject(in.directory, in.io)
		if failure != nil {
			add("domains", "failed", failure.Message)
			return done()
		}
		domainIDs := make([]string, len(opened.domains))
		for i, domain := range opened.domains {
			domainIDs[i] = domain.Definition.ID
		}
		if len(domainIDs) == 0 {
			add("domains", "ok", "none")
		} else {
			add("domains", "ok", strings.Join(domainIDs, ", "))
		}

		var featured []string
		for _, source := range loaded.sources {
			if source.features {
				featured = append(featured, source.id)
			}
		}
		if len(featured) > 0 {
			add("features", "ok", "on for "+strings.Join(featured, ", "))
		} else {
			add("features", "ok", "off. "+featuresHint)
		}

		for _, source := range opened.sources {
			id := "source:" + source.Record.ID
			// A source that is read over the network is not asked here: doctor was not allowed
			// the network. What it needs from the environment is named, never shown.
			if remote, ok := source.Adapter.(*remoteSource); ok {
				if missing := remote.missing(); len(missing) > 0 {
					verb := "are"
					if len(missing) == 1 {
						verb = "is"
					}
					said := "Read over the network with the " + source.Record.Adapter + " adapter. It needs " + joined(missing) + " in the environment, which " + verb + " not set."
					for _, name := range missing {
						if isToken(name) {
							said += " A token may be kept in the keychain under the name of its variable instead."
							break
						}
					}
					add(id, "warning", said)
				} else {
					add(id, "ok", "Read over the network with the "+source.Record.Adapter+" adapter, and only by a command given --allow-network. Not asked now.")
				}
				// How fresh it is (ADR 0078).
				if fresh := freshnessOfRemote(opened, remote.config.id, in.io.Now()); fresh.line != "" {
					add("fetched:"+source.Record.ID, fresh.check, fresh.line)
				}
				continue
			}
			outcome := "unreadable"
			if len(core.CheckSourceAdapter(source.Adapter)) == 0 {
				outcome = probe(source.Adapter)
			}
			switch outcome {
			case "readable":
				add(id, "ok", "Readable with the "+source.Record.Adapter+" adapter")
			case "empty":
				add(id, "warning", "Lists no documents")
			default:
				hint := ""
				if source.Record.Adapter == adapterGit {
					hint = " Is its root a Git working tree, and is git installed?"
				}
				add(id, "failed", "Could not be listed. Does its root exist and can it be read?"+hint)
			}
		}
		// The kinds of remote source none of which is configured, and how to connect one: what
		// ask points to when its question touches none of them (the interviews of 2026-11-30).
		var unconnected, adapters []string
		for _, kind := range consultable {
			if !slices.ContainsFunc(loaded.sources, func(source sourceConfig) bool { return source.adapter == kind.adapter }) {
				unconnected = append(unconnected, kind.name)
				adapters = append(adapters, `"`+kind.adapter+`"`)
			}
		}
		if len(unconnected) > 0 {
			add("connectors", "ok", "Not connected: "+strings.Join(unconnected, ", ")+". To connect one, add a source with the adapter "+strings.Join(adapters, ", ")+" to "+configFile+"; its address and credential come from the environment.")
		}

		if ignored, inRepository := ignoredByGit(in.directory); inRepository {
			if ignored {
				add("git-ignore", "ok", "Git ignores "+atlasDirectory+"/")
			} else {
				add("git-ignore", "failed", "Git does not ignore "+indexFile+`. It could be committed. Add "*" to `+atlasDirectory+"/.gitignore.")
			}
		}

		index, failure := loadIndex(opened)
		if failure != nil {
			if failure.Code == "no_index" {
				add("index", "warning", `Not built yet. Run "atlas index".`)
			} else {
				add("index", "failed", indexFile+` does not load or does not build. Run "atlas index" to rebuild it.`)
			}
			return done()
		}
		records := len(index.index.Entities) + len(index.index.Relationships) + len(index.index.Claims)
		add("index", "ok", number(records)+" records")

		// Made-up material that crowds out the project's own (ADR 0021). Said only when there
		// is some.
		if fromFixtures, directories := entitiesFromFixtures(index.index); fromFixtures > 0 {
			counted := number(fromFixtures) + " of " + number(len(index.index.Entities)) + " entities come from directories that look like fixtures or test data (" + namedFixtures(directories) + ")."
			if 2*fromFixtures > len(index.index.Entities) {
				add("fixtures", "warning", counted+` The explorer and search will mostly show them. To leave them out, add them to "ignore" in `+configFile+", as atlas init --ignore-fixtures does.")
			} else {
				add("fixtures", "ok", counted)
			}
		}

		if info, err := os.Lstat(filepath.Join(opened.atlasDirectory, storage.IndexFileName)); err == nil && info.Mode().Perm()&0o077 == 0 {
			add("index-private", "ok", "Readable by its owner only")
		} else {
			add("index-private", "warning", "Others on this machine can read the index. It summarizes the sources.")
		}

		// The files of .atlas/ an earlier run wrote, by the judgment the index is written with (ADR
		// 0099, decisions 6 and 7): an earlier version wrote what it now withholds.
		if places, count, read := secretPlaces(index.index, opened.atlasDirectory); count == 0 {
			add("index-secrets", "ok", nothingFound(strings.Join(read, ", ")))
		} else {
			add("index-secrets", "failed", "Text that reads as a secret, in "+number(count)+" places: "+strings.Join(places, "; ")+`. Run "atlas index" and "atlas explore" to write them again.`)
		}
		// The rules the index was written by, as what the run remembers says (ADR 0099, decision 8).
		if text, found := storage.LoadState(opened.atlasDirectory); found {
			if header, _, ok := readState(text); ok && header.secretRules != pipeline.SecretRulesVersion {
				written := header.secretRules
				if written == "" {
					written = "no version"
				}
				add("secret-rules", "failed", "The index was written by other rules for secrets ("+written+"; now "+pipeline.SecretRulesVersion+`). Run "atlas index --full" to write it by these.`)
			} else if ok {
				add("secret-rules", "ok", "The index was written by the rules for secrets of this version ("+pipeline.SecretRulesVersion+", "+number(len(pipeline.SecretRuleNames()))+" rules).")
			}
		}
		if scanned != nil {
			checks = append(checks, *scanned)
		}
		return done()
	},
}
