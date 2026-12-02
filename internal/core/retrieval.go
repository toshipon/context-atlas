package core

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// RetrievalLimitsSchema gives every limit a default and a hard maximum. A request cannot ask
// for an unbounded walk.
var RetrievalLimitsSchema = schema.Object(
	// How many edges away from a seed the walk may go.
	schema.Field{Key: "maxDepth", Schema: schema.Default(schema.Int().Min(0).Max(8), 2.0)},
	schema.Field{Key: "maxEntities", Schema: schema.Default(schema.Int().Min(1).Max(500), 50.0)},
	// Evidence is taken in with the records that cite it, so this goes with the budget below:
	// what 16,000 tokens of records cite is about this many.
	schema.Field{Key: "maxEvidence", Schema: schema.Default(schema.Int().Min(0).Max(200), 60.0)},
	// Budget for the whole result, in estimated tokens (see EstimateTokens). The defaults were
	// chosen by measurement (ADR 0015): on a project of modules called from several
	// directories, half of 16,000 held the records of two or three files. ADR 0075 halved it:
	// at 8,000 the curated questions of M4 keep as much of their evidence as at 16,000.
	schema.Field{Key: "maxTokens", Schema: schema.Default(schema.Int().Min(1).Max(200_000), 8_000.0)},
)

// Which edges a walk follows from an entity: those that end at it (incoming: what depends on
// it), those that start at it (outgoing: what it depends on), or both.
const (
	DirectionBoth     = "both"
	DirectionOutgoing = "outgoing"
	DirectionIncoming = "incoming"
)

var retrievalRequestSchema = schema.Object(
	schema.Field{Key: "seedIds", Schema: schema.Array(IDSchema).Min(1).Max(50)},
	schema.Field{Key: "limits", Schema: schema.Prefault(RetrievalLimitsSchema, jsonx.Object{})},
	schema.Field{Key: "direction", Schema: schema.Default(schema.Enum(DirectionBoth, DirectionOutgoing, DirectionIncoming), DirectionBoth)},
)

// RetrievalLimits are the limits of one walk, after defaults.
type RetrievalLimits struct {
	MaxDepth    int
	MaxEntities int
	MaxEvidence int
	MaxTokens   int
}

// JSON returns the limits as a JSON object.
func (l RetrievalLimits) JSON() any {
	return jsonx.Object{
		{Key: "maxDepth", Value: l.MaxDepth},
		{Key: "maxEntities", Value: l.MaxEntities},
		{Key: "maxEvidence", Value: l.MaxEvidence},
		{Key: "maxTokens", Value: l.MaxTokens},
	}
}

// LimitsFromJSON reads limits from a value that has passed RetrievalLimitsSchema.
func LimitsFromJSON(object jsonx.Object) RetrievalLimits {
	return RetrievalLimits{
		MaxDepth:    integer(object, "maxDepth"),
		MaxEntities: integer(object, "maxEntities"),
		MaxEvidence: integer(object, "maxEvidence"),
		MaxTokens:   integer(object, "maxTokens"),
	}
}

// RetrievalRequest asks for the context around some entities.
type RetrievalRequest struct {
	SeedIDs []string
	// Any of maxDepth, maxEntities, maxEvidence and maxTokens. It is input and is validated.
	Limits jsonx.Object
	// Empty for both.
	Direction string
	// When set, which edges the walk follows from an entity it took in, in place of Direction:
	// those for which it says true. The seeds are walked from as any other entity.
	Follows func(at *Entity, edge *Relationship) bool
}

// Gap is something a reader must know is missing, disputed or uncheckable. Never papered over.
type Gap struct {
	// unknown, conflict, insufficient_evidence, stale_evidence or inaccessible_evidence.
	Kind     string
	RecordID string
}

// JSON returns the gap as a JSON object.
func (g Gap) JSON() any {
	return jsonx.Object{{Key: "kind", Value: g.Kind}, {Key: "recordId", Value: g.RecordID}}
}

