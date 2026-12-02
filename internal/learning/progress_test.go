package learning

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const (
	day0 = "2026-06-01T09:00:00.000Z"
	day1 = "2026-06-02T09:00:00.000Z"
	day2 = "2026-06-03T09:00:00.000Z"
	day5 = "2026-06-06T09:00:00.000Z"
)

func wrongOption(question *Question) string {
	for _, option := range question.Options {
		if option.ID != question.Answer {
			return option.ID
		}
	}
	return ""
}

// answer records an answer, right or wrong, and fails the test if it is refused.
func answer(t *testing.T, progress *Progress, question *Question, right bool, confidence, at string) *Progress {
	t.Helper()
	option := question.Answer
	if !right {
		option = wrongOption(question)
	}
	next, _, failure := Record(progress, question, Answer{Option: option, Confidence: confidence, At: at})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return next
}

func entryOf(progress *Progress, questionID string) *Entry {
	for i := range progress.Entries {
		if progress.Entries[i].QuestionID == questionID {
			return &progress.Entries[i]
		}
	}
	return nil
}

func TestAnAnswerIsGradedAndScheduled(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	elapsed := 4200
	empty := &Progress{}

	first, outcome, failure := Record(empty, question, Answer{Option: question.Answer, Confidence: ConfidenceHigh, At: day0, ElapsedMs: &elapsed})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "outcome", *outcome, Outcome{Correct: true, Box: 1, DueAt: day1})
	same(t, "the progress given is left as it was", len(empty.Entries), 0)
	same(t, "entry", first.Entries, []Entry{{
		QuestionID: question.ID, Fingerprint: question.Fingerprint, EvidenceIDs: []string{"ev:edges"}, Box: 1, DueAt: day1,
		Attempts: []Attempt{{At: day0, Answer: question.Answer, Correct: true, Confidence: ConfidenceHigh, ElapsedMs: &elapsed, Fingerprint: question.Fingerprint}},
	}})

	// Right again: the next interval is longer. One day, then three, seven, fourteen, thirty.
	second := answer(t, first, question, true, ConfidenceMedium, day1)
	same(t, "box and due after two right answers", [2]any{second.Entries[0].Box, second.Entries[0].DueAt}, [2]any{2, "2026-06-05T09:00:00.000Z"})
	later := second
	for range 6 {
		later = answer(t, later, question, true, ConfidenceHigh, day5)
	}
	same(t, "the last box and its interval", [2]any{later.Entries[0].Box, later.Entries[0].DueAt}, [2]any{5, "2026-07-06T09:00:00.000Z"})

	// Right without being sure is not promoted: it may have been a guess.
	guessed := answer(t, second, question, true, ConfidenceLow, day5)
	same(t, "box after a right answer given with low confidence", guessed.Entries[0].Box, 2)
	same(t, "a first right guess", answer(t, empty, question, true, ConfidenceLow, day0).Entries[0].Box, 1)

	// Wrong: back to the start, and due at once.
	missed, outcome, _ := Record(second, question, Answer{Option: wrongOption(question), Confidence: ConfidenceHigh, At: day5})
	same(t, "outcome of a wrong answer", *outcome, Outcome{Correct: false, Box: 0, DueAt: day5})
	same(t, "attempts kept", len(missed.Entries[0].Attempts), 3)
	if missed.Entries[0].Attempts[2].ElapsedMs != nil {
		t.Error("a time is recorded for an answer that was not timed")
	}

	// The history of one question is bounded.
	many := empty
	for range MaxAttempts + 5 {
		many = answer(t, many, question, true, ConfidenceHigh, day0)
	}
	same(t, "attempts kept", len(many.Entries[0].Attempts), MaxAttempts)
}

