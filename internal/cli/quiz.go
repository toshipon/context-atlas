package cli

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/terms"
)

// ---------------------------------------------------------------------------------------------
// The learner's file
// ---------------------------------------------------------------------------------------------

const (
	// Where an earlier version kept a learner's file: in the project, next to the index.
	projectLearningFile = atlasDirectory + "/" + storage.LearningFileName
	// Questions listed or asked in one call, by default and at most.
	defaultQuestions = 10
	maxQuestions     = 100
	// Gaps of a learner listed in one call, by default.
	defaultGaps = 20
	// Times a session asks again for an option the question does not offer.
	maxRetries = 3
)

// randomKey is a new key for a learner's file, from the system's source of randomness.
func randomKey() (string, error) {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(key[:]), nil
}

// learnerPlace is a directory a learner's file may be in, and that file as output says it, with
// no absolute path.
type learnerPlace struct {
	directory, shown string
}

// learnerPlaces is where the learner's file of a project is kept and where it may have been kept
// before, in the order they are looked at (ADR 0097, amended): in the home of the person, apart
// from every project, under the ID the project is registered by, or under a hash of its directory
// when it is registered by none; then under that hash, for a project registered since; then in
// the project, where an earlier version kept it.
func learnerPlaces(in input) ([]learnerPlace, *core.Failure) {
	home, shownHome, failure := personalHome(in.io)
	if failure != nil {
		return nil, failure
	}
	projects, _, failure := loadProjects(in.io)
	if failure != nil {
		return nil, failure
	}
	directory := canonicalDirectory(in.project.directory)
	sum := sha256.Sum256([]byte(directory))
	hashed := "learning/directories/" + hex.EncodeToString(sum[:16])
	place := func(relative string) learnerPlace {
		return learnerPlace{filepath.Join(home, filepath.FromSlash(relative)), shownHome + "/" + relative + "/" + storage.LearningFileName}
	}
	var places []learnerPlace
	for _, project := range projects {
		if canonicalDirectory(project.directory) == directory {
			places = append(places, place("learning/projects/"+project.name))
			break
		}
	}
	return append(places, place(hashed), learnerPlace{in.project.atlasDirectory, projectLearningFile + " of the project"}), nil
}

// canonicalDirectory is a directory with its links resolved, as far as they can be.
func canonicalDirectory(directory string) string {
	if resolved, err := filepath.EvalSymlinks(directory); err == nil {
		return resolved
	}
	return filepath.Clean(directory)
}

// openLearning loads the learner's state, or starts one. A state that is started is written
// at once: the fingerprints of the questions are made with its key, and they can be compared
// only as long as the key stays. A file found where it was kept before is read where it is by a
// command that only reads, and moved to where it is kept now, with a line that says so, only by
// one that writes an answer (writes): reading a project, such as a fixture, never moves its file
// into the home of whoever reads it. A file that does not load is left alone; it may hold all the
// answers there are. The failure codes are no_home, invalid_projects, invalid_progress and
// save_failed.
func openLearning(in input, writes bool) (*learning.State, learnerPlace, *core.Failure) {
	places, failure := learnerPlaces(in)
	if failure != nil {
		return nil, learnerPlace{}, failure
	}
	kept := places[0]
	for _, place := range places {
		state, failure, err := storage.LoadLearning(place.directory)
		switch {
		case err != nil:
			// The cause may name a local path, so it is not repeated.
			return nil, kept, fail("invalid_progress", place.shown+" could not be read")
		case failure == nil && !writes:
			return state, place, nil
		case failure == nil:
			if place != kept {
				if err := storage.SaveLearning(kept.directory, state); err != nil {
					return nil, kept, fail("save_failed", "Could not write "+kept.shown+"; "+place.shown+" is untouched")
				}
				if err := storage.RemoveLearning(place.directory); err != nil {
					return nil, kept, fail("save_failed", "Could not remove "+place.shown+" after it was written to "+kept.shown)
				}
				if in.io.Stderr != nil {
					in.io.Stderr("Moved your answers from " + place.shown + " to " + kept.shown + ".\n")
				}
			}
			return state, kept, nil
		case failure.Code != "not_found":
			return nil, kept, fail("invalid_progress", place.shown+" does not load. Move it away to start again; the answers in it are then lost.\n"+failure.Message)
		}
	}
	newKey := in.io.NewKey
	if newKey == nil {
		newKey = randomKey
	}
	key, err := newKey()
	if err != nil || !learning.ValidKey(key) {
		return nil, kept, fail("save_failed", "Could not make a key for "+kept.shown)
	}
	state := learning.NewState(key)
	if failure := saveLearning(kept, state); failure != nil {
		return nil, kept, failure
	}
	return state, kept, nil
}

