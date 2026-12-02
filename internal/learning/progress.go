package learning

import (
	"sort"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// How sure a learner says they are of an answer. It is their word, and it is used for two
// things only: a right answer given with low confidence is not promoted, and a wrong one given
// with high confidence is reported first.
const (
	ConfidenceLow    = "low"
	ConfidenceMedium = "medium"
	ConfidenceHigh   = "high"
)

// Confidences lists every confidence, lowest first.
var Confidences = []string{ConfidenceLow, ConfidenceMedium, ConfidenceHigh}

const (
	// MaxAttempts is how many answers to one question are kept. Older ones are dropped.
	MaxAttempts = 50
	// A question answered right this many times in a row, each time when it was due, is
	// counted as mastered.
	masteredBox = 3
	lastBox     = 5
	dayMs       = 24 * 60 * 60 * 1000
)

// Days until a question is due again, by its box. A right answer moves a question one box up
// and a wrong one back to the first: spaced repetition as a card box does it.
var intervalDays = [lastBox + 1]int{0, 1, 3, 7, 14, 30}

// Attempt is one answer a learner gave.
type Attempt struct {
	At string
	// The ID of the option chosen.
	Answer     string
	Correct    bool
	Confidence string
	// How long the answer took. Nil when it was not timed.
	ElapsedMs *int
	// The fingerprint of the question as it was answered.
	Fingerprint string
}

// Entry is what a learner has done with one question.
type Entry struct {
	QuestionID string
	// The fingerprint of the question when it was last answered. The answers stand for that
	// question; when the bank holds another fingerprint, they no longer stand.
	Fingerprint string
	// The evidence the question rested on when it was last answered.
	EvidenceIDs []string
	Box         int
	DueAt       string
	Attempts    []Attempt
}

// Progress is a learner's answers, ordered by question ID. It is learner state: it is kept
// apart from the index and is never exported (ADR 0004).
type Progress struct {
	Entries []Entry
}

// State is what the learner's file holds: the key of the fingerprints, and the progress.
type State struct {
	// 64 hex digits, made at random on the learner's machine. It never leaves the file.
	Key      string
	Progress Progress
}

// NewState returns the state of a learner who has answered nothing.
func NewState(key string) *State { return &State{Key: key} }

// ---------------------------------------------------------------------------------------------
// As JSON
// ---------------------------------------------------------------------------------------------

const (
	hexPattern      = `^[0-9a-f]{`
	maxElapsedMs    = dayMs
	maxEntries      = 200_000
	maxEvidenceIDs  = 2_000
	progressFormat  = 1.0
	invalidProgress = "invalid_progress"
)

var (
	fingerprintSchema = schema.String().Pattern(hexPattern+`32}$`, "must be 32 hex digits")
	keySchema         = schema.String().Pattern(hexPattern+`64}$`, "must be 64 hex digits")
	attemptSchema     = schema.Object(
		schema.Field{Key: "at", Schema: schema.String().DateTime()},
		schema.Field{Key: "answer", Schema: schema.String().Pattern(`^[a-z]{1,10}$`, "must be the ID of an option")},
		schema.Field{Key: "correct", Schema: schema.Bool()},
		schema.Field{Key: "confidence", Schema: schema.Enum(Confidences...)},
		schema.Field{Key: "elapsedMs", Schema: schema.Optional(schema.Int().Min(0).Max(maxElapsedMs))},
		schema.Field{Key: "fingerprint", Schema: fingerprintSchema},
	)
	entrySchema = schema.Object(
		schema.Field{Key: "questionId", Schema: core.IDSchema},
		schema.Field{Key: "fingerprint", Schema: fingerprintSchema},
		schema.Field{Key: "evidenceIds", Schema: schema.Array(core.IDSchema).Max(maxEvidenceIDs)},
		schema.Field{Key: "box", Schema: schema.Int().Min(0).Max(lastBox)},
		schema.Field{Key: "dueAt", Schema: schema.String().DateTime()},
		schema.Field{Key: "attempts", Schema: schema.Array(attemptSchema).Min(1).Max(MaxAttempts)},
	)
	entriesSchema = schema.Array(entrySchema).Max(maxEntries).Refine(func(entries []any) bool {
		seen := map[any]bool{}
		for _, entry := range entries {
			object, _ := entry.(jsonx.Object)
			id, _ := object.Get("questionId")
			if seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	}, "a question must appear once")
	// ProgressSchema is a learner's progress without the key: what a browser keeps.
	ProgressSchema = schema.Object(
		schema.Field{Key: "format", Schema: schema.Literal(progressFormat)},
		schema.Field{Key: "questions", Schema: entriesSchema},
	)
	stateSchema = schema.Object(
		schema.Field{Key: "format", Schema: schema.Literal(progressFormat)},
		schema.Field{Key: "key", Schema: keySchema},
		schema.Field{Key: "questions", Schema: entriesSchema},
	)
)

// ValidKey reports whether text can be the key of a learner's state.
func ValidKey(text string) bool { return core.Valid(keySchema, text) }

func (a Attempt) json() any {
	out := jsonx.Object{
		{Key: "at", Value: a.At},
		{Key: "answer", Value: a.Answer},
		{Key: "correct", Value: a.Correct},
		{Key: "confidence", Value: a.Confidence},
	}
	if a.ElapsedMs != nil {
		out = append(out, jsonx.Member{Key: "elapsedMs", Value: *a.ElapsedMs})
	}
	return append(out, jsonx.Member{Key: "fingerprint", Value: a.Fingerprint})
}

func (p *Progress) entriesJSON() []any {
	entries := make([]any, len(p.Entries))
	for i := range p.Entries {
		entry := &p.Entries[i]
		attempts := make([]any, len(entry.Attempts))
		for position, attempt := range entry.Attempts {
			attempts[position] = attempt.json()
		}
		entries[i] = jsonx.Object{
			{Key: "questionId", Value: entry.QuestionID},
			{Key: "fingerprint", Value: entry.Fingerprint},
			{Key: "evidenceIds", Value: stringsJSON(entry.EvidenceIDs)},
			{Key: "box", Value: entry.Box},
			{Key: "dueAt", Value: entry.DueAt},
			{Key: "attempts", Value: attempts},
		}
	}
	return entries
}

// JSON returns the progress as a JSON object, without a key.
func (p *Progress) JSON() any {
	return jsonx.Object{{Key: "format", Value: progressFormat}, {Key: "questions", Value: p.entriesJSON()}}
}

func text(object jsonx.Object, key string) string {
	value, _ := object.Get(key)
	out, _ := value.(string)
	return out
}

func whole(object jsonx.Object, key string) int {
	value, _ := object.Get(key)
	number, _ := value.(float64)
	return int(number)
}

func list(object jsonx.Object, key string) []any {
	value, _ := object.Get(key)
	out, _ := value.([]any)
	return out
}

// entriesFrom reads entries from a value that has passed entriesSchema.
func entriesFrom(values []any) []Entry {
	var entries []Entry
	for _, value := range values {
		object := value.(jsonx.Object)
		entry := Entry{
			QuestionID:  text(object, "questionId"),
			Fingerprint: text(object, "fingerprint"),
			EvidenceIDs: []string{},
			Box:         whole(object, "box"),
			DueAt:       text(object, "dueAt"),
		}
		for _, id := range list(object, "evidenceIds") {
			entry.EvidenceIDs = append(entry.EvidenceIDs, id.(string))
		}
		for _, item := range list(object, "attempts") {
			attempt := item.(jsonx.Object)
			correct, _ := attempt.Get("correct")
			read := Attempt{
				At:          text(attempt, "at"),
				Answer:      text(attempt, "answer"),
				Correct:     correct == true,
				Confidence:  text(attempt, "confidence"),
				Fingerprint: text(attempt, "fingerprint"),
			}
			if attempt.Has("elapsedMs") {
				elapsed := whole(attempt, "elapsedMs")
				read.ElapsedMs = &elapsed
			}
			entry.Attempts = append(entry.Attempts, read)
		}
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool { return jstext.Less(entries[i].QuestionID, entries[j].QuestionID) })
	return entries
}

// ParseProgress validates a JSON value as a learner's progress. The failure code is
// invalid_progress.
func ParseProgress(value any) (*Progress, *core.Failure) {
	valid, issues := schema.Parse(ProgressSchema, value)
	if len(issues) > 0 {
		return nil, &core.Failure{Code: invalidProgress, Message: schema.Prettify(issues)}
	}
	return &Progress{Entries: entriesFrom(list(valid.(jsonx.Object), "questions"))}, nil
}

// ParseState parses and validates the text of a learner's file. The only way text becomes a
// State. The failure code is invalid_progress.
func ParseState(input string) (*State, *core.Failure) {
	value, err := jsonx.Parse(input)
	if err != nil {
		return nil, &core.Failure{Code: invalidProgress, Message: "The learning progress is not valid JSON"}
	}
	valid, issues := schema.Parse(stateSchema, value)
	if len(issues) > 0 {
		return nil, &core.Failure{Code: invalidProgress, Message: schema.Prettify(issues)}
	}
	object := valid.(jsonx.Object)
	return &State{Key: text(object, "key"), Progress: Progress{Entries: entriesFrom(list(object, "questions"))}}, nil
}

// SerializeState returns the text of a learner's file.
func SerializeState(state *State) string {
	return jsonx.Stringify(jsonx.Object{
		{Key: "format", Value: progressFormat},
		{Key: "key", Value: state.Key},
		{Key: "questions", Value: state.Progress.entriesJSON()},
	}, 2) + "\n"
}

// ---------------------------------------------------------------------------------------------
// Answering
// ---------------------------------------------------------------------------------------------

// Answer is what a learner gave for a question.
type Answer struct {
	// The ID of the option chosen.
	Option string
	// One of Confidences.
	Confidence string
	// When the answer was given, as an ISO 8601 timestamp in UTC.
	At string
	// How long it took. Nil when it was not timed.
	ElapsedMs *int
}

// Outcome is what an answer came to.
type Outcome struct {
	Correct bool
	Box     int
	DueAt   string
}

func timeOf(stamp string) (time.Time, bool) {
	if !schema.IsDateTime(stamp) {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, stamp)
	return parsed, err == nil
}

// later is a timestamp some days after another, to the millisecond, as the progress stores it.
func later(at time.Time, days int) string {
	return at.Add(time.Duration(days) * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
}

// Record grades an answer and returns the progress with it added. The progress given is left
// as it was. The failure code is invalid_answer.
func Record(progress *Progress, question *Question, given Answer) (*Progress, *Outcome, *core.Failure) {
	refuse := func(message string) (*Progress, *Outcome, *core.Failure) {
		return nil, nil, &core.Failure{Code: "invalid_answer", Message: message}
	}
	offered := false
	for _, option := range question.Options {
		offered = offered || option.ID == given.Option
	}
	if !offered {
		return refuse("The question does not offer that option")
	}
	if !core.Valid(schema.Enum(Confidences...), given.Confidence) {
		return refuse("The confidence must be low, medium or high")
	}
	at, ok := timeOf(given.At)
	if !ok {
		return refuse("The time of the answer is not a timestamp")
	}
	if given.ElapsedMs != nil && (*given.ElapsedMs < 0 || *given.ElapsedMs > maxElapsedMs) {
		return refuse("The time taken must be between nothing and a day")
	}

	entry := Entry{QuestionID: question.ID}
	position := sort.Search(len(progress.Entries), func(i int) bool { return !jstext.Less(progress.Entries[i].QuestionID, question.ID) })
	found := position < len(progress.Entries) && progress.Entries[position].QuestionID == question.ID
	if found {
		entry = progress.Entries[position]
		// Answers to the question as it was say nothing about the question as it is.
		if entry.Fingerprint != question.Fingerprint {
			entry.Box = 0
		}
	}
	correct := given.Option == question.Answer
	switch {
	case !correct:
		entry.Box = 0
	case given.Confidence == ConfidenceLow:
		entry.Box = max(entry.Box, 1)
	default:
		entry.Box = min(entry.Box+1, lastBox)
	}
	entry.Fingerprint = question.Fingerprint
	entry.EvidenceIDs = append([]string{}, question.EvidenceIDs...)
	entry.DueAt = later(at, intervalDays[entry.Box])
	attempts := append(append([]Attempt{}, entry.Attempts...), Attempt{
		At: given.At, Answer: given.Option, Correct: correct, Confidence: given.Confidence, ElapsedMs: given.ElapsedMs, Fingerprint: question.Fingerprint,
	})
	entry.Attempts = attempts[max(0, len(attempts)-MaxAttempts):]

	entries := make([]Entry, 0, len(progress.Entries)+1)
	entries = append(entries, progress.Entries[:position]...)
	entries = append(entries, entry)
	if found {
		position++
	}
	entries = append(entries, progress.Entries[position:]...)
	return &Progress{Entries: entries}, &Outcome{Correct: correct, Box: entry.Box, DueAt: entry.DueAt}, nil
}

// ---------------------------------------------------------------------------------------------
// Where a learner stands with a question
// ---------------------------------------------------------------------------------------------

// Where a learner stands with one question. Nothing of this is stored: it follows from the
// answers and from the bank, so an index that changes cannot leave it out of date.
const (
	// Never answered.
	StateNew = "new"
	// Answered, and a record the answer rests on, or the text behind its evidence, has changed
	// since. What was learned may no longer be so.
	StateChanged = "changed"
	// Answered, and the question is not asked any more: what it rested on is no longer
	// confirmed, or its evidence can no longer be read.
	StateWithdrawn = "withdrawn"
	// The last answer was wrong.
	StateMissed = "missed"
	// The last answer was right, and it has not been right often enough yet.
	StateLearning = "learning"
	StateMastered = "mastered"
)

func (p *Progress) entry(questionID string) *Entry {
	position := sort.Search(len(p.Entries), func(i int) bool { return !jstext.Less(p.Entries[i].QuestionID, questionID) })
	if position < len(p.Entries) && p.Entries[position].QuestionID == questionID {
		return &p.Entries[position]
	}
	return nil
}

func stateOf(question *Question, entry *Entry) string {
	switch {
	case entry == nil:
		return StateNew
	case question == nil:
		return StateWithdrawn
	case entry.Fingerprint != question.Fingerprint:
		return StateChanged
	case !entry.Attempts[len(entry.Attempts)-1].Correct:
		return StateMissed
	case entry.Box >= masteredBox:
		return StateMastered
	}
	return StateLearning
}

// StateOf says where a learner stands with a question.
func StateOf(bank *Bank, progress *Progress, questionID string) string {
	return stateOf(bank.Question(questionID), progress.entry(questionID))
}

// Staleness is what of a learner's progress no longer stands, given the questions of the
// index as it is now.
type Staleness struct {
	// Answered questions whose records or evidence changed. They are asked again first.
	Changed []string
	// Answered questions that are not asked any more.
	Withdrawn []string
}

// JSON returns the staleness as a JSON object.
func (s Staleness) JSON() any {
	return jsonx.Object{{Key: "changed", Value: stringsJSON(s.Changed)}, {Key: "withdrawn", Value: stringsJSON(s.Withdrawn)}}
}

// Stale compares a learner's progress with the questions of the index as it is now. This is
// how progress is invalidated: by comparison, whenever it is read, and never by a step that
// an update of the index has to remember to run.
func Stale(bank *Bank, progress *Progress) Staleness {
	out := Staleness{Changed: []string{}, Withdrawn: []string{}}
	for i := range progress.Entries {
		entry := &progress.Entries[i]
		switch stateOf(bank.Question(entry.QuestionID), entry) {
		case StateChanged:
			out.Changed = append(out.Changed, entry.QuestionID)
		case StateWithdrawn:
			out.Withdrawn = append(out.Withdrawn, entry.QuestionID)
		}
	}
	return out
}

// Citing returns the answered questions that rested on any of some evidence records when they
// were last answered, ordered by ID. An update of the index that knows which evidence it is
// about to change can say what that will touch.
func Citing(progress *Progress, evidenceIDs []string) []string {
	wanted := map[string]bool{}
	for _, id := range evidenceIDs {
		wanted[id] = true
	}
	out := []string{}
	for i := range progress.Entries {
		for _, id := range progress.Entries[i].EvidenceIDs {
			if wanted[id] {
				out = append(out, progress.Entries[i].QuestionID)
				break
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------------------------
// What to ask next
// ---------------------------------------------------------------------------------------------

// Why a question is asked now.
const (
	ReasonChanged = "changed"
	ReasonDue     = "due"
	ReasonNew     = "new"
)

// NextRequest asks for the questions to put to a learner now.
type NextRequest struct {
	// The time of asking, as an ISO 8601 timestamp in UTC.
	Now string
	// Levels to ask at. All when empty.
	Levels []string
	// Ask only about this entity. Any when empty.
	EntityID string
	// Ask only what has evidence in this directory or under it; `.` or empty is every directory.
	Area string
	// A set of questions: SetIntro, or empty for every question.
	Set string
	// The most questions to return.
	Limit int
}

// Pick is a question to ask, and why now.
type Pick struct {
	Question *Question
	Reason   string
}

// NextCounts counts the questions a request covers, before its limit.
type NextCounts struct {
	Changed, Due, New int
	// Answered, and not due yet.
	Later int
}

// JSON returns the counts as a JSON object.
func (c NextCounts) JSON() any {
	return jsonx.Object{
		{Key: "changed", Value: c.Changed},
		{Key: "due", Value: c.Due},
		{Key: "new", Value: c.New},
		{Key: "later", Value: c.Later},
	}
}

// Next is what to ask a learner now.
type Next struct {
	Picks  []Pick
	Counts NextCounts
}

// SetIntro is the set to start with: the first IntroQuestions new questions, the map first (ADR
// 0064, ADR 0090).
const SetIntro = "intro"

// IntroQuestions is how many questions the set to start with holds at most.
const IntroQuestions = 10

// AskOrder is the order the templates take turns in when new questions are asked (ADR 0090,
// ADR 0153): the map first (what the commands do, what each part is for, how a process goes,
// what the words mean, which part does what), then why things are as they are, then how the
// parts connect (interactions), then what a change reaches (troubleshooting). A template not
// listed comes last, by its name.
var AskOrder = []string{
	"command-does", "part-role", "flow-step", "term-meaning", "role-part",
	"decision-context", "proposal-reason", "decision-why", "comment-reason", "setting-source", "conflict-subject", "proposal-change",
	"connection", "change-reaches",
}

// orderOf is where a template stands in AskOrder.
func orderOf(template string) int {
	for position, name := range AskOrder {
		if name == template {
			return position
		}
	}
	return len(AskOrder)
}

// inArea says whether a question has evidence in a directory or under it.
func inArea(question *Question, area string) bool {
	if area == "" || area == "." {
		return true
	}
	for _, at := range question.Areas {
		if at == area || strings.HasPrefix(at, area+"/") {
			return true
		}
	}
	return false
}

func (r NextRequest) covers(question *Question) bool {
	if !inArea(question, r.Area) {
		return false
	}
	if len(r.Levels) > 0 {
		found := false
		for _, level := range r.Levels {
			found = found || level == question.Level
		}
		if !found {
			return false
		}
	}
	if r.EntityID == "" {
		return true
	}
	for _, id := range question.EntityIDs {
		if id == r.EntityID {
			return true
		}
	}
	return false
}

// topicOf is the educational topic a question is about: the flow of a step, the part a
// connection starts from, or otherwise the first entity. Questions of one template take turns
// across topics when their importance is equal (ADR 0153).
func topicOf(question *Question) string {
	switch question.Template {
	case "flow-step":
		for _, id := range question.EntityIDs {
			if strings.HasPrefix(id, "flow:") && !strings.Contains(id, "/step-") {
				return id
			}
		}
	case "connection", "change-reaches", "comment-reason", "part-role", "role-part",
		"command-does", "term-meaning", "decision-context", "decision-why", "proposal-reason",
		"setting-source", "conflict-subject", "proposal-change":
		if len(question.EntityIDs) > 0 {
			return question.EntityIDs[0]
		}
	}
	if len(question.EntityIDs) > 0 {
		return question.EntityIDs[0]
	}
	return question.ID
}

// lessNewByImportance says whether a should be asked before b when only importance, difficulty
// and ID decide: importance first, then easier, then ID.
func lessNewByImportance(a, b *Question) bool {
	if a.Importance != b.Importance {
		return a.Importance > b.Importance
	}
	if a.Difficulty != b.Difficulty {
		return a.Difficulty < b.Difficulty
	}
	return jstext.Less(a.ID, b.ID)
}

// orderNewByImportanceAndTopic orders new questions of one template: importance first, and
// within the same importance, topics take turns so a session is not all about one flow or one
// part. Difficulty and ID break the remaining ties (ADR 0153).
func orderNewByImportanceAndTopic(questions []*Question) []*Question {
	if len(questions) < 2 {
		return questions
	}
	sort.SliceStable(questions, func(i, j int) bool { return lessNewByImportance(questions[i], questions[j]) })
	type band struct {
		importance int
		items      []*Question
	}
	var bands []band
	for _, question := range questions {
		if n := len(bands); n == 0 || bands[n-1].importance != question.Importance {
			bands = append(bands, band{importance: question.Importance, items: []*Question{question}})
			continue
		}
		bands[len(bands)-1].items = append(bands[len(bands)-1].items, question)
	}
	out := make([]*Question, 0, len(questions))
	for _, group := range bands {
		out = append(out, interleaveTopics(group.items)...)
	}
	return out
}

// interleaveTopics takes questions of one importance and returns them so that topics take
// turns: the best of each topic first, then a second of each, and so on. Within a topic,
// difficulty then ID decide.
func interleaveTopics(questions []*Question) []*Question {
	byTopic := map[string][]*Question{}
	for _, question := range questions {
		topic := topicOf(question)
		byTopic[topic] = append(byTopic[topic], question)
	}
	topics := make([]string, 0, len(byTopic))
	for topic := range byTopic {
		topics = append(topics, topic)
	}
	sort.SliceStable(topics, func(i, j int) bool {
		a, b := byTopic[topics[i]][0], byTopic[topics[j]][0]
		if a.Difficulty != b.Difficulty {
			return a.Difficulty < b.Difficulty
		}
		if topics[i] != topics[j] {
			return jstext.Less(topics[i], topics[j])
		}
		return jstext.Less(a.ID, b.ID)
	})
	for _, topic := range topics {
		sort.SliceStable(byTopic[topic], func(i, j int) bool {
			return lessNewByImportance(byTopic[topic][i], byTopic[topic][j])
		})
	}
	out := make([]*Question, 0, len(questions))
	for round := 0; ; round++ {
		any := false
		for _, topic := range topics {
			if round < len(byTopic[topic]) {
				any = true
				out = append(out, byTopic[topic][round])
			}
		}
		if !any {
			break
		}
	}
	return out
}

// NextQuestions chooses what to ask: first what changed since the learner answered it, then
// what is due, the longest overdue first, then what is new. The templates of new questions take
// turns in AskOrder, the map first, the most important of each first and distinct topics when
// importance ties, so that a session is not all of one kind (ADR 0090, ADR 0153).
func NextQuestions(bank *Bank, progress *Progress, request NextRequest) Next {
	now, _ := timeOf(request.Now)
	type due struct {
		question *Question
		at       time.Time
	}
	var changed, fresh []*Question
	var overdue []due
	next := Next{Picks: []Pick{}}
	for i := range bank.Questions {
		question := &bank.Questions[i]
		if !request.covers(question) {
			continue
		}
		entry := progress.entry(question.ID)
		switch stateOf(question, entry) {
		case StateNew:
			fresh = append(fresh, question)
		case StateChanged:
			changed = append(changed, question)
		default:
			if at, _ := timeOf(entry.DueAt); at.After(now) {
				next.Counts.Later++
			} else {
				overdue = append(overdue, due{question, at})
			}
		}
	}
	next.Counts.Changed, next.Counts.Due, next.Counts.New = len(changed), len(overdue), len(fresh)

	sort.SliceStable(changed, func(i, j int) bool { return jstext.Less(changed[i].ID, changed[j].ID) })
	sort.SliceStable(overdue, func(i, j int) bool {
		if !overdue[i].at.Equal(overdue[j].at) {
			return overdue[i].at.Before(overdue[j].at)
		}
		return jstext.Less(overdue[i].question.ID, overdue[j].question.ID)
	})
	// New questions by template: the most important of each first, then distinct topics when
	// importance ties, then the easiest (ADR 0086, ADR 0153). ID is only the last tie-break.
	byTemplate := map[string][]*Question{}
	for _, question := range fresh {
		byTemplate[question.Template] = append(byTemplate[question.Template], question)
	}
	for template, questions := range byTemplate {
		byTemplate[template] = orderNewByImportanceAndTopic(questions)
	}
	limit := request.Limit
	if request.Set == SetIntro {
		limit = min(limit, IntroQuestions)
	}

	add := func(question *Question, reason string) bool {
		if len(next.Picks) >= limit {
			return false
		}
		next.Picks = append(next.Picks, Pick{Question: question, Reason: reason})
		return true
	}
	for _, question := range changed {
		add(question, ReasonChanged)
	}
	for _, item := range overdue {
		add(item.question, ReasonDue)
	}
	// The templates take turns, in AskOrder, so that a session is not all of one kind (ADR 0090).
	templates := make([]string, 0, len(byTemplate))
	for template := range byTemplate {
		templates = append(templates, template)
	}
	sort.SliceStable(templates, func(i, j int) bool {
		if a, b := orderOf(templates[i]), orderOf(templates[j]); a != b {
			return a < b
		}
		return jstext.Less(templates[i], templates[j])
	})
	for round := 0; ; round++ {
		any := false
		for _, template := range templates {
			if round < len(byTemplate[template]) {
				any = true
				if !add(byTemplate[template][round], ReasonNew) {
					return next
				}
			}
		}
		if !any {
			break
		}
	}
	return next
}

// ---------------------------------------------------------------------------------------------
// What a learner does not know yet
// ---------------------------------------------------------------------------------------------

// The kinds of gap in what a learner knows, the worst first. These are gaps of the learner;
// what the index itself does not know is never asked about and is not among them.
const (
	// The last answer was wrong and given with high confidence.
	GapMisconception = "misconception"
	// The last answer was wrong.
	GapMissed = "missed"
	// What was learned may no longer be so: the question or its evidence changed.
	GapChanged = "changed"
	// The last answer was right and given with low confidence.
	GapShaky = "shaky"
	// Never answered.
	GapUnseen = "unseen"
)

// GapKinds lists every kind of gap, the worst first.
var GapKinds = []string{GapMisconception, GapMissed, GapChanged, GapShaky, GapUnseen}

// LearningGap is something about one entity, at one level, that a learner does not know yet.
type LearningGap struct {
	Kind  string
	Level string
	// The entity the questions ask about.
	EntityID    string
	QuestionIDs []string
}

// LevelSummary counts the questions of one level by where the learner stands with them.
type LevelSummary struct {
	Level                                           string
	Total, Mastered, Learning, Missed, Changed, New int
}

// ReviewRequest asks where a learner stands.
type ReviewRequest struct {
	Now string
	// The most gaps to list. All are counted.
	MaxGaps int
}

// Review is where a learner stands with the questions of a project.
type Review struct {
	Levels []LevelSummary
	// The worst first, then by level, then by entity.
	Gaps      []LearningGap
	GapsTotal int
	// Questions that can be asked now: changed, or due.
	Due int
	// Answered questions that are not asked any more.
	Withdrawn         int
	Attempts, Correct int
}

// JSON returns the review as a JSON object.
func (r Review) JSON() any {
	levels := make([]any, len(r.Levels))
	for i, level := range r.Levels {
		levels[i] = jsonx.Object{
			{Key: "level", Value: level.Level},
			{Key: "total", Value: level.Total},
			{Key: "mastered", Value: level.Mastered},
			{Key: "learning", Value: level.Learning},
			{Key: "missed", Value: level.Missed},
			{Key: "changed", Value: level.Changed},
			{Key: "new", Value: level.New},
		}
	}
	gaps := make([]any, len(r.Gaps))
	for i, gap := range r.Gaps {
		gaps[i] = jsonx.Object{
			{Key: "kind", Value: gap.Kind},
			{Key: "level", Value: gap.Level},
			{Key: "entityId", Value: gap.EntityID},
			{Key: "questionIds", Value: stringsJSON(gap.QuestionIDs)},
		}
	}
	return jsonx.Object{
		{Key: "levels", Value: levels},
		{Key: "attempts", Value: r.Attempts},
		{Key: "correct", Value: r.Correct},
		{Key: "due", Value: r.Due},
		{Key: "withdrawn", Value: r.Withdrawn},
		{Key: "gaps", Value: gaps},
		{Key: "gapsTotal", Value: r.GapsTotal},
	}
}

func gapOf(state string, entry *Entry) string {
	switch state {
	case StateNew:
		return GapUnseen
	case StateChanged:
		return GapChanged
	}
	last := entry.Attempts[len(entry.Attempts)-1]
	switch {
	case state == StateMissed && last.Confidence == ConfidenceHigh:
		return GapMisconception
	case state == StateMissed:
		return GapMissed
	case last.Confidence == ConfidenceLow:
		return GapShaky
	}
	return ""
}

// ReviewOf says where a learner stands: how much of each level is mastered, and what they
// do not know yet, by entity.
func ReviewOf(bank *Bank, progress *Progress, request ReviewRequest) Review {
	now, _ := timeOf(request.Now)
	review := Review{Levels: make([]LevelSummary, len(Levels)), Gaps: []LearningGap{}}
	rank := levelRanks()
	for position, level := range Levels {
		review.Levels[position].Level = level
	}
	severity := map[string]int{}
	for position, kind := range GapKinds {
		severity[kind] = position
	}
	type place struct{ kind, level, entityID string }
	gaps := map[place]int{}
	for i := range bank.Questions {
		question := &bank.Questions[i]
		entry := progress.entry(question.ID)
		state := stateOf(question, entry)
		summary := &review.Levels[rank[question.Level]]
		summary.Total++
		switch state {
		case StateNew:
			summary.New++
		case StateChanged:
			summary.Changed++
			review.Due++
		case StateMissed:
			summary.Missed++
		case StateLearning:
			summary.Learning++
		case StateMastered:
			summary.Mastered++
		}
		if state != StateNew && state != StateChanged {
			if at, _ := timeOf(entry.DueAt); !at.After(now) {
				review.Due++
			}
		}
		kind := gapOf(state, entry)
		if kind == "" {
			continue
		}
		at := place{kind, question.Level, question.EntityIDs[0]}
		position, found := gaps[at]
		if !found {
			position = len(review.Gaps)
			gaps[at] = position
			review.Gaps = append(review.Gaps, LearningGap{Kind: kind, Level: question.Level, EntityID: question.EntityIDs[0]})
		}
		review.Gaps[position].QuestionIDs = append(review.Gaps[position].QuestionIDs, question.ID)
	}
	for i := range progress.Entries {
		entry := &progress.Entries[i]
		if bank.Question(entry.QuestionID) == nil {
			review.Withdrawn++
		}
		for _, attempt := range entry.Attempts {
			review.Attempts++
			if attempt.Correct {
				review.Correct++
			}
		}
	}
	sort.SliceStable(review.Gaps, func(i, j int) bool {
		a, b := review.Gaps[i], review.Gaps[j]
		if a.Kind != b.Kind {
			return severity[a.Kind] < severity[b.Kind]
		}
		if a.Level != b.Level {
			return rank[a.Level] < rank[b.Level]
		}
		return jstext.Less(a.EntityID, b.EntityID)
	})
	review.GapsTotal = len(review.Gaps)
	review.Gaps = review.Gaps[:min(len(review.Gaps), max(request.MaxGaps, 0))]
	return review
}
