package query

import (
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
	// A question that asks what a change breaks is answered by what depends on it (ADR 0151).
	if change := changeImpactOf(index, graph, found); change != nil {
		summary.Change = change
		summary.Answer, summary.Reason, summary.NearClaimIDs = "found", "", nil
	}
	return summary
}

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
	TargetID, TargetName   string
	Code, Tests, Documents int
	FirstCode, FirstTests  []string
	Complete               bool
}

// changeImpactOf is what a change of the thing a question names reaches: the first word of the
// question that names an entity (a path, an ID), else the seed search found best. Nil when the
// question does not ask it.
func changeImpactOf(index *core.Index, graph *core.Graph, found *GroundedContext) *ChangeImpact {
	if !AsksImpact(found.Question) {
		return nil
	}
	target := ""
	for _, field := range strings.Fields(QuestionQuery(found.Question)) {
		if !strings.ContainsAny(field, "/.:_") {
			continue
		}
		if id, failure := ResolveEntity(index, field); failure == nil && graph.Entity(id) != nil {
			target = id
			break
		}
	}
	if target == "" {
		for _, seed := range found.Seeds {
			if seed.Origin == "search" || seed.Origin == "given" {
				target = seed.ID
				break
			}
		}
	}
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
	first := func(kind string) []string {
		out := []string{}
		for _, id := range impact.Groups[kind][:min(len(impact.Groups[kind]), changeFirst)] {
			out = append(out, names[id])
		}
		return out
	}
	counts := impact.Counts()
	return &ChangeImpact{
		TargetID: impact.TargetID, TargetName: impact.TargetName,
		Code: counts[GroupCode], Tests: counts[GroupTest], Documents: counts[GroupDocument],
		FirstCode: first(GroupCode), FirstTests: first(GroupTest), Complete: impact.Complete,
	}
}

// JSON returns what a change reaches as a JSON object.
func (c *ChangeImpact) JSON() any {
	return jsonx.Object{
		{Key: "targetId", Value: c.TargetID}, {Key: "code", Value: c.Code}, {Key: "tests", Value: c.Tests},
		{Key: "documents", Value: c.Documents}, {Key: "firstCode", Value: c.FirstCode}, {Key: "firstTests", Value: c.FirstTests},
		{Key: "complete", Value: c.Complete},
	}
}