func saveLearning(place learnerPlace, state *learning.State) *core.Failure {
	if err := storage.SaveLearning(place.directory, state); err != nil {
		return fail("save_failed", "Could not write "+place.shown+"; what was there is untouched")
	}
	return nil
}

// keptIn says where a learner's answers are written (ADR 0097, decision 7, amended).
func keptIn(place learnerPlace) string {
	return "Your answers are kept on this machine in " + place.shown + ", outside the project."
}

// questionsOf writes the questions of an index with the key of this project's learner. It is
// what the explorer is given too, so that a page and the command line ask the same questions.
func questionsOf(in input, opened *openedIndex, writes bool) (*learning.State, learnerPlace, *learning.Bank, *core.Failure) {
	state, place, failure := openLearning(in, writes)
	if failure != nil {
		return nil, place, nil, failure
	}
	return state, place, learning.Generate(opened.index, opened.graph, state.Key), nil
}

// ---------------------------------------------------------------------------------------------
// quiz
// ---------------------------------------------------------------------------------------------

type quiz struct {
	in     input
	opened *openedIndex
	state  *learning.State
	// Where the learner's file is kept.
	place learnerPlace
	bank  *learning.Bank
	// The text is read in Japanese: a text of a source in another language is marked (ADR 0097).
	japanese bool
}

// openQuiz opens the questions and the learner's state; writes says whether the command writes an
// answer.
func openQuiz(in input, writes bool) (*quiz, *core.Failure) {
	// The index first: a project without one gets no learner's file.
	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	state, place, bank, failure := questionsOf(in, opened, writes)
	if failure != nil {
		return nil, failure
	}
	return &quiz{in: in, opened: opened, state: state, place: place, bank: bank, japanese: languageOfRun(in) == "ja"}, nil
}

// The longest a text of a source in another language is shown in Japanese, in UTF-16 code units.
const originalLength = 100

// nameOf is what a question gives or offers, as text shows it: the name of an entity, whose ID is
// listed with the records after the answer, or a text. On a Japanese page a text of a source in
// another language is marked as the original and cut short; it is never translated (ADR 0097).
func (q *quiz) nameOf(text, entityID string, alike bool) string {
	if entityID != "" || !q.japanese || !(isProse(text) || alike && terms.IsEnglishQuote(text)) || hasJapanese(text) {
		return text
	}
	// A sentence the linker of settings writes in its own voice is said in Japanese, as the
	// explorer says it (`says-another-value` and `asks-another-value` of
	// packages/explorer/src/i18n/sentences.ts).
	if found := saysAnotherValue.FindStringSubmatch(text); found != nil {
		return found[1] + " の " + found[4] + " 行目は " + found[2] + " " + found[3] + " としていますが、設定は " + found[5] + " です。"
	}
	if found := asksAnotherValue.FindStringSubmatch(text); found != nil {
		return found[1] + " は " + found[2] + " " + found[3] + " を求めていて、閉じていません。設定は " + found[4] + " です。"
	}
	if jstext.Len16(text) > originalLength {
		cut := jstext.Slice16(text, originalLength)
		if space := strings.LastIndexByte(cut, ' '); space > originalLength/2 {
			cut = cut[:space]
		}
		text = strings.TrimRight(strings.TrimSuffix(cut, "…"), " ,;:") + "…"
	}
	return "原文（英語）「" + text + "」"
}

var (
	saysAnotherValue = regexp.MustCompile(`^(\S+) says (\S+) (\S+) at line (\d+); the configuration sets (.+)\.$`)
	asksAnotherValue = regexp.MustCompile(`^(\S+) asks for (\S+) (\S+) and is not closed; the configuration sets (.+)\.$`)
)

