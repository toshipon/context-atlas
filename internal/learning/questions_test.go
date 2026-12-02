package learning

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a question may rest on: a confirmed record whose evidence can be read now, about
// entities of which the same is true.
func TestEveryQuestionRestsOnConfirmedRecordsWithSufficientEvidence(t *testing.T) {
	index := world()
	graph := graphOf(t, index)
	bank := Generate(index, graph, testKey)
	if len(bank.Questions) == 0 {
		t.Fatal("no questions")
	}
	records := map[string]*core.Assertion{}
	for i := range index.Entities {
		records[index.Entities[i].ID] = &index.Entities[i].Assertion
	}
	for i := range index.Relationships {
		records[index.Relationships[i].ID] = &index.Relationships[i].Assertion
	}
	for i := range index.Claims {
		records[index.Claims[i].ID] = &index.Claims[i].Assertion
	}
	confirmed := func(id string) bool {
		record := records[id]
		return record != nil && (record.Status == core.ConfirmedFact || record.Status == core.ConfirmedDecision) &&
			core.ProvenanceOf(graph, record).EvidenceState == "sufficient"
	}
	seen := map[string]bool{}
	for i := range bank.Questions {
		question := &bank.Questions[i]
		if seen[question.ID] || !core.Valid(core.IDSchema, question.ID) {
			t.Errorf("%s: the ID is repeated or not an ID", question.ID)
		}
		seen[question.ID] = true
		if len(question.RecordIDs) == 0 || len(question.EvidenceIDs) == 0 || len(question.EntityIDs) == 0 || len(question.SourceRevisions) == 0 {
			t.Errorf("%s: records %v, evidence %v, entities %v, revisions %v", question.ID, question.RecordIDs, question.EvidenceIDs, question.EntityIDs, question.SourceRevisions)
		}
		cited := map[string]bool{}
		for _, id := range question.RecordIDs {
			if !confirmed(id) {
				t.Errorf("%s rests on %s, which is not confirmed with sufficient evidence", question.ID, id)
			}
			for _, evidenceID := range records[id].EvidenceIDs {
				cited[evidenceID] = true
			}
		}
		for _, id := range question.EntityIDs {
			if !confirmed(id) {
				t.Errorf("%s is about %s, which is not confirmed with sufficient evidence", question.ID, id)
			}
		}
		for _, id := range question.EvidenceIDs {
			if resolved := graph.Evidence(id); !cited[id] || resolved == nil || resolved.Availability != "available" {
				t.Errorf("%s cites %s, which its records do not cite or which cannot be read", question.ID, id)
			}
		}
		if question.Objective == "" || question.Matters == "" || question.Prompt == "" || question.Explanation == "" || question.Difficulty < 1 || question.Difficulty > 5 || question.Importance < 1 {
			t.Errorf("%s lacks an objective, why it matters, a prompt, an explanation, a difficulty of 1 to 5 or an importance", question.ID)
		}
		if !slices.Contains(Levels, question.Level) || len(question.Fingerprint) != 32 {
			t.Errorf("%s: level %q, fingerprint %q", question.ID, question.Level, question.Fingerprint)
		}
		ids := map[string]bool{}
		for _, option := range question.Options {
			if ids[option.ID] || option.Text == "" {
				t.Errorf("%s: option %q is repeated or empty", question.ID, option.ID)
			}
			ids[option.ID] = true
		}
		if !ids[question.Answer] {
			t.Errorf("%s: the answer %q is not one of its options", question.ID, question.Answer)
		}
		if question.Kind != KindMultipleChoice || len(question.Options) < 3 || len(question.Options) > 4 {
			t.Errorf("%s is %s with %d options", question.ID, question.Kind, len(question.Options))
		}
	}
}

// The spec's one hard rule for learning: what is unknown, inferred, proposed or disputed is
// never taught as a fact. Neither as a correct answer nor as a wrong one.
func TestNothingUnconfirmedReachesAQuestion(t *testing.T) {
	bank := bankOf(t, world())
	unconfirmed := []string{
		"risk:loss", "policy:dr", "rel:api-cache", "rel:risk-db", "rel:req-policy",
		"claim:cache-why", "claim:api-guess", "claim:queue-proposal", "claim:policy-minimum", "claim:risk-listed",
		"The risk is listed in the register.", "A mistaken delete would remove the data.", "Sets the minimum backup retention.",
		"No document says why the cache exists.", "The API is probably stateless.", "Replace the queue with a managed one.",
		"The policy requires 14 days of backups.", "Data loss", "Recovery policy",
	}
	for i := range bank.Questions {
		question := &bank.Questions[i]
		// Caveats name what is unknown or disputed about the entities of a question, by ID.
		// They are shown as such, after the answer.
		withoutCaveats := *question
		withoutCaveats.Caveats = nil
		text := jsonx.Stringify(withoutCaveats.JSON(), 0)
		for _, word := range unconfirmed {
			if strings.Contains(text, jsonx.Stringify(word, 0)) {
				t.Errorf("%s holds %q:\n%s", question.ID, word, text)
			}
		}
	}
	same(t, "what was not asked about", bank.NotAsked, NotAsked{Unknown: 1, Inference: 4, Proposal: 1, InsufficientEvidence: 2, UnconfirmedEntity: 2})
}

