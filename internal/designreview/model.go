// Package designreview is an exploratory proof of concept for issue 22.
// A versioned model goes in and one standalone HTML file comes out.
// The package is not part of the index, the command line, or an accepted
// architecture decision. The model and the pull request stay the sources of
// truth; the page is disposable and does not approve anything.
package designreview

// SchemaVersion is the only model shape this package reads.
const SchemaVersion = "1"

// Kinds of record. Natural language is kept only as a short statement.
const (
	KindRequirement = "requirement"
	KindConstraint  = "constraint"
	KindDecision    = "decision"
	KindAlternative = "alternative"
	KindRationale   = "rationale"
	KindDependency  = "dependency"
	KindInvariant   = "invariant"
	KindEvidence    = "evidence"
	KindChange      = "change"
	KindRisk        = "risk"
	KindScenario    = "scenario"
)

// Standings a record may have. "accepted" is absent on purpose: this package
// cannot record that a person approved the design.
const (
	StandingProposed   = "proposed"
	StandingOpen       = "open"
	StandingRejected   = "rejected"
	StandingSuperseded = "superseded"
	StandingRecorded   = "recorded"
)

// Evidence states. Historically reported and independently verified are
// different, and neither is filled in by the generator.
const (
	StateHistoricallyReported  = "historically_reported"
	StateIndependentlyVerified = "independently_verified"
	StateMissing               = "missing"
	StateUnverifiable          = "unverifiable"
	StateConflicting           = "conflicting"
)

// ApprovalHumanRequired is the only approval state a model may carry.
// The page has no way to grant approval.
const ApprovalHumanRequired = "human_required"

// Model is the canonical design record for one review view.
type Model struct {
	SchemaVersion  string     `json:"schemaVersion"`
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Exploratory    bool       `json:"exploratory"`
	TiedTo         Pin        `json:"tiedTo"`
	Approval       Approval   `json:"approval"`
	SourcesOfTruth []string   `json:"sourcesOfTruth"`
	ReadFirst      []string   `json:"readFirst"`
	Sources        []Source   `json:"sources"`
	Records        []Record   `json:"records"`
	Flows          []Flow     `json:"flows"`
	Quiz           []Question `json:"quiz"`
}

// Pin names the commit the view was built from. It is a git object name,
// not a hash of a secret.
type Pin struct {
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
	Subject    string `json:"subject"`
}

// Approval says who may approve the design. The view never stores a grant.
type Approval struct {
	State string `json:"state"`
	Note  string `json:"note"`
}

// Source is a file, commit, pull request, ADR, issue, or the model itself.
type Source struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Path    string `json:"path,omitempty"`
	URL     string `json:"url,omitempty"`
	Locator string `json:"locator,omitempty"`
	Commit  string `json:"commit,omitempty"`
}

// Record is one requirement, constraint, decision, or other design fact.
type Record struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Version       int      `json:"version"`
	Standing      string   `json:"standing"`
	Title         string   `json:"title"`
	Statement     string   `json:"statement"`
	Material      bool     `json:"material,omitempty"`
	Surfaces      []string `json:"surfaces,omitempty"`
	Before        string   `json:"before,omitempty"`
	After         string   `json:"after,omitempty"`
	EvidenceState string   `json:"evidenceState,omitempty"`
	EvidenceIDs   []string `json:"evidenceIds,omitempty"`
	DependsOn     []string `json:"dependsOn,omitempty"`
	SourceIDs     []string `json:"sourceIds"`
}

// Flow is a before/after path on one surface, such as the index or the sync file.
type Flow struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Surface   string   `json:"surface"`
	Before    []Step   `json:"before"`
	After     []Step   `json:"after"`
	RecordIDs []string `json:"recordIds"`
	SourceIDs []string `json:"sourceIds"`
}

// Step is one box in a flow.
type Step struct {
	Text string `json:"text"`
}

// Question is one item of the author quiz. The score is not proof.
type Question struct {
	ID        string   `json:"id"`
	Prompt    string   `json:"prompt"`
	Choices   []string `json:"choices"`
	Answer    *int     `json:"answer"`
	Because   string   `json:"because"`
	RecordIDs []string `json:"recordIds"`
}

// Gap is one hole the author should see before asking for review.
type Gap struct {
	ID       string
	RecordID string
	Kind     string
	Title    string
	Detail   string
}

// Issue is one validation or safety failure. Path is a JSON-like location.
type Issue struct {
	Path    string
	Message string
}