// isProse says whether a text is a sentence, not a name or a value: three words or more of
// letters alone ("14 days (ADR 0003)" is a value with what names it).
func isProse(text string) bool {
	words := 0
	for _, field := range strings.Fields(text) {
		field = strings.Trim(field, ".,;:!?()[]\"'`")
		letters := len(field) >= 2
		for _, r := range field {
			letters = letters && unicode.IsLetter(r)
		}
		if letters {
			words++
		}
	}
	return words >= 3
}

// hasJapanese says whether a text holds a letter of Japanese.
func hasJapanese(text string) bool {
	for _, r := range text {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) {
			return true
		}
	}
	return false
}

// marksAlike says whether the options of a question are marked as the original alike: when one
// of them is a sentence of a source, every option in English is, so that no mark gives the
// answer away (the interviews of 2026-11-30). The explorer decides it the same way (`marksAlike`
// of packages/explorer/src/views/learn.ts).
func marksAlike(question *learning.Question) bool {
	if question.Kind == learning.KindTrueFalse {
		return false
	}
	for _, option := range question.Options {
		if option.EntityID == "" && isProse(option.Text) {
			return true
		}
	}
	return false
}

// shown is a question as a learner sees it before answering.
func (q *quiz) shown(question *learning.Question) []string {
	lines := []string{"  Goal: " + question.Objective, "  " + question.Prompt}
	for _, given := range question.Given {
		lines = append(lines, "    "+given.Label+": "+q.nameOf(given.Text, given.EntityID, false))
	}
	for _, option := range question.Options {
		lines = append(lines, "      "+option.ID+") "+q.nameOf(option.Text, option.EntityID, marksAlike(question)))
	}
	return lines
}

func optionIDs(question *learning.Question) string {
	ids := make([]string, len(question.Options))
	for i, option := range question.Options {
		ids[i] = option.ID
	}
	return strings.Join(ids, "|")
}

// nextRequestOf reads which questions a command line asks for.
func nextRequestOf(in input) (learning.NextRequest, *core.Failure) {
	arguments := in.arguments
	request := learning.NextRequest{Now: in.io.Now(), Levels: arguments.lists["level"], Limit: defaultQuestions}
	for _, level := range request.Levels {
		known := false
		for _, candidate := range learning.Levels {
			known = known || candidate == level
		}
		if !known {
			return request, fail(usage, "--level must be one of "+strings.Join(learning.Levels, ", "))
		}
	}
	if entity, given := arguments.value("entity"); given {
		if !core.Valid(core.IDSchema, entity) {
			return request, fail(usage, "--entity must be the ID of an entity")
		}
		request.EntityID = entity
	}
	if set, given := arguments.value("set"); given {
		if set != learning.SetIntro {
			return request, fail(usage, "--set must be "+learning.SetIntro+": the "+number(learning.IntroQuestions)+" questions to start with")
		}
		request.Set = set
	}
	if area, given := arguments.value("area"); given {
		clean := strings.TrimSuffix(area, "/")
		if clean == "" || strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") || strings.HasSuffix(clean, "/..") {
			return request, fail(usage, "--area must be a directory of the project, relative to its root")
		}
		request.Area = clean
	}
	limit, valid := integerOption(arguments, "limit")
	if !valid || (limit != nil && (*limit < 1 || *limit > maxQuestions)) {
		return request, fail(usage, "--limit must be a whole number from 1 to "+number(maxQuestions))
	}
	if limit != nil {
		request.Limit = int(*limit)
	}
	return request, nil
}

func plural(count int, one, many string) string {
	if count == 1 {
		return number(count) + " " + one
	}
	return number(count) + " " + many
}