// ADR 0086: the templates that ask what a newcomer needs, and none of those that asked which
// entity a text belongs to, whether a record exists, or what words a comment says.
func TestTheTemplatesThatTeachAreAskedAndTheRetiredOnesAreNot(t *testing.T) {
	templates, levels := map[string]int{}, map[string]int{}
	for _, index := range []*core.Index{world(), reasonWorld(), commentWorld()} {
		bank := bankOf(t, index)
		for i := range bank.Questions {
			templates[bank.Questions[i].Template]++
			levels[bank.Questions[i].Level]++
		}
		// Ordered by level, then by ID: the order does not depend on how the index is ordered.
		for i := 1; i < len(bank.Questions); i++ {
			before, after := &bank.Questions[i-1], &bank.Questions[i]
			if slices.Index(Levels, before.Level) > slices.Index(Levels, after.Level) || (before.Level == after.Level && before.ID >= after.ID) {
				t.Errorf("%s comes before %s", before.ID, after.ID)
			}
		}
	}
	for _, template := range []string{"decision-context", "comment-reason", "conflict-subject", "proposal-change", "change-reaches", "connection"} {
		if templates[template] == 0 {
			t.Errorf("the template %s wrote nothing: %v", template, templates)
		}
	}
	for _, retired := range []string{"describe", "claim-subject", "claim-true-false", "edge-target", "edge-true-false", "decision-statement", "decision-reason", "comment-says", "impact-dependent"} {
		if templates[retired] > 0 {
			t.Errorf("the retired template %s still writes questions", retired)
		}
	}
	for _, level := range []string{LevelRelationships, LevelRationale, LevelImpact} {
		if levels[level] == 0 {
			t.Errorf("no question at the level %s: %v", level, levels)
		}
	}
}

func TestGenerationIsDeterministic(t *testing.T) {
	first := bankOf(t, world())
	shuffled := world()
	slices.Reverse(shuffled.Entities)
	slices.Reverse(shuffled.Relationships)
	slices.Reverse(shuffled.Claims)
	slices.Reverse(shuffled.Evidence)
	second := bankOf(t, shuffled)
	if a, b := jsonx.Stringify(first.JSON(), 0), jsonx.Stringify(second.JSON(), 0); a != b {
		t.Errorf("the same records in another order give other questions:\n%s\n%s", a, b)
	}
}

// "What does the API depend on?" The cache is an inferred dependency: it may be one. So it
// is not the answer, and it is not offered as a wrong answer either.
func TestWhatTheIndexMayHoldIsNotOfferedAsWrong(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	same(t, "the answer", correctOption(question).EntityID, "svc:db")
	same(t, "level", question.Level, LevelRelationships)
	if slices.Contains(optionEntities(question), "svc:cache") {
		t.Errorf("the inferred dependency is offered: %v", optionEntities(question))
	}
	// Nothing is said to be wrong about an entity that has something recorded as unknown.
	for i := range bank.Questions {
		question := &bank.Questions[i]
		if correctOption(question).EntityID != "svc:cache" && slices.Contains(optionEntities(question), "svc:cache") {
			t.Errorf("%s offers the cache as a wrong answer, and something about the cache is unknown", question.ID)
		}
	}
}

// A connection is asked about what a part does, never about where it is or why it is so.
func TestAConnectionIsAskedOfWhatAPartDoes(t *testing.T) {
	index := world()
	index.Entities = append(index.Entities, entity("dir:services", "component", "services", "A directory.", core.ConfirmedFact, "ev:api"))
	index.Relationships = append(index.Relationships,
		edge("rel:api-in-services", "part_of", "svc:api", "dir:services", core.ConfirmedFact, "ev:api"),
		edge("rel:api-cites-store", "references", "svc:api", "svc:store", core.ConfirmedFact, "ev:api"))
	for _, question := range questionsOf(bankOf(t, index), "connection") {
		switch question.RecordIDs[0] {
		case "rel:api-in-services", "rel:api-cites-store", "rel:db-decided", "rel:decision-justified":
			t.Errorf("%s asks about %s", question.ID, question.RecordIDs[0])
		}
	}
}

