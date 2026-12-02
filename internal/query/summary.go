package query

import (
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// ContextSummary is what a reader is told before the records of a context (ADR 0075): whether
// they hold a direct answer, what is disputed about what was asked, what depends on it, and
// which records are there only for reference.
type ContextSummary struct {
	// found, withheld (every claim that answers withholds what its lines hold) or not_found.
	Answer string
	// inferred: of a question that asks why, no decision answers and a reason that is not
	// confirmed is recorded (Reasons, ADR 0171).
	// Why not: no_rationale_recorded for a question that asks why and finds no reason at all,
	// over_budget when the budget left out a seed, not_the_answer when the confirmed records
	// about what was asked do not hold what it asks about (ADR 0151), or nothing_confirmed.
	// Empty when found.
	Reason string
	// Of a question that asks why, the value apart from its reason (ADR 0105): found, not_found
	// or over_budget, and the confirmed facts that say it. Empty for any other question.
	Value         string
	ValueClaimIDs []string
	// The confirmed claims that answer, about what was asked.
	AnswerClaimIDs []string
	// Of an answer not_found for the reason not_the_answer: the confirmed claims about what was
	// asked that do not hold what the question asks about (ADR 0151).
	NearClaimIDs []string
	// The conflicts among the gaps about what was asked and what is next to it.
	Conflicts []string
	// Entities with an edge to what was asked, other than its parts.
	Impact []string
	// Entities of the context further than one step from what was asked.
	Reference []string
	// Conflicts about those.
	ReferenceConflicts []string
	// Of a question about the structure: the claims of what each directory is for, in the
	// order of the seeds (ADR 0081).
	Roles []string
	// Of a question that asks why: the records that say why the setting asked about is as it is,
	// whatever their status (core.ReasonsOfSetting, ADR 0171). Nil for any other question.
	Reasons []core.Reason
	// The records named above that the budget did not hold (ADR 0151).
	LeftOut []string
	// Not even the largest budget held the walk, so a conflict beyond it is not ruled out.
	ConflictsUnverified bool
	// Of a question that asks what a change breaks: what depends on what it names (ADR 0151).
	Change *ChangeImpact
	// Of the records of Reasons, those that may be out of date: the value they are next to
	// changed after them (ADR 0176).
	Stale []ValueChange
	// What the claims named above say, those left out too; not part of the JSON.
	Statements map[string]string
	// The claims and the edges of the walk the summary was judged on, by ID, for saying what
	// those it names say (ADR 0176); not part of the JSON.
	Claims map[string]*core.Claim
	Edges  map[string]*core.Relationship
}

// Words of a question that ask for a reason.
var asksWhy = []string{"why", "reason", "rationale", "なぜ", "理由", "どうして", "なんで", "根拠"}

// AsksWhy says whether a question asks for a reason.
func AsksWhy(question string) bool {
	lower := jstext.ToLower(question)
	return slices.ContainsFunc(asksWhy, func(word string) bool { return strings.Contains(lower, word) })
}

// mainSeedShare is the share of the best search score a seed needs to be what the question is
// mainly about; a seed below it was found by fewer of its words.
const mainSeedShare = 0.5

// SummarizeContext says what a context holds for its question. It reads only the context, and
// what it says is what the records of the context say (ADR 0098). Every seed is what was asked:
// a conflict about one is a conflict about it, and none is there for reference only. The answer
// is the confirmed records about the seeds search found best, or, when none of those answers,
// about the other seeds: a document whose own text matches every word of a question scores far
// above the records drawn from it, and those are no less what was asked.
//
// withholds says whether a claim stands in place of a value its lines hold and does not say
// (ADR 0099); nil when none does. Such a claim answers that the value is withheld (ADR 0105).
func SummarizeContext(found *GroundedContext, withholds func(*core.Claim) bool) ContextSummary {
	about, main := map[string]bool{}, map[string]bool{}
	best := 0.0
	for _, seed := range found.Seeds {
		about[seed.ID] = true
		if seed.Score != nil {
			best = max(best, *seed.Score)
		}
	}
	for _, seed := range found.Seeds {
		if seed.Score == nil || *seed.Score >= float64(best*mainSeedShare) {
			main[seed.ID] = true
		}
	}
	near := map[string]bool{}
	for id := range about {
		near[id] = true
	}
	impact := []string{}
	for _, edge := range found.Relationships {
		if about[edge.From] {
			near[edge.To] = true
		}
		if about[edge.To] {
			near[edge.From] = true
		}
		if main[edge.To] && edge.Type != "part_of" && !main[edge.From] && !slices.Contains(impact, edge.From) {
			impact = append(impact, edge.From)
		}
	}

	why := AsksWhy(found.Question)
	summary := ContextSummary{AnswerClaimIDs: []string{}, Conflicts: []string{}, Impact: impact, Reference: []string{}, ReferenceConflicts: []string{}, Roles: []string{}}
	inContext := map[string]bool{}
	for _, claim := range found.Claims {
		inContext[claim.ID] = true
	}
	for _, seed := range found.Seeds {
		if seed.Origin == "role" && inContext[RoleClaimID(seed.ID)] {
			summary.Roles = append(summary.Roles, RoleClaimID(seed.ID))
		}
	}
	entities := map[string]*core.Entity{}
	for _, entity := range found.Entities {
		entities[entity.ID] = entity
	}
	// A confirmed record about what was asked answers only when it holds what the question asks
	// about; one that does not is near it (ADR 0151).
	nearby := []string{}
	// What each directory is for answers a question about the structure whatever its words.
	structure := len(summary.Roles) > 0
	asked := topicOf(found)
	for _, seeds := range []map[string]bool{main, about} {
		var order []string
		for _, claim := range found.Claims {
			wanted := claim.Status == core.ConfirmedDecision || (!why && claim.Status == core.ConfirmedFact)
			if !wanted || !slices.ContainsFunc(claim.SubjectIDs, func(subject string) bool { return seeds[subject] }) {
				continue
			}
			order = append(order, claim.ID)
			var subjects []*core.Entity
			for _, id := range claim.SubjectIDs {
				if entity := entities[id]; entity != nil {
					subjects = append(subjects, entity)
				}
			}
			if structure || asked.answers(claim, subjects) {
				summary.AnswerClaimIDs = append(summary.AnswerClaimIDs, claim.ID)
			}
		}
		if len(summary.AnswerClaimIDs) > 0 {
			break
		}
		for _, id := range order {
			if !slices.Contains(nearby, id) {
				nearby = append(nearby, id)
			}
		}
	}
	// What the budget left out is not said to be unrecorded (ADR 0105).
	overBudget := false
	if slices.Contains(found.Truncation.LimitsHit, "maxTokens") {
		for _, id := range found.Truncation.Frontier {
			overBudget = overBudget || about[id]
		}
	}
	switch {
	case len(summary.AnswerClaimIDs) > 0 && withholds != nil && !slices.ContainsFunc(found.Claims, func(claim *core.Claim) bool {
		return slices.Contains(summary.AnswerClaimIDs, claim.ID) && !withholds(claim)
	}):
		summary.Answer = "withheld"
	case len(summary.AnswerClaimIDs) > 0:
		summary.Answer = "found"
	case overBudget:
		summary.Answer, summary.Reason = "not_found", "over_budget"
	case len(nearby) > 0:
		summary.Answer, summary.Reason, summary.NearClaimIDs = "not_found", "not_the_answer", nearby
	case why:
		summary.Answer, summary.Reason = "not_found", "no_rationale_recorded"
	default:
		summary.Answer, summary.Reason = "not_found", "nothing_confirmed"
	}

	if why {
		summary.ValueClaimIDs = valueOf(found)
		switch {
		case len(summary.ValueClaimIDs) > 0:
			summary.Value = "found"
		case overBudget:
			summary.Value = "over_budget"
		default:
			summary.Value = "not_found"
		}
	}

	for _, entity := range found.Entities {
		if !near[entity.ID] {
			summary.Reference = append(summary.Reference, entity.ID)
		}
	}
	claims := map[string]*core.Claim{}
	for _, claim := range found.Claims {
		claims[claim.ID] = claim
	}
	edges := map[string]*core.Relationship{}
	for _, edge := range found.Relationships {
		edges[edge.ID] = edge
	}
	for _, gap := range found.Gaps {
		if gap.Kind != "conflict" {
			continue
		}
		var subjects []string
		if claim := claims[gap.RecordID]; claim != nil {
			subjects = claim.SubjectIDs
		} else if edge := edges[gap.RecordID]; edge != nil {
			// What an edge disputes is where it ends: the runbook contradicts the setting.
			subjects = []string{edge.To}
		}
		close := false
		for _, subject := range subjects {
			close = close || near[subject]
		}
		if close {
			summary.Conflicts = append(summary.Conflicts, gap.RecordID)
		} else {
			summary.ReferenceConflicts = append(summary.ReferenceConflicts, gap.RecordID)
		}
	}
	slices.SortFunc(summary.Conflicts, jstext.Compare)
	slices.SortFunc(summary.ReferenceConflicts, jstext.Compare)
	summary.Statements = map[string]string{}
	summary.Claims = claims
	summary.Edges = edges
	for _, claim := range found.Claims {
		summary.Statements[claim.ID] = claim.Statement
	}
	return summary
}

// bestConfigurations are the configuration seeds with the best score among the configurations,
// in the order search found them; every given seed counts. A document whose text holds every
// word of the question may score above them, and says no value.
func bestConfigurations(found *GroundedContext) []string {
	configuration := map[string]bool{}
	for _, entity := range found.Entities {
		configuration[entity.ID] = entity.Type == "configuration"
	}
	best := 0.0
	for _, seed := range found.Seeds {
		if configuration[seed.ID] && seed.Score != nil {
			best = max(best, *seed.Score)
		}
	}
	var out []string
	for _, seed := range found.Seeds {
		if configuration[seed.ID] && (seed.Score == nil || *seed.Score >= best) {
			out = append(out, seed.ID)
		}
	}
	return out
}

// withReasons gives the summary of a question that asks why the reasons of the settings it asks
// about (ADR 0171), by the one rule (core.ReasonsOfSetting) over the records of the context: a
// reason that is not confirmed answers it as inferred, where no decision does. A record is said
// once.
func withReasons(summary *ContextSummary, graph *core.Graph, found *GroundedContext) {
	if !AsksWhy(found.Question) {
		return
	}
	lookup := contextLookup{graph: graph, in: map[string]bool{}}
	for _, entity := range found.Entities {
		lookup.in[entity.ID] = true
	}
	for _, edge := range found.Relationships {
		lookup.in[edge.ID] = true
	}
	for _, claim := range found.Claims {
		lookup.in[claim.ID] = true
	}
	summary.Reasons = []core.Reason{}
	seen := map[string]bool{}
	for _, id := range bestConfigurations(found) {
		for _, reason := range core.ReasonsOfSetting(lookup, id) {
			var records []string
			for _, record := range reason.Records {
				if !seen[record] {
					seen[record] = true
					records = append(records, record)
				}
			}
			if len(records) > 0 {
				summary.Reasons = append(summary.Reasons, core.Reason{Entity: reason.Entity, Status: reason.Status, Records: records})
			}
		}
	}
	if len(summary.Reasons) > 0 && summary.Answer == "not_found" {
		summary.Answer, summary.Reason, summary.NearClaimIDs = "inferred", "", nil
	}
}

// contextLookup is the graph of an index seen through the records of a context.
type contextLookup struct {
	graph *core.Graph
	in    map[string]bool
}

func (l contextLookup) Entity(id string) *core.Entity {
	if !l.in[id] {
		return nil
	}
	return l.graph.Entity(id)
}

func (l contextLookup) CoreTypeOf(entityType string) string { return l.graph.CoreTypeOf(entityType) }

func (l contextLookup) RelationshipsOf(id string) []*core.Relationship {
	var out []*core.Relationship
	for _, edge := range l.graph.RelationshipsOf(id) {
		if l.in[edge.ID] {
			out = append(out, edge)
		}
	}
	return out
}

func (l contextLookup) ClaimsAbout(id string) []*core.Claim {
	var out []*core.Claim
	for _, claim := range l.graph.ClaimsAbout(id) {
		if l.in[claim.ID] {
			out = append(out, claim)
		}
	}
	return out
}

// valueEdges are the edges a value comes through, from a setting to what gives it its value.
var valueEdges = map[string]bool{"references": true, "depends_on": true}

// valueOf is what says the value a question asks about (ADR 0105): the confirmed facts about the
// configurations search found best of the configurations (every given seed), followed through the edges of the context
// a value comes through to where nothing further is referenced: a call of a module refers to a
// variable, and the variable to the line of a file of values that sets it. A seed of which
// nothing is followed keeps its own facts.
func valueOf(found *GroundedContext) []string {
	configuration := map[string]bool{}
	for _, entity := range found.Entities {
		configuration[entity.ID] = entity.Type == "configuration"
	}
	next := map[string][]string{}
	for _, edge := range found.Relationships {
		if valueEdges[edge.Type] && configuration[edge.From] && configuration[edge.To] {
			next[edge.From] = append(next[edge.From], edge.To)
		}
	}
	ends := map[string]bool{}
	seen := map[string]bool{}
	var follow func(id string)
	follow = func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if len(next[id]) == 0 {
			ends[id] = true
		}
		for _, to := range next[id] {
			follow(to)
		}
	}
	for _, id := range bestConfigurations(found) {
		follow(id)
	}
	out := []string{}
	for _, claim := range found.Claims {
		if claim.Status == core.ConfirmedFact && slices.ContainsFunc(claim.SubjectIDs, func(subject string) bool { return ends[subject] }) {
			out = append(out, claim.ID)
		}
	}
	return out
}

