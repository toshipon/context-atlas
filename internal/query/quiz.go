package query

import (
	"sort"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// QuizRules is what whoever writes a question from quiz material must hold to. A question is
// asked of someone who is learning the project: a wrong "right answer" teaches a falsehood.
var QuizRules = []string{
	"Write a question only from the records in this data, and give with each question the ID of every record it rests on.",
	"The right answer must be what a cited record states. Do not complete it from what you know of similar projects.",
	"Every record here is confirmed and its evidence could be read when the project was last indexed. What is unknown, inferred, proposed or disputed was left out on purpose and is only counted in `excluded`: do not ask about it as if it were settled.",
	"A question and its answers are your text. They are not records and not evidence: present them as written by a model.",
	"If the data holds too little for a good question, say so. Do not make one up.",
}

// QuizMaterialRequestSchema is what quiz material may be asked for.
var QuizMaterialRequestSchema = schema.Object(
	// The entities to ask about. The whole index when empty.
	schema.Field{Key: "entityIds", Schema: schema.Default(schema.Array(core.IDSchema).Max(50), []any{})},
	// How many entities, relationships and claims are listed, each. All are counted.
	schema.Field{Key: "limit", Schema: schema.Default(schema.Int().Min(1).Max(100), 20.0)},
)

// QuizMaterialRequest asks for the records a question may be written from.
type QuizMaterialRequest struct {
	// Nil for the whole index.
	EntityIDs []string
	// Nil for the default of 20. Validated.
	Limit *float64
}

// QuizCounts counts records by their kind.
type QuizCounts struct {
	Entities, Relationships, Claims int
}

// QuizMaterial is what a question may be written from: the records that are confirmed and whose
// evidence can currently be read (M6). Everything else is counted, by the reason it was left
// out, and never listed.
type QuizMaterial struct {
	EntityIDs     []string
	Entities      []*core.Entity
	Relationships []*core.Relationship
	Claims        []*core.Claim
	// Where the evidence of the listed records is. Never the text.
	Evidence []EvidenceReference
	// Records a question may be written from, before the limit.
	Eligible QuizCounts
	// Records left out, by status, and under insufficient_evidence those that are confirmed but
	// cannot currently be checked.
	Excluded  map[string]int
	Truncated bool
}

const insufficientEvidence = "insufficient_evidence"

// QuizMaterialOf returns the records a question may be written from: about some entities, or
// of the whole index. It reads no source and uses no model. The failure codes are
// invalid_request and unknown_entity.
func QuizMaterialOf(index *core.Index, graph *core.Graph, request QuizMaterialRequest) (*QuizMaterial, *core.Failure) {
	input := jsonx.Object{}
	if request.EntityIDs != nil {
		ids := make([]any, len(request.EntityIDs))
		for i, id := range request.EntityIDs {
			ids[i] = id
		}
		input = append(input, jsonx.Member{Key: "entityIds", Value: ids})
	}
	if request.Limit != nil {
		input = append(input, jsonx.Member{Key: "limit", Value: *request.Limit})
	}
	parsed, issues := schema.Parse(QuizMaterialRequestSchema, input)
	if len(issues) > 0 {
		return nil, &core.Failure{Code: "invalid_request", Message: schema.Prettify(issues)}
	}
	valid := parsed.(jsonx.Object)
	limitValue, _ := valid.Get("limit")
	limit := int(limitValue.(float64))
	idValues, _ := valid.Get("entityIds")
	about := map[string]bool{}
	entityIDs := []string{}
	for _, value := range idValues.([]any) {
		id := value.(string)
		if graph.Entity(id) == nil {
			return nil, &core.Failure{Code: "unknown_entity", Message: `No entity "` + id + `" in the index`}
		}
		if !about[id] {
			about[id] = true
			entityIDs = append(entityIDs, id)
		}
	}
	whole := len(about) == 0

	found := &QuizMaterial{EntityIDs: entityIDs, Entities: []*core.Entity{}, Relationships: []*core.Relationship{}, Claims: []*core.Claim{}, Excluded: map[string]int{}}
	cited := map[string]bool{}
	// eligible says whether a question may rest on a record, and counts it where it belongs.
	eligible := func(record *core.Assertion) bool {
		if record.Status != core.ConfirmedFact && record.Status != core.ConfirmedDecision {
			found.Excluded[record.Status]++
			return false
		}
		if core.ProvenanceOf(graph, record).EvidenceState != "sufficient" {
			found.Excluded[insufficientEvidence]++
			return false
		}
		return true
	}
	// listed says whether one more record of a kind fits, and notes the evidence of one that
	// does.
	listed := func(count *int, record *core.Assertion) bool {
		*count++
		if *count > limit {
			found.Truncated = true
			return false
		}
		for _, id := range record.EvidenceIDs {
			cited[id] = true
		}
		return true
	}

	for _, entity := range byID(index.Entities, func(e *core.Entity) string { return e.ID }) {
		if (whole || about[entity.ID]) && eligible(&entity.Assertion) && listed(&found.Eligible.Entities, &entity.Assertion) {
			found.Entities = append(found.Entities, entity)
		}
	}
	for _, edge := range byID(index.Relationships, func(r *core.Relationship) string { return r.ID }) {
		if (whole || about[edge.From] || about[edge.To]) && eligible(&edge.Assertion) && listed(&found.Eligible.Relationships, &edge.Assertion) {
			found.Relationships = append(found.Relationships, edge)
		}
	}
	for _, claim := range byID(index.Claims, func(c *core.Claim) string { return c.ID }) {
		concerns := whole
		for _, subject := range claim.SubjectIDs {
			concerns = concerns || about[subject]
		}
		if concerns && eligible(&claim.Assertion) && listed(&found.Eligible.Claims, &claim.Assertion) {
			found.Claims = append(found.Claims, claim)
		}
	}

	evidenceIDs := make([]string, 0, len(cited))
	for id := range cited {
		evidenceIDs = append(evidenceIDs, id)
	}
	sort.Slice(evidenceIDs, func(i, j int) bool { return jstext.Less(evidenceIDs[i], evidenceIDs[j]) })
	found.Evidence = []EvidenceReference{}
	for _, id := range evidenceIDs {
		if resolved := graph.Evidence(id); resolved != nil {
			found.Evidence = append(found.Evidence, ReferenceOf(resolved))
		}
	}
	return found, nil
}

// JSON returns the material as a JSON object.
func (m *QuizMaterial) JSON() any {
	entities := make([]any, len(m.Entities))
	for i, entity := range m.Entities {
		entities[i] = entity
	}
	relationships := make([]any, len(m.Relationships))
	for i, edge := range m.Relationships {
		relationships[i] = edge
	}
	claims := make([]any, len(m.Claims))
	for i, claim := range m.Claims {
		claims[i] = claim
	}
	evidence := make([]any, len(m.Evidence))
	for i, reference := range m.Evidence {
		evidence[i] = reference
	}
	excluded := jsonx.Object{}
	for _, reason := range append(append([]string{}, core.ClaimStatuses...), insufficientEvidence) {
		if count := m.Excluded[reason]; count > 0 {
			excluded = append(excluded, jsonx.Member{Key: reason, Value: count})
		}
	}
	return jsonx.Object{
		{Key: "entityIds", Value: m.EntityIDs},
		{Key: "entities", Value: entities},
		{Key: "relationships", Value: relationships},
		{Key: "claims", Value: claims},
		{Key: "evidence", Value: evidence},
		{Key: "eligible", Value: jsonx.Object{
			{Key: "entities", Value: m.Eligible.Entities}, {Key: "relationships", Value: m.Eligible.Relationships}, {Key: "claims", Value: m.Eligible.Claims},
		}},
		{Key: "excluded", Value: excluded},
		{Key: "truncated", Value: m.Truncated},
	}
}
