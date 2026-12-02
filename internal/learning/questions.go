// Package learning is the learning engine: the questions a project can be asked about, and what
// a learner's answers say about what they know.
//
// Questions are written from the index by fixed rules, with no model. A question rests only on
// records that are confirmed and whose evidence can be read now, so what is unknown, inferred,
// proposed or disputed is never taught as a fact: not as a right answer, and not as a wrong one
// (ADR 0012). Questions are learning content and a learner's answers are learner state; neither
// is part of the knowledge index (ADR 0004).
//
// Like core, this package reads no file, opens no connection and asks no clock.
package learning

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// The four levels a project is learned at, in the order they build on each other.
const (
	LevelRecognition   = "recognition"
	LevelRelationships = "relationships"
	LevelRationale     = "rationale"
	LevelImpact        = "impact"
)

// Levels lists every level, lowest first.
var Levels = []string{LevelRecognition, LevelRelationships, LevelRationale, LevelImpact}

// The kinds of question. Free text with a rubric and scenarios need a model to grade them, and
// a model is a transmission; they are not written here (ADR 0012). No question of true or false
// is written any more: each asked whether a record exists, not what it means (ADR 0086). A
// learner's file may still name the kind.
const (
	KindMultipleChoice = "multiple_choice"
	KindTrueFalse      = "true_false"
)

// The relationship types that say why something is the way it is. A confirmed edge of one of
// them is a recorded rationale; every other edge is asked about as a connection.
var rationaleTypes = map[string]bool{"decided_by": true, "justified_by": true, "satisfies": true, "constrained_by": true}

const (
	// Wrong answers offered next to the right one, at most and at least.
	maxDistractors = 3
	minDistractors = 2
	// Candidates looked at for one question. A question that finds too few within it is not
	// written.
	maxCandidates = 200
	// Questions of what a change reaches that may have one entity as their answer.
	maxSameAnswer = 2
	// Entities one walk for impact may visit. A walk that would visit more cannot say what
	// does not depend on an entity, so no question is written from it.
	maxReach = 2000
)

// Given is one thing a question shows: a description, a statement or an entity.
type Given struct {
	// The generator's word for what this is.
	Label string
	// Text of a record. It is data from a source, never the generator's words.
	Text string
	// Set when what is shown is an entity.
	EntityID string
}

// Option is one answer a learner can choose.
type Option struct {
	ID   string
	Text string
	// Set when the option is an entity.
	EntityID string
}

// SourceRevision is the revision of a source that the evidence of a question was captured at.
type SourceRevision struct {
	SourceID string
	Revision string
}

// Question is one question about a project, with everything needed to check its answer.
type Question struct {
	ID string
	// One of Levels.
	Level string
	// KindMultipleChoice or KindTrueFalse.
	Kind string
	// The rule that wrote the question.
	Template string
	// What a learner who answers it can do: the learning objective, shown above the prompt. The
	// generator's words (ADR 0086).
	Objective string
	// Why that matters to someone new to the project, shown after the answer. The generator's words.
	Matters string
	// How much what it asks about matters to a newcomer: the most important is asked first within
	// a template (ADR 0086). Worked out from the records, never calibrated against learners.
	Importance int
	// The question. The generator's words: text of a record is in Given and Options only.
	Prompt  string
	Given   []Given
	Options []Option
	// The ID of the right option.
	Answer string
	// Why the answer is right, in the generator's words. The records say the rest.
	Explanation string
	// The entities the answer is about, the one asked about first. Wrong options are not listed.
	EntityIDs []string
	// The confirmed records the answer rests on.
	RecordIDs []string
	// The evidence of those records that can be read now.
	EvidenceIDs []string
	// The directories of the documents that evidence is in, `.` for the root of a source: what
	// a learner who asks about one part of a project is asked (ADR 0064).
	Areas []string
	// 1 to 5, from the rules that wrote the question. Not calibrated against learners.
	Difficulty      int
	SourceRevisions []SourceRevision
	// What is recorded as unknown or disputed about the entities of the question.
	Caveats []core.Gap
	// Changes when a record the answer rests on changes, or the text behind its evidence.
	// It is keyed, so that it says nothing about that text to someone without the key.
	Fingerprint string
}

// NotAsked counts the records no question was written from, by why.
type NotAsked struct {
	// By status: a record that is not confirmed is not a fact to teach.
	Unknown, Conflict, Inference, Proposal int
	// Confirmed, and too little of the evidence can be read now.
	InsufficientEvidence int
	// Confirmed, and about an entity that is not.
	UnconfirmedEntity int
}

// JSON returns the counts as a JSON object.
func (n NotAsked) JSON() any {
	return jsonx.Object{
		{Key: "unknown", Value: n.Unknown},
		{Key: "conflict", Value: n.Conflict},
		{Key: "inference", Value: n.Inference},
		{Key: "proposal", Value: n.Proposal},
		{Key: "insufficientEvidence", Value: n.InsufficientEvidence},
		{Key: "unconfirmedEntity", Value: n.UnconfirmedEntity},
	}
}

// Bank is the questions an index gives, ordered by level and then by ID.
type Bank struct {
	// Names the place a learner's progress on these questions is kept. Derived from the key.
	StoreID   string
	Questions []Question
	// How many questions the index gives. More than Questions holds when the bank was limited.
	Total    int
	NotAsked NotAsked
	byID     map[string]int
}

// Question returns the question with the ID, or nil.
func (b *Bank) Question(id string) *Question {
	if position, found := b.byID[id]; found {
		return &b.Questions[position]
	}
	return nil
}

// JSON returns the bank as a JSON object, with the answers.
func (b *Bank) JSON() any {
	questions := make([]any, len(b.Questions))
	for i := range b.Questions {
		questions[i] = b.Questions[i].JSON()
	}
	return jsonx.Object{
		{Key: "storeId", Value: b.StoreID},
		{Key: "total", Value: b.Total},
		{Key: "questions", Value: questions},
		{Key: "notAsked", Value: b.NotAsked.JSON()},
	}
}