func TestImpactFollowsConfirmedRelationshipsOnly(t *testing.T) {
	bank := bankOf(t, world())
	var found *Question
	for _, question := range questionsOf(bank, "change-reaches") {
		if question.EntityIDs[0] == "svc:db" {
			found = question
		}
	}
	if found == nil {
		t.Fatal("no impact question about the database")
	}
	// The queue depends on the API, which depends on the database. The API is asked for: a change
	// goes on through it, and ends at the queue, which nothing depends on (ADR 0090).
	same(t, "the answer", correctOption(found).EntityID, "svc:api")
	same(t, "the chain", found.RecordIDs, []string{"rel:api-db"})
	same(t, "the entities on it", found.EntityIDs, []string{"svc:db", "svc:api"})
	for _, id := range optionEntities(found) {
		if id == "svc:queue" || id == "risk:loss" || id == "svc:cache" {
			t.Errorf("%s is offered as not depending on the database", id)
		}
	}
}

// What cites a part, or what it lies in, is not what a change to it reaches.
func TestAChangeIsNotFollowedAlongWhatCitesOrContains(t *testing.T) {
	index := world()
	index.Relationships = append(index.Relationships, edge("rel:search-cites-db", "references", "svc:search", "svc:db", core.ConfirmedFact, "ev:search"))
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if question.EntityIDs[0] == "svc:db" && correctOption(question).EntityID == "svc:search" {
			t.Errorf("%s says a change to the database reaches what only cites it", question.ID)
		}
	}
}

func fingerprints(bank *Bank) map[string]string {
	out := map[string]string{}
	for i := range bank.Questions {
		out[bank.Questions[i].ID] = bank.Questions[i].Fingerprint
	}
	return out
}

// The fingerprint is what tells a learner's progress that the ground under a question moved.
func TestAFingerprintChangesWithTheEvidenceAndNotWithTheRevision(t *testing.T) {
	before := bankOf(t, world())

	changed := world()
	for i := range changed.Evidence {
		if changed.Evidence[i].ID == "ev:edges" {
			changed.Evidence[i].ContentHash = "sha256:" + strings.Repeat("f", 64)
		}
	}
	after := bankOf(t, changed)
	was, is := fingerprints(before), fingerprints(after)
	moved := 0
	for i := range after.Questions {
		question := &after.Questions[i]
		cites := slices.Contains(question.EvidenceIDs, "ev:edges")
		if cites != (was[question.ID] != is[question.ID]) {
			t.Errorf("%s cites the changed evidence: %v; its fingerprint changed: %v", question.ID, cites, was[question.ID] != is[question.ID])
		}
		if cites {
			moved++
		}
	}
	if moved == 0 || moved == len(after.Questions) {
		t.Errorf("%d of %d questions cite the evidence that changed", moved, len(after.Questions))
	}

	// A new revision with the same text behind every locator: nothing a learner was asked changed.
	recommitted := world()
	for i := range recommitted.Evidence {
		recommitted.Evidence[i].Revision = "r2"
	}
	later := bankOf(t, recommitted)
	same(t, "fingerprints at a new revision", fingerprints(later), was)
	same(t, "the revision a question names", later.Questions[0].SourceRevisions, []SourceRevision{{SourceID: "src:repo", Revision: "r2"}})

	// Another project, or another machine: the fingerprints cannot be compared, by design.
	index := world()
	other := Generate(index, graphOf(t, index), strings.Repeat("ab", 32))
	for id, fingerprint := range fingerprints(other) {
		if fingerprint == was[id] {
			t.Errorf("%s has the same fingerprint under another key", id)
		}
	}
	if other.StoreID == before.StoreID || len(before.StoreID) != 16 {
		t.Errorf("store IDs %q and %q", before.StoreID, other.StoreID)
	}

	// An entity that has nothing to do with a question leaves its ID and its fingerprint alone.
	grown := world()
	grown.Evidence = append(grown.Evidence, evidence("ev:mail", "src:repo"))
	grown.Entities = append(grown.Entities, entity("svc:mail", "component", "Mailer", "Sends receipts.", core.ConfirmedFact, "ev:mail"))
	larger := fingerprints(bankOf(t, grown))
	for id, fingerprint := range was {
		if larger[id] != fingerprint {
			t.Errorf("%s changed when an unrelated entity was added", id)
		}
	}
}

// A question whose evidence can no longer be read is not asked: "currently sufficient".
func TestAQuestionIsWithdrawnWhenItsEvidenceCannotBeRead(t *testing.T) {
	if len(questionsOf(bankOf(t, world()), "decision-context")) != 2 {
		t.Fatal("the world does not ask why its two decisions were made to begin with")
	}
	for _, availability := range []string{"stale", "inaccessible"} {
		index := world()
		for i := range index.Evidence {
			if index.Evidence[i].ID == "ev:replicas" {
				index.Evidence[i].Availability = availability
			}
		}
		bank := bankOf(t, index)
		for i := range bank.Questions {
			if slices.Contains(bank.Questions[i].RecordIDs, "claim:replicas-context") || slices.Contains(bank.Questions[i].EntityIDs, "dec:replicas") {
				t.Errorf("%s still rests on records whose evidence is %s", bank.Questions[i].ID, availability)
			}
		}
		same(t, "counted", bank.NotAsked.InsufficientEvidence, 5)
	}
}

