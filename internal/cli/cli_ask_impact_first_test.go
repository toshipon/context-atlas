package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// askingProject is a project whose sources may be sent to a model, built from files.
func askingProject(t *testing.T, files ...string) *testProject {
	t.Helper()
	p := builtProject(t, files...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	return p
}

// What a change breaks is answered first by what atlas impact counts (the ninth interviews): the
// answer of ask told how a decision came about, and the counts and the tests to look at first were
// only in a block outside it. The first sentence of the answer is now the impact, with the tests
// to look at first and why the counts are a lower bound, and it is said where no record answers.
func TestAskAnswersWhatAChangeBreaksFirstByItsImpact(t *testing.T) {
	files := append(append([]string{}, changeStartFiles...),
		"internal/cli/cli_parts_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestParts(t *testing.T) { _ = defaultAskTimeout }\n")
	p := askingProject(t, files...)
	silent := &agent.Fake{ID: "fake:silent", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	question := "ask のタイムアウトを変えると何が壊れるか"
	_, text := p.withText(silent, "ask", question, "--lang", "ja")
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "回答：internal/cli/ask.go を変えると、コード 1 件・テスト 3 件・文書 0 件に影響します（atlas impact が数えたもの）。まず見るテスト：internal/cli/cli_parts_test.go（本文で名指し）") {
		t.Errorf("the answer does not begin with the impact:\n%s", text)
	}
	if strings.Contains(text, "この質問に答える記録は見つかりませんでした") {
		t.Errorf("said that no record answers, where the impact does:\n%s", text)
	}
	_, en := p.withText(silent, "ask", question)
	if !strings.Contains(en, "\nAnswer: changing internal/cli/ask.go affects 1 of code, 3 tests and 0 documents, as atlas impact counts them. Look first at internal/cli/cli_parts_test.go (names it in its text)") {
		t.Errorf("in English:\n%s", en)
	}
	_, data, _ := p.with(silent, "ask", question)
	if got, _ := at(data, "changeImpact.incomplete").([]any); got == nil {
		t.Errorf("changeImpact.incomplete = %v", at(data, "changeImpact"))
	}
}

// Where a change starts does not depend on how the question is put (the ninth interviews): a path
// with a question mark after it, or with no space before a Japanese word, is the path; a word of
// the question that names no record starts from the file that holds it most.
func TestWhereAChangeStartsDoesNotDependOnThePhrasing(t *testing.T) {
	files := append(append([]string{}, changeStartFiles...),
		"internal/cli/doctor.go", "package cli\n\n// checks are what doctor checks.\nvar checks = map[string]string{\n\t\"index-secrets\": \"no text reads as a secret\",\n}\n\n// Secrets checks.\nfunc Secrets() string { return checks[\"index-secrets\"] }\n",
		"internal/cli/commands.go", "package cli\n\n// Run runs.\nfunc Run() string { return \"index-secrets\" }\n",
	)
	p := builtProject(t, files...)
	for question, want := range map[string]string{
		"What breaks if I edit ask.go?":         "file:internal/cli/ask.go",
		"ask.goを変えたら何が壊れる？":                     "file:internal/cli/ask.go",
		"「internal/cli/ask.go」を変えると何に影響する？":     "file:internal/cli/ask.go",
		"doctor の index-secrets の規則を変えたら何が壊れる？": "file:internal/cli/doctor.go",
	} {
		_, data := p.json("context", question)
		if got := at(data, "summary.changeImpact.targetId"); got != want {
			t.Errorf("%s: starts from %v, want %s; %v", question, got, want, at(data, "summary"))
		}
	}
	_, text, _ := p.atlas("--lang", "ja", "context", "doctor の index-secrets の規則を変えたら何が壊れる？")
	if !strings.Contains(text, "\n起点：internal/cli/doctor.go（質問の語 index-secrets をいちばん多く書いているファイル）\n") {
		t.Errorf("the start:\n%s", text)
	}
}

// A person's words quoted in a record are what was said in an interview, not evidence of the
// system (the ninth interviews): such a line is not sent to a model as an excerpt.
func TestAPersonsWordsQuotedInARecordAreNotSent(t *testing.T) {
	p := askingProject(t,
		"docs/adr/0001-timeouts.md", "# ADR 0001: Timeouts\n\n## Context\n\n- The count said nothing: 「安全だと思ってしまう」 (中村).\n- A reader said \"it looks safe\" (Tanaka).\n\n## Decision\n\nThe timeout of ask is 120 seconds.\n",
	)
	fake := &agent.Fake{ID: "fake:silent", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	p.with(fake, "ask", "What is the timeout of ask?")
	if len(fake.Requests) == 0 {
		t.Fatal("the model was not asked")
	}
	prompt := fake.Requests[0].Prompt
	if strings.Contains(prompt, "安全だと思ってしまう") || strings.Contains(prompt, "it looks safe") {
		t.Errorf("a person's words were sent:\n%s", prompt)
	}
	if !strings.Contains(prompt, "120 seconds") {
		t.Errorf("the decision was not sent:\n%s", prompt)
	}
}
