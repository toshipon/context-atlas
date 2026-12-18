package designreview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,80}$`)
	shaPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

var kinds = map[string]bool{
	KindRequirement: true, KindConstraint: true, KindDecision: true,
	KindAlternative: true, KindRationale: true, KindDependency: true,
	KindInvariant: true, KindEvidence: true, KindChange: true,
	KindRisk: true, KindScenario: true,
}

var standings = map[string]bool{
	StandingProposed: true, StandingOpen: true, StandingRejected: true,
	StandingSuperseded: true, StandingRecorded: true,
}

var evidenceStates = map[string]bool{
	StateHistoricallyReported: true, StateIndependentlyVerified: true,
	StateMissing: true, StateUnverifiable: true, StateConflicting: true,
}

var sourceKinds = map[string]bool{
	"model": true, "file": true, "commit": true, "pull_request": true,
	"adr": true, "issue": true,
}

var surfaceNames = map[string]bool{
	"index": true, "state": true, "sync": true, "verify": true, "ask": true,
	"rules": true, "migration": true, "records": true,
}

// Invalid is the set of problems found in a model.
type Invalid []Issue

func (v Invalid) Error() string {
	var b strings.Builder
	for i, issue := range v {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s: %s", issue.Path, issue.Message)
	}
	return b.String()
}

// Parse reads a model and checks its shape, its references, and its text.
// The same bytes always yield the same model or the same error.
func Parse(data []byte) (Model, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var model Model
	if err := dec.Decode(&model); err != nil {
		return Model{}, fmt.Errorf("parse design model: %w", err)
	}
	if dec.More() {
		return Model{}, fmt.Errorf("parse design model: extra json after the model")
	}
	if err := model.validate(); err != nil {
		return Model{}, err
	}
	if err := model.scanSecrets(); err != nil {
		return Model{}, err
	}
	return model, nil
}

func (m Model) validate() error {
	var issues Invalid
	add := func(path, message string) {
		issues = append(issues, Issue{Path: path, Message: message})
	}
	if m.SchemaVersion != SchemaVersion {
		add("schemaVersion", "must be "+SchemaVersion)
	}
	if !idPattern.MatchString(m.ID) {
		add("id", "must be a short lowercase id")
	}
	if strings.TrimSpace(m.Title) == "" {
		add("title", "is empty")
	}
	if !m.Exploratory {
		add("exploratory", "must be true: this package does not render an accepted architecture decision")
	}
	if !repoPattern.MatchString(m.TiedTo.Repository) {
		add("tiedTo.repository", "must be owner/name")
	}
	if !shaPattern.MatchString(m.TiedTo.SHA) {
		add("tiedTo.sha", "must be 40 lowercase hex digits, a git commit name")
	}
	if strings.TrimSpace(m.TiedTo.Subject) == "" {
		add("tiedTo.subject", "is empty")
	}
	if m.Approval.State != ApprovalHumanRequired {
		add("approval.state", "must be human_required; the view cannot record a grant")
	}
	if strings.TrimSpace(m.Approval.Note) == "" {
		add("approval.note", "is empty")
	}

	sources := map[string]Source{}
	for i, source := range m.Sources {
		path := fmt.Sprintf("sources[%d]", i)
		if !idPattern.MatchString(source.ID) {
			add(path+".id", "must be a short lowercase id")
		}
		if _, dup := sources[source.ID]; dup {
			add(path+".id", "is duplicated")
		}
		sources[source.ID] = source
		if !sourceKinds[source.Kind] {
			add(path+".kind", "is not a known source kind")
		}
		if strings.TrimSpace(source.Label) == "" {
			add(path+".label", "is empty")
		}
		if source.URL != "" && !validURL(m.TiedTo.Repository, source.URL) {
			add(path+".url", "must be an https URL on the pinned repository")
		}
		if source.Commit != "" && !shaPattern.MatchString(source.Commit) {
			add(path+".commit", "must be 40 lowercase hex digits")
		}
	}
	if len(m.SourcesOfTruth) < 2 {
		add("sourcesOfTruth", "needs the model and the pull request")
	}
	sawModel, sawPR := false, false
	for i, id := range m.SourcesOfTruth {
		source, ok := sources[id]
		if !ok {
			add(fmt.Sprintf("sourcesOfTruth[%d]", i), "is not a source")
			continue
		}
		if source.Kind == "model" {
			sawModel = true
		}
		if source.Kind == "pull_request" {
			sawPR = true
		}
	}
	if !sawModel || !sawPR {
		add("sourcesOfTruth", "must name the model and a pull request")
	}

	records := map[string]Record{}
	for i, record := range m.Records {
		path := fmt.Sprintf("records[%d]", i)
		if !idPattern.MatchString(record.ID) {
			add(path+".id", "must be a short lowercase id")
		}
		if _, dup := records[record.ID]; dup {
			add(path+".id", "is duplicated")
		}
		records[record.ID] = record
		if !kinds[record.Kind] {
			add(path+".kind", "is not a known kind")
		}
		if record.Version < 1 {
			add(path+".version", "must be at least 1")
		}
		if !standings[record.Standing] {
			add(path+".standing", "is not a known standing")
		}
		if strings.TrimSpace(record.Title) == "" || strings.TrimSpace(record.Statement) == "" {
			add(path, "needs a title and a statement")
		}
		if len(record.SourceIDs) == 0 {
			add(path+".sourceIds", "needs a source")
		}
		if record.Material && record.Kind != KindConstraint {
			add(path+".material", "only a constraint can be material")
		}
		if record.Kind == KindEvidence && !evidenceStates[record.EvidenceState] {
			add(path+".evidenceState", "an evidence record needs a verification state")
		}
		if record.EvidenceState != "" && !evidenceStates[record.EvidenceState] {
			add(path+".evidenceState", "is not a known state")
		}
		if record.Kind == KindChange && (strings.TrimSpace(record.Before) == "" || strings.TrimSpace(record.After) == "") {
			add(path, "a change needs a before and an after")
		}
		if needsSurface(record.Kind) && len(record.Surfaces) == 0 {
			add(path+".surfaces", "needs a surface")
		}
		for _, surface := range record.Surfaces {
			if !surfaceNames[surface] {
				add(path+".surfaces", surface+" is not a known surface")
			}
		}
	}
	for i, id := range m.ReadFirst {
		if _, ok := records[id]; !ok {
			add(fmt.Sprintf("readFirst[%d]", i), "is not a record")
		}
	}
	for i, record := range m.Records {
		path := fmt.Sprintf("records[%d]", i)
		checkIDs(add, path+".sourceIds", record.SourceIDs, sources)
		checkRecordIDs(add, path+".dependsOn", record.DependsOn, records, "")
		checkRecordIDs(add, path+".evidenceIds", record.EvidenceIDs, records, KindEvidence)
	}

	if len(m.Flows) == 0 {
		add("flows", "needs a before and after")
	}
	flowIDs := map[string]bool{}
	for i, flow := range m.Flows {
		path := fmt.Sprintf("flows[%d]", i)
		if !idPattern.MatchString(flow.ID) {
			add(path+".id", "must be a short lowercase id")
		}
		if flowIDs[flow.ID] {
			add(path+".id", "is duplicated")
		}
		flowIDs[flow.ID] = true
		if strings.TrimSpace(flow.Title) == "" {
			add(path+".title", "is empty")
		}
		if !surfaceNames[flow.Surface] {
			add(path+".surface", "is not a known surface")
		}
		if len(flow.Before) == 0 || len(flow.After) == 0 {
			add(path, "needs steps on both sides")
		}
		for j, step := range flow.Before {
			if strings.TrimSpace(step.Text) == "" {
				add(fmt.Sprintf("%s.before[%d]", path, j), "is empty")
			}
		}
		for j, step := range flow.After {
			if strings.TrimSpace(step.Text) == "" {
				add(fmt.Sprintf("%s.after[%d]", path, j), "is empty")
			}
		}
		checkIDs(add, path+".sourceIds", flow.SourceIDs, sources)
		checkRecordIDs(add, path+".recordIds", flow.RecordIDs, records, "")
	}

	if len(m.Quiz) == 0 {
		add("quiz", "author mode needs a question")
	}
	quizIDs := map[string]bool{}
	for i, question := range m.Quiz {
		path := fmt.Sprintf("quiz[%d]", i)
		if !idPattern.MatchString(question.ID) {
			add(path+".id", "must be a short lowercase id")
		}
		if quizIDs[question.ID] {
			add(path+".id", "is duplicated")
		}
		quizIDs[question.ID] = true
		if strings.TrimSpace(question.Prompt) == "" || strings.TrimSpace(question.Because) == "" {
			add(path, "needs a prompt and a because")
		}
		if len(question.Choices) < 2 {
			add(path+".choices", "needs at least two choices")
		}
		for j, choice := range question.Choices {
			if strings.TrimSpace(choice) == "" {
				add(fmt.Sprintf("%s.choices[%d]", path, j), "is empty")
			}
		}
		if question.Answer == nil || *question.Answer < 0 || *question.Answer >= len(question.Choices) {
			add(path+".answer", "is outside the choices")
		}
		checkRecordIDs(add, path+".recordIds", question.RecordIDs, records, "")
	}

	if countKind(m, KindConstraint, true) == 0 || countKind(m, KindDecision, false) == 0 || countKind(m, KindEvidence, false) == 0 {
		add("records", "needs a material constraint, a decision, and an evidence record")
	}
	if len(issues) > 0 {
		return issues
	}
	return nil
}

func needsSurface(kind string) bool {
	switch kind {
	case KindConstraint, KindChange, KindRisk, KindScenario:
		return true
	default:
		return false
	}
}

func countKind(m Model, kind string, materialOnly bool) int {
	n := 0
	for _, record := range m.Records {
		if record.Kind == kind && (!materialOnly || record.Material) {
			n++
		}
	}
	return n
}

func checkIDs(add func(string, string), path string, ids []string, sources map[string]Source) {
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			add(fmt.Sprintf("%s[%d]", path, i), "is duplicated")
		}
		seen[id] = true
		if _, ok := sources[id]; !ok {
			add(fmt.Sprintf("%s[%d]", path, i), "is not a source")
		}
	}
}

func checkRecordIDs(add func(string, string), path string, ids []string, records map[string]Record, kind string) {
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			add(fmt.Sprintf("%s[%d]", path, i), "is duplicated")
		}
		seen[id] = true
		record, ok := records[id]
		if !ok {
			add(fmt.Sprintf("%s[%d]", path, i), "is not a record")
			continue
		}
		if kind != "" && record.Kind != kind {
			add(fmt.Sprintf("%s[%d]", path, i), "is not "+kind)
		}
	}
}

func validURL(repository, raw string) bool {
	prefix := "https://github.com/" + repository + "/"
	if !strings.HasPrefix(raw, prefix) {
		return false
	}
	rest := strings.TrimPrefix(raw, prefix)
	if rest == "" || strings.Contains(rest, "\\") || strings.Contains(rest, " ") {
		return false
	}
	return !strings.Contains(rest, "..")
}