// What a learner is shown before answering gives nothing away.
func TestWhatALearnerSeesHoldsNoAnswer(t *testing.T) {
	bank := bankOf(t, world())
	for i := range bank.Questions {
		question := &bank.Questions[i]
		shown := question.LearnerJSON().(jsonx.Object)
		var keys []string
		for _, member := range shown {
			keys = append(keys, member.Key)
		}
		same(t, "keys", keys, []string{"id", "level", "kind", "objective", "prompt", "given", "options", "difficulty"})
		text := jsonx.Stringify(shown, 0)
		// An entity that is one of the options is shown, as every option is.
		offered := optionEntities(question)
		for _, id := range append(append([]string{}, question.RecordIDs...), question.EvidenceIDs...) {
			if !slices.Contains(offered, id) && strings.Contains(text, jsonx.Stringify(id, 0)) {
				t.Errorf("%s shows %s before it is answered", question.ID, id)
			}
		}
	}
	full := bank.Questions[0].JSON().(jsonx.Object)
	for _, key := range []string{"answer", "explanation", "matters", "importance", "entityIds", "recordIds", "evidenceIds", "sourceRevisions", "caveats", "fingerprint", "template"} {
		if !full.Has(key) {
			t.Errorf("the whole question lacks %s", key)
		}
	}
}

// What is unknown or disputed about the entities of a question travels with it.
func TestCaveatsNameWhatIsUnknownOrDisputedAboutTheEntities(t *testing.T) {
	index := world()
	index.Claims = append(index.Claims, claim("claim:db-size-dispute", core.Conflict, "One document says 50 GiB, another 100.", []string{"svc:db"}, "ev:db", "ev:engine"))
	bank := bankOf(t, index)
	question := about(t, bank, "connection", "rel:api-db")
	if !slices.Contains(question.Caveats, core.Gap{Kind: core.Conflict, RecordID: "claim:db-size-dispute"}) {
		t.Errorf("caveats: %v", question.Caveats)
	}
	same(t, "a question about something else", len(about(t, bank, "connection", "rel:billing-store").Caveats), 0)
}

// Each rule that keeps an entity from being offered as a wrong answer, one at a time. Without
// the record that is added, the object store is offered.
func TestWhyAnEntityIsNotOfferedAsAWrongAnswer(t *testing.T) {
	offered := func(index *core.Index, template, recordID string) []string {
		return optionEntities(about(t, bankOf(t, index), template, recordID))
	}
	if !slices.Contains(offered(world(), "connection", "rel:api-db"), "svc:store") {
		t.Fatal("the object store is not offered to begin with, so the cases below show nothing")
	}
	for name, add := range map[string]func(*core.Index){
		"the index holds, confirmed, an edge of the type to it": func(index *core.Index) {
			index.Relationships = append(index.Relationships, edge("rel:api-store", "depends_on", "svc:api", "svc:store", core.ConfirmedFact, "ev:edges"))
		},
		"an inferred edge of another type ties the two": func(index *core.Index) {
			index.Relationships = append(index.Relationships, edge("rel:store-api", "references", "svc:store", "svc:api", core.Inference, "ev:edges"))
		},
		"a proposal is about the two together": func(index *core.Index) {
			index.Claims = append(index.Claims, claim("claim:move", core.Proposal, "Move uploads through the API.", []string{"svc:api", "svc:store"}, "ev:api"))
		},
		"something about it is recorded as unknown": func(index *core.Index) {
			index.Claims = append(index.Claims, claim("claim:store-unknown", core.Unknown, "What reads the store was not analysed.", []string{"svc:store"}))
		},
	} {
		index := world()
		add(index)
		if slices.Contains(offered(index, "connection", "rel:api-db"), "svc:store") {
			t.Errorf("the object store is offered as a wrong answer although %s", name)
		}
	}

	// Something unknown about the entity asked about: nothing is said not to be connected to it.
	index := world()
	index.Claims = append(index.Claims, claim("claim:api-unknown", core.Unknown, "What the API calls was not analysed.", []string{"svc:api"}))
	for _, question := range questionsOf(bankOf(t, index), "connection") {
		if question.RecordIDs[0] == "rel:api-db" {
			t.Error("a question is asked about the connections of an entity whose connections may not be known")
		}
	}

	// Impact: what may depend on an entity, by a record of any standing, is not offered as
	// something that does not.
	// When too few are left to ask with, nothing is asked, and nothing is offered.
	impactOn := func(index *core.Index) []string {
		for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
			if question.EntityIDs[0] == "svc:db" {
				return optionEntities(question)
			}
		}
		return nil
	}
	if !slices.Contains(impactOn(world()), "svc:store") {
		t.Fatal("the object store is not offered to begin with")
	}
	inferred := world()
	inferred.Relationships = append(inferred.Relationships, edge("rel:store-db", "depends_on", "svc:store", "svc:db", core.Inference, "ev:edges"))
	if slices.Contains(impactOn(inferred), "svc:store") {
		t.Error("an entity with an inferred dependency on the database is offered as not depending on it")
	}
	further := world()
	further.Relationships = append(further.Relationships, edge("rel:store-queue", "references", "svc:store", "svc:queue", core.Proposal, "ev:edges"))
	if slices.Contains(impactOn(further), "svc:store") {
		t.Error("an entity that may reach the database through others is offered as not depending on it")
	}
}

