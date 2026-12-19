package cli

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// ---------------------------------------------------------------------------------------------
// rules
// ---------------------------------------------------------------------------------------------

var rulesCommand = command{
	name:    "rules",
	summary: "Hold the rules of the decision records to the values the index states and to each other",
	usage:   "atlas rules [--check]",
	options: map[string]option{"check": {}},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) > 0 {
			return nil, fail(usage, "rules takes no argument")
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		data, found := rulesOf(opened)
		lines := rulesText(found, recordWordsOf(in, opened.graph))
		// With --check, a rule that does not hold, or two that cannot both hold, fail the run.
		failed := in.arguments.flags["check"] && (found.counts["conflict"] > 0 || len(found.between) > 0)
		return &output{data: data, text: lines, failed: failed}, nil
	},
}

// A rule of a record, with what the linker made of it (ADR 0191).
type ruleFound struct {
	claim    *core.Claim
	rule     domaindocs.Rule
	record   string
	path     string
	lines    *core.Lines
	outcome  string
	said     *core.Claim
	replaces *core.Claim
}

type rulesFound struct {
	rules   []*ruleFound
	between []*core.Claim
	unread  []*core.Claim
	counts  map[string]int
}

// findRules reads the rules, and what became of each, from the claims of the index.
func findRules(opened *openedIndex) rulesFound {
	out := rulesFound{counts: map[string]int{}}
	byID := map[string]*ruleFound{}
	claims := opened.index.Claims
	locate := func(claim *core.Claim) (string, *core.Lines) {
		if len(claim.EvidenceIDs) > 0 {
			if cited := opened.graph.Evidence(claim.EvidenceIDs[0]); cited != nil {
				return cited.Record.Locator.Path, cited.Record.Locator.Lines
			}
		}
		if len(claim.SubjectIDs) > 0 {
			if entity := opened.graph.Entity(claim.SubjectIDs[0]); entity != nil {
				if at, ok := firstLocator(opened.graph, entity); ok {
					return at.Path, nil
				}
			}
		}
		return "", nil
	}
	for i := range claims {
		claim := &claims[i]
		if len(claim.SubjectIDs) == 0 || !strings.HasPrefix(claim.SubjectIDs[0], "decision:") {
			continue
		}
		record := claim.SubjectIDs[0]
		if _, ok := strings.CutPrefix(claim.ID, "claim:"+record+"/rule-unread/"); ok {
			out.unread = append(out.unread, claim)
			continue
		}
		id, ok := strings.CutPrefix(claim.ID, domaindocs.RuleClaimID(record, ""))
		if !ok || strings.Contains(id, "/") {
			continue
		}
		rule, ok := domaindocs.RuleOfStatement(claim.Statement)
		if !ok {
			continue
		}
		found := &ruleFound{claim: claim, rule: rule, record: record, outcome: "none"}
		found.path, found.lines = locate(claim)
		byID[claim.ID] = found
		out.rules = append(out.rules, found)
	}
	for i := range claims {
		claim := &claims[i]
		if len(claim.SubjectIDs) == 0 {
			continue
		}
		parent, last, cut := strings.Cut(claim.ID, "/against/")
		if cut && byID[parent] != nil && last != "" {
			out.between = append(out.between, claim)
			continue
		}
		at := strings.LastIndexByte(claim.ID, '/')
		if at < 0 || byID[claim.ID[:at]] == nil {
			continue
		}
		found, outcome := byID[claim.ID[:at]], claim.ID[at+1:]
		if outcome == "replaces-nothing" {
			found.replaces = claim
			continue
		}
		for _, known := range domaindocs.RuleOutcomes {
			if known == outcome {
				found.outcome, found.said = outcome, claim
			}
		}
	}
	sort.Slice(out.rules, func(i, j int) bool { return out.rules[i].claim.ID < out.rules[j].claim.ID })
	sort.Slice(out.between, func(i, j int) bool { return out.between[i].ID < out.between[j].ID })
	sort.Slice(out.unread, func(i, j int) bool { return out.unread[i].ID < out.unread[j].ID })
	for _, found := range out.rules {
		out.counts[found.outcome]++
	}
	return out
}