// list says what to ask now. It shows no answer.
func (q *quiz) list(request learning.NextRequest) (*output, *core.Failure) {
	next := learning.NextQuestions(q.bank, &q.state.Progress, request)
	stale := learning.Stale(q.bank, &q.state.Progress)

	questions := make([]any, len(next.Picks))
	text := []string{
		"To ask now: " + number(next.Counts.Changed) + " changed since you answered, " + number(next.Counts.Due) + " due, " + number(next.Counts.New) +
			" new. " + number(next.Counts.Later) + " answered and not due yet.",
	}
	if len(stale.Withdrawn) > 0 {
		text = append(text, plural(len(stale.Withdrawn), "question you answered is", "questions you answered are")+
			" not asked any more: what they rested on is no longer confirmed, or its evidence can no longer be read.")
	}
	for position, pick := range next.Picks {
		question := pick.Question
		questions[position] = append(question.LearnerJSON().(jsonx.Object), jsonx.Member{Key: "reason", Value: pick.Reason})
		text = append(text, "", number(position+1)+". "+question.ID+"  ["+pick.Reason+", "+question.Level+", difficulty "+number(question.Difficulty)+"]")
		text = append(text, q.shown(question)...)
		text = append(text, "  Answer with: atlas quiz answer "+question.ID+" <"+optionIDs(question)+">")
	}
	if len(next.Picks) == 0 {
		text = append(text, "Nothing to ask now.")
	}
	data := jsonx.Object{
		{Key: "questions", Value: questions},
		{Key: "counts", Value: next.Counts.JSON()},
		{Key: "total", Value: q.bank.Total},
		{Key: "stale", Value: stale.JSON()},
		{Key: "notAsked", Value: q.bank.NotAsked.JSON()},
	}
	if request.Set == learning.SetIntro {
		set, said := q.setOf(request, next)
		data = append(data, jsonx.Member{Key: "set", Value: set})
		text = append(text, said...)
	}
	return &output{data: data, text: text}, nil
}

// setOf is what the set to start with came to, and, when it is short, why (ADR 0097): the
// project gives fewer questions, what was asked for covers fewer, or the rest are answered and
// not due yet.
func (q *quiz) setOf(request learning.NextRequest, next learning.Next) (jsonx.Object, []string) {
	given := len(next.Picks)
	set := jsonx.Object{{Key: "name", Value: learning.SetIntro}, {Key: "size", Value: learning.IntroQuestions}, {Key: "given", Value: given}}
	if given >= learning.IntroQuestions {
		return set, nil
	}
	opening := "The set to start with is " + number(learning.IntroQuestions) + " questions; "
	covered := next.Counts.Changed + next.Counts.Due + next.Counts.New + next.Counts.Later
	notAsked := q.bank.NotAsked
	switch {
	case q.bank.Total < learning.IntroQuestions:
		return append(set, jsonx.Member{Key: "short", Value: "project"}), []string{"", opening + "this project gives " + number(q.bank.Total) + " in all. " +
			"Nothing is asked about what the index does not hold as confirmed with evidence that can be read: " +
			number(notAsked.Inference) + " inferred, " + number(notAsked.Proposal) + " proposed, " + number(notAsked.Unknown) + " unknown and " +
			number(notAsked.Conflict) + " disputed records."}
	case covered < learning.IntroQuestions:
		return append(set, jsonx.Member{Key: "short", Value: "request"}), []string{"", opening + "what you asked for covers " + number(covered) + "."}
	default:
		return append(set, jsonx.Member{Key: "short", Value: "answered"}), []string{"", opening + number(given) + " can be asked now. The others you answered are not due yet."}
	}
}

// recordOf finds a record of the index by its ID.
func (q *quiz) recordOf(id string) core.Record {
	index := q.opened.index
	for i := range index.Entities {
		if index.Entities[i].ID == id {
			return &index.Entities[i]
		}
	}
	for i := range index.Relationships {
		if index.Relationships[i].ID == id {
			return &index.Relationships[i]
		}
	}
	for i := range index.Claims {
		if index.Claims[i].ID == id {
			return &index.Claims[i]
		}
	}
	return nil
}

func recordLine(record core.Record) string {
	status := "  [" + record.Asserted().Status + "]"
	switch r := record.(type) {
	case *core.Entity:
		return r.ID + "  " + r.Name + status
	case *core.Relationship:
		return r.From + " -" + r.Type + "-> " + r.To + status
	case *core.Claim:
		return r.ID + status + " " + r.Statement
	}
	return record.RecordID() + status
}

func locatorLine(reference query.EvidenceReference) string {
	line := reference.ID + "  " + reference.Locator.Path
	if lines := reference.Locator.Lines; lines != nil {
		line += ", lines " + number(lines.Start) + "-" + number(lines.End)
	}
	return line + "  (" + reference.Locator.SourceID + ", revision " + reference.Revision + ")"
}

// graded is an answer with everything that shows why it is right or wrong: the question with
// its answer, the records it rests on, where their evidence is, and what is recorded as
// unknown or disputed about its entities.
type graded struct {
	data jsonx.Object
	text []string
}