// A record that cites two documents stays checkable when one of them goes out of reach. The
// question then cites the one that can be read, and is no longer the question it was.
func TestAQuestionCitesOnlyEvidenceThatCanBeReadNow(t *testing.T) {
	twice := func(availability string) *Question {
		index := world()
		for i := range index.Relationships {
			if index.Relationships[i].ID == "rel:billing-store" {
				index.Relationships[i].EvidenceIDs = []string{"ev:wire", "ev:store"}
			}
		}
		for i := range index.Evidence {
			if index.Evidence[i].ID == "ev:wire" {
				index.Evidence[i].Availability = availability
			}
		}
		return about(t, bankOf(t, index), "connection", "rel:billing-store")
	}
	both, one := twice("available"), twice("stale")
	same(t, "with both readable", both.EvidenceIDs, []string{"ev:wire", "ev:store"})
	same(t, "with one stale", one.EvidenceIDs, []string{"ev:store"})
	if both.Fingerprint == one.Fingerprint {
		t.Error("the fingerprint is the same although part of the evidence can no longer be read")
	}
}

// small is an index of confirmed entities named a, b, c and so on, each with its own evidence.
func small(names ...string) *core.Index {
	index := &core.Index{Sources: []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"}}}
	for _, name := range names {
		index.Evidence = append(index.Evidence, evidence("ev:"+name, "src:repo"))
		index.Entities = append(index.Entities, entity(name, "component", "Part "+name, "What only "+name+" does.", core.ConfirmedFact, "ev:"+name))
	}
	return index
}

// "Nothing depends on this" must not be read from "nobody looked" (ADR 0007).
func TestImpactIsNotAskedAboutAnEntityWithSomethingUnknown(t *testing.T) {
	index := world()
	index.Claims = append(index.Claims, claim("claim:db-unknown", core.Unknown, "What reads the database was not analysed.", []string{"svc:db"}))
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if question.EntityIDs[0] == "svc:db" {
			t.Errorf("%s asks what depends on the database, and that is recorded as not known", question.ID)
		}
	}
}

// A question is the same question for a learner as long as what it rests on is the same.
// Something else that comes to depend on the entity does not change which dependent is asked
// for, unless it is the one asked for now.
func TestAnImpactQuestionStaysWhenAnotherDependentAppears(t *testing.T) {
	// Each dependent of the hub is depended on in turn, by root: a change goes on through it.
	index := small("hub", "a", "b", "c", "d", "x", "y", "z", "root", "top")
	index.Relationships = append(index.Relationships, edge("rel:top-root", "depends_on", "top", "root", core.ConfirmedFact, "ev:top"))
	for _, name := range []string{"a", "b", "c", "d"} {
		index.Relationships = append(index.Relationships, edge("rel:"+name, "depends_on", name, "hub", core.ConfirmedFact, "ev:"+name),
			edge("rel:root-"+name, "depends_on", "root", name, core.ConfirmedFact, "ev:root"))
	}
	// x, y and z are parts too, connected to each other and not to the hub.
	index.Relationships = append(index.Relationships,
		edge("rel:x", "depends_on", "x", "y", core.ConfirmedFact, "ev:x"), edge("rel:y", "depends_on", "y", "z", core.ConfirmedFact, "ev:y"))
	impactOnHub := func(index *core.Index) *Question {
		for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
			if question.EntityIDs[0] == "hub" {
				return question
			}
		}
		t.Fatal("no impact question about the hub")
		return nil
	}
	before := impactOnHub(index)
	kept := 0
	for _, name := range []string{"e", "f", "g", "h", "i", "j"} {
		grown := small("hub", "a", "b", "c", "d", "x", "y", "z", "root", "top", name)
		grown.Relationships = append(append([]core.Relationship{}, index.Relationships...), edge("rel:"+name, "depends_on", name, "hub", core.ConfirmedFact, "ev:"+name),
			edge("rel:root-"+name, "depends_on", "root", name, core.ConfirmedFact, "ev:root"))
		after := impactOnHub(grown)
		if after.EntityIDs[1] == name {
			continue
		}
		kept++
		if after.Fingerprint != before.Fingerprint || after.EntityIDs[1] != before.EntityIDs[1] {
			t.Errorf("with %s depending on the hub too, the question asks for %s instead of %s", name, after.EntityIDs[1], before.EntityIDs[1])
		}
	}
	if kept < 3 {
		t.Errorf("the new dependent was the one asked for %d times of 6", 6-kept)
	}
}

