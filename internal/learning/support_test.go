package learning

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

const (
	timestamp = "2026-01-01T00:00:00Z"
	testKey   = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
)

func assertion(status string, evidenceIDs ...string) core.Assertion {
	if evidenceIDs == nil {
		evidenceIDs = []string{}
	}
	return core.Assertion{Status: status, EvidenceIDs: evidenceIDs, Confidence: 0.9, AssertedBy: core.Asserter{Kind: "human", ID: "tester"}, CreatedAt: timestamp, UpdatedAt: timestamp}
}

func entity(id, entityType, name, description, status string, evidenceIDs ...string) core.Entity {
	return core.Entity{ID: id, Type: entityType, Name: name, Description: description, Assertion: assertion(status, evidenceIDs...)}
}

func edge(id, edgeType, from, to, status string, evidenceIDs ...string) core.Relationship {
	return core.Relationship{ID: id, Type: edgeType, From: from, To: to, Assertion: assertion(status, evidenceIDs...)}
}

func claim(id, status, statement string, subjects []string, evidenceIDs ...string) core.Claim {
	return core.Claim{ID: id, SubjectIDs: subjects, Statement: statement, Assertion: assertion(status, evidenceIDs...)}
}

// evidence makes an evidence record whose content hash is told apart by its ID.
func evidence(id, sourceID string) core.Evidence {
	sum := sha256.Sum256([]byte(id))
	return core.Evidence{ID: id, Locator: core.Locator{SourceID: sourceID, Path: "docs/" + strings.TrimPrefix(id, "ev:") + ".md"}, Revision: "r1",
		ContentHash: "sha256:" + hex.EncodeToString(sum[:]), CapturedAt: timestamp, Availability: "available"}
}