func (q *quiz) grade(question *learning.Question, given learning.Answer) (*graded, *core.Failure) {
	progress, outcome, failure := learning.Record(&q.state.Progress, question, given)
	if failure != nil {
		return nil, failure
	}
	q.state.Progress = *progress
	if failure := saveLearning(q.place, q.state); failure != nil {
		return nil, failure
	}

	var right learning.Option
	for _, option := range question.Options {
		if option.ID == question.Answer {
			right = option
		}
	}
	text := []string{"Right."}
	if !outcome.Correct {
		text = []string{"Wrong. The answer is " + right.ID + ") " + q.nameOf(right.Text, right.EntityID, marksAlike(question)) + "."}
	}
	text = append(text, question.Explanation, "Why it matters: "+question.Matters, "Rests on:")
	records := make([]any, 0, len(question.RecordIDs))
	for _, id := range question.RecordIDs {
		if record := q.recordOf(id); record != nil {
			records = append(records, record)
			text = append(text, "  "+recordLine(record))
		}
	}
	text = append(text, "Evidence:")
	evidence := make([]any, 0, len(question.EvidenceIDs))
	for _, id := range question.EvidenceIDs {
		if resolved := q.opened.graph.Evidence(id); resolved != nil {
			reference := query.ReferenceOf(resolved)
			evidence = append(evidence, reference)
			text = append(text, "  "+locatorLine(reference))
		}
	}
	caveats := make([]any, 0, len(question.Caveats))
	if len(question.Caveats) > 0 {
		text = append(text, "Also recorded about this, and not asked, because it is not confirmed:")
	}
	for _, caveat := range question.Caveats {
		if record := q.recordOf(caveat.RecordID); record != nil {
			caveats = append(caveats, record)
			text = append(text, "  "+recordLine(record))
		}
	}
	state := learning.StateOf(q.bank, &q.state.Progress, question.ID)
	if outcome.Correct {
		text = append(text, "Due again "+outcome.DueAt+" (box "+number(outcome.Box)+" of 5).")
	} else {
		text = append(text, "Due again now.")
	}
	text = append(text, keptIn(q.place))
	return &graded{
		data: jsonx.Object{
			{Key: "learningFile", Value: q.place.shown},
			{Key: "questionId", Value: question.ID},
			{Key: "correct", Value: outcome.Correct},
			{Key: "given", Value: given.Option},
			{Key: "answer", Value: question.Answer},
			{Key: "question", Value: question.JSON()},
			{Key: "records", Value: records},
			{Key: "evidence", Value: evidence},
			{Key: "caveats", Value: caveats},
			{Key: "progress", Value: jsonx.Object{{Key: "state", Value: state}, {Key: "box", Value: outcome.Box}, {Key: "dueAt", Value: outcome.DueAt}}},
		},
		text: text,
	}, nil
}

func confidenceOf(text string) (string, bool) {
	switch jstext.ToLower(jstext.Trim(text)) {
	case "l", learning.ConfidenceLow:
		return learning.ConfidenceLow, true
	case "", "m", learning.ConfidenceMedium:
		return learning.ConfidenceMedium, true
	case "h", learning.ConfidenceHigh:
		return learning.ConfidenceHigh, true
	}
	return "", false
}

// answerOf reads the answer a command line gives: a question ID, an option, and optionally how
// sure the learner is and how long it took.
func answerOf(in input) (string, learning.Answer, *core.Failure) {
	given := learning.Answer{Confidence: learning.ConfidenceMedium, At: in.io.Now()}
	if len(in.positionals) != 3 {
		return "", given, fail(usage, "quiz answer needs a question ID and an option")
	}
	given.Option = in.positionals[2]
	if confidence, present := in.arguments.value("confidence"); present {
		known := false
		for _, candidate := range learning.Confidences {
			known = known || candidate == confidence
		}
		if !known {
			return "", given, fail(usage, "--confidence must be one of "+strings.Join(learning.Confidences, ", "))
		}
		given.Confidence = confidence
	}
	seconds, valid := integerOption(in.arguments, "seconds")
	if !valid || (seconds != nil && *seconds > 24*60*60) {
		return "", given, fail(usage, "--seconds must be a whole number of seconds, a day at most")
	}
	if seconds != nil {
		elapsed := int(*seconds) * 1000
		given.ElapsedMs = &elapsed
	}
	return in.positionals[1], given, nil
}