// Two parts of one name, as a module in two environments, are one question, and an option never
// reads like another.
func TestTheSameThingIsNotAskedTwice(t *testing.T) {
	index := small("dev/app", "prod/app", "dev/db", "prod/db", "dev/ui", "prod/ui", "x", "y", "z")
	for i := range index.Entities {
		index.Entities[i].Name = strings.TrimPrefix(strings.TrimPrefix(index.Entities[i].ID, "dev/"), "prod/")
	}
	index.Relationships = append(index.Relationships,
		edge("rel:dev", "depends_on", "dev/app", "dev/db", core.ConfirmedFact, "ev:dev/app"),
		edge("rel:prod", "depends_on", "prod/app", "prod/db", core.ConfirmedFact, "ev:prod/app"),
		edge("rel:dev-ui", "depends_on", "dev/ui", "dev/app", core.ConfirmedFact, "ev:dev/ui"),
		edge("rel:prod-ui", "depends_on", "prod/ui", "prod/app", core.ConfirmedFact, "ev:prod/ui"),
		edge("rel:x", "depends_on", "x", "y", core.ConfirmedFact, "ev:x"), edge("rel:y", "depends_on", "y", "z", core.ConfirmedFact, "ev:y"))
	asked := 0
	for _, question := range questionsOf(bankOf(t, index), "connection") {
		names := map[string]bool{}
		for _, option := range question.Options {
			if names[option.Text] {
				t.Errorf("%s offers %q twice", question.ID, option.Text)
			}
			names[option.Text] = true
		}
		if question.Given[0].Text == "app" {
			asked++
		}
	}
	same(t, "questions about what the app connects to", asked, 1)
}

// The rule has no exception: where something about an entity is recorded as unknown, no
// question says what is not so about it.
func TestNothingIsDeniedAboutAnEntityWithSomethingUnknown(t *testing.T) {
	index := world()
	index.Claims = append(index.Claims, claim("claim:store-context", core.Unknown, "Why the store was split off is not recorded.", []string{"svc:store"}))
	bank := bankOf(t, index)
	for i := range bank.Questions {
		question := &bank.Questions[i]
		if slices.Contains(optionEntities(question), "svc:store") && correctOption(question).EntityID != "svc:store" {
			t.Errorf("%s offers the store as a wrong answer", question.ID)
		}
	}
}

// ADR 0024, ADR 0086. Why something is as it is, as a comment next to it says, is asked about
// as what the comment says, never as whether it is so: the comment is an inference, and its text
// is what can be checked against the evidence. Only a comment that gives a reason is asked.
func commentWorld() *core.Index {
	index := world()
	index.Evidence = append(index.Evidence,
		evidence("ev:c-db", "src:repo"), evidence("ev:c-api", "src:repo"), evidence("ev:c-queue", "src:repo"),
		evidence("ev:c-store", "src:repo"), evidence("ev:c-lost", "src:wiki"), evidence("ev:c-line", "src:repo"), evidence("ev:c-name", "src:repo"))
	extractor := core.Asserter{Kind: "extractor", ID: "terraform"}
	comment := func(id, subject, statement, evidenceID string) core.Claim {
		c := claim(id, core.Inference, statement, []string{subject}, evidenceID)
		c.AssertedBy = extractor
		return c
	}
	index.Claims = append(index.Claims,
		comment("claim:svc:db/comment", "svc:db", "A comment on Database says: 監査要件により 1 年間保持する (WI #4310)。", "ev:c-db"),
		comment("claim:svc:api/comment", "svc:api", "A comment on API says: Keep the timeout short because the gateway retries.", "ev:c-api"),
		comment("claim:svc:queue/comment", "svc:queue", "A comment on Queue says: One consumer only, to keep the order of jobs.", "ev:c-queue"),
		comment("claim:svc:store/comment", "svc:store", "A comment on Object store is not repeated here: it stands on a value that is withheld.", "ev:c-store"),
		comment("claim:svc:cache/comment", "svc:cache", "A comment on Cache says: Its source can no longer be read, so it is kept.", "ev:c-lost"),
		comment("claim:svc:search/comment", "svc:search", "A comment on Search says: ---------- Search (Encryption KeyVault) ----------", "ev:c-line"),
		comment("claim:svc:billing/comment", "svc:billing", "A comment on Billing says: Billing service of the platform", "ev:c-name"),
	)
	return index
}

