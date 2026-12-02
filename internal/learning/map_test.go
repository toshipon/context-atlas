package learning

import (
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// mapWorld is a project with a map a newcomer starts from (ADR 0090): its commands and what each
// does, the parts of its code and what each is for, a flow its documents list step by step and
// the words of its service.
func mapWorld() *core.Index {
	index := &core.Index{Sources: []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"}}}
	add := func(id, entityType, name, description string) {
		index.Evidence = append(index.Evidence, evidence("ev:"+id, "src:repo"))
		index.Entities = append(index.Entities, entity(id, entityType, name, description, core.ConfirmedFact, "ev:"+id))
	}
	for _, command := range [][2]string{
		{"index", "builds the index of the project; later runs update it"},
		{"explore", "writes the explorer page; open it in a browser"},
		{"quiz", "questions to answer now, and what you do not know yet"},
		{"serve", "the explorer on this machine, with a panel to ask questions"},
		{"init", "A command of atlas, as the README shows it."},
		{"status", "A command of atlas, as the README shows it."},
	} {
		add("capability:atlas-"+command[0], "capability", "atlas "+command[0], command[1])
	}
	for _, dir := range [][2]string{
		{"internal/agent", "Package agent is the one place where a model may be asked for something."},
		{"internal/storage", "Package storage reads and writes the index file and the learner's file."},
		{"internal/query", "Package query holds search, inspect and the grounded context of a question."},
		{"internal/serve", "Package serve is the server of atlas serve, on this machine only."},
		{"internal/empty", "---------- Section ----------"},
	} {
		id := "dir:" + dir[0]
		add(id, "code:directory", dir[0], "Directory "+dir[0]+".")
		index.Claims = append(index.Claims, claim("claim:"+id+"/role", core.ConfirmedFact, "Its package comment says: "+dir[1], []string{id}, "ev:"+id))
	}
	add("flow:order", "guide:flow", "注文の流れ", "注文が届いてから約定するまで")
	for position, step := range []string{"注文を受け付ける", "残高を確かめる", "取引所に送る", "約定を記録する", "利用者に知らせる"} {
		id := "step:order-" + strconv.Itoa(position+1)
		index.Evidence = append(index.Evidence, core.Evidence{ID: "ev:" + id, Locator: core.Locator{SourceID: "src:repo", Path: "docs/flow.md",
			Lines: &core.Lines{Start: 10 + position, End: 10 + position}}, Revision: "r1", ContentHash: "sha256:" + strings.Repeat(strconv.Itoa(position), 64), CapturedAt: timestamp, Availability: "available"})
		index.Entities = append(index.Entities, entity(id, "guide:step", step, step, core.ConfirmedFact, "ev:"+id))
		index.Relationships = append(index.Relationships, edge("rel:"+id, "part_of", id, "flow:order", core.ConfirmedFact, "ev:"+id))
	}
	for _, term := range [][2]string{
		{"約定", "注文が成立し、売買が確定すること。"},
		{"終値", "その日の最後についた値段のこと。"},
		{"模擬売買", "実際の注文を出さずに売買を試すこと。"},
		{"資産", "利用者が持っている現金と株式のすべて。"},
	} {
		add("term:"+term[0], "guide:term", term[0], term[1])
	}
	return index
}

func TestTheCommandsAreAskedForWhatTheyDo(t *testing.T) {
	bank := bankOf(t, mapWorld())
	question := about(t, bank, "command-does", "capability:atlas-explore")
	same(t, "the answer", correctOption(question).Text, "writes the explorer page; open it in a browser")
	same(t, "what it shows", question.Given[0], Given{Label: "Feature", Text: "atlas explore", EntityID: "capability:atlas-explore"})
	for _, q := range questionsOf(bank, "command-does") {
		// "atlas index" builds the index: its name gives the answer away.
		if q.EntityIDs[0] == "capability:atlas-index" {
			t.Errorf("%s asks what atlas index does, and the answer says index", q.ID)
		}
		for _, option := range q.Options {
			// A description every command shares tells nothing apart: never an option.
			if option.Text == "A command of atlas, as the README shows it." {
				t.Errorf("%s offers the placeholder", q.ID)
			}
		}
		if q.EntityIDs[0] == "capability:atlas-init" {
			t.Errorf("%s asks what a command does that the README does not say", q.ID)
		}
	}
}

func TestAPartIsAskedForWhatItIsForAndTheOtherWayRound(t *testing.T) {
	bank := bankOf(t, mapWorld())
	asked := map[string]string{}
	for _, template := range []string{"part-role", "role-part"} {
		for _, question := range questionsOf(bank, template) {
			if prior, twice := asked[question.EntityIDs[0]]; twice {
				t.Errorf("%s is asked as %s and as %s", question.EntityIDs[0], prior, template)
			}
			asked[question.EntityIDs[0]] = template
			for _, option := range question.Options {
				// What a package comment says, without the name it would give away.
				if strings.Contains(option.Text, "Package ") || strings.Contains(option.Text, "------") {
					t.Errorf("%s offers %q", question.ID, option.Text)
				}
			}
			for _, given := range question.Given {
				if strings.Contains(given.Text, "Package ") {
					t.Errorf("%s shows %q", question.ID, given.Text)
				}
			}
		}
	}
	// A separator says nothing; "the server of atlas serve" names internal/serve, both ways.
	if len(asked) != 3 || asked["dir:internal/empty"] != "" || asked["dir:internal/serve"] != "" {
		t.Errorf("the parts asked about: %v", asked)
	}
	if len(questionsOf(bank, "part-role")) == 0 || len(questionsOf(bank, "role-part")) == 0 {
		t.Errorf("one way only: %v", asked)
	}
}

func TestAFlowIsAskedStepByStep(t *testing.T) {
	bank := bankOf(t, mapWorld())
	questions := questionsOf(bank, "flow-step")
	if len(questions) == 0 {
		t.Fatal("no question about the flow")
	}
	next := map[string]string{"注文を受け付ける": "残高を確かめる", "残高を確かめる": "取引所に送る", "取引所に送る": "約定を記録する", "約定を記録する": "利用者に知らせる"}
	for _, question := range questions {
		same(t, "the flow shown", question.Given[0].Text, "注文の流れ")
		if want := next[question.Given[1].Text]; correctOption(question).Text != want {
			t.Errorf("%s: after %q comes %q, not %q", question.ID, question.Given[1].Text, want, correctOption(question).Text)
		}
		for _, option := range question.Options {
			if option.Text == question.Given[1].Text {
				t.Errorf("%s offers the step it shows", question.ID)
			}
		}
	}
}

func TestAWordOfTheServiceIsAskedForWhatItMeans(t *testing.T) {
	question := about(t, bankOf(t, mapWorld()), "term-meaning", "term:約定")
	same(t, "the answer", correctOption(question).Text, "注文が成立し、売買が確定すること。")
}

// ADR 0090: the map is asked first, and no one template is more than a third of a session.
func TestTheMapIsAskedFirstAndNoTemplateCrowdsTheOthersOut(t *testing.T) {
	index := mapWorld()
	more := reasonWorld()
	index.Sources = append(index.Sources, more.Sources[1:]...)
	index.Evidence = append(index.Evidence, more.Evidence...)
	index.Entities = append(index.Entities, more.Entities...)
	index.Relationships = append(index.Relationships, more.Relationships...)
	index.Claims = append(index.Claims, more.Claims...)
	bank := bankOf(t, index)
	picks := NextQuestions(bank, &Progress{}, NextRequest{Limit: 12}).Picks
	if len(picks) != 12 {
		t.Fatalf("%d picks", len(picks))
	}
	byTemplate, onMap := map[string]int{}, 0
	for _, pick := range picks {
		byTemplate[pick.Question.Template]++
		if mapTemplates[pick.Question.Template] {
			onMap++
		}
	}
	if onMap*2 < len(picks) {
		t.Errorf("%d of %d are about the map: %v", onMap, len(picks), byTemplate)
	}
	for template, count := range byTemplate {
		if count*10 > len(picks)*3 {
			t.Errorf("%s is %d of %d", template, count, len(picks))
		}
	}
	if !mapTemplates[picks[0].Question.Template] {
		t.Errorf("the first question is a %s", picks[0].Question.Template)
	}
}

// An option shows a first sentence, without the marks of Markdown, and never "1." alone.
func TestATextIsShownBrief(t *testing.T) {
	for text, want := range map[string]string{
		"1. **The options of every command may come before it.** When the command is first": "The options of every command may come before it.",
		"Phases 0 to 2 were written in TypeScript. The owner decided to move":               "Phases 0 to 2 were written in TypeScript.",
		"注文を受け付ける。次に残高を確かめる。":                                                               "注文を受け付ける。",
		"e.g. this is a sentence that is short":                                             "e.g. this is a sentence that is short",
	} {
		same(t, text, brief(text), want)
	}
	long := strings.Repeat("word ", 60)
	if got := brief(long); jstext.Len16(got) > briefLength+1 || !strings.HasSuffix(got, "…") {
		t.Errorf("a long text: %q", got)
	}
}

// "Run scenario 6, then scenario 7": a step numbered like the next is counted, not understood.
func TestStepsThatDifferByANumberAreNotAsked(t *testing.T) {
	index := mapWorld()
	for i := range index.Entities {
		if strings.HasPrefix(index.Entities[i].ID, "step:order-") {
			index.Entities[i].Name = "シナリオ " + strings.TrimPrefix(index.Entities[i].ID, "step:order-") + " を流す"
		}
	}
	if questions := questionsOf(bankOf(t, index), "flow-step"); len(questions) != 0 {
		t.Errorf("%d questions ask which numbered step comes next", len(questions))
	}
}

// The parts others use most are asked first; a helper few use, as one of mathematics, after them.
func TestThePartsMostUsedAreAskedFirst(t *testing.T) {
	index := mapWorld()
	// Three files use query, none uses agent.
	for _, file := range []string{"a", "b", "c"} {
		id := "file:" + file
		index.Evidence = append(index.Evidence, evidence("ev:"+id, "src:repo"))
		index.Entities = append(index.Entities, entity(id, "code:directory", "cmd/"+file, "Directory cmd/"+file+".", core.ConfirmedFact, "ev:"+id))
		index.Relationships = append(index.Relationships, edge("rel:"+id, "references", id, "dir:internal/query", core.ConfirmedFact, "ev:"+id))
	}
	bank := bankOf(t, index)
	importance := map[string]int{}
	for _, template := range []string{"part-role", "role-part"} {
		for _, question := range questionsOf(bank, template) {
			importance[question.EntityIDs[0]] = question.Importance
		}
	}
	if importance["dir:internal/query"] <= importance["dir:internal/agent"] {
		t.Errorf("the part three others use weighs no more than one none uses: %v", importance)
	}
}
