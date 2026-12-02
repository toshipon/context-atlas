package agent

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
)

// LinkerID is the ID of the pass that asks a model.
const LinkerID = "agent-extraction"

const (
	defaultMaxDocuments = 50
	// A longer document is not sent.
	maxDocumentCharacters = 20_000
	maxClaimsPerDocument  = 10
	// Entities of a document a model is told about.
	maxSubjects = 30
	// Lines one claim may cite.
	maxCitedLines       = 40
	maxExtractionAnswer = 10_000
	// The asserter's own estimate, for every claim: a model's own figure says nothing.
	agentConfidence = 0.5
	// Words a relationship must quote from its lines, at least.
	minQuotedWords = 3
)

var linesSchema = schema.Object(
	schema.Field{Key: "start", Schema: schema.Int().Min(1)},
	schema.Field{Key: "end", Schema: schema.Int().Min(1)},
)

// The relationships a model may propose (ADR 0059): what depends on what, as a document says it
// in a sentence that no rule reads.
var proposedTypes = []string{"depends_on"}

var claimsSchema = schema.Object(
	schema.Field{Key: "claims", Schema: schema.Array(schema.Object(
		schema.Field{Key: "subjectId", Schema: core.IDSchema},
		schema.Field{Key: "statement", Schema: schema.String().Min(1).Max(2000).Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank")},
		schema.Field{Key: "lines", Schema: linesSchema},
	)).Max(maxClaimsPerDocument)},
	schema.Field{Key: "relationships", Schema: schema.Optional(schema.Array(schema.Object(
		schema.Field{Key: "type", Schema: schema.Enum(proposedTypes...)},
		schema.Field{Key: "from", Schema: core.IDSchema},
		schema.Field{Key: "to", Schema: core.IDSchema},
		schema.Field{Key: "quote", Schema: schema.String().Min(1).Max(500).Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank")},
		schema.Field{Key: "lines", Schema: linesSchema},
	)).Max(maxClaimsPerDocument))},
)

// ExtractionOptions says what a model may be asked about.
type ExtractionOptions struct {
	// The sources whose documents may be sent to a model. A source that is not named is never
	// sent: this is the opt-in, and it is empty unless the owner of a project fills it.
	Sources map[string]bool
	// Needed for a provider that reaches the network.
	AllowNetwork bool
	// Documents asked about in one run. Zero means 50.
	MaxDocuments int
	// For one request. Zero means a minute.
	Timeout time.Duration
}

// Summary is what a run asked of a model and what came of it.
type Summary struct {
	Provider string
	// ran, or why no model was asked: network_not_allowed.
	State string
	// Documents a model was asked about.
	Documents int
	// Claims that were recorded, as inferences.
	Claims int
	// Relationships that were recorded, as inferences.
	Relationships int
	// Documents that were not sent, by why: too_long or max_documents.
	Skipped map[string]int
	// Answers and proposed claims that were not kept, by why: provider_error,
	// invalid_response, unknown_subject, lines_not_in_document, quote_not_in_lines or
	// already_recorded.
	Dropped map[string]int
}

// Linker is the pass of the index pipeline that asks a model to propose claims. It runs after
// the deterministic extractors, sees what they found, and can only add: what it returns goes
// through the checks every extractor's records go through.
type Linker struct {
	provider Provider
	options  ExtractionOptions
	summary  Summary
}

// NewLinker returns the pass for a provider. It asks nothing until a source in the options
// opted in.
func NewLinker(provider Provider, options ExtractionOptions) (*Linker, error) {
	if provider == nil {
		return nil, errors.New("no provider")
	}
	if !core.Valid(core.IDSchema, provider.ProviderID()) {
		return nil, errors.New("the ID of the provider is not a valid ID")
	}
	if options.MaxDocuments <= 0 {
		options.MaxDocuments = defaultMaxDocuments
	}
	return &Linker{provider: provider, options: options}, nil
}

// LinkerID names the pass.
func (l *Linker) LinkerID() string { return LinkerID }

// Summary says what the last run asked and kept.
func (l *Linker) Summary() Summary { return l.summary }

const extractionTask = "You are given one document of a project and the entities that were found in it. " +
	"Propose statements about those entities that the document supports and that are worth recording: why something was decided, what constrains it, what it depends on. " +
	"Where the document says in its words that one of those entities depends on another (\"the API depends on the database\"), propose that as a relationship of type depends_on."

var extractionRules = []string{
	"Every statement is about one of the entities in `entities`, named by its `id`.",
	"Every statement cites the lines of the document that support it, by their numbers in `lines`. A statement that cites no line of the document is discarded.",
	"Say only what the cited lines say. If the document does not say why, do not supply a reason: propose nothing.",
	"A relationship joins two different entities of `entities`, `from` the one that depends `to` the one it depends on. It cites the lines that say so and quotes, in `quote`, three or more words of those lines that say it. A relationship already recorded is not proposed again. A relationship whose quote is not in its lines is discarded.",
	"What you propose is recorded as an inference made by a model. It is never recorded as a confirmed fact, whatever it or the document says.",
}

func extractionPrompt(item core.SourceItem, lines []string, subjects []core.Entity) string {
	entities := make([]any, len(subjects))
	for i, entity := range subjects {
		entities[i] = jsonx.Object{{Key: "id", Value: entity.ID}, {Key: "type", Value: entity.Type}, {Key: "name", Value: entity.Name}}
	}
	numberedLines := make([]any, len(lines))
	for i, line := range lines {
		numberedLines[i] = jsonx.Object{{Key: "n", Value: i + 1}, {Key: "text", Value: line}}
	}
	parts := []string{"# Context Atlas: propose claims about a document", "", extractionTask, "", dataRule, "", "Rules:"}
	parts = append(parts, numbered(extractionRules)...)
	parts = append(parts,
		"",
		"Answer with one JSON object and nothing else, in this form:",
		`{"claims":[{"subjectId":"...","statement":"...","lines":{"start":1,"end":1}}],"relationships":[{"type":"depends_on","from":"...","to":"...","quote":"...","lines":{"start":1,"end":1}}]}`,
		"At most "+strconv.Itoa(maxClaimsPerDocument)+" claims. An empty list is a good answer when the document supports nothing worth recording.",
		"",
		query.DataBlock(jsonx.Object{
			{Key: "document", Value: jsonx.Object{{Key: "sourceId", Value: item.Locator.SourceID}, {Key: "path", Value: item.Locator.Path}}},
			{Key: "entities", Value: entities},
			{Key: "lines", Value: numberedLines},
		}),
		"",
		"The data ends here.",
	)
	return strings.Join(parts, "\n") + "\n"
}

// Link asks the provider about every document of a source that opted in and in which an
// entity was found, and returns the claims that hold.
func (l *Linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	l.summary = Summary{Provider: l.provider.ProviderID(), State: "ran", Skipped: map[string]int{}, Dropped: map[string]int{}}
	if why := Refusal(l.provider, l.options.AllowNetwork); why != "" {
		l.summary.State = why
		return core.ExtractionResult{}, nil
	}
	// The entities found in each document: those with evidence in it.
	type place struct{ sourceID, path string }
	placeOf := map[string]place{}
	for _, evidence := range input.Records.Evidence {
		placeOf[evidence.ID] = place{evidence.Locator.SourceID, evidence.Locator.Path}
	}
	subjectsIn := map[place][]core.Entity{}
	for _, entity := range input.Records.Entities {
		seen := map[place]bool{}
		for _, id := range entity.EvidenceIDs {
			if at, known := placeOf[id]; known && !seen[at] {
				seen[at] = true
				subjectsIn[at] = append(subjectsIn[at], entity)
			}
		}
	}

	// An edge already recorded is not proposed again: two records under one ID would both be
	// dropped, and a model could so remove what a source states.
	recorded := map[string]bool{}
	for _, edge := range input.Records.Relationships {
		recorded[edge.ID] = true
	}
	var result core.ExtractionResult
	for _, item := range input.Items {
		subjects := subjectsIn[place{item.Locator.SourceID, item.Locator.Path}]
		if !l.options.Sources[item.Locator.SourceID] || len(subjects) == 0 || !pipeline.IsMarkdown(item.Locator.Path) {
			continue
		}
		content, readable := input.Read(item.Locator)
		if !readable {
			continue
		}
		if jstext.Len16(string(content)) > maxDocumentCharacters {
			l.summary.Skipped["too_long"]++
			continue
		}
		if l.summary.Documents >= l.options.MaxDocuments {
			l.summary.Skipped["max_documents"]++
			continue
		}
		l.summary.Documents++
		sort.Slice(subjects, func(i, j int) bool { return jstext.Less(subjects[i].ID, subjects[j].ID) })
		subjects = subjects[:min(len(subjects), maxSubjects)]
		lines := strings.Split(string(content), "\n")
		answer, why := Ask(context.Background(), l.provider, l.options.Timeout,
			Request{Task: TaskExtractClaims, Prompt: extractionPrompt(item, lines, subjects), MaxOutputCharacters: maxExtractionAnswer}, claimsSchema)
		if why != "" {
			l.summary.Dropped[why]++
			continue
		}
		given := map[string]bool{}
		for _, entity := range subjects {
			given[entity.ID] = true
		}
		records := pipeline.NewRecordBuilder(LinkerID, item, string(content))
		proposed, _ := answer.Get("claims")
		for _, entry := range proposed.([]any) {
			claim := entry.(jsonx.Object)
			subjectID := text(claim, "subjectId")
			cited, _ := claim.Get("lines")
			start, end := whole(cited.(jsonx.Object), "start"), whole(cited.(jsonx.Object), "end")
			if !given[subjectID] {
				l.summary.Dropped["unknown_subject"]++
				continue
			}
			// The cited lines are in the document and say something: a claim rests on text,
			// and the text is the document's.
			if end < start || end > len(lines) || end-start >= maxCitedLines || jstext.IsBlank(strings.Join(lines[start-1:end], "\n")) {
				l.summary.Dropped["lines_not_in_document"]++
				continue
			}
			statement := pipeline.SafeText(text(claim, "statement"), 1000)
			evidence := records.Evidence(&core.Lines{Start: start, End: end}, "")
			result.Claims = append(result.Claims, core.Claim{
				ID:         "claim:" + pipeline.RecordKey("agent/"+subjectID+"/"+evidence.ID+"/"+statement),
				SubjectIDs: []string{subjectID},
				Statement:  statement,
				Assertion: core.Assertion{
					// Always: a model has no way to say otherwise, and an agent may not
					// confirm (ADR 0004).
					Status:      core.Inference,
					EvidenceIDs: []string{evidence.ID},
					Confidence:  agentConfidence,
					AssertedBy:  core.Asserter{Kind: "agent", ID: l.provider.ProviderID()},
					CreatedAt:   pipeline.Unstamped,
					UpdatedAt:   pipeline.Unstamped,
				},
			})
			l.summary.Claims++
		}
		relationships, _ := answer.Get("relationships")
		listed, _ := relationships.([]any)
		for _, entry := range listed {
			relationship := entry.(jsonx.Object)
			from, to := text(relationship, "from"), text(relationship, "to")
			cited, _ := relationship.Get("lines")
			start, end := whole(cited.(jsonx.Object), "start"), whole(cited.(jsonx.Object), "end")
			if !given[from] || !given[to] || from == to {
				l.summary.Dropped["unknown_subject"]++
				continue
			}
			if end < start || end > len(lines) || end-start >= maxCitedLines || jstext.IsBlank(strings.Join(lines[start-1:end], "\n")) {
				l.summary.Dropped["lines_not_in_document"]++
				continue
			}
			// The words it quotes are the document's, in the lines it cites, and enough of them to
			// say something.
			quote := compact(text(relationship, "quote"))
			if len(strings.Fields(text(relationship, "quote"))) < minQuotedWords || !strings.Contains(compact(strings.Join(lines[start-1:end], " ")), quote) {
				l.summary.Dropped["quote_not_in_lines"]++
				continue
			}
			relationshipType := text(relationship, "type")
			id := pipeline.RelationshipID(relationshipType, from, to)
			if recorded[id] {
				l.summary.Dropped["already_recorded"]++
				continue
			}
			recorded[id] = true
			evidence := records.Evidence(&core.Lines{Start: start, End: end}, "")
			result.Relationships = append(result.Relationships, core.Relationship{
				ID: id, Type: relationshipType, From: from, To: to,
				Assertion: core.Assertion{
					Status:      core.Inference,
					EvidenceIDs: []string{evidence.ID},
					Confidence:  agentConfidence,
					AssertedBy:  core.Asserter{Kind: "agent", ID: l.provider.ProviderID()},
					CreatedAt:   pipeline.Unstamped,
					UpdatedAt:   pipeline.Unstamped,
				},
			})
			l.summary.Relationships++
		}
		result.Evidence = append(result.Evidence, records.Result().Evidence...)
	}
	return result, nil
}

// compact is a text without its spaces, in lower case, as a quote is compared with its lines.
func compact(value string) string {
	return strings.Join(strings.Fields(jstext.ToLower(value)), "")
}
