package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The connection asked about first in these tests: the gateway sends to the orders service.
const gatewayWire = "edge component:gateway component:orders"

// An option that is not the given one.
var otherThan = map[string]string{"a": "b", "b": "a", "c": "a", "d": "a", "true": "false", "false": "true"}

var quizFiles = []string{
	"parts.notes", "entity component:gateway Edge gateway\nentity component:orders Orders service\nentity component:store Order store\n" +
		"entity component:mailer Receipt mailer\nentity component:audit Audit log\nentity component:payments Payments\nentity component:search Search index" +
		"\nentity component:web Web app\nentity component:checkout Checkout\nentity component:cdn Content network\nentity component:shop Shop front",
	"wires.notes", gatewayWire + "\nedge component:orders component:store\nedge component:payments component:mailer\nedge component:search component:store" +
		"\nedge component:web component:gateway\nedge component:checkout component:payments\nedge component:cdn component:web\nedge component:shop component:checkout",
	"facts.notes", "claim component:store It keeps orders for seven years.\nunknown component:audit Nobody wrote down who reads it.",
}

func quizzable(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, defaultConfig, quizFiles...)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	return p
}

// questions returns what `atlas quiz` lists, as JSON.
func (p *testProject) questions(argv ...string) []any {
	p.t.Helper()
	code, output := p.json(append([]string{"quiz", "--limit", "100"}, argv...)...)
	if code != 0 {
		p.t.Fatalf("quiz: %s", jsonx.Stringify(output, 0))
	}
	return at(output, "questions").([]any)
}

// answerTo looks the right answer up where a learner cannot: in the bank.
func (p *testProject) answerTo(questionID string) *learning.Question {
	p.t.Helper()
	opened, failure := openProject(p.directory, IO{Catalog: notesCatalog})
	if failure != nil {
		p.t.Fatal(failure.Message)
	}
	index, failure := openIndex(opened)
	if failure != nil {
		p.t.Fatal(failure.Message)
	}
	state, _, err := storage.LoadLearning(p.learningDirectory())
	if err != nil || state == nil {
		p.t.Fatal("no learner's file")
	}
	question := learning.Generate(index.index, index.graph, state.Key).Question(questionID)
	if question == nil {
		p.t.Fatalf("no question %s", questionID)
	}
	return question
}

// partShown is how a question that asks what a part connects to shows the part.
func partShown(name string) string { return `{"label":"Part","text":"` + name + `"` }

// about returns the ID of the listed question that shows some text.
func questionShowing(t *testing.T, questions []any, shown string) string {
	t.Helper()
	for _, question := range questions {
		if strings.Contains(jsonx.Stringify(at(question, "given"), 0), shown) {
			return at(question, "id").(string)
		}
	}
	t.Fatalf("no question shows %q", shown)
	return ""
}