func stringsJSON(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func (q *Question) shown() jsonx.Object {
	given := make([]any, len(q.Given))
	for i, item := range q.Given {
		object := jsonx.Object{{Key: "label", Value: item.Label}, {Key: "text", Value: item.Text}}
		if item.EntityID != "" {
			object = append(object, jsonx.Member{Key: "entityId", Value: item.EntityID})
		}
		given[i] = object
	}
	options := make([]any, len(q.Options))
	for i, option := range q.Options {
		object := jsonx.Object{{Key: "id", Value: option.ID}, {Key: "text", Value: option.Text}}
		if option.EntityID != "" {
			object = append(object, jsonx.Member{Key: "entityId", Value: option.EntityID})
		}
		options[i] = object
	}
	return jsonx.Object{
		{Key: "id", Value: q.ID},
		{Key: "level", Value: q.Level},
		{Key: "kind", Value: q.Kind},
		{Key: "objective", Value: q.Objective},
		{Key: "prompt", Value: q.Prompt},
		{Key: "given", Value: given},
		{Key: "options", Value: options},
		{Key: "difficulty", Value: q.Difficulty},
	}
}

// LearnerJSON returns what a learner is shown before answering: the question and its options,
// and nothing that gives the answer away.
func (q *Question) LearnerJSON() any { return q.shown() }

// JSON returns the whole question, with its answer and what the answer rests on.
func (q *Question) JSON() any {
	revisions := make([]any, len(q.SourceRevisions))
	for i, revision := range q.SourceRevisions {
		revisions[i] = jsonx.Object{{Key: "sourceId", Value: revision.SourceID}, {Key: "revision", Value: revision.Revision}}
	}
	caveats := make([]any, len(q.Caveats))
	for i, caveat := range q.Caveats {
		caveats[i] = caveat.JSON()
	}
	return append(q.shown(),
		jsonx.Member{Key: "template", Value: q.Template},
		jsonx.Member{Key: "areas", Value: stringsJSON(q.Areas)},
		jsonx.Member{Key: "answer", Value: q.Answer},
		jsonx.Member{Key: "explanation", Value: q.Explanation},
		jsonx.Member{Key: "matters", Value: q.Matters},
		jsonx.Member{Key: "importance", Value: q.Importance},
		jsonx.Member{Key: "entityIds", Value: stringsJSON(q.EntityIDs)},
		jsonx.Member{Key: "recordIds", Value: stringsJSON(q.RecordIDs)},
		jsonx.Member{Key: "evidenceIds", Value: stringsJSON(q.EvidenceIDs)},
		jsonx.Member{Key: "sourceRevisions", Value: revisions},
		jsonx.Member{Key: "caveats", Value: caveats},
		jsonx.Member{Key: "fingerprint", Value: q.Fingerprint},
	)
}

// ---------------------------------------------------------------------------------------------
// Choosing without chance
// ---------------------------------------------------------------------------------------------

// digest is the SHA-256 of some parts, each ended so that no two lists of parts run together
// into the same bytes.
func digest(parts ...string) [sha256.Size]byte {
	hash := sha256.New()
	for _, part := range parts {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	var out [sha256.Size]byte
	hash.Sum(out[:0])
	return out
}

func hexOf(parts ...string) string {
	sum := digest(parts...)
	return hex.EncodeToString(sum[:])
}

// placeOf turns a seed into a place among n things. The same seed gives the same place, and
// that is all the "choice" there is: nothing here is random.
func placeOf(n int, seed ...string) int {
	sum := digest(seed...)
	return int(binary.BigEndian.Uint64(sum[:8]) % uint64(n))
}

// StoreID names the place where a learner's progress on a project's questions is kept. It is
// derived from the key, and says nothing about it.
func StoreID(key string) string { return hexOf("context-atlas learning store", key)[:16] }

// ---------------------------------------------------------------------------------------------
// Generation
// ---------------------------------------------------------------------------------------------

type generator struct {
	graph *core.Graph
	key   string
	// The records a question may rest on, each ordered by ID.
	entities      []*core.Entity
	relationships []*core.Relationship
	claims        []*core.Claim
	usable        map[string]bool
	// Usable entities by their kind: the core type they are or extend, or their own type.
	byKind map[string][]*core.Entity
	// The core type of each entity whose type is or extends one.
	coreOf map[string]string
	// How much each usable entity matters to a newcomer (ADR 0086, decision 3).
	importance map[string]int
	// Usable entities that a usable `part_of` edge says something lies in.
	holds map[string]bool
	// Entities that have something recorded as unknown. Nothing is said to be not so about
	// them: "not recorded" may be "not looked at".
	unknownAbout map[string]bool
	// Pairs of entities that a record which is not usable ties together, in either order.
	inDoubt map[[2]string]bool
	// Edges of every status: type, then from, then to.
	edges map[string]map[string]map[string]bool
	// Edges of every status that end at an entity.
	incoming map[string][]*core.Relationship
	// Usable edges that end at an entity and say what it does, not where it is or what cites it.
	dependents map[string][]*core.Relationship
	// Statements of claims of every status, by subject.
	statements map[string]map[string]bool
	// Unknown and disputed records, by an entity they are about.
	caveats map[string][]core.Gap
	// Pairs of entities that any record of any standing ties together: an edge between them, or
	// a claim about both. One is never offered as a wrong answer about the other.
	tied map[[2]string]bool
	// Entities of the core type decision.
	decisions map[string]bool
	// Usable claims of a decision that state its context, by the decision.
	contexts map[string]*core.Claim
	// Usable claims of `confirmed_decision` about one decision alone, by the decision.
	decided map[string]*core.Claim
	// Usable claims of `confirmed_decision` about a decision and something else, by the decision.
	decidedAbout map[string][]*core.Claim
	// Of a decision record that is proposed and can be read: the confirmed claim that states its
	// context, and the claim of the status `proposal` that states what it proposes (ADR 0097).
	proposedContexts, proposedStatements map[string]*core.Claim
	// The reason each decision record with a context gives, confirmed or proposed (ADR 0097,
	// decision 1). A record whose context has no sentence that tells it apart has none.
	reasons map[string][]string
	// Claims that report a comment of a source that gives a reason, about a usable entity, whose
	// evidence can be read (ADR 0024, ADR 0086).
	comments  []*core.Claim
	questions []Question
	// How many usable entities of a kind have each word in their name (wordsOf), by the kind.
	nameWords map[string]map[string]int
	// How many questions of what a change reaches have an entity of each name as their answer.
	reachedBy map[string]int
	// What each question asks, in the words a learner reads but where it is written: the same
	// thing is not asked twice, as of a module of one name in two environments.
	seen map[string]bool
}

// kindOf is what an entity is, for the options of a question: the core type it is or extends,
// such as a resource or a component, or its own type when it extends none.
func (g *generator) kindOf(entity *core.Entity) string {
	if kind := g.coreOf[entity.ID]; kind != "" {
		return kind
	}
	return entity.Type
}

// What an extractor writes when it reports the text of a comment next to what it is on:
// "A comment on <name> says: <text>". Such a claim is an inference: someone wrote it, and no
// source confirms it. What can be checked is the text, against the evidence.
const (
	commentOpening = "A comment on "
	commentSays    = " says: "
)

// commentText returns the text a claim reports a comment to say, when the claim is such a
// report: an inference of an extractor in the words above.
func commentText(claim *core.Claim) (string, bool) {
	if claim.Status != core.Inference || claim.AssertedBy.Kind != "extractor" || !strings.HasPrefix(claim.Statement, commentOpening) {
		return "", false
	}
	_, text, found := strings.Cut(claim.Statement, commentSays)
	if !found || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

func pair(a, b string) [2]string {
	if jstext.Less(b, a) {
		a, b = b, a
	}
	return [2]string{a, b}
}

// Relationships that say where something is or what cites it: they tell a newcomer nothing of
// what a part does, so nothing is asked from them and a change is not followed along them.
var placeTypes = map[string]bool{"part_of": true, "references": true}

// Generate writes every question an index gives. The key makes the fingerprints; a learner's
// progress can be compared only with questions written with the same key.
func Generate(index *core.Index, graph *core.Graph, key string) *Bank {
	g := &generator{
		graph: graph, key: key,
		usable: map[string]bool{}, byKind: map[string][]*core.Entity{}, coreOf: map[string]string{}, importance: map[string]int{}, holds: map[string]bool{},
		unknownAbout: map[string]bool{}, inDoubt: map[[2]string]bool{}, edges: map[string]map[string]map[string]bool{},
		incoming: map[string][]*core.Relationship{}, dependents: map[string][]*core.Relationship{},
		statements: map[string]map[string]bool{}, caveats: map[string][]core.Gap{},
		tied: map[[2]string]bool{}, decisions: map[string]bool{}, contexts: map[string]*core.Claim{}, decided: map[string]*core.Claim{},
		decidedAbout: map[string][]*core.Claim{}, proposedContexts: map[string]*core.Claim{}, proposedStatements: map[string]*core.Claim{},
	}
	for _, coreType := range core.CoreEntityTypes {
		for _, entity := range graph.EntitiesOfCoreType(coreType) {
			g.coreOf[entity.ID] = coreType
		}
	}
	g.seen = map[string]bool{}
	g.nameWords, g.reachedBy = map[string]map[string]int{}, map[string]int{}
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		g.decisions[entity.ID] = true
	}
	bank := &Bank{StoreID: StoreID(key)}
	// A record that is not confirmed, or cannot be checked now, is counted and left alone.
	sufficient := func(record *core.Assertion) bool {
		switch {
		case record.Status == core.Unknown:
			bank.NotAsked.Unknown++
		case record.Status == core.Conflict:
			bank.NotAsked.Conflict++
		case record.Status == core.Inference:
			bank.NotAsked.Inference++
		case record.Status == core.Proposal:
			bank.NotAsked.Proposal++
		case core.ProvenanceOf(graph, record).EvidenceState != "sufficient":
			bank.NotAsked.InsufficientEvidence++
		default:
			return true
		}
		return false
	}

	entities := make([]*core.Entity, len(index.Entities))
	for i := range index.Entities {
		entities[i] = &index.Entities[i]
	}
	sort.SliceStable(entities, func(i, j int) bool { return jstext.Less(entities[i].ID, entities[j].ID) })
	for _, entity := range entities {
		if sufficient(&entity.Assertion) {
			g.usable[entity.ID] = true
			g.entities = append(g.entities, entity)
		}
	}
	for _, entity := range g.entities {
		g.byKind[g.kindOf(entity)] = append(g.byKind[g.kindOf(entity)], entity)
		kind := g.kindOf(entity)
		if g.nameWords[kind] == nil {
			g.nameWords[kind] = map[string]int{}
		}
		for word := range wordsOf(entity.Name) {
			g.nameWords[kind][word]++
		}
	}

	relationships := make([]*core.Relationship, len(index.Relationships))
	for i := range index.Relationships {
		relationships[i] = &index.Relationships[i]
	}
	sort.SliceStable(relationships, func(i, j int) bool { return jstext.Less(relationships[i].ID, relationships[j].ID) })
	for _, edge := range relationships {
		byFrom := g.edges[edge.Type]
		if byFrom == nil {
			byFrom = map[string]map[string]bool{}
			g.edges[edge.Type] = byFrom
		}
		if byFrom[edge.From] == nil {
			byFrom[edge.From] = map[string]bool{}
		}
		byFrom[edge.From][edge.To] = true
		g.incoming[edge.To] = append(g.incoming[edge.To], edge)
		g.tied[pair(edge.From, edge.To)] = true
		if edge.Status == core.Unknown || edge.Status == core.Conflict {
			gap := core.Gap{Kind: edge.Status, RecordID: edge.ID}
			g.caveats[edge.From] = append(g.caveats[edge.From], gap)
			g.caveats[edge.To] = append(g.caveats[edge.To], gap)
		}
		ok := sufficient(&edge.Assertion)
		if ok && !(g.usable[edge.From] && g.usable[edge.To]) {
			bank.NotAsked.UnconfirmedEntity++
			ok = false
		}
		if !ok {
			g.inDoubt[pair(edge.From, edge.To)] = true
			continue
		}
		g.usable[edge.ID] = true
		g.relationships = append(g.relationships, edge)
		if !placeTypes[edge.Type] {
			g.dependents[edge.To] = append(g.dependents[edge.To], edge)
		}
		if edge.Type == "part_of" {
			g.holds[edge.To] = true
		}
	}

	claims := make([]*core.Claim, len(index.Claims))
	for i := range index.Claims {
		claims[i] = &index.Claims[i]
	}
	sort.SliceStable(claims, func(i, j int) bool { return jstext.Less(claims[i].ID, claims[j].ID) })
	for _, claim := range claims {
		for i, first := range claim.SubjectIDs {
			for _, second := range claim.SubjectIDs[i+1:] {
				g.tied[pair(first, second)] = true
			}
		}
		for _, subject := range claim.SubjectIDs {
			if g.statements[subject] == nil {
				g.statements[subject] = map[string]bool{}
			}
			g.statements[subject][claim.Statement] = true
			if claim.Status == core.Unknown {
				g.unknownAbout[subject] = true
			}
			if claim.Status == core.Unknown || claim.Status == core.Conflict {
				g.caveats[subject] = append(g.caveats[subject], core.Gap{Kind: claim.Status, RecordID: claim.ID})
			}
		}
		ok := sufficient(&claim.Assertion)
		g.keepProposed(claim)
		if ok {
			for _, subject := range claim.SubjectIDs {
				if !g.usable[subject] {
					bank.NotAsked.UnconfirmedEntity++
					ok = false
					break
				}
			}
		}
		if !ok {
			for i, first := range claim.SubjectIDs {
				for _, second := range claim.SubjectIDs[i+1:] {
					g.inDoubt[pair(first, second)] = true
				}
			}
			continue
		}
		g.usable[claim.ID] = true
		g.claims = append(g.claims, claim)
		if len(claim.SubjectIDs) == 1 && g.decisions[claim.SubjectIDs[0]] {
			subject := claim.SubjectIDs[0]
			if claim.Status == core.ConfirmedDecision && g.decided[subject] == nil {
				g.decided[subject] = claim
			} else if strings.HasPrefix(claim.Statement, contextOpening) && g.contexts[subject] == nil {
				g.contexts[subject] = claim
			}
		} else if claim.Status == core.ConfirmedDecision {
			for _, subject := range claim.SubjectIDs {
				if g.decisions[subject] {
					g.decidedAbout[subject] = append(g.decidedAbout[subject], claim)
				}
			}
		}
	}
	// A comment is kept to be asked about only when it gives a reason, its one subject is usable
	// and every piece of its evidence can be read: the text is the answer, and the evidence is
	// what checks it.
	for _, claim := range claims {
		text, ok := commentText(claim)
		if !ok || !givesAReason(text) || len(claim.SubjectIDs) != 1 || !g.usable[claim.SubjectIDs[0]] || !g.readable(&claim.Assertion) {
			continue
		}
		g.comments = append(g.comments, claim)
	}
	g.weigh(claims)
	g.reasons = g.reasonsOfRecords()

	for _, entity := range g.entities {
		g.changeReaches(entity)
	}
	for _, edge := range g.relationships {
		g.connection(edge)
	}
	for _, comment := range g.comments {
		g.commentReason(comment)
	}
	for _, entity := range g.entities {
		g.decisionContext(entity)
	}
	for _, claim := range g.claims {
		g.decisionWhy(claim)
	}
	for _, decision := range entities {
		g.proposalReason(decision)
	}
	for _, entity := range g.entities {
		g.settingSource(entity, claims)
	}
	g.withStanding(claims)
	g.askMap()

	bank.hold(g.questions)
	bank.Total = len(bank.Questions)
	return bank
}

func levelRanks() map[string]int {
	rank := map[string]int{}
	for position, level := range Levels {
		rank[level] = position
	}
	return rank
}

// hold gives a bank its questions, in the order every bank has them.
func (b *Bank) hold(questions []Question) {
	rank := levelRanks()
	sort.SliceStable(questions, func(i, j int) bool {
		if questions[i].Level != questions[j].Level {
			return rank[questions[i].Level] < rank[questions[j].Level]
		}
		return jstext.Less(questions[i].ID, questions[j].ID)
	})
	b.Questions = questions
	if b.Questions == nil {
		b.Questions = []Question{}
	}
	b.byID = map[string]int{}
	for position := range b.Questions {
		b.byID[b.Questions[position].ID] = position
	}
}

// Limited returns a bank of at most limit questions: those a learner who has answered nothing
// would be asked first. A document that carries questions is bounded like everything else, and
// says how many there are in all.
func (b *Bank) Limited(limit int) *Bank {
	if limit >= len(b.Questions) {
		return b
	}
	picks := NextQuestions(b, &Progress{}, NextRequest{Limit: limit}).Picks
	questions := make([]Question, len(picks))
	for i, pick := range picks {
		questions[i] = *pick.Question
	}
	out := &Bank{StoreID: b.StoreID, Total: b.Total, NotAsked: b.NotAsked}
	out.hold(questions)
	return out
}

// alike chooses up to maxDistractors entities of the kind of the right answer to offer as wrong
// answers. Where it starts looking is decided by the seed. A wrong answer is of the kind of the
// right one, and has a name of its own: an entity of another kind, or one named like the right
// answer or like another option, is never offered (ADR 0086).
func (g *generator) alike(seed string, right *core.Entity, valid func(*core.Entity) bool, shown ...string) []*core.Entity {
	var chosen []*core.Entity
	pool := g.byKind[g.kindOf(right)]
	if len(pool) == 0 {
		return nil
	}
	names := map[string]bool{right.Name: true}
	for _, name := range shown {
		names[name] = true
	}
	start := placeOf(len(pool), "distractors", seed)
	for step := 0; step < len(pool) && len(chosen) < maxDistractors && step < maxCandidates; step++ {
		candidate := pool[(start+step)%len(pool)]
		if names[candidate.Name] || g.isPlace(candidate.ID) || !valid(candidate) {
			continue
		}
		names[candidate.Name] = true
		chosen = append(chosen, candidate)
	}
	return chosen
}

// isPlace says whether an entity is only where other things are: something lies in it, and it
// matters for nothing else, as a directory. It is never offered as a wrong answer.
func (g *generator) isPlace(id string) bool {
	return g.importance[id] == 0 && g.holds[id]
}

// whereIs is what a question shows of where an entity is written: the file of its first evidence
// that can be read. It tells apart two parts of one name, as a module in two environments.
func (g *generator) whereIs(entity *core.Entity) []Given {
	// What other things lie in is where they are, not where it is written.
	if g.holds[entity.ID] {
		return nil
	}
	for _, id := range entity.EvidenceIDs {
		if resolved := g.graph.Evidence(id); resolved != nil && resolved.Availability == "available" {
			if resolved.Record.Locator.Path == entity.Name {
				return nil
			}
			return []Given{{Label: "In", Text: resolved.Record.Locator.Path}}
		}
	}
	return nil
}

// basis is what the right answer of a question rests on.
type basis struct {
	// The records, the one the question is written from first.
	records []core.Record
	// The entities the answer is about, the one asked about first.
	entityIDs []string
	// What of the records the question shows. With the evidence, it makes the fingerprint: a
	// question is the same question for a learner as long as none of it changes.
	said []string
}

// finish gives a question what follows from its basis and adds it to the bank, when it passes
// the gate (ADR 0086, decision 5).
func (g *generator) finish(question Question, naturalKey string, rests basis, options []Option, answer string) bool {
	question.ID = "q:" + question.Template + ":" + hexOf("question", question.Template, naturalKey)[:16]
	// The order of the options is decided by the question, so the right one is anywhere.
	keyOf := func(option Option) string { return hexOf("order", question.ID, option.EntityID, option.Text) }
	sort.SliceStable(options, func(i, j int) bool { return keyOf(options[i]) < keyOf(options[j]) })
	for position := range options {
		options[position].ID = string(rune('a' + position))
		if options[position].EntityID+"\x00"+options[position].Text == answer {
			question.Answer = options[position].ID
		}
	}
	question.Options = options
	if g.admissible(question) != "" {
		return false
	}
	asked := []string{question.Template, question.Prompt}
	for _, given := range question.Given {
		if given.Label != "In" {
			asked = append(asked, given.Label, given.Text)
		}
	}
	key := hexOf(asked...)
	if g.seen[key] {
		return false
	}
	g.seen[key] = true

	question.EntityIDs = rests.entityIDs
	// The empty part stood for the statement a question of true or false made (ADR 0012); it is
	// kept, so that a question that stays keeps its fingerprint.
	parts := []string{"fingerprint", g.key, question.Template, ""}
	parts = append(parts, rests.said...)
	seenEvidence := map[string]bool{}
	seenRevision := map[SourceRevision]bool{}
	seenCaveat := map[core.Gap]bool{}
	question.RecordIDs, question.EvidenceIDs, question.SourceRevisions, question.Caveats = []string{}, []string{}, []SourceRevision{}, []core.Gap{}
	for _, record := range rests.records {
		question.RecordIDs = append(question.RecordIDs, record.RecordID())
		parts = append(parts, "record", record.RecordID(), record.Asserted().Status)
		for _, evidenceID := range record.Asserted().EvidenceIDs {
			resolved := g.graph.Evidence(evidenceID)
			if resolved == nil || resolved.Availability != "available" || seenEvidence[evidenceID] {
				continue
			}
			seenEvidence[evidenceID] = true
			question.EvidenceIDs = append(question.EvidenceIDs, evidenceID)
			revision := SourceRevision{SourceID: resolved.Record.Locator.SourceID, Revision: resolved.Record.Revision}
			if !seenRevision[revision] {
				seenRevision[revision] = true
				question.SourceRevisions = append(question.SourceRevisions, revision)
			}
		}
	}
	question.Areas = []string{}
	seenArea := map[string]bool{}
	for _, evidenceID := range question.EvidenceIDs {
		path := g.graph.Evidence(evidenceID).Record.Locator.Path
		area := "."
		if slash := strings.LastIndexByte(path, '/'); slash > 0 {
			area = path[:slash]
		}
		if !seenArea[area] {
			seenArea[area] = true
			question.Areas = append(question.Areas, area)
		}
	}
	sort.SliceStable(question.Areas, func(i, j int) bool { return jstext.Less(question.Areas[i], question.Areas[j]) })
	// The evidence in the order of its IDs, so that the order records cite it in says nothing.
	hashed := append([]string(nil), question.EvidenceIDs...)
	sort.SliceStable(hashed, func(i, j int) bool { return jstext.Less(hashed[i], hashed[j]) })
	for _, evidenceID := range hashed {
		parts = append(parts, "evidence", evidenceID, g.graph.Evidence(evidenceID).Record.ContentHash)
	}
	question.Fingerprint = hexOf(parts...)[:32]
	sort.SliceStable(question.SourceRevisions, func(i, j int) bool {
		a, b := question.SourceRevisions[i], question.SourceRevisions[j]
		if a.SourceID != b.SourceID {
			return jstext.Less(a.SourceID, b.SourceID)
		}
		return jstext.Less(a.Revision, b.Revision)
	})
	// What the question rests on is not listed again as what it does not ask about (ADR 0066).
	for _, id := range question.RecordIDs {
		seenCaveat[core.Gap{Kind: core.Conflict, RecordID: id}] = true
		seenCaveat[core.Gap{Kind: core.Unknown, RecordID: id}] = true
	}
	for _, entityID := range rests.entityIDs {
		for _, caveat := range g.caveats[entityID] {
			if !seenCaveat[caveat] {
				seenCaveat[caveat] = true
				question.Caveats = append(question.Caveats, caveat)
			}
		}
	}
	sort.SliceStable(question.Caveats, func(i, j int) bool { return jstext.Less(question.Caveats[i].RecordID, question.Caveats[j].RecordID) })
	g.questions = append(g.questions, question)
	return true
}

func entityOption(entity *core.Entity) Option {
	return Option{Text: entity.Name, EntityID: entity.ID}
}

func answerOf(option Option) string { return option.EntityID + "\x00" + option.Text }

func givenEntity(label string, entity *core.Entity) Given {
	return Given{Label: label, Text: entity.Name, EntityID: entity.ID}
}

// apart says whether an entity may be offered as a wrong answer about some others: confirmed,
// with nothing recorded as unknown, and tied to none of them by a record of any standing.
func (g *generator) apart(candidate *core.Entity, of ...string) bool {
	if g.unknownAbout[candidate.ID] {
		return false
	}
	for _, id := range of {
		if candidate.ID == id || g.tied[pair(candidate.ID, id)] || g.inDoubt[pair(candidate.ID, id)] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------------------------
// Impact: what a change reaches
// ---------------------------------------------------------------------------------------------

// changeReaches asks what else a change to a part reaches: what has a chain of confirmed
// relationships that say what it does (not where it is, not what cites it) leading to it. An
// entity is offered as not reached only when no record of any standing leads from it to the part.
func (g *generator) changeReaches(target *core.Entity) {
	if g.unknownAbout[target.ID] || g.importance[target.ID] == 0 || g.coreOf[target.ID] == "configuration" || len(g.dependents[target.ID]) == 0 {
		return
	}
	// Everything that may depend on the target, over records of every standing.
	may := map[string]bool{target.ID: true}
	queue := []string{target.ID}
	for position := 0; position < len(queue); position++ {
		for _, edge := range g.incoming[queue[position]] {
			if !may[edge.From] {
				may[edge.From] = true
				queue = append(queue, edge.From)
			}
		}
		if len(queue) > maxReach {
			return
		}
	}
	// What does depend on it, by confirmed edges, with the edge that takes each one step closer.
	distance := map[string]int{target.ID: 0}
	next := map[string]*core.Relationship{}
	queue = []string{target.ID}
	for position := 0; position < len(queue); position++ {
		current := queue[position]
		for _, edge := range g.dependents[current] {
			if _, seen := distance[edge.From]; seen {
				continue
			}
			distance[edge.From] = distance[current] + 1
			next[edge.From] = edge
			queue = append(queue, edge.From)
		}
	}
	// Up to two steps away, two steps before one: that is what a list of neighbours does not show.
	// What is reached is a part of the kind of the one that changes, a resource of a resource, a
	// module of a module, a file of a file: a module reached by a resource it is made of says only
	// where the resource is.
	var tier []string
	for _, id := range queue[1:] {
		if distance[id] <= 2 && g.reachable(target, id) {
			tier = append(tier, id)
		}
	}
	if len(tier) == 0 {
		return
	}
	// Which of them is asked first is decided by each one alone, not by how many there are: a
	// dependent that comes or goes then changes the question only when it is the one asked for.
	// One through which a change goes on further still comes first (one of what depends on it is
	// depended on in turn), then one others depend on: a helper of tests, which only tests depend
	// on, ends a change.
	carries := func(id string) bool {
		for _, edge := range g.dependents[id] {
			if len(g.dependents[edge.From]) > 0 {
				return true
			}
		}
		return false
	}
	rank := func(id string) int {
		switch {
		case carries(id):
			return 0
		case len(g.dependents[id]) > 0:
			return 1
		default:
			return 2
		}
	}
	// Only a part a change goes on through is asked for: what a change ends at teaches less, a part
	// nothing depends on (a test, an entry point) and a part only such parts depend on (a helper of
	// tests) alike (ADR 0090).
	kept := tier[:0]
	for _, id := range tier {
		if rank(id) == 0 {
			kept = append(kept, id)
		}
	}
	tier = kept
	sort.SliceStable(tier, func(i, j int) bool {
		if a, b := rank(tier[i]), rank(tier[j]); a != b {
			return a < b
		}
		if distance[tier[i]] != distance[tier[j]] {
			return distance[tier[i]] > distance[tier[j]]
		}
		return hexOf("impact", target.ID, tier[i]) < hexOf("impact", target.ID, tier[j])
	})
	// The first that makes a question that passes the gate is asked for: one whose name gives it
	// away is not.
	for _, id := range tier {
		if g.askReach(target, g.graph.Entity(id), distance[id], may, next) {
			return
		}
	}
}

// askReach writes the question of what a change to the target reaches, with one dependent as the
// answer, along the chain of confirmed relationships that leads from it to the target.
func (g *generator) askReach(target, dependent *core.Entity, wanted int, may map[string]bool, next map[string]*core.Relationship) bool {
	// The same answer to many such questions teaches to guess it.
	if g.reachedBy[dependent.Name] >= maxSameAnswer {
		return false
	}
	others := g.alike("impact\x00"+target.ID, dependent, func(candidate *core.Entity) bool {
		return !may[candidate.ID] && g.askable(candidate.ID) && !g.unknownAbout[candidate.ID] && !g.inDoubt[pair(target.ID, candidate.ID)]
	}, target.Name)
	rests := basis{entityIDs: []string{target.ID, dependent.ID}, said: []string{target.ID, target.Name, dependent.ID, dependent.Name}}
	for at := dependent.ID; at != target.ID; at = next[at].To {
		edge := next[at]
		rests.records = append(rests.records, edge)
		rests.said = append(rests.said, edge.ID, edge.Type, edge.From, edge.To)
		if edge.To != target.ID {
			rests.entityIDs = append(rests.entityIDs, edge.To)
		}
	}
	options := []Option{entityOption(dependent)}
	for _, other := range others {
		options = append(options, entityOption(other))
	}
	difficulty := 3
	if wanted >= 2 {
		difficulty++
	}
	asked := g.finish(Question{
		Level: LevelImpact, Kind: KindMultipleChoice, Template: "change-reaches",
		Objective:   "Say what else a change to this part reaches, before you make it.",
		Matters:     "Before changing it, you know what else to check, and whom to tell.",
		Prompt:      "Which of these would a change to this entity reach? A change reaches what has a chain of recorded relationships leading to the entity, directly or through others.",
		Given:       append([]Given{givenEntity("Entity that changes", target)}, g.whereIs(target)...),
		Explanation: "A chain of confirmed relationships leads from the answer to the entity; no record of any standing leads there from the other options. The chain and its evidence are listed below.",
		Difficulty:  difficulty,
		Importance:  g.importance[target.ID],
	}, target.ID, rests, options, answerOf(entityOption(dependent)))
	if asked {
		g.reachedBy[dependent.Name]++
	}
	return asked
}

// reachable says whether a part may be asked for as what a change to the target reaches: it can
// be asked about, it is of the kind of the target, and it is not named like it.
func (g *generator) reachable(target *core.Entity, id string) bool {
	entity := g.graph.Entity(id)
	return g.askable(id) && g.kindOf(entity) == g.kindOf(target) && entity.Name != target.Name
}

// askable says whether a part may be the answer of a question about the structure, or offered
// as a wrong one: it matters to a newcomer, and it is not a setting (a setting is asked about
// for its reason, not for where it sits).
func (g *generator) askable(id string) bool {
	return g.importance[id] > 0 && g.coreOf[id] != "configuration"
}

// ---------------------------------------------------------------------------------------------
// Relationships: how the parts connect
// ---------------------------------------------------------------------------------------------

// connection asks what a part is connected to by a confirmed relationship that says what it
// does: where it sends data, what it runs in, what it depends on or uses. Not where it is
// (`part_of`), not what cites it, and not why it is so (a decision is asked for its reason).
func (g *generator) connection(edge *core.Relationship) {
	// What nothing depends on, as a test or a tool, is asked about last if at all: a part others
	// depend on is what a newcomer meets (ADR 0090).
	if placeTypes[edge.Type] || rationaleTypes[edge.Type] || !g.askable(edge.From) || !g.askable(edge.To) || g.unknownAbout[edge.From] ||
		len(g.dependents[edge.From]) == 0 {
		return
	}
	from, to := g.graph.Entity(edge.From), g.graph.Entity(edge.To)
	if from.Name == to.Name {
		return
	}
	others := g.alike(edge.ID, to, func(candidate *core.Entity) bool {
		return candidate.ID != to.ID && g.askable(candidate.ID) && g.apart(candidate, from.ID) && !g.edges[edge.Type][from.ID][candidate.ID]
	}, from.Name)
	options := []Option{entityOption(to)}
	for _, other := range others {
		options = append(options, entityOption(other))
	}
	g.finish(Question{
		Level: LevelRelationships, Kind: KindMultipleChoice, Template: "connection",
		Objective:   "Trace how a part of the system connects to the others.",
		Matters:     "When this part fails or has to change, you know which other part to look at next.",
		Prompt:      "Which of these is this part connected to by this relationship?",
		Given:       append([]Given{givenEntity("Part", from)}, append(g.whereIs(from), Given{Label: "Relationship type", Text: edge.Type})...),
		Explanation: "This relationship is recorded as a confirmed record; none of this type leads from the part to the other options. The record and its evidence are listed below.",
		Difficulty:  2,
		Importance:  g.importance[from.ID] + g.importance[to.ID],
	}, edge.ID, basis{
		records:   []core.Record{edge},
		entityIDs: []string{from.ID, to.ID},
		said:      []string{edge.ID, edge.Type, from.ID, from.Name, to.ID, to.Name},
	}, options, answerOf(entityOption(to)))
}

// ---------------------------------------------------------------------------------------------
// Reasons (ADR 0064, ADR 0086)
// ---------------------------------------------------------------------------------------------

// What `internal/domaindocs` writes before the context a decision record states.
const contextOpening = "Context: "

// reasonText is a text that could be the reason something is so, and the entities it belongs to.
type reasonText struct {
	text   string
	owners []string
}

// pickTexts chooses up to maxDistractors texts of a pool to offer as wrong answers next to the
// right one: each worth reading, of a length that does not give the answer away, and offered
// once. Where it starts looking is decided by the seed.
func pickTexts(seed, right string, pool []reasonText, valid func(reasonText) bool) []string {
	var chosen []string
	taken := map[string]bool{right: true}
	if len(pool) == 0 {
		return nil
	}
	start := placeOf(len(pool), seed)
	for step := 0; step < len(pool) && len(chosen) < maxDistractors && step < maxCandidates; step++ {
		candidate := pool[(start+step)%len(pool)]
		if taken[candidate.text] || !offerable(candidate.text) || !withinBand(right, candidate.text) || !valid(candidate) {
			continue
		}
		taken[candidate.text] = true
		chosen = append(chosen, candidate.text)
	}
	return chosen
}

// decisionContext asks why something was decided, as its record gives the reason. It shows what
// was decided and, when a confirmed decision ties the record to something else, what it is
// about: "why 14 days for the backups?". The wrong answers are other reasons the project gives:
// the contexts of other decisions and what its requirements, risks and constraints say, never
// one tied by a record of any standing to the decision or to what it is about.
func (g *generator) decisionContext(decision *core.Entity) {
	context, decided := g.contexts[decision.ID], g.decided[decision.ID]
	if context == nil || decided == nil || g.unknownAbout[decision.ID] {
		return
	}
	near := []string{decision.ID}
	var about *core.Entity
	var aboutClaim *core.Claim
	for _, claim := range g.decidedAbout[decision.ID] {
		for _, subject := range claim.SubjectIDs {
			if subject == decision.ID {
				continue
			}
			near = append(near, subject)
			if about == nil && !g.decisions[subject] && !g.unknownAbout[subject] {
				about, aboutClaim = g.graph.Entity(subject), claim
			}
		}
	}
	given := []Given{givenEntity("Decision record", decision), {Label: "Decision", Text: brief(decided.Statement)}}
	rests := basis{
		records:   []core.Record{context, decided},
		entityIDs: []string{decision.ID},
		said:      []string{decision.ID, decision.Name, context.ID, context.Statement, decided.ID, decided.Statement},
	}
	if about != nil {
		given = append(given, givenEntity("About", about))
		rests.records = append(rests.records, aboutClaim)
		rests.entityIDs = append(rests.entityIDs, about.ID)
		rests.said = append(rests.said, aboutClaim.ID, aboutClaim.Statement, about.ID, about.Name)
	}
	// The first reason of the record that makes a question that passes the gate is asked for.
	for _, reason := range g.reasons[decision.ID] {
		options := g.reasonOptions("context-distractors\x00"+context.ID, reason, near, decided.Statement)
		if g.finish(Question{
			Level: LevelRationale, Kind: KindMultipleChoice, Template: "decision-context",
			Objective:   "Explain why a decision of the project was made, as its record gives the reason.",
			Matters:     "Knowing why it was decided, you can tell whether a change still fits the decision or calls for a new one.",
			Prompt:      "Why was this decided? Which is the reason its record gives?",
			Given:       given,
			Explanation: "The record of the decision states this as its context, as a confirmed record. The other options are reasons the project gives for other things. The records and their evidence are listed below.",
			Difficulty:  3,
			Importance:  g.importance[decision.ID],
		}, decision.ID, rests, options, answerOf(Option{Text: reason})) {
			return
		}
	}
}

// reasonPool is every reason the project gives that a question may offer as a wrong one: the
// reasons the decision records give, confirmed or proposed, and what requirements, risks and
// constraints say. Each with the entities it belongs to. What a decision decided is no reason,
// and is not offered (ADR 0097, decision 2).
func (g *generator) reasonPool() []reasonText {
	var pool []reasonText
	ids := make([]string, 0, len(g.reasons))
	for id := range g.reasons {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
	for _, id := range ids {
		pool = append(pool, reasonText{g.reasons[id][0], []string{id}})
	}
	for _, entity := range g.entities {
		switch g.coreOf[entity.ID] {
		case "requirement", "risk", "constraint":
			pool = append(pool, reasonText{brief(entity.Description), []string{entity.ID}})
		}
	}
	return pool
}

// decisionWhy asks why something is as it is, where a confirmed decision says why in its own
// words ("14 days was chosen because REQ-001 requires at least 14"). A decision whose record
// states its context is asked by decisionContext instead. The wrong answers are other reasons of
// the project, never one tied to what the decision is about.
func (g *generator) decisionWhy(claim *core.Claim) {
	if claim.Status != core.ConfirmedDecision || !saysWhy(claim.Statement) {
		return
	}
	var decision, about *core.Entity
	for _, id := range claim.SubjectIDs {
		if g.unknownAbout[id] {
			return
		}
		switch {
		case g.decisions[id] && g.contexts[id] != nil:
			return
		case g.decisions[id] && decision == nil:
			decision = g.graph.Entity(id)
		case !g.decisions[id] && about == nil:
			about = g.graph.Entity(id)
		}
	}
	reason := brief(claim.Statement)
	chosen := pickTexts("why-distractors\x00"+claim.ID, reason, g.reasonPool(), func(candidate reasonText) bool {
		if g.statements[claim.SubjectIDs[0]][candidate.text] {
			return false
		}
		for _, owner := range candidate.owners {
			if entity := g.graph.Entity(owner); entity == nil || !g.apart(entity, claim.SubjectIDs...) {
				return false
			}
		}
		return true
	})
	options := []Option{{Text: reason}}
	for _, text := range chosen {
		options = append(options, Option{Text: text})
	}
	var given []Given
	rests := basis{records: []core.Record{claim}, said: []string{claim.ID, claim.Statement}}
	importance := 0
	for _, entity := range []*core.Entity{about, decision} {
		if entity == nil {
			continue
		}
		label := "About"
		if entity == decision {
			label = "Decision record"
		}
		given = append(given, givenEntity(label, entity))
		rests.entityIDs = append(rests.entityIDs, entity.ID)
		rests.said = append(rests.said, entity.ID, entity.Name)
		importance = max(importance, g.importance[entity.ID])
	}
	g.finish(Question{
		Level: LevelRationale, Kind: KindMultipleChoice, Template: "decision-why",
		Objective:   "Explain why something of the project is as it is, as the decision about it says.",
		Matters:     "Knowing why it was decided, you can tell whether a change still fits the decision or calls for a new one.",
		Prompt:      "Why is this as it is? Which is the reason the decision gives?",
		Given:       given,
		Explanation: "A confirmed decision about it says this. The other options are reasons the project gives for other things. The record and its evidence are listed below.",
		Difficulty:  3,
		Importance:  importance,
	}, claim.ID, rests, options, answerOf(Option{Text: reason}))
}

// commentReason asks why something is as it is, as a comment next to it in the source says
// (ADR 0024, ADR 0086). Only a comment that gives a reason is asked about, and the wrong answers
// are the reasons comments next to other things give. Nothing in the question says that what
// the comment says is so.
func (g *generator) commentReason(comment *core.Claim) {
	text, _ := commentText(comment)
	subject := g.graph.Entity(comment.SubjectIDs[0])
	if g.unknownAbout[subject.ID] {
		return
	}
	// A bare Terraform variable (or other setting) with only a comment is trivia unless a
	// decision, proposal, disagreement, risk or constraint also names it (ADR 0153).
	if g.coreOf[subject.ID] == "configuration" && !g.designOrOps(subject.ID) {
		return
	}
	var pool []reasonText
	for _, other := range g.comments {
		said, _ := commentText(other)
		pool = append(pool, reasonText{said, other.SubjectIDs})
	}
	own := map[string]bool{}
	for _, other := range g.comments {
		if other.SubjectIDs[0] == subject.ID {
			said, _ := commentText(other)
			own[said] = true
		}
	}
	chosen := pickTexts("comment-distractors\x00"+comment.ID, text, pool, func(candidate reasonText) bool {
		return !own[candidate.text] && candidate.owners[0] != subject.ID
	})
	options := []Option{{Text: text}}
	for _, said := range chosen {
		options = append(options, Option{Text: said})
	}
	given := []Given{givenEntity("Next to", subject), {Label: "In", Text: g.graph.Evidence(comment.EvidenceIDs[0]).Record.Locator.Path}}
	g.finish(Question{
		Level: LevelRationale, Kind: KindMultipleChoice, Template: "comment-reason",
		Objective:   "Explain why something is set as it is, as the people who wrote it say in a comment next to it.",
		Matters:     "A reason kept only in a comment is easy to undo by mistake; knowing it keeps you from changing it back.",
		Prompt:      "Why is this as it is? A comment next to it in the source gives the reason: which?",
		Given:       given,
		Explanation: "The source holds this comment next to it, where the evidence below points. A comment is what someone wrote: the index records it as an inference, not as a confirmed fact, and it may be out of date. The other options are reasons comments give next to other things.",
		Difficulty:  3,
		Importance:  g.importance[subject.ID],
	}, comment.ID, basis{
		records:   []core.Record{comment},
		entityIDs: []string{subject.ID},
		said:      []string{comment.ID, comment.Statement, subject.ID, subject.Name},
	}, options, answerOf(Option{Text: text}))
}

// ---------------------------------------------------------------------------------------------
// A proposal or a disagreement, asked about with its standing (ADR 0066)
// ---------------------------------------------------------------------------------------------

// readable says whether every piece of a record's evidence can be read now.
func (g *generator) readable(record *core.Assertion) bool {
	if len(record.EvidenceIDs) == 0 {
		return false
	}
	for _, id := range record.EvidenceIDs {
		if resolved := g.graph.Evidence(id); resolved == nil || resolved.Availability != "available" {
			return false
		}
	}
	return true
}

// withStanding asks what a proposal would change and what a disagreement is about, saying in the
// question that the one is not decided and that neither side of the other is called right. Each is
// written only where a claim and an edge of the same standing tie the same two confirmed
// entities: the question rests on those two records and on nothing else.
func (g *generator) withStanding(claims []*core.Claim) {
	edgeOf := func(kind, status, from, to string) *core.Relationship {
		for _, edge := range g.incoming[to] {
			if edge.Type == kind && edge.Status == status && edge.From == from {
				return edge
			}
		}
		return nil
	}
	for _, claim := range claims {
		switch claim.Status {
		case core.Proposal:
			if len(claim.SubjectIDs) != 2 {
				continue
			}
			changed, by := claim.SubjectIDs[0], claim.SubjectIDs[1]
			if edge := edgeOf("affects", core.Proposal, by, changed); edge != nil {
				g.askWithStanding(claim, edge, by, changed, Question{
					Level: LevelImpact, Kind: KindMultipleChoice, Template: "proposal-change",
					Objective:   "Say what a proposal would change if it were accepted as it asks, and that it is not decided.",
					Matters:     "Someone new hears of a proposal as if it were decided; knowing what it would change, and that it is still open, you neither build on it nor miss it.",
					Prompt:      "This is still a proposal: it is not decided. If it were accepted as it asks, which of these would change?",
					Given:       []Given{{Label: "Proposal"}, {Label: "Recorded as a proposal"}},
					Explanation: "The proposal asks to change this. The index records it as a proposal, not as a decision: it may never be accepted. The records are listed below with their status, and the lines they cite.",
					Difficulty:  3,
				})
			}
		case core.Conflict:
			if len(claim.SubjectIDs) != 1 {
				continue
			}
			about := claim.SubjectIDs[0]
			for _, edge := range g.incoming[about] {
				if edge.Type == "contradicts" && edge.Status == core.Conflict {
					g.askWithStanding(claim, edge, edge.From, about, Question{
						Level: LevelRationale, Kind: KindMultipleChoice, Template: "conflict-subject",
						Objective:   "Say what two sources disagree about. Neither is said to be right.",
						Matters:     "Where the sources disagree, the one you read first may be the wrong one; knowing where, you check both before you act.",
						Prompt:      "The records say that this source and another disagree. What do they disagree about?",
						Given:       []Given{{Label: "Source"}, {Label: "Recorded as a disagreement"}},
						Explanation: "The records say that these disagree. Neither side is called right: read the lines of both below, with the status of each record.",
						Difficulty:  3,
					})
					break
				}
			}
		}
	}
}

// askWithStanding finishes a question that shows one entity, under the label of its first Given,
// and the statement of the claim, under the label of its second, and asks which entity the claim
// and the edge tie it to. The wrong answers are entities of its type that no record of any
// standing ties to either.
func (g *generator) askWithStanding(claim *core.Claim, edge *core.Relationship, shownID, answerID string, question Question) {
	shown, answer := g.graph.Entity(shownID), g.graph.Entity(answerID)
	if shown == nil || answer == nil || !g.usable[shownID] || !g.usable[answerID] || g.unknownAbout[answerID] ||
		!g.readable(&claim.Assertion) || !g.readable(&edge.Assertion) {
		return
	}
	others := g.alike(question.Template+"\x00"+claim.ID, answer, func(candidate *core.Entity) bool {
		return g.apart(candidate, shownID, answerID)
	}, shown.Name)
	options := []Option{entityOption(answer)}
	for _, other := range others {
		options = append(options, entityOption(other))
	}
	question.Given = []Given{givenEntity(question.Given[0].Label, shown), {Label: question.Given[1].Label, Text: claim.Statement}}
	question.Importance = g.importance[answerID]
	g.finish(question, claim.ID, basis{
		records:   []core.Record{claim, edge},
		entityIDs: []string{answerID, shownID},
		said:      []string{claim.ID, claim.Statement, edge.ID, edge.Type, shownID, shown.Name, answerID, answer.Name},
	}, options, answerOf(entityOption(answer)))
}