func TestAnAnswerThatCannotBeGradedIsRefused(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	negative := -1
	for name, given := range map[string]Answer{
		"an option the question does not offer": {Option: "z", Confidence: ConfidenceHigh, At: day0},
		"true for a multiple choice question":   {Option: "true", Confidence: ConfidenceHigh, At: day0},
		"a confidence that is not one":          {Option: question.Answer, Confidence: "certain", At: day0},
		"a time that is not one":                {Option: question.Answer, Confidence: ConfidenceHigh, At: "yesterday"},
		"a negative time taken":                 {Option: question.Answer, Confidence: ConfidenceHigh, At: day0, ElapsedMs: &negative},
	} {
		progress, outcome, failure := Record(&Progress{}, question, given)
		if failure == nil || failure.Code != "invalid_answer" || progress != nil || outcome != nil {
			t.Errorf("%s: %v %v %v", name, progress, outcome, failure)
		}
	}
}

// What is asked next: what changed under the learner, then what is due, then what is new, a
// level at a time.
func TestWhatIsAskedNext(t *testing.T) {
	index := world()
	bank := bankOf(t, index)
	edgeQuestion := about(t, bank, "connection", "rel:api-db")
	engine := about(t, bank, "connection", "rel:billing-store")
	decision := about(t, bank, "decision-context", "claim:retention-context")
	var impact *Question
	for _, question := range questionsOf(bank, "change-reaches") {
		if question.EntityIDs[0] == "svc:db" {
			impact = question
		}
	}

	progress := answer(t, &Progress{}, edgeQuestion, true, ConfidenceHigh, day0) // due on day 1
	progress = answer(t, progress, decision, false, ConfidenceHigh, day0)        // due at once
	progress = answer(t, progress, impact, true, ConfidenceHigh, day0)           // due on day 1
	progress = answer(t, progress, impact, true, ConfidenceHigh, day0)           // due on day 3
	progress = answer(t, progress, engine, true, ConfidenceHigh, day0)

	// The evidence of the engine claim changes after it was answered.
	changed := world()
	for i := range changed.Evidence {
		if changed.Evidence[i].ID == "ev:wire" {
			changed.Evidence[i].ContentHash = "sha256:" + strings.Repeat("e", 64)
		}
	}
	bank = bankOf(t, changed)

	next := NextQuestions(bank, progress, NextRequest{Now: day2, Limit: 100})
	total := len(bank.Questions)
	same(t, "counts", next.Counts, NextCounts{Changed: 1, Due: 2, New: total - 4, Later: 1})
	same(t, "all that can be asked now are picked", len(next.Picks), total-1)
	var reasons, ids []string
	for _, pick := range next.Picks[:4] {
		reasons = append(reasons, pick.Reason)
		ids = append(ids, pick.Question.ID)
	}
	same(t, "the first reasons", reasons, []string{ReasonChanged, ReasonDue, ReasonDue, ReasonNew})
	// The one missed was due first.
	same(t, "the first questions", ids[:3], []string{engine.ID, decision.ID, edgeQuestion.ID})

	// The templates of new questions take turns in AskOrder (ADR 0090), the most important of each
	// first; within one importance, topics take turns (ADR 0153); then the easiest (ADR 0086).
	fresh := next.Picks[3:]
	lastImportance := map[string]int{}
	for position, pick := range fresh {
		if pick.Reason != ReasonNew {
			t.Fatalf("new question %d is asked because it is %s", position, pick.Reason)
		}
		question := pick.Question
		key := question.Template + "/" + question.Level
		if before, seen := lastImportance[key]; seen && before < question.Importance {
			t.Errorf("%s (importance %d) is asked after a less important %s of the same template", question.ID, question.Importance, key)
		}
		lastImportance[key] = question.Importance
	}

	// Bounded, and filtered by level and by entity. The counts are of what the filter leaves.
	few := NextQuestions(bank, progress, NextRequest{Now: day2, Limit: 2})
	same(t, "a limit", [2]any{len(few.Picks), few.Counts}, [2]any{2, next.Counts})
	rationale := NextQuestions(bank, progress, NextRequest{Now: day2, Limit: 100, Levels: []string{LevelRationale}})
	for _, pick := range rationale.Picks {
		if pick.Question.Level != LevelRationale {
			t.Errorf("%s is not a rationale question", pick.Question.ID)
		}
	}
	same(t, "rationale counts", [2]int{rationale.Counts.Due, rationale.Counts.Changed}, [2]int{1, 0})
	store := NextQuestions(bank, progress, NextRequest{Now: day2, Limit: 100, EntityID: "svc:store"})
	for _, pick := range store.Picks {
		if !slices.Contains(pick.Question.EntityIDs, "svc:store") {
			t.Errorf("%s is not about the store", pick.Question.ID)
		}
	}
	if len(store.Picks) == 0 || len(store.Picks) >= len(next.Picks) {
		t.Errorf("%d questions about the store", len(store.Picks))
	}
}