// Truncation says where a walk was cut. No limit hit means the result is complete for the
// reachable neighbourhood.
type Truncation struct {
	LimitsHit []string
	// Entities that would have come next. Pass them as seeds to expand.
	Frontier           []string
	OmittedEvidenceIDs []string
	// When the budget does not hold even the first seed with the evidence it cites: what that
	// costs (ADR 0098). Zero otherwise.
	MinimumTokens int
}

// Usage is what a walk consumed.
type Usage struct {
	Depth           int
	Entities        int
	Evidence        int
	EstimatedTokens int
}

// JSON returns the usage as a JSON object.
func (u Usage) JSON() any {
	return jsonx.Object{
		{Key: "depth", Value: u.Depth},
		{Key: "entities", Value: u.Entities},
		{Key: "evidence", Value: u.Evidence},
		{Key: "estimatedTokens", Value: u.EstimatedTokens},
	}
}

// ContextBundle is the result of a walk.
type ContextBundle struct {
	SeedIDs   []string
	Limits    RetrievalLimits
	Direction string
	// Nearest to the seeds first.
	Entities []*Entity
	// Edges whose two ends are both included.
	Relationships []*Relationship
	Claims        []*Claim
	Evidence      []*ResolvedEvidence
	Gaps          []Gap
	Truncation    Truncation
	Usage         Usage
}

// EstimateTokens is a provider-independent estimate: serialized length divided by four. It is
// not a tokenizer; treat the budget as approximate.
func EstimateTokens(record jsonx.Marshaler) int {
	return (jstext.Len16(jsonx.Stringify(record, 0)) + 3) / 4
}

type listed struct {
	values []string
	seen   map[string]bool
}

func (l *listed) add(value string) {
	if l.seen == nil {
		l.seen = map[string]bool{}
	}
	if !l.seen[value] {
		l.seen[value] = true
		l.values = append(l.values, value)
	}
}

func (l *listed) list() []string {
	if l.values == nil {
		return []string{}
	}
	return l.values
}

// GapsOf says what a reader must be told about some records: which are unknown or disputed,
// which cannot currently be checked, and which of the evidence they cite is stale or out of
// reach. Gaps about records come first, in the order of the records; gaps about evidence
// follow, each once. This is the one definition of a gap: retrieval reports it for what it
// includes, and a view of the whole index reports it for every record.
func GapsOf(graph *Graph, records []Record) []Gap {
	gaps := []Gap{}
	var evidenceGaps []Gap
	seenEvidence := map[string]bool{}
	for _, record := range records {
		assertion := record.Asserted()
		if assertion.Status == Unknown || assertion.Status == Conflict {
			gaps = append(gaps, Gap{Kind: assertion.Status, RecordID: record.RecordID()})
		}
		if ProvenanceOf(graph, assertion).EvidenceState == "insufficient" {
			gaps = append(gaps, Gap{Kind: "insufficient_evidence", RecordID: record.RecordID()})
		}
		for _, evidenceID := range assertion.EvidenceIDs {
			resolved := graph.Evidence(evidenceID)
			if resolved == nil || seenEvidence[evidenceID] {
				continue
			}
			seenEvidence[evidenceID] = true
			if resolved.Availability != "available" {
				evidenceGaps = append(evidenceGaps, Gap{Kind: resolved.Availability + "_evidence", RecordID: evidenceID})
			}
		}
	}
	return append(gaps, evidenceGaps...)
}