// answer grades one answer given on the command line.
func (q *quiz) answer(questionID string, given learning.Answer) (*output, *core.Failure) {
	question := q.bank.Question(questionID)
	if question == nil {
		return nil, fail("unknown_question", "No such question. The index may have changed: list the questions again with \"atlas quiz\".")
	}
	result, failure := q.grade(question, given)
	if failure != nil {
		return nil, failure
	}
	return &output{data: result.data, text: result.text}, nil
}

// progress says where the learner stands.
func (q *quiz) progress(maxGaps int) (*output, *core.Failure) {
	review := learning.ReviewOf(q.bank, &q.state.Progress, learning.ReviewRequest{Now: q.in.io.Now(), MaxGaps: maxGaps})

	pad := func(text string, width int) string { return text + strings.Repeat(" ", max(1, width-len(text))) }
	text := []string{pad("Level", 15) + pad("mastered", 10) + pad("learning", 10) + pad("missed", 8) + pad("changed", 9) + pad("new", 6) + "total"}
	for _, level := range review.Levels {
		text = append(text, pad(level.Level, 15)+pad(number(level.Mastered), 10)+pad(number(level.Learning), 10)+pad(number(level.Missed), 8)+
			pad(number(level.Changed), 9)+pad(number(level.New), 6)+number(level.Total))
	}
	text = append(text, "Answered "+plural(review.Attempts, "time", "times")+", "+number(review.Correct)+" right. "+
		plural(review.Due, "answered question", "answered questions")+" can be asked again now.")
	if review.Withdrawn > 0 {
		text = append(text, plural(review.Withdrawn, "question you answered is", "questions you answered are")+" not asked any more.")
	}
	if review.GapsTotal > 0 {
		text = append(text, "What you do not know yet ("+number(len(review.Gaps))+" of "+number(review.GapsTotal)+", the worst first):")
	}
	for _, gap := range review.Gaps {
		text = append(text, "  "+pad(gap.Kind, 15)+pad(gap.Level, 15)+gap.EntityID+"  ("+plural(len(gap.QuestionIDs), "question", "questions")+")")
	}
	notAsked := q.bank.NotAsked
	text = append(text,
		"Not asked about as facts, because the index does not hold it as confirmed with evidence that can be read: "+
			number(notAsked.Unknown)+" unknown, "+number(notAsked.Conflict)+" disputed, "+number(notAsked.Inference)+" inferred and "+
			number(notAsked.Proposal)+" proposed records, "+number(notAsked.InsufficientEvidence)+" whose evidence cannot be read now, and "+
			number(notAsked.UnconfirmedEntity)+" about an entity that is not confirmed.",
		"Ask about one entity with: atlas quiz --entity <id>",
		"Start with ten questions about reasons and impact with: atlas quiz --set intro; ask about one part of the project with: atlas quiz --area <dir>",
	)
	return &output{
		data: append(review.JSON().(jsonx.Object), jsonx.Member{Key: "notAsked", Value: notAsked.JSON()}),
		text: text,
	}, nil
}

// elapsedBetween is the time between two timestamps of the run, in milliseconds.
func elapsedBetween(from, to string) *int {
	start, errStart := time.Parse(time.RFC3339Nano, from)
	end, errEnd := time.Parse(time.RFC3339Nano, to)
	if errStart != nil || errEnd != nil || end.Before(start) {
		return nil
	}
	elapsed := int(min(end.Sub(start).Milliseconds(), 24*60*60*1000))
	return &elapsed
}