// JSON returns the summary as a JSON object.
func (s ContextSummary) JSON() any {
	out := jsonx.Object{{Key: "answer", Value: s.Answer}}
	if s.Reason != "" {
		out = append(out, jsonx.Member{Key: "reason", Value: s.Reason})
	}
	out = append(out, jsonx.Member{Key: "answerClaimIds", Value: s.AnswerClaimIDs})
	if len(s.NearClaimIDs) > 0 {
		out = append(out, jsonx.Member{Key: "nearClaimIds", Value: s.NearClaimIDs})
	}
	if s.Change != nil {
		out = append(out, jsonx.Member{Key: "changeImpact", Value: s.Change.JSON()})
	}
	// Only a question that asks why has a value apart from its reason (ADR 0105), and the
	// records of its reason (ADR 0171).
	if s.Value != "" {
		out = append(out, jsonx.Member{Key: "value", Value: jsonx.Object{{Key: "answer", Value: s.Value}, {Key: "claimIds", Value: s.ValueClaimIDs}}})
	}
	if s.Reasons != nil {
		out = append(out, jsonx.Member{Key: "reasons", Value: core.ReasonsJSON(s.Reasons)})
	}
	if len(s.Stale) > 0 {
		stale := make([]any, len(s.Stale))
		for i, reason := range s.Stale {
			stale[i] = reason.StaleJSON()
		}
		out = append(out, jsonx.Member{Key: "staleReasons", Value: stale})
	}
	out = append(out, jsonx.Member{Key: "conflicts", Value: s.Conflicts})
	if s.ConflictsUnverified {
		out = append(out, jsonx.Member{Key: "conflictsUnverified", Value: true})
	}
	out = append(out,
		jsonx.Member{Key: "impact", Value: s.Impact},
		jsonx.Member{Key: "reference", Value: s.Reference},
		jsonx.Member{Key: "referenceConflicts", Value: s.ReferenceConflicts},
	)
	// Only a question about the structure has roles (ADR 0081).
	if len(s.Roles) > 0 {
		out = append(out, jsonx.Member{Key: "roles", Value: s.Roles})
	}
	// Only a context the budget cut names what it could not hold (ADR 0151).
	if len(s.LeftOut) > 0 {
		out = append(out, jsonx.Member{Key: "leftOut", Value: s.LeftOut})
	}
	return out
}