// RetrieveContext collects the context around some entities, breadth-first, within explicit
// limits.
func RetrieveContext(graph *Graph, request RetrievalRequest) (*ContextBundle, *Failure) {
	input := jsonx.Object{{Key: "seedIds", Value: anyList(request.SeedIDs)}}
	if request.Limits != nil {
		input = append(input, jsonx.Member{Key: "limits", Value: request.Limits})
	}
	if request.Direction != "" {
		input = append(input, jsonx.Member{Key: "direction", Value: request.Direction})
	}
	parsed, issues := schema.Parse(retrievalRequestSchema, input)
	if len(issues) > 0 {
		return nil, &Failure{Code: "invalid_request", Message: schema.Prettify(issues)}
	}
	valid := parsed.(jsonx.Object)
	seedIDs := texts(valid, "seedIds")
	limits := LimitsFromJSON(child(valid, "limits"))
	direction := text(valid, "direction")

	var unknownSeeds []string
	for _, id := range seedIDs {
		if graph.Entity(id) == nil {
			unknownSeeds = append(unknownSeeds, id)
		}
	}
	if len(unknownSeeds) > 0 {
		return nil, &Failure{Code: "unknown_seed", Message: "Unknown entity IDs: " + strings.Join(unknownSeeds, ", ")}
	}

	entities := []*Entity{}
	included := map[string]bool{}
	relationships := []*Relationship{}
	hasRelationship := map[string]bool{}
	claims := []*Claim{}
	hasClaim := map[string]bool{}
	// Everything included, in the order it was included; evidence is taken in this order.
	var assertions []Record
	var limitsHit, frontier listed
	estimatedTokens := 0
	depthReached := 0
	minimumTokens := 0

	type queued struct {
		id    string
		depth int
	}
	var queue []queued
	inQueue := map[string]bool{}
	for _, id := range seedIDs {
		if !inQueue[id] {
			inQueue[id] = true
			queue = append(queue, queued{id, 0})
		}
	}
	// Once one entity is refused, later ones are too: the result is a prefix of the walk order.
	closed := false

	// A record is taken in together with the evidence it cites, at one cost: a context that
	// was cut for size still says where everything it holds comes from. The count of evidence
	// is a limit of its own; beyond it records are still taken in, and what was left out is
	// named.
	evidence := []*ResolvedEvidence{}
	omittedEvidenceIDs := []string{}
	seenEvidence := map[string]bool{}
	evidenceLimitHit := false

	for position := 0; position < len(queue); position++ {
		id, depth := queue[position].id, queue[position].depth
		entity := graph.Entity(id)
		if entity == nil {
			continue
		}
		edges := graph.RelationshipsOf(id)

		if !closed && len(entities) >= limits.MaxEntities {
			limitsHit.add("maxEntities")
			closed = true
		}
		var newClaims []*Claim
		for _, claim := range graph.ClaimsAbout(id) {
			if !hasClaim[claim.ID] {
				newClaims = append(newClaims, claim)
			}
		}
		var newEdges []*Relationship
		for _, edge := range edges {
			other := edge.From
			if edge.From == id {
				other = edge.To
			}
			if included[other] {
				newEdges = append(newEdges, edge)
			}
		}
		additions := make([]Record, 0, 1+len(newClaims)+len(newEdges))
		additions = append(additions, entity)
		for _, claim := range newClaims {
			additions = append(additions, claim)
		}
		for _, edge := range newEdges {
			additions = append(additions, edge)
		}
		cost := 0
		// The evidence these records cite and nothing so far does: what has room, and what
		// the count leaves out.
		var cited, beyond []*ResolvedEvidence
		pending := map[string]bool{}
		for _, record := range additions {
			cost += EstimateTokens(record)
			for _, evidenceID := range record.Asserted().EvidenceIDs {
				resolved := graph.Evidence(evidenceID)
				if resolved == nil || seenEvidence[evidenceID] || pending[evidenceID] {
					continue
				}
				pending[evidenceID] = true
				if len(evidence)+len(cited) >= limits.MaxEvidence {
					beyond = append(beyond, resolved)
					continue
				}
				cited = append(cited, resolved)
				cost += EstimateTokens(resolved.Record)
			}
		}
		alone := false
		if !closed && estimatedTokens+cost > limits.MaxTokens {
			limitsHit.add("maxTokens")
			closed = true
			// The least a context holds is its first seed and where that comes from (ADR
			// 0098), then as many of its claims, its decisions and facts first, as the budget still holds;
			// its edges are left out, and it stays in the frontier for the rest. When even
			// the seed does not fit, the context says what it would cost.
			if len(entities) == 0 {
				cited, beyond = nil, nil
				taken := map[string]bool{}
				costOf := func(record Record) int {
					cost := EstimateTokens(record)
					for _, evidenceID := range record.Asserted().EvidenceIDs {
						if resolved := graph.Evidence(evidenceID); resolved != nil && !taken[evidenceID] && len(cited) < limits.MaxEvidence {
							cost += EstimateTokens(resolved.Record)
						}
					}
					return cost
				}
				take := func(record Record) {
					for _, evidenceID := range record.Asserted().EvidenceIDs {
						resolved := graph.Evidence(evidenceID)
						if resolved == nil || taken[evidenceID] {
							continue
						}
						taken[evidenceID] = true
						if len(cited) >= limits.MaxEvidence {
							beyond = append(beyond, resolved)
						} else {
							cited = append(cited, resolved)
						}
					}
				}
				if least := costOf(entity); least > limits.MaxTokens {
					minimumTokens = least
				} else {
					alone, cost = true, least
					take(entity)
					additions = additions[:1]
					// What answers is what a small budget is most likely asked for: decisions
					// are tried first, then facts, then the other claims, each in their order
					// (ADR 0105).
					var fitting []*Claim
					var decisionsFirst []*Claim
					for _, status := range []string{ConfirmedDecision, ConfirmedFact, ""} {
						for _, claim := range newClaims {
							if claim.Status == status || status == "" && claim.Status != ConfirmedDecision && claim.Status != ConfirmedFact {
								decisionsFirst = append(decisionsFirst, claim)
							}
						}
					}
					for _, claim := range decisionsFirst {
						if more := costOf(claim); cost+more <= limits.MaxTokens {
							cost += more
							take(claim)
							fitting = append(fitting, claim)
							additions = append(additions, claim)
						}
					}
					newClaims, newEdges = fitting, nil
				}
			}
		}
		if closed {
			frontier.add(id)
			if !alone {
				continue
			}
		}

		entities = append(entities, entity)
		included[id] = true
		evidence = append(evidence, cited...)
		for _, resolved := range cited {
			seenEvidence[resolved.Record.ID] = true
		}
		for _, resolved := range beyond {
			seenEvidence[resolved.Record.ID] = true
			omittedEvidenceIDs = append(omittedEvidenceIDs, resolved.Record.ID)
			evidenceLimitHit = true
		}
		for _, claim := range newClaims {
			claims = append(claims, claim)
			hasClaim[claim.ID] = true
		}
		for _, edge := range newEdges {
			if !hasRelationship[edge.ID] {
				relationships = append(relationships, edge)
				hasRelationship[edge.ID] = true
			}
		}
		assertions = append(assertions, additions...)
		estimatedTokens += cost
		depthReached = max(depthReached, depth)
		if alone {
			continue
		}

		for _, edge := range edges {
			leaves := edge.From == id
			if request.Follows != nil {
				if !request.Follows(entity, edge) {
					continue
				}
			} else if direction != DirectionBoth && leaves != (direction == DirectionOutgoing) {
				continue
			}
			neighbour := edge.From
			if leaves {
				neighbour = edge.To
			}
			if inQueue[neighbour] {
				continue
			}
			inQueue[neighbour] = true
			if depth+1 > limits.MaxDepth {
				limitsHit.add("maxDepth")
				frontier.add(neighbour)
			} else {
				queue = append(queue, queued{neighbour, depth + 1})
			}
		}
	}

	if evidenceLimitHit {
		limitsHit.add("maxEvidence")
	}

	return &ContextBundle{
		SeedIDs:       seedIDs,
		Limits:        limits,
		Direction:     direction,
		Entities:      entities,
		Relationships: relationships,
		Claims:        claims,
		Evidence:      evidence,
		Gaps:          GapsOf(graph, assertions),
		Truncation: Truncation{
			LimitsHit:          limitsHit.list(),
			Frontier:           frontier.list(),
			OmittedEvidenceIDs: omittedEvidenceIDs,
			MinimumTokens:      minimumTokens,
		},
		Usage: Usage{
			Depth:           depthReached,
			Entities:        len(entities),
			Evidence:        len(evidence),
			EstimatedTokens: estimatedTokens,
		},
	}, nil
}