func TestWhyAThingIsAsItIsIsAskedFromACommentThatGivesAReason(t *testing.T) {
	bank := bankOf(t, commentWorld())
	about := map[string]*Question{}
	for _, question := range questionsOf(bank, "comment-reason") {
		about[question.EntityIDs[0]] = question
	}
	// A comment whose text is withheld, whose source cannot be read, or that gives no reason is
	// not asked about.
	same(t, "the entities whose comment is asked about", len(about), 3)
	question, ok := about["svc:db"]
	if !ok {
		t.Fatalf("no question about the comment on the database: %v", about)
	}
	same(t, "level", question.Level, LevelRationale)
	same(t, "what it rests on", question.RecordIDs, []string{"claim:svc:db/comment"})
	same(t, "its evidence", question.EvidenceIDs, []string{"ev:c-db"})
	same(t, "where it is", question.Given[1], Given{Label: "In", Text: "docs/c-db.md"})
	texts := map[string]bool{}
	for _, option := range question.Options {
		texts[option.Text] = true
		// The options are what the comments say, without the words that name what they are on.
		if strings.HasPrefix(option.Text, "A comment on") {
			t.Errorf("an option names its entity: %q", option.Text)
		}
	}
	same(t, "the right answer", correctOption(question).Text, "監査要件により 1 年間保持する (WI #4310)。")
	for _, never := range []string{"Its source can no longer be read, so it is kept.", "---------- Search (Encryption KeyVault) ----------", "Billing service of the platform"} {
		if texts[never] {
			t.Errorf("%q is offered", never)
		}
	}
	if !strings.HasPrefix(question.Prompt, "Why is this as it is?") {
		t.Errorf("the prompt: %q", question.Prompt)
	}
	// It says that a comment is not a confirmed fact.
	if !strings.Contains(question.Explanation, "not as a confirmed fact") {
		t.Errorf("the explanation: %q", question.Explanation)
	}
	// Nothing else is written from a comment.
	for _, other := range bank.Questions {
		if other.Template != "comment-reason" && slices.ContainsFunc(other.RecordIDs, func(id string) bool { return strings.HasSuffix(id, "/comment") }) {
			t.Errorf("%s rests on a comment", other.ID)
		}
	}
}

// The rule of ADR 0012 holds with comments in the index: a question rests on confirmed records,
// but for one that asks the reason a comment gives, which rests on that comment alone.
func TestOnlyAQuestionAboutACommentRestsOnAnInference(t *testing.T) {
	index := commentWorld()
	graph := graphOf(t, index)
	statuses := map[string]string{}
	for i := range index.Entities {
		statuses[index.Entities[i].ID] = index.Entities[i].Status
	}
	for i := range index.Relationships {
		statuses[index.Relationships[i].ID] = index.Relationships[i].Status
	}
	for i := range index.Claims {
		statuses[index.Claims[i].ID] = index.Claims[i].Status
	}
	comments := 0
	for _, question := range Generate(index, graph, testKey).Questions {
		for _, id := range question.RecordIDs {
			status := statuses[id]
			switch {
			case question.Template == "comment-reason":
				comments++
				if status != core.Inference || !strings.HasSuffix(id, "/comment") || len(question.RecordIDs) != 1 {
					t.Errorf("%s rests on %s (%s)", question.ID, id, status)
				}
			case status != core.ConfirmedFact && status != core.ConfirmedDecision:
				t.Errorf("%s rests on %s, which is %s", question.ID, id, status)
			}
		}
	}
	if comments == 0 {
		t.Error("no question about a comment")
	}
}

// What a change reaches is asked of parts of the kind of the one that changes: a module reached
// by a resource it is made of says only where the resource is (ADR 0086).
func TestAChangeIsAskedForWhatItReachesOfItsOwnKind(t *testing.T) {
	index := world()
	index.Entities = append(index.Entities, entity("res:disk", "resource", "disk", "The disk of the database.", core.ConfirmedFact, "ev:db"))
	index.Relationships = append(index.Relationships, edge("rel:db-disk", "depends_on", "svc:db", "res:disk", core.ConfirmedFact, "ev:db"))
	graph := graphOf(t, index)
	bank := Generate(index, graph, testKey)
	asked := 0
	for _, question := range questionsOf(bank, "change-reaches") {
		target, reached := graph.Entity(question.EntityIDs[0]), graph.Entity(correctOption(question).EntityID)
		if target.Type != reached.Type {
			t.Errorf("%s asks what a change to %s (%s) reaches, and answers %s (%s)", question.ID, target.ID, target.Type, reached.ID, reached.Type)
		}
		if target.ID == "res:disk" || target.ID == "dec:retention" {
			asked++
		}
	}
	same(t, "questions about what a change to the disk or the decision reaches", asked, 0)
}