// run asks questions and reads the answers from standard input, a line each. It prints as it
// goes: a learner reads what was right before the next question.
func (q *quiz) run(request learning.NextRequest) (*output, *core.Failure) {
	// Nil is an input that has ended: the session then asks its first question and stops.
	var input io.Reader = strings.NewReader("")
	if q.in.io.Stdin != nil {
		input = q.in.io.Stdin
	}
	lines := bufio.NewScanner(input)
	readLine := func() (string, bool) {
		if !lines.Scan() {
			return "", false
		}
		return lines.Text(), true
	}
	say := func(lines ...string) { q.in.io.Stdout(strings.Join(lines, "\n") + "\n") }
	picks := learning.NextQuestions(q.bank, &q.state.Progress, request).Picks
	right, wrong := 0, 0
session:
	for position, pick := range picks {
		question := pick.Question
		say("", "Question "+number(position+1)+" of "+number(len(picks))+"  ["+pick.Reason+", "+question.Level+", difficulty "+number(question.Difficulty)+"]")
		say(q.shown(question)...)
		asked := q.in.io.Now()
		option := ""
		for try := 0; ; try++ {
			say("Your answer (" + optionIDs(question) + ", or q to stop):")
			line, more := readLine()
			option = jstext.ToLower(jstext.Trim(line))
			if !more || option == "q" {
				break session
			}
			offered := false
			for _, candidate := range question.Options {
				offered = offered || candidate.ID == option
			}
			if offered {
				break
			}
			if try+1 >= maxRetries {
				say("Skipped.")
				continue session
			}
			say("Choose one of " + optionIDs(question) + ".")
		}
		answered := q.in.io.Now()
		say("How sure are you? (l)ow, (m)edium or (h)igh. Enter for medium:")
		line, _ := readLine()
		confidence, known := confidenceOf(line)
		if !known {
			confidence = learning.ConfidenceMedium
		}
		result, failure := q.grade(question, learning.Answer{Option: option, Confidence: confidence, At: answered, ElapsedMs: elapsedBetween(asked, answered)})
		if failure != nil {
			return nil, failure
		}
		if correct, _ := result.data.Get("correct"); correct == true {
			right++
		} else {
			wrong++
		}
		say(result.text...)
	}
	return &output{text: []string{
		"",
		"Answered " + number(right+wrong) + ": " + number(right) + " right, " + number(wrong) + " wrong.",
		"See where you stand with: atlas quiz progress",
	}}, nil
}

var quizCommand = command{
	name:    "quiz",
	summary: "Questions about the project from confirmed records, and what you do not know yet",
	usage:   "atlas quiz [answer <question-id> <option> | progress | run] [--level <level>]... [--entity <id>] [--set intro] [--area <dir>] [--limit <n>]",
	options: map[string]option{
		"level":      {takesValue: true, multiple: true},
		"entity":     {takesValue: true},
		"set":        {takesValue: true},
		"area":       {takesValue: true},
		"limit":      {takesValue: true},
		"confidence": {takesValue: true},
		"seconds":    {takesValue: true},
	},
	run: func(in input) (*output, *core.Failure) {
		action := "list"
		if len(in.positionals) > 0 {
			action = in.positionals[0]
		}
		// What can be told from the command line alone is refused before anything is read or
		// written.
		var act func(*quiz) (*output, *core.Failure)
		// Only what writes an answer moves a file an earlier version kept elsewhere.
		writes := action == "answer" || action == "run"
		switch {
		case action == "answer":
			questionID, given, failure := answerOf(in)
			if failure != nil {
				return nil, failure
			}
			act = func(q *quiz) (*output, *core.Failure) { return q.answer(questionID, given) }
		case action == "progress" && len(in.positionals) == 1:
			limit, valid := integerOption(in.arguments, "limit")
			if !valid || (limit != nil && (*limit < 1 || *limit > maxQuestions)) {
				return nil, fail(usage, "--limit must be a whole number from 1 to "+number(maxQuestions))
			}
			maxGaps := defaultGaps
			if limit != nil {
				maxGaps = int(*limit)
			}
			act = func(q *quiz) (*output, *core.Failure) { return q.progress(maxGaps) }
		case len(in.positionals) == 0, action == "run" && len(in.positionals) == 1:
			request, failure := nextRequestOf(in)
			if failure != nil {
				return nil, failure
			}
			act = func(q *quiz) (*output, *core.Failure) { return q.list(request) }
			if action == "run" {
				if in.arguments.flags["json"] {
					return nil, fail(usage, "quiz run asks and answers line by line and prints no JSON. Use \"atlas quiz\" and \"atlas quiz answer\"")
				}
				act = func(q *quiz) (*output, *core.Failure) { return q.run(request) }
			}
		default:
			return nil, fail(usage, "quiz takes nothing, or one of: answer <question-id> <option>, progress, run")
		}
		opened, failure := openQuiz(in, writes)
		if failure != nil {
			return nil, failure
		}
		return act(opened)
	},
}