func TestAtlasQuizListsQuestionsWithoutTheirAnswers(t *testing.T) {
	p := quizzable(t)
	index := p.read(".atlas/atlas-index.json")
	code, output := p.json("quiz")
	expect(t, "exit code", code, 0)
	questions := at(output, "questions").([]any)
	total := int(at(output, "total").(float64))
	if len(questions) == 0 || len(questions) > 10 || total < len(questions) {
		t.Fatalf("%d questions listed of %d", len(questions), total)
	}
	expect(t, "new questions", at(output, "counts.new"), float64(total))
	expect(t, "nothing is due yet", jsonx.Stringify(at(output, "counts"), 0), `{"changed":0,"due":0,"new":`+number(total)+`,"later":0}`)
	// What the index holds as unknown is not asked about, and the output says how much that is.
	expect(t, "not asked", jsonx.Stringify(at(output, "notAsked"), 0), `{"unknown":1,"conflict":0,"inference":0,"proposal":0,"insufficientEvidence":0,"unconfirmedEntity":0}`)

	for _, question := range questions {
		object := question.(jsonx.Object)
		var keys []string
		for _, member := range object {
			keys = append(keys, member.Key)
		}
		expect(t, "what a listed question holds", strings.Join(keys, " "), "id level kind objective prompt given options difficulty reason")
		expect(t, "reason", at(question, "reason"), "new")
	}
	text := jsonx.Stringify(output, 0)
	for _, hidden := range []string{`"answer"`, `"explanation"`, `"recordIds"`, `"evidenceIds"`, `"fingerprint"`, "sha256:", p.directory, "Nobody wrote down"} {
		if strings.Contains(text, hidden) {
			t.Errorf("the list holds %s", hidden)
		}
	}

	// The learner's file is its own file, private, and holds a key and no answers yet. The
	// index is as it was.
	if modeOf(t, filepath.Join(p.learningDirectory(), storage.LearningFileName)) != 0o600 {
		t.Error("the learner's file can be read by others")
	}
	state, failure, err := storage.LoadLearning(p.learningDirectory())
	if err != nil || failure != nil || !learning.ValidKey(state.Key) || len(state.Progress.Entries) != 0 {
		t.Fatalf("the learner's file: %v %v %v", state, failure, err)
	}
	if p.read(".atlas/atlas-index.json") != index {
		t.Error("the index changed")
	}
	// The same key the next time: fingerprints must stay comparable.
	p.atlas("quiz")
	again, _, _ := storage.LoadLearning(p.learningDirectory())
	expect(t, "key", again.Key, state.Key)

	// As text: the question, its options, how to answer, and no answer.
	code, stdout, _ := p.atlas("quiz", "--limit", "2", "--level", "relationships")
	expect(t, "exit code", code, 0)
	first := p.questions("--level", "relationships")[0]
	for _, shown := range []string{at(first, "id").(string), at(first, "prompt").(string), at(first, "options.0.id").(string) + ") ", "atlas quiz answer " + at(first, "id").(string), "new", "relationships"} {
		if !strings.Contains(stdout, shown) {
			t.Errorf("the text lacks %q:\n%s", shown, stdout)
		}
	}
	if strings.Contains(stdout, p.directory) || strings.Count(stdout, "atlas quiz answer ") != 2 {
		t.Errorf("the text:\n%s", stdout)
	}

	// Filters.
	for _, question := range p.questions("--level", "impact", "--level", "recognition") {
		if level := at(question, "level"); level != "impact" && level != "recognition" {
			t.Errorf("a question at the level %v", level)
		}
	}
	about := p.questions("--entity", "component:mailer")
	if len(about) == 0 || len(about) >= total {
		t.Errorf("%d questions about the mailer", len(about))
	}
}

func TestAtlasQuizAnswer(t *testing.T) {
	p := quizzable(t)
	id := questionShowing(t, p.questions(), partShown("Edge gateway"))
	question := p.answerTo(id)
	wrong := otherThan[question.Answer]

	p.now = "2026-06-01T09:00:00.000Z"
	code, output := p.json("quiz", "answer", id, wrong, "--confidence", "high", "--seconds", "12")
	expect(t, "exit code", code, 0)
	expect(t, "correct", at(output, "correct"), false)
	expect(t, "given", at(output, "given"), wrong)
	expect(t, "answer", at(output, "answer"), question.Answer)
	expect(t, "the whole question", at(output, "question.explanation"), question.Explanation)
	expect(t, "progress", jsonx.Stringify(at(output, "progress"), 0), `{"state":"missed","box":0,"dueAt":"2026-06-01T09:00:00.000Z"}`)
	expect(t, "why it matters", at(output, "question.matters"), question.Matters)
	// What the answer rests on: the record with its status, and where its evidence is.
	expect(t, "record", at(output, "records.0.id"), question.RecordIDs[0])
	expect(t, "status", at(output, "records.0.status"), "confirmed_fact")
	expect(t, "locator", jsonx.Stringify(at(output, "evidence.0.locator"), 0), `{"sourceId":"src:repo","path":"wires.notes","lines":{"start":1,"end":1}}`)
	if text := jsonx.Stringify(output, 0); strings.Contains(text, "sha256:") || strings.Contains(text, p.directory) || strings.Contains(text, "contentHash") {
		t.Errorf("the output holds a content hash or a local path: %s", text)
	}

	// Right this time: one box up, due in a day.
	p.now = "2026-06-01T09:05:00.000Z"
	code, output = p.json("quiz", "answer", id, question.Answer)
	expect(t, "exit code", code, 0)
	expect(t, "correct", at(output, "correct"), true)
	expect(t, "progress", jsonx.Stringify(at(output, "progress"), 0), `{"state":"learning","box":1,"dueAt":"2026-06-02T09:05:00.000Z"}`)

	state, _, _ := storage.LoadLearning(p.learningDirectory())
	attempts := state.Progress.Entries[0].Attempts
	if len(state.Progress.Entries) != 1 || len(attempts) != 2 || *attempts[0].ElapsedMs != 12000 || attempts[0].Confidence != "high" ||
		attempts[1].ElapsedMs != nil || attempts[1].Confidence != "medium" || attempts[1].Answer != question.Answer {
		t.Errorf("the learner's file: %s", learning.SerializeState(state))
	}

	// It is not asked again until it is due.
	for _, listed := range p.questions() {
		if at(listed, "id") == id {
			t.Error("a question that is not due is asked")
		}
	}
	p.now = "2026-06-03T09:00:00.000Z"
	due := p.questions()[0]
	expect(t, "the due question comes first", jsonx.Stringify([]any{at(due, "id"), at(due, "reason")}, 0), jsonx.Stringify([]any{id, "due"}, 0))

	// As text.
	code, stdout, _ := p.atlas("quiz", "answer", id, wrong)
	expect(t, "exit code", code, 0)
	for _, shown := range []string{"Wrong.", "The answer is " + question.Answer, question.Explanation, "Why it matters: " + question.Matters, "component:gateway -depends_on-> component:orders", "[confirmed_fact]", "wires.notes", "lines 1-1", "Due again"} {
		if !strings.Contains(stdout, shown) {
			t.Errorf("the text lacks %q:\n%s", shown, stdout)
		}
	}
	_, stdout, _ = p.atlas("quiz", "answer", id, question.Answer)
	if !strings.HasPrefix(stdout, "Right.") {
		t.Errorf("the text:\n%s", stdout)
	}
}