// rulesOf is what `atlas rules --json` prints, and the tool `rules` of the server returns.
func rulesOf(opened *openedIndex) (jsonx.Object, rulesFound) {
	found := findRules(opened)
	text := func(claim *core.Claim) any {
		if claim == nil {
			return nil
		}
		return claim.Statement
	}
	idOf := func(claim *core.Claim) any {
		if claim == nil {
			return nil
		}
		return claim.ID
	}
	rules := make([]any, len(found.rules))
	for i, one := range found.rules {
		var value any
		switch {
		case one.rule.IsList:
			list := make([]any, len(one.rule.Value))
			for j, item := range one.rule.Value {
				list[j] = item
			}
			value = list
		case len(one.rule.Value) == 1:
			value = one.rule.Value[0]
		}
		when := jsonx.Object{}
		for _, pair := range one.rule.When {
			when = append(when, jsonx.Member{Key: pair[0], Value: pair[1]})
		}
		var lines any
		if one.lines != nil {
			lines = jsonx.Object{{Key: "start", Value: one.lines.Start}, {Key: "end", Value: one.lines.End}}
		}
		rules[i] = jsonx.Object{
			{Key: "claimId", Value: one.claim.ID},
			{Key: "record", Value: one.record},
			{Key: "path", Value: one.path},
			{Key: "lines", Value: lines},
			{Key: "id", Value: one.rule.ID},
			{Key: "subject", Value: one.rule.Subject},
			{Key: "attribute", Value: one.rule.Attribute},
			{Key: "op", Value: one.rule.Op},
			{Key: "value", Value: value},
			{Key: "unit", Value: nilIfEmptyText(one.rule.Unit)},
			{Key: "when", Value: when},
			{Key: "replaces", Value: nilIfEmptyText(one.rule.Replaces)},
			{Key: "status", Value: one.claim.Status},
			{Key: "outcome", Value: one.outcome},
			{Key: "outcomeClaimId", Value: idOf(one.said)},
			{Key: "said", Value: text(one.said)},
			{Key: "replacesNothing", Value: text(one.replaces)},
		}
	}
	between := make([]any, len(found.between))
	for i, claim := range found.between {
		between[i] = jsonx.Object{{Key: "claimId", Value: claim.ID}, {Key: "records", Value: append([]string{}, claim.SubjectIDs...)}, {Key: "said", Value: claim.Statement}}
	}
	unread := make([]any, len(found.unread))
	for i, claim := range found.unread {
		path := ""
		if entity := opened.graph.Entity(claim.SubjectIDs[0]); entity != nil {
			if at, ok := firstLocator(opened.graph, entity); ok {
				path = at.Path
			}
		}
		unread[i] = jsonx.Object{{Key: "claimId", Value: claim.ID}, {Key: "record", Value: claim.SubjectIDs[0]}, {Key: "path", Value: path}, {Key: "said", Value: claim.Statement}}
	}
	counts := jsonx.Object{{Key: "rules", Value: len(found.rules)}}
	for _, outcome := range append(append([]string{}, domaindocs.RuleOutcomes...), "none") {
		counts = append(counts, jsonx.Member{Key: outcome, Value: found.counts[outcome]})
	}
	counts = append(counts, jsonx.Member{Key: "cannotBothHold", Value: len(found.between)}, jsonx.Member{Key: "unread", Value: len(found.unread)})
	return jsonx.Object{
		{Key: "rules", Value: rules},
		{Key: "cannotBothHold", Value: between},
		{Key: "unread", Value: unread},
		{Key: "counts", Value: counts},
	}, found
}

func nilIfEmptyText(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// rulesText is what `atlas rules` prints: each rule with where it is and what became of it,
// then the rules that cannot both hold and those that were not read.
func rulesText(found rulesFound, words recordWords) []string {
	if len(found.rules) == 0 && len(found.unread) == 0 {
		return []string{"No decision record has rules."}
	}
	var lines []string
	for _, one := range found.rules {
		at := one.path
		if one.lines != nil {
			at += ":" + number(one.lines.Start)
			if one.lines.End != one.lines.Start {
				at += "-" + number(one.lines.End)
			}
		}
		lines = append(lines, "["+one.outcome+"] "+at, "  "+words.claim(one.claim))
		if one.said != nil {
			lines = append(lines, "  "+words.claim(one.said))
		}
		if one.replaces != nil {
			lines = append(lines, "  "+words.claim(one.replaces))
		}
	}
	if len(found.between) > 0 {
		lines = append(lines, "", "Rules that cannot both hold:")
		for _, claim := range found.between {
			lines = append(lines, "  "+words.claim(claim))
		}
	}
	if len(found.unread) > 0 {
		lines = append(lines, "", "Rules that were not read:")
		for _, claim := range found.unread {
			path := strings.TrimPrefix(claim.SubjectIDs[0], "decision:")
			if entity := words.graph.Entity(claim.SubjectIDs[0]); entity != nil {
				if at, ok := firstLocator(words.graph, entity); ok {
					path = at.Path
				}
			}
			lines = append(lines, "  "+path+": "+words.claim(claim))
		}
	}
	lines = append(lines, "", number(len(found.rules))+" rules: "+number(found.counts["holds"])+" hold, "+number(found.counts["conflict"])+" do not hold, "+
		number(found.counts["differs"])+" of proposals differ, "+number(found.counts["unchecked"])+" not checked, "+number(found.counts["replaced"])+" replaced; "+
		number(len(found.between))+" pairs cannot both hold; "+number(len(found.unread))+" not read")
	return lines
}