// A learner's answer stands for the question as it was. When the text behind the evidence
// changes, or the evidence can no longer be read, the answer no longer stands.
func TestProgressIsInvalidatedWhenTheEvidenceChanges(t *testing.T) {
	index := world()
	bank := bankOf(t, index)
	engine := about(t, bank, "connection", "rel:billing-store")
	edgeQuestion := about(t, bank, "connection", "rel:api-db")
	progress := &Progress{}
	for range 3 {
		progress = answer(t, progress, engine, true, ConfidenceHigh, day0)
		progress = answer(t, progress, edgeQuestion, true, ConfidenceHigh, day0)
	}
	same(t, "both are mastered", [2]string{StateOf(bank, progress, engine.ID), StateOf(bank, progress, edgeQuestion.ID)}, [2]string{StateMastered, StateMastered})
	same(t, "nothing is stale", Stale(bank, progress), Staleness{Changed: []string{}, Withdrawn: []string{}})

	with := func(change func(*core.Evidence)) *Bank {
		copied := world()
		for i := range copied.Evidence {
			if copied.Evidence[i].ID == "ev:wire" {
				change(&copied.Evidence[i])
			}
		}
		return bankOf(t, copied)
	}

	// The text behind the locator changed: another hash.
	rewritten := with(func(evidence *core.Evidence) { evidence.ContentHash = "sha256:" + strings.Repeat("e", 64) })
	same(t, "after the text changed", Stale(rewritten, progress), Staleness{Changed: []string{engine.ID}, Withdrawn: []string{}})
	same(t, "state", [2]string{StateOf(rewritten, progress, engine.ID), StateOf(rewritten, progress, edgeQuestion.ID)}, [2]string{StateChanged, StateMastered})

	// The source moved to a new revision and the text is the same: the answer stands.
	recommitted := with(func(evidence *core.Evidence) { evidence.Revision = "r2" })
	same(t, "after a new revision with the same text", Stale(recommitted, progress), Staleness{Changed: []string{}, Withdrawn: []string{}})

	// The evidence went stale, or out of reach: the question is not asked any more.
	for _, availability := range []string{"stale", "inaccessible"} {
		gone := with(func(evidence *core.Evidence) { evidence.Availability = availability })
		same(t, "after the evidence became "+availability, Stale(gone, progress), Staleness{Changed: []string{}, Withdrawn: []string{engine.ID}})
		same(t, "state", StateOf(gone, progress, engine.ID), StateWithdrawn)
		for _, pick := range NextQuestions(gone, progress, NextRequest{Now: day5, Limit: 100}).Picks {
			if pick.Question.ID == engine.ID {
				t.Error("a withdrawn question is asked")
			}
		}
	}
	// It came back as it was: so does the progress.
	same(t, "state when the evidence is as it was again", StateOf(bank, progress, engine.ID), StateMastered)

	// Answering the changed question starts it over, against what it rests on now.
	changed := rewritten.Question(engine.ID)
	again := answer(t, progress, changed, true, ConfidenceHigh, day5)
	entry := entryOf(again, engine.ID)
	same(t, "box, fingerprint and state after answering again", [3]any{entry.Box, entry.Fingerprint, StateOf(rewritten, again, engine.ID)}, [3]any{1, changed.Fingerprint, StateLearning})
	same(t, "the earlier attempts are kept, each with what it was answered against",
		[2]string{entry.Attempts[0].Fingerprint, entry.Attempts[3].Fingerprint}, [2]string{engine.Fingerprint, changed.Fingerprint})

	// Which answered questions rest on some evidence: what an update of the index can ask
	// before it writes anything.
	same(t, "citing the engine evidence", Citing(progress, []string{"ev:wire", "ev:nothing"}), []string{engine.ID})
	same(t, "citing both", len(Citing(progress, []string{"ev:wire", "ev:edges"})), 2)
	same(t, "citing none", Citing(progress, nil), []string{})
}