// One part reached by a change to many others is the answer of two such questions at most: the
// same answer again and again teaches to guess it (ADR 0086).
func TestOnePartIsTheAnswerOfFewQuestionsOfImpact(t *testing.T) {
	index := small("top", "m1", "m2", "m3", "m4", "l1", "l2", "l3", "l4", "x", "y", "z", "above", "sky")
	index.Relationships = append(index.Relationships, edge("rel:above", "depends_on", "above", "top", core.ConfirmedFact, "ev:above"),
		edge("rel:sky", "depends_on", "sky", "above", core.ConfirmedFact, "ev:sky"))
	for _, n := range []string{"1", "2", "3", "4"} {
		index.Relationships = append(index.Relationships,
			edge("rel:top-m"+n, "depends_on", "top", "m"+n, core.ConfirmedFact, "ev:top"),
			edge("rel:m-l"+n, "depends_on", "m"+n, "l"+n, core.ConfirmedFact, "ev:m"+n))
	}
	index.Relationships = append(index.Relationships,
		edge("rel:x", "depends_on", "x", "y", core.ConfirmedFact, "ev:x"), edge("rel:y", "depends_on", "y", "z", core.ConfirmedFact, "ev:y"))
	answered := 0
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if correctOption(question).EntityID == "top" {
			answered++
		}
	}
	same(t, "questions of impact whose answer is top", answered, maxSameAnswer)
}

// A connection is asked from a part others depend on: reports, which nothing depends on, as a
// test or a tool, is not asked what it connects to (ADR 0090).
func TestAConnectionIsAskedFromWhatOthersDependOn(t *testing.T) {
	asked := map[string]bool{}
	for _, question := range questionsOf(bankOf(t, world()), "connection") {
		asked[question.EntityIDs[0]] = true
	}
	if asked["svc:reports"] || !asked["svc:billing"] {
		t.Errorf("connections asked from: %v", asked)
	}
}

// Of parts a change goes on through, the one two steps away is asked for before a neighbour.
func TestTwoStepsAwayIsAskedBeforeANeighbour(t *testing.T) {
	index := small("base", "mid", "top", "user", "fan", "x", "y", "z")
	index.Relationships = append(index.Relationships,
		edge("rel:fan", "depends_on", "fan", "user", core.ConfirmedFact, "ev:fan"),
		edge("rel:mid", "depends_on", "mid", "base", core.ConfirmedFact, "ev:mid"),
		edge("rel:top", "depends_on", "top", "mid", core.ConfirmedFact, "ev:top"),
		edge("rel:user", "depends_on", "user", "top", core.ConfirmedFact, "ev:user"),
		edge("rel:x", "depends_on", "x", "y", core.ConfirmedFact, "ev:x"), edge("rel:y", "depends_on", "y", "z", core.ConfirmedFact, "ev:y"))
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if question.EntityIDs[0] == "base" {
			same(t, "the answer", correctOption(question).EntityID, "top")
			same(t, "difficulty", question.Difficulty, 4)
			return
		}
	}
	t.Fatal("no question about base")
}

// A helper of tests, which only parts that nothing depends on use, is not what a change is asked
// to reach: the gate turns it away (ADR 0090).
func TestAHelperOfTestsIsNotWhatAChangeReaches(t *testing.T) {
	index := small("lib", "helper", "t1", "t2", "app", "main", "launcher", "x", "y", "z")
	index.Relationships = append(index.Relationships,
		edge("rel:helper", "depends_on", "helper", "lib", core.ConfirmedFact, "ev:helper"),
		edge("rel:t1", "depends_on", "t1", "helper", core.ConfirmedFact, "ev:t1"),
		edge("rel:t2", "depends_on", "t2", "helper", core.ConfirmedFact, "ev:t2"),
		edge("rel:x", "depends_on", "x", "y", core.ConfirmedFact, "ev:x"), edge("rel:y", "depends_on", "y", "z", core.ConfirmedFact, "ev:y"))
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if correctOption(question).EntityID == "helper" {
			t.Errorf("%s asks for the helper of tests", question.ID)
		}
	}
	// With a part a change goes on through, that part is asked for.
	index.Relationships = append(index.Relationships,
		edge("rel:app", "depends_on", "app", "lib", core.ConfirmedFact, "ev:app"),
		edge("rel:main", "depends_on", "main", "app", core.ConfirmedFact, "ev:main"),
		edge("rel:launcher", "depends_on", "launcher", "main", core.ConfirmedFact, "ev:launcher"))
	found := false
	for _, question := range questionsOf(bankOf(t, index), "change-reaches") {
		if question.EntityIDs[0] == "lib" {
			found = true
			same(t, "the answer", correctOption(question).EntityID, "app")
		}
	}
	if !found {
		t.Error("nothing asks what a change to lib reaches")
	}
}