// world is a small project with one of everything the generator must tell apart:
//
//	scheduler -depends_on-> queue -depends_on-> api -depends_on-> db -decided_by-> retention decision -justified_by-> REQ-1
//	billing -depends_on-> store <-depends_on- search, and reports depends on billing and search
//	api -depends_on-> cache      (inferred, and something about the cache is unknown)
//	risk -affects-> db           (inferred, and the risk is an inference too)
//	two decisions that state their context, a requirement and a risk that give other reasons
//	the policy is confirmed, and its only evidence is in a source that cannot be read
func world() *core.Index {
	return &core.Index{
		Sources: []core.Source{
			{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"},
			{ID: "src:wiki", Adapter: "memory", Description: "Wiki", Availability: "inaccessible"},
		},
		Evidence: []core.Evidence{
			evidence("ev:api", "src:repo"), evidence("ev:db", "src:repo"), evidence("ev:cache", "src:repo"), evidence("ev:queue", "src:repo"),
			evidence("ev:decision", "src:repo"), evidence("ev:req", "src:repo"), evidence("ev:edges", "src:repo"), evidence("ev:engine", "src:repo"),
			evidence("ev:store", "src:repo"), evidence("ev:wiki", "src:wiki"), evidence("ev:replicas", "src:repo"), evidence("ev:latency", "src:repo"),
			evidence("ev:leak", "src:repo"), evidence("ev:search", "src:repo"), evidence("ev:billing", "src:repo"), evidence("ev:wire", "src:repo"), evidence("ev:reports", "src:repo"), evidence("ev:cron", "src:repo"),
		},
		Entities: []core.Entity{
			entity("svc:api", "component", "API", "Handles HTTP requests.", core.ConfirmedFact, "ev:api"),
			entity("svc:db", "component", "Database", "Stores orders.", core.ConfirmedFact, "ev:db"),
			entity("svc:cache", "component", "Cache", "Keeps hot keys in memory.", core.ConfirmedFact, "ev:cache"),
			entity("svc:queue", "component", "Queue", "Buffers background jobs.", core.ConfirmedFact, "ev:queue"),
			entity("svc:store", "component", "Object store", "Keeps uploaded files.", core.ConfirmedFact, "ev:store"),
			entity("svc:search", "component", "Search", "Finds orders by their words.", core.ConfirmedFact, "ev:search"),
			entity("svc:billing", "component", "Billing", "Sends the invoices.", core.ConfirmedFact, "ev:billing"),
			entity("svc:reports", "component", "Reports", "Sums up the month.", core.ConfirmedFact, "ev:reports"),
			entity("svc:cron", "component", "Scheduler", "Starts the jobs of the night.", core.ConfirmedFact, "ev:cron"),
			entity("dec:retention", "decision", "Retention decision", "Keep backups for 14 days.", core.ConfirmedDecision, "ev:decision"),
			entity("dec:replicas", "decision", "Availability decision", "Run two replicas of the API.", core.ConfirmedDecision, "ev:replicas"),
			entity("req:backups", "requirement", "REQ-1", "Backups must be kept for two weeks.", core.ConfirmedFact, "ev:req"),
			entity("req:latency", "requirement", "REQ-2", "Pages must load in under two seconds for a buyer.", core.ConfirmedFact, "ev:latency"),
			entity("risk:leak", "risk", "Key leak", "A leaked key would expose every order to anyone.", core.ConfirmedFact, "ev:leak"),
			entity("risk:loss", "risk", "Data loss", "A mistaken delete would remove the data.", core.Inference, "ev:db"),
			entity("policy:dr", "constraint", "Recovery policy", "Sets the minimum backup retention.", core.ConfirmedFact, "ev:wiki"),
		},
		Relationships: []core.Relationship{
			edge("rel:api-db", "depends_on", "svc:api", "svc:db", core.ConfirmedFact, "ev:edges"),
			edge("rel:api-cache", "depends_on", "svc:api", "svc:cache", core.Inference, "ev:edges"),
			edge("rel:queue-api", "depends_on", "svc:queue", "svc:api", core.ConfirmedFact, "ev:edges"),
			edge("rel:billing-store", "depends_on", "svc:billing", "svc:store", core.ConfirmedFact, "ev:wire"),
			edge("rel:search-store", "depends_on", "svc:search", "svc:store", core.ConfirmedFact, "ev:search"),
			edge("rel:cron-queue", "depends_on", "svc:cron", "svc:queue", core.ConfirmedFact, "ev:cron"),
			edge("rel:reports-billing", "depends_on", "svc:reports", "svc:billing", core.ConfirmedFact, "ev:reports"),
			edge("rel:reports-search", "depends_on", "svc:reports", "svc:search", core.ConfirmedFact, "ev:reports"),
			edge("rel:db-decided", "decided_by", "svc:db", "dec:retention", core.ConfirmedDecision, "ev:decision"),
			edge("rel:decision-justified", "justified_by", "dec:retention", "req:backups", core.ConfirmedFact, "ev:decision"),
			edge("rel:risk-db", "affects", "risk:loss", "svc:db", core.Inference, "ev:db"),
			edge("rel:req-policy", "constrained_by", "req:backups", "policy:dr", core.ConfirmedFact, "ev:req"),
		},
		Claims: []core.Claim{
			claim("claim:db-engine", core.ConfirmedFact, "The engine is PostgreSQL.", []string{"svc:db"}, "ev:engine"),
			claim("claim:queue-size", core.ConfirmedFact, "At most 100 jobs wait at once.", []string{"svc:queue"}, "ev:queue"),
			claim("claim:retention-why", core.ConfirmedDecision, "14 days were chosen because REQ-1 requires two weeks.", []string{"svc:db", "dec:retention"}, "ev:decision"),
			claim("claim:retention-decided", core.ConfirmedDecision, "Keep backups for 14 days.", []string{"dec:retention"}, "ev:decision"),
			claim("claim:retention-context", core.ConfirmedFact, "Context: REQ-1 requires two weeks of backups so that a restore is possible.", []string{"dec:retention"}, "ev:decision"),
			claim("claim:replicas-decided", core.ConfirmedDecision, "Run two replicas of the API.", []string{"dec:replicas"}, "ev:replicas"),
			claim("claim:replicas-context", core.ConfirmedFact, "Context: one replica went down during a deploy and the API stopped.", []string{"dec:replicas"}, "ev:replicas"),
			claim("claim:store-why", core.ConfirmedDecision, "Files are kept outside the database to keep backups small.", []string{"svc:store"}, "ev:store"),
			claim("claim:cache-why", core.Unknown, "No document says why the cache exists.", []string{"svc:cache"}),
			claim("claim:api-guess", core.Inference, "The API is probably stateless.", []string{"svc:api"}, "ev:api"),
			claim("claim:queue-proposal", core.Proposal, "Replace the queue with a managed one.", []string{"svc:queue"}, "ev:queue"),
			claim("claim:policy-minimum", core.ConfirmedFact, "The policy requires 14 days of backups.", []string{"policy:dr"}, "ev:wiki"),
			// Confirmed, with evidence that can be read, about an entity that is only inferred.
			claim("claim:risk-listed", core.ConfirmedFact, "The risk is listed in the register.", []string{"risk:loss"}, "ev:db"),
		},
	}
}

// testDomain names the types of the domains a test index may hold, as the command line registers
// them: the code structure and the guide of documents.
var testDomain = &core.DomainDefinition{ID: "test", Version: "1", Description: "Types of tests", EntityTypes: []core.EntityTypeDefinition{
	{Name: "code:directory", Description: "A directory"}, {Name: "guide:flow", Description: "A flow"},
	{Name: "guide:step", Description: "A step"}, {Name: "guide:term", Description: "A term"},
}}

func graphOf(t *testing.T, index *core.Index) *core.Graph {
	t.Helper()
	registry, failure := core.NewTypeRegistry([]*core.DomainDefinition{testDomain})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return graph
}

func bankOf(t *testing.T, index *core.Index) *Bank {
	t.Helper()
	return Generate(index, graphOf(t, index), testKey)
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

// questionsOf returns the questions of a bank that a template wrote.
func questionsOf(bank *Bank, template string) []*Question {
	var out []*Question
	for i := range bank.Questions {
		if bank.Questions[i].Template == template {
			out = append(out, &bank.Questions[i])
		}
	}
	return out
}

// about returns the question a template wrote from one record, or fails.
func about(t *testing.T, bank *Bank, template, recordID string) *Question {
	t.Helper()
	for _, question := range questionsOf(bank, template) {
		if question.RecordIDs[0] == recordID {
			return question
		}
	}
	t.Fatalf("no %s question rests on %s", template, recordID)
	return nil
}

func optionEntities(question *Question) []string {
	var out []string
	for _, option := range question.Options {
		out = append(out, option.EntityID)
	}
	return out
}

func correctOption(question *Question) Option {
	for _, option := range question.Options {
		if option.ID == question.Answer {
			return option
		}
	}
	return Option{}
}