func TestLearningGapsAreFound(t *testing.T) {
	index := world()
	bank := bankOf(t, index)
	engine := about(t, bank, "connection", "rel:billing-store")
	edgeQuestion := about(t, bank, "connection", "rel:api-db")
	decision := about(t, bank, "decision-context", "claim:retention-context")
	queueSize := about(t, bank, "connection", "rel:search-store")
	justified := about(t, bank, "decision-context", "claim:replicas-context")

	progress := answer(t, &Progress{}, engine, false, ConfidenceHigh, day0)  // sure, and wrong
	progress = answer(t, progress, edgeQuestion, false, ConfidenceLow, day0) // wrong
	progress = answer(t, progress, decision, true, ConfidenceLow, day0)      // right, unsure
	progress = answer(t, progress, queueSize, true, ConfidenceHigh, day0)    // right: learning
	for range 3 {
		progress = answer(t, progress, justified, true, ConfidenceHigh, day0) // mastered
	}

	review := ReviewOf(bank, progress, ReviewRequest{Now: day2, MaxGaps: 1000})
	total := len(bank.Questions)
	sum := LevelSummary{}
	for position, level := range review.Levels {
		same(t, "level", level.Level, Levels[position])
		sum.Total += level.Total
		sum.Mastered += level.Mastered
		sum.Learning += level.Learning
		sum.Missed += level.Missed
		sum.Changed += level.Changed
		sum.New += level.New
	}
	same(t, "all levels together", sum, LevelSummary{Total: total, Mastered: 1, Learning: 2, Missed: 2, New: total - 5})
	same(t, "attempts, right ones, due now", [3]int{review.Attempts, review.Correct, review.Due}, [3]int{7, 5, 4})

	// The worst first: what the learner was sure of and got wrong.
	same(t, "the first gaps", review.Gaps[:3], []LearningGap{
		{Kind: GapMisconception, Level: LevelRelationships, EntityID: "svc:billing", QuestionIDs: []string{engine.ID}},
		{Kind: GapMissed, Level: LevelRelationships, EntityID: "svc:api", QuestionIDs: []string{edgeQuestion.ID}},
		{Kind: GapShaky, Level: LevelRationale, EntityID: "dec:retention", QuestionIDs: []string{decision.ID}},
	})
	unseen := 0
	for _, gap := range review.Gaps[3:] {
		if gap.Kind != GapUnseen {
			t.Errorf("a gap of kind %s after the first three", gap.Kind)
		}
		unseen += len(gap.QuestionIDs)
		if slices.Contains(gap.QuestionIDs, queueSize.ID) || slices.Contains(gap.QuestionIDs, justified.ID) {
			t.Error("a question answered right, and not by a guess, is listed as a gap")
		}
	}
	same(t, "questions never answered", unseen, total-5)
	same(t, "gaps in all", review.GapsTotal, len(review.Gaps))

	// The list is bounded and says how much there is.
	short := ReviewOf(bank, progress, ReviewRequest{Now: day2, MaxGaps: 2})
	same(t, "a bounded list", [2]int{len(short.Gaps), short.GapsTotal}, [2]int{2, review.GapsTotal})

	// What changed under the learner is a gap of its own kind, and what was withdrawn is counted.
	changed := world()
	for i := range changed.Evidence {
		switch changed.Evidence[i].ID {
		case "ev:search":
			changed.Evidence[i].ContentHash = "sha256:" + strings.Repeat("e", 64)
		case "ev:wire":
			changed.Evidence[i].Availability = "stale"
		}
	}
	later := ReviewOf(bankOf(t, changed), progress, ReviewRequest{Now: day2, MaxGaps: 1000})
	found := false
	for _, gap := range later.Gaps {
		found = found || (gap.Kind == GapChanged && slices.Contains(gap.QuestionIDs, queueSize.ID))
	}
	same(t, "the changed question is a gap, and one is withdrawn", [2]any{found, later.Withdrawn}, [2]any{true, 1})
}