func TestAtlasQuizRefusesWhatItCannotGrade(t *testing.T) {
	p := quizzable(t)
	id := at(p.questions()[0], "id").(string)
	before := p.learningFile()
	for name, row := range map[string]struct {
		argv []string
		code string
	}{
		"a question that does not exist": {[]string{"quiz", "answer", "q:describe:0000000000000000", "a"}, "unknown_question"},
		"an option that is not offered":  {[]string{"quiz", "answer", id, "z"}, "invalid_answer"},
	} {
		code, output := p.json(row.argv...)
		if code != 1 || at(output, "error.code") != row.code {
			t.Errorf("%s: exit %d, %s", name, code, jsonx.Stringify(output, 0))
		}
	}
	for name, argv := range map[string][]string{
		"no option":              {"quiz", "answer", id},
		"a confidence":           {"quiz", "answer", id, "a", "--confidence", "certain"},
		"seconds":                {"quiz", "answer", id, "a", "--seconds", "soon"},
		"a level":                {"quiz", "--level", "expert"},
		"a limit of nothing":     {"quiz", "--limit", "0"},
		"a limit over the bound": {"quiz", "--limit", "101"},
		"something else to do":   {"quiz", "cheat"},
		"an entity that is none": {"quiz", "--entity", "a b"},
	} {
		if code, stdout, stderr := p.atlas(argv...); code != 2 || stdout != "" || !strings.HasPrefix(stderr, "error: ") {
			t.Errorf("%s: exit %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if p.learningFile() != before {
		t.Error("a refused answer changed the learner's file")
	}

	// A learner's file that does not load is not replaced: it may be all the answers there are.
	if err := os.WriteFile(filepath.Join(p.learningDirectory(), storage.LearningFileName), []byte(`{"format":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"quiz"}, {"quiz", "answer", id, "a"}, {"quiz", "progress"}} {
		code, output := p.json(argv...)
		if code != 1 || at(output, "error.code") != "invalid_progress" || strings.Contains(jsonx.Stringify(output, 0), p.directory) {
			t.Errorf("atlas %v: exit %d, %s", argv, code, jsonx.Stringify(output, 0))
		}
	}
	expect(t, "the file", p.learningFile(), `{"format":1}`)

	// No index, no questions.
	empty := newProject(t, defaultConfig, quizFiles...)
	code, output := empty.json("quiz")
	if code != 1 || at(output, "error.code") != "no_index" {
		t.Errorf("without an index: exit %d, %s", code, jsonx.Stringify(output, 0))
	}
	if _, err := os.Lstat(empty.learningDirectory()); err == nil {
		t.Error("a learner's file was made for a project that has no index")
	}
}

// The content hash of the evidence for the first line of wires.notes, in the index file.
var hashOfGatewayWire = regexp.MustCompile(`("contentHash":"sha256:)[0-9a-f]{64}(",\s*"id":"[^"]*wires\.notes#L1")`)

// The availability of the same evidence.
var availabilityOfGatewayWire = regexp.MustCompile(`("availability":")available(",\s*"capturedAt":"[^"]*",\s*"contentHash":"sha256:[0-9a-f]{64}",\s*"id":"[^"]*wires\.notes#L1")`)

// Progress stands for the question as it was answered. An index written again with other
// evidence under a question invalidates it, with nothing to run in between.
func TestAtlasQuizNoticesThatTheEvidenceChanged(t *testing.T) {
	p := quizzable(t)
	p.now = "2026-06-01T09:00:00.000Z"
	listed := p.questions()
	storeID := questionShowing(t, listed, partShown("Edge gateway"))
	mailerID := questionShowing(t, listed, partShown("Payments"))
	for _, id := range []string{storeID, mailerID} {
		if code, output := p.json("quiz", "answer", id, p.answerTo(id).Answer); code != 0 {
			t.Fatal(jsonx.Stringify(output, 0))
		}
	}
	_, output := p.json("quiz")
	expect(t, "nothing changed yet", jsonx.Stringify(at(output, "stale"), 0), `{"changed":[],"withdrawn":[]}`)
	index := p.read(".atlas/atlas-index.json")

	// The text behind the locator is another: the hash an update writes for it differs.
	if !hashOfGatewayWire.MatchString(index) {
		t.Fatalf("the index holds no evidence for the first line of wires.notes:\n%s", index)
	}
	p.write(".atlas/atlas-index.json", hashOfGatewayWire.ReplaceAllString(index, "${1}"+strings.Repeat("e", 64)+"${2}"))
	_, output = p.json("quiz")
	expect(t, "stale", jsonx.Stringify(at(output, "stale"), 0), `{"changed":["`+storeID+`"],"withdrawn":[]}`)
	expect(t, "counts", jsonx.Stringify(at(output, "counts.changed"), 0), "1")
	expect(t, "asked again first", jsonx.Stringify([]any{at(output, "questions.0.id"), at(output, "questions.0.reason")}, 0), jsonx.Stringify([]any{storeID, "changed"}, 0))
	_, stdout, _ := p.atlas("quiz")
	if !strings.Contains(stdout, "1 changed since you answered") {
		t.Errorf("the text does not say what changed:\n%s", stdout)
	}

	// The evidence can no longer be read: the question is not asked any more.
	if !availabilityOfGatewayWire.MatchString(index) {
		t.Fatal("the index holds no availability of the first line of wires.notes")
	}
	p.write(".atlas/atlas-index.json", availabilityOfGatewayWire.ReplaceAllString(index, "${1}stale${2}"))
	_, output = p.json("quiz", "progress")
	withdrawn := int(at(output, "withdrawn").(float64))
	if withdrawn < 1 {
		t.Errorf("nothing is withdrawn although evidence went stale: %s", jsonx.Stringify(output, 0))
	}

	// A real change of the source, indexed again: the gateway is named otherwise now.
	p.write(".atlas/atlas-index.json", index)
	p.write("parts.notes", strings.Replace(quizFiles[1], "Edge gateway", "Edge router", 1))
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	_, output = p.json("quiz")
	expect(t, "stale after indexing again", jsonx.Stringify(at(output, "stale"), 0), `{"changed":["`+storeID+`"],"withdrawn":[]}`)
	// The same question, about what the source says now.
	if shown := jsonx.Stringify(at(output, "questions.0"), 0); !strings.Contains(shown, "Edge router") || at(output, "questions.0.id") != storeID {
		t.Errorf("the changed question: %s", shown)
	}
	// Answering it again settles it. The other answer stood all along.
	if code, _ := p.json("quiz", "answer", storeID, p.answerTo(storeID).Answer); code != 0 {
		t.Fatal("the changed question cannot be answered")
	}
	_, output = p.json("quiz")
	expect(t, "stale after answering again", jsonx.Stringify(at(output, "stale"), 0), `{"changed":[],"withdrawn":[]}`)
	expect(t, "later", at(output, "counts.later"), 2.0)
}

func TestAtlasQuizProgress(t *testing.T) {
	p := quizzable(t)
	p.now = "2026-06-01T09:00:00.000Z"
	listed := p.questions()
	storeID := questionShowing(t, listed, partShown("Edge gateway"))
	mailerID := questionShowing(t, listed, partShown("Payments"))
	store, mailer := p.answerTo(storeID), p.answerTo(mailerID)
	p.json("quiz", "answer", storeID, otherThan[store.Answer], "--confidence", "high")
	p.json("quiz", "answer", mailerID, mailer.Answer, "--confidence", "low")

	code, output := p.json("quiz", "progress")
	expect(t, "exit code", code, 0)
	total := len(p.answerToAll())
	sum := map[string]float64{}
	for _, level := range at(output, "levels").([]any) {
		for _, member := range level.(jsonx.Object) {
			if count, isNumber := member.Value.(float64); isNumber {
				sum[member.Key] += count
			}
		}
	}
	expect(t, "levels", len(at(output, "levels").([]any)), 4)
	expect(t, "counted", jsonx.Stringify([]any{sum["total"], sum["mastered"], sum["learning"], sum["missed"], sum["changed"], sum["new"]}, 0),
		jsonx.Stringify([]any{float64(total), 0.0, 1.0, 1.0, 0.0, float64(total - 2)}, 0))
	expect(t, "attempts", jsonx.Stringify([]any{at(output, "attempts"), at(output, "correct"), at(output, "due"), at(output, "withdrawn")}, 0), "[2,1,1,0]")
	expect(t, "the worst gap", jsonx.Stringify(at(output, "gaps.0"), 0),
		`{"kind":"misconception","level":"relationships","entityId":"component:gateway","questionIds":["`+storeID+`"]}`)
	expect(t, "the next", jsonx.Stringify(at(output, "gaps.1"), 0),
		`{"kind":"shaky","level":"relationships","entityId":"component:payments","questionIds":["`+mailerID+`"]}`)
	if listed, all := len(at(output, "gaps").([]any)), at(output, "gapsTotal").(float64); float64(listed) != all || listed < 3 {
		t.Errorf("%d gaps listed of %v", listed, all)
	}
	expect(t, "not asked", at(output, "notAsked.unknown"), 1.0)

	_, output = p.json("quiz", "progress", "--limit", "1")
	expect(t, "a bounded list", len(at(output, "gaps").([]any)), 1)

	code, stdout, _ := p.atlas("quiz", "progress")
	expect(t, "exit code", code, 0)
	for _, shown := range []string{"recognition", "impact", "Answered 2 times, 1 right", "misconception", "component:gateway", "shaky", "1 unknown", "atlas quiz"} {
		if !strings.Contains(stdout, shown) {
			t.Errorf("the text lacks %q:\n%s", shown, stdout)
		}
	}
	if strings.Contains(stdout, p.directory) || strings.Contains(stdout, "Nobody wrote down") {
		t.Errorf("the text:\n%s", stdout)
	}
}

// answerToAll returns every question of the project, with answers.
func (p *testProject) answerToAll() []learning.Question {
	p.t.Helper()
	opened, _ := openProject(p.directory, IO{Catalog: notesCatalog})
	index, failure := openIndex(opened)
	if failure != nil {
		p.t.Fatal(failure.Message)
	}
	state, _, _ := storage.LoadLearning(p.learningDirectory())
	return learning.Generate(index.index, index.graph, state.Key).Questions
}

// A session at a terminal: a question, an answer typed, how sure, what was right, the next.
func TestAtlasQuizRun(t *testing.T) {
	p := quizzable(t)
	p.atlas("quiz")
	next := p.questions()
	first, second := p.answerTo(at(next[0], "id").(string)), p.answerTo(at(next[1], "id").(string))

	// Answers and confidences, a line each. An option that is not offered is asked for again.
	p.input = []string{"nonsense", first.Answer, "h", otherThan[second.Answer], "", "q"}
	code, stdout, stderr := p.atlas("quiz", "run", "--limit", "5")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, shown := range []string{"Question 1 of 5", first.Prompt, "Choose one of", "Right.", "Question 2 of 5", "Wrong.", second.Explanation, "Question 3 of 5", "Answered 2: 1 right, 1 wrong.", "atlas quiz progress"} {
		if !strings.Contains(stdout, shown) {
			t.Errorf("the session lacks %q:\n%s", shown, stdout)
		}
	}
	state, _, _ := storage.LoadLearning(p.learningDirectory())
	if len(state.Progress.Entries) != 2 {
		t.Fatalf("%d questions answered", len(state.Progress.Entries))
	}
	confidences := map[string]string{}
	for _, entry := range state.Progress.Entries {
		confidences[entry.QuestionID] = entry.Attempts[0].Confidence
		if entry.Attempts[0].ElapsedMs == nil {
			t.Error("an answer in a session is not timed")
		}
	}
	expect(t, "confidence typed", confidences[first.ID], "high")
	expect(t, "confidence by default", confidences[second.ID], "medium")

	// The input ends: the session ends, and what was answered is kept.
	p.input = []string{}
	code, stdout, _ = p.atlas("quiz", "run")
	if code != 0 || !strings.Contains(stdout, "Answered 0") {
		t.Errorf("exit %d:\n%s", code, stdout)
	}
	// It prints as it goes, so there is nothing to print as one JSON document.
	if code, _, stderr := p.atlas("quiz", "run", "--json"); code != 2 || !strings.Contains(stderr, "run") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// The set to start with, and an area (ADR 0064).
func TestAtlasQuizSetAndArea(t *testing.T) {
	p := quizzable(t)
	intro := p.questions("--set", "intro")
	if len(intro) == 0 || len(intro) > learning.IntroQuestions {
		t.Fatalf("%d questions in the set to start with", len(intro))
	}
	for _, question := range intro {
		if at(question, "level") == "recognition" {
			t.Errorf("the set to start with asks %v", at(question, "prompt"))
		}
	}
	expect(t, "every question has its evidence at the root", len(p.questions("--area", ".")), len(p.questions()))
	expect(t, "nothing is under a directory that holds none of it", len(p.questions("--area", "nowhere")), 0)
	for _, argv := range [][]string{{"--set", "all"}, {"--area", "../up"}, {"--area", "/abs"}} {
		if code, _, _ := p.atlas(append([]string{"quiz"}, argv...)...); code != 2 {
			t.Errorf("%v: exit code %d", argv, code)
		}
	}
}

// The quiz of the AWS fixture, as a learner reads it (ADR 0097): names without their IDs, a text
// of a source that is not Japanese marked as such on a Japanese page, a set to start with that
// says why it is short, and where the answers are kept.
func TestTheQuizSaysWhatItShowsInTheLanguageOfTheReader(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	p.catalog = BuiltInDomains
	_, english, _ := p.atlas("quiz", "--set", "intro")
	_, japanese, _ := p.atlas("quiz", "--set", "intro", "--lang", "ja")
	for _, text := range []string{english, japanese} {
		for _, id := range []string{"(decision:adr-0003)", "(config:infra/aws_db_instance.orders/backup_retention_period)", "(issue:ORD-57)"} {
			if strings.Contains(text, id) {
				t.Errorf("a question shows the ID %s:\n%s", id, text)
			}
		}
	}
	for _, want := range []string{
		") REQ-001 requires at least 14 days of automated backups.",
		"The set to start with is 10 questions; this project gives 5 in all. Nothing is asked about what the index does not hold as confirmed with evidence that can be read:",
	} {
		if !strings.Contains(english, want) {
			t.Errorf("the English lacks %q:\n%s", want, english)
		}
	}
	for _, want := range []string{
		"原文（英語）「REQ-001 requires at least 14 days of automated backups.」",
		"入門セットは 10 問ですが、このプロジェクトから出せるのは全部で 5 問です。",
		"    設定：backup_retention_period",
	} {
		if !strings.Contains(japanese, want) {
			t.Errorf("the Japanese lacks %q:\n%s", want, japanese)
		}
	}
	// What a name shows is not marked: it is no sentence of a source.
	if strings.Contains(japanese, "原文（英語）「backup_retention_period") || strings.Contains(japanese, "原文（英語）「14 days") {
		t.Errorf("a name is marked as a text of a source:\n%s", japanese)
	}
	_, listed := p.json("quiz", "--set", "intro")
	expect(t, "the set", jsonx.Stringify(at(listed, "set"), 0), `{"name":"intro","size":10,"given":5,"short":"project"}`)

	// Where the answers are kept, said when they are written.
	id := at(at(listed, "questions").([]any)[0], "id").(string)
	_, answered, _ := p.atlas("quiz", "answer", id, "a")
	shown := "$XDG_CONFIG_HOME/context-atlas/learning/directories/" + filepath.Base(p.learningDirectory()) + "/atlas-learning.json"
	if !strings.Contains(answered, "Your answers are kept on this machine in "+shown+", outside the project.") {
		t.Errorf("the answer does not say where it is kept:\n%s", answered)
	}
	_, inJapanese, _ := p.atlas("quiz", "answer", id, "a", "--lang", "ja")
	if !strings.Contains(inJapanese, "回答は、このマシンの "+shown+" に、プロジェクトの外に記録しています。") {
		t.Errorf("the answer does not say in Japanese where it is kept:\n%s", inJapanese)
	}
	_, graded := p.json("quiz", "answer", id, "a")
	expect(t, "the learner's file", at(graded, "learningFile"), shown)
}

// The answers of a learner are kept in the home of the user, apart from every project, under the
// ID the project is registered by, or under a hash of its directory when it is registered by none;
// a file left in the project by an earlier version is moved there once, and that is said in one
// line (ADR 0097, amended).
func TestTheLearnersFileIsKeptInTheHomeOfTheUser(t *testing.T) {
	p := quizzable(t)
	legacy := filepath.Join(p.directory, ".atlas", storage.LearningFileName)
	t.Run("nothing is written into the project", func(t *testing.T) {
		if code, _, stderr := p.atlas("quiz"); code != 0 {
			t.Fatal(stderr)
		}
		id := at(p.questions()[0], "id").(string)
		if code, _, stderr := p.atlas("quiz", "answer", id, "a"); code != 0 {
			t.Fatal(stderr)
		}
		if _, err := os.Lstat(legacy); err == nil {
			t.Error("a learner's file was written into the project")
		}
		state, failure, err := storage.LoadLearning(p.learningDirectory())
		if err != nil || failure != nil || len(state.Progress.Entries) != 1 {
			t.Fatalf("the learner's file in the home: %v %v %v", state, failure, err)
		}
		for _, directory := range []string{filepath.Join(p.home, "context-atlas"), filepath.Join(p.home, "context-atlas", "learning"), p.learningDirectory()} {
			if modeOf(t, directory) != 0o700 {
				t.Errorf("%s can be read by others", directory)
			}
		}
	})

	t.Run("a file left in the project is read where it is, and moved only by an answer", func(t *testing.T) {
		moved := quizzable(t)
		id := at(moved.questions()[0], "id").(string)
		moved.atlas("quiz", "answer", id, "a")
		home := filepath.Join(moved.learningDirectory(), storage.LearningFileName)
		legacy := filepath.Join(moved.directory, ".atlas", storage.LearningFileName)
		if err := os.Rename(home, legacy); err != nil {
			t.Fatal(err)
		}
		before := moved.read(".atlas/" + storage.LearningFileName)
		// What only reads leaves it where it is and moves nothing (the report of 2026-11-30: an
		// explore of a fixture moved its file into the home of whoever ran it).
		for _, argv := range [][]string{{"explore"}, {"export", "--out", "shared.html"}, {"quiz"}, {"quiz", "progress"}, {"status"}, {"context", "gateway"}} {
			code, _, stderr := moved.atlas(argv...)
			if code != 0 || strings.Contains(stderr, "Moved") {
				t.Errorf("atlas %v: exit %d, %q", argv, code, stderr)
			}
		}
		expect(t, "the file in the project", moved.read(".atlas/"+storage.LearningFileName), before)
		if _, err := os.Lstat(home); err == nil {
			t.Error("a command that only reads wrote a learner's file in the home")
		}
		// It is read where it is: the answer in it is counted.
		_, progress := moved.json("quiz", "progress")
		expect(t, "the answers read", at(progress, "attempts"), 1.0)

		// An answer moves it, and says so once.
		code, _, stderr := moved.atlas("quiz", "answer", id, "a")
		expect(t, "exit code", code, 0)
		shown := "$XDG_CONFIG_HOME/context-atlas/learning/directories/" + filepath.Base(moved.learningDirectory()) + "/atlas-learning.json"
		expect(t, "what is said", stderr, "Moved your answers from .atlas/atlas-learning.json of the project to "+shown+".\n")
		if _, err := os.Lstat(legacy); err == nil {
			t.Error("the file is still in the project")
		}
		state, _, _ := storage.LoadLearning(moved.learningDirectory())
		if state == nil || state.Key != testLearningKey || len(state.Progress.Entries[0].Attempts) != 2 {
			t.Errorf("the file moved: %v", state)
		}
		if _, _, again := moved.atlas("quiz", "answer", id, "a"); again != "" {
			t.Errorf("said again: %q", again)
		}
		// In Japanese too.
		if err := os.Rename(home, legacy); err != nil {
			t.Fatal(err)
		}
		_, _, inJapanese := moved.atlas("quiz", "answer", id, "a", "--lang", "ja")
		expect(t, "in Japanese", inJapanese, "回答の記録を、プロジェクトの .atlas/atlas-learning.json から "+shown+" に移しました。\n")
	})

	t.Run("a file left in the project that does not load is left there", func(t *testing.T) {
		broken := quizzable(t)
		broken.write(".atlas/"+storage.LearningFileName, "{")
		code, output := broken.json("quiz")
		if code != 1 || at(output, "error.code") != "invalid_progress" {
			t.Errorf("exit %d, %s", code, jsonx.Stringify(output, 0))
		}
		expect(t, "the file", broken.read(".atlas/"+storage.LearningFileName), "{")
		if _, err := os.Lstat(broken.learningDirectory()); err == nil {
			t.Error("a learner's file was started beside one that does not load")
		}
	})

	t.Run("a registered project is kept under its ID, and what was kept by its directory follows it", func(t *testing.T) {
		named := quizzable(t)
		id := at(named.questions()[0], "id").(string)
		named.atlas("quiz", "answer", id, "a")
		if code, _, stderr := named.atlas("projects", "add", "alpha"); code != 0 {
			t.Fatal(stderr)
		}
		if _, _, stderr := named.atlas("quiz", "progress"); stderr != "" {
			t.Errorf("progress moved something: %q", stderr)
		}
		_, _, stderr := named.atlas("quiz", "answer", id, "b")
		byID := filepath.Join(named.home, "context-atlas", "learning", "projects", "alpha")
		expect(t, "what is said", stderr, "Moved your answers from $XDG_CONFIG_HOME/context-atlas/learning/directories/"+filepath.Base(named.learningDirectory())+"/atlas-learning.json to $XDG_CONFIG_HOME/context-atlas/learning/projects/alpha/atlas-learning.json.\n")
		state, _, err := storage.LoadLearning(byID)
		if err != nil || state == nil || state.Key != testLearningKey || len(state.Progress.Entries[0].Attempts) != 2 {
			t.Errorf("the file kept by the ID: %v %v", err, state)
		}
		if _, err := os.Lstat(named.learningDirectory()); err == nil {
			t.Error("the file kept by the directory is still there")
		}
		_, graded := named.json("quiz", "answer", id, "a")
		expect(t, "the learner's file", at(graded, "learningFile"), "$XDG_CONFIG_HOME/context-atlas/learning/projects/alpha/atlas-learning.json")
	})

	t.Run("without a home, nothing is asked", func(t *testing.T) {
		homeless := quizzable(t)
		homeless.home = ""
		code, output := homeless.json("quiz")
		if code != 1 || at(output, "error.code") != "no_home" {
			t.Errorf("exit %d, %s", code, jsonx.Stringify(output, 0))
		}
	})
}

// The environment of the program (DefaultIO) is the one the tests run in: XDG_CONFIG_HOME is a
// directory of the tests (TestMain), so what explore and quiz keep for a person goes there and
// never into the home of whoever runs the tests.
func TestTheProgramKeepsTheLearnersFileInTheHomeTheTestsGiveIt(t *testing.T) {
	p := quizzable(t)
	home := os.Getenv("XDG_CONFIG_HOME")
	if real, _ := os.UserHomeDir(); home == "" || strings.HasPrefix(home, filepath.Join(real, ".config")) {
		t.Fatalf("the tests run with XDG_CONFIG_HOME %q", home)
	}
	io := DefaultIO()
	io.Cwd, io.Catalog = p.directory, notesCatalog
	io.Stdout, io.Stderr = func(string) {}, func(string) {}
	for _, argv := range [][]string{{"explore"}, {"quiz"}} {
		if code := Main(argv, io); code != 0 {
			t.Fatalf("atlas %v: exit %d", argv, code)
		}
	}
	sum := sha256.Sum256([]byte(p.directory))
	if _, err := os.Stat(filepath.Join(home, "context-atlas", "learning", "directories", hex.EncodeToString(sum[:16]), storage.LearningFileName)); err != nil {
		t.Errorf("the learner's file is not in the home of the tests: %v", err)
	}
}