func TestProgressIsReadAndWrittenAsJSON(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	elapsed := 1500
	progress, _, _ := Record(&Progress{}, question, Answer{Option: question.Answer, Confidence: ConfidenceHigh, At: day0, ElapsedMs: &elapsed})
	progress = answer(t, progress, about(t, bank, "connection", "rel:billing-store"), false, ConfidenceLow, day0)
	state := &State{Key: testKey, Progress: *progress}

	text := SerializeState(state)
	if !strings.HasSuffix(text, "\n") || !strings.Contains(text, `"format": 1`) {
		t.Errorf("serialized:\n%s", text)
	}
	back, failure := ParseState(text)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "a state written and read", back, state)
	same(t, "written again", SerializeState(back), text)

	// The progress alone, as a browser keeps it: the same entries, and no key.
	shared := jsonx.Stringify(progress.JSON(), 0)
	if strings.Contains(shared, testKey) || !strings.HasPrefix(shared, `{"format":1,"questions":[{"questionId":`) {
		t.Errorf("progress as JSON: %s", shared)
	}
	value, _ := jsonx.Parse(shared)
	parsed, failure := ParseProgress(value)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "progress written and read", parsed, progress)

	fresh := NewState(testKey)
	same(t, "a new state", [2]any{fresh.Key, len(fresh.Progress.Entries)}, [2]any{testKey, 0})
	if _, failure := ParseState(SerializeState(fresh)); failure != nil {
		t.Error(failure.Message)
	}
}

// The file is input like any other: what does not fit is refused, not repaired.
func TestAProgressFileThatDoesNotFitIsRefused(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	progress := answer(t, &Progress{}, question, true, ConfidenceHigh, day0)
	good := SerializeState(&State{Key: testKey, Progress: *progress})
	if _, failure := ParseState(good); failure != nil {
		t.Fatal(failure.Message)
	}
	for name, edit := range map[string][2]string{
		"another format":                  {`"format": 1`, `"format": 2`},
		"a key that is not one":           {testKey, "secret"},
		"a box that does not exist":       {`"box": 1`, `"box": 9`},
		"a due time that is not a time":   {`"dueAt": "` + day1 + `"`, `"dueAt": "tomorrow"`},
		"a fingerprint that is not one":   {`"fingerprint": "` + question.Fingerprint + `"`, `"fingerprint": "<script>"`},
		"an answer that is no option ID":  {`"answer": "` + question.Answer + `"`, `"answer": "<b>"`},
		"a confidence that is not one":    {`"confidence": "high"`, `"confidence": "total"`},
		"a question ID that is not an ID": {`"questionId": "` + question.ID + `"`, `"questionId": "a b"`},
	} {
		if !strings.Contains(good, edit[0]) {
			t.Fatalf("%s: the state does not hold %s", name, edit[0])
		}
		state, failure := ParseState(strings.Replace(good, edit[0], edit[1], 1))
		if failure == nil || failure.Code != "invalid_progress" || state != nil {
			t.Errorf("%s: %v %v", name, state, failure)
		}
	}
	for name, text := range map[string]string{"not JSON": "{", "not an object": "[]", "nothing": ""} {
		if state, failure := ParseState(text); failure == nil || failure.Code != "invalid_progress" || state != nil {
			t.Errorf("%s is accepted", name)
		}
	}
	twice := &State{Key: testKey, Progress: Progress{Entries: []Entry{progress.Entries[0], progress.Entries[0]}}}
	if state, failure := ParseState(SerializeState(twice)); failure == nil || state != nil {
		t.Error("the same question twice is accepted")
	}
}

func TestAKeyIsSixtyFourHexDigits(t *testing.T) {
	for key, want := range map[string]bool{testKey: true, strings.Repeat("0", 64): true, strings.Repeat("0", 63): false, strings.Repeat("G", 64): false, "": false} {
		if ValidKey(key) != want {
			t.Errorf("ValidKey(%q) = %v", key, !want)
		}
	}
}

// A document that carries questions carries a bounded number of them: some of every level,
// the easiest first, and says how many there are in all.
func TestABankCanBeLimited(t *testing.T) {
	bank := bankOf(t, world())
	total := len(bank.Questions)
	same(t, "a limit above the total changes nothing", jsonx.Stringify(bank.Limited(total+10).JSON(), 0), jsonx.Stringify(bank.JSON(), 0))

	limited := bank.Limited(6)
	same(t, "questions and total", [2]int{len(limited.Questions), limited.Total}, [2]int{6, total})
	first := map[string]bool{}
	for _, pick := range NextQuestions(bank, &Progress{}, NextRequest{Limit: 6}).Picks {
		first[pick.Question.ID] = true
	}
	for i := range limited.Questions {
		question := &limited.Questions[i]
		if !first[question.ID] {
			t.Errorf("%s is kept, and a learner who has answered nothing is not asked it first", question.ID)
		}
		if limited.Question(question.ID) == nil || bank.Question(question.ID) == nil {
			t.Errorf("%s cannot be found", question.ID)
		}
		if i > 0 {
			before := &limited.Questions[i-1]
			if slices.Index(Levels, before.Level) > slices.Index(Levels, question.Level) || (before.Level == question.Level && before.ID >= question.ID) {
				t.Errorf("%s comes before %s", before.ID, question.ID)
			}
		}
	}
	same(t, "what was left out of the index is still counted", limited.NotAsked, bank.NotAsked)
	object := limited.JSON().(jsonx.Object)
	total64, _ := object.Get("total")
	same(t, "total as JSON", total64, total)
}

func TestWhatALearnerIsToldIsOneShapeOfJSON(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "connection", "rel:api-db")
	progress := answer(t, &Progress{}, question, false, ConfidenceHigh, day0)
	review := ReviewOf(bank, progress, ReviewRequest{Now: day2, MaxGaps: 1})
	text := jsonx.Stringify(review.JSON(), 0)
	if !strings.HasPrefix(text, `{"levels":[{"level":"recognition","total":`) ||
		!strings.Contains(text, `"attempts":1,"correct":0,"due":1,"withdrawn":0,"gaps":[{"kind":"misconception","level":"relationships","entityId":"svc:api","questionIds":["`+question.ID+`"]}],"gapsTotal":`) {
		t.Errorf("a review as JSON: %s", text)
	}
	next := NextQuestions(bank, progress, NextRequest{Now: day2, Limit: 1})
	same(t, "counts as JSON", jsonx.Stringify(next.Counts.JSON(), 0), `{"changed":0,"due":1,"new":`+jsonx.Stringify(len(bank.Questions)-1, 0)+`,"later":0}`)
	same(t, "staleness as JSON", jsonx.Stringify(Stale(bank, progress).JSON(), 0), `{"changed":[],"withdrawn":[]}`)
}
