package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A made-up project of Go with a note of measurements whose section speaks of a change, as the
// notes of context-atlas do (ADR 0176).
var changeStartFiles = []string{
	"go.mod", "module example.com/shop\n\ngo 1.26\n",
	"internal/cli/ask.go", "package cli\n\nconst (\n\t// The seconds a model is given.\n\tdefaultAskTimeout = 120\n)\n\n// Ask asks.\nfunc Ask() int { return defaultAskTimeout }\n",
	"internal/cli/serve.go", "package cli\n\n// Serve serves.\nfunc Serve() {}\n",
	"internal/cli/cli_ask_timeout_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestAsk(t *testing.T) { _ = Ask() }\n",
	"internal/cli/cli_serve_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestServe(t *testing.T) { Serve() }\n",
	"docs/adr/0001-timeouts.md", "# ADR 0001: Timeouts\n\n## Context\n\nSomeone asked: ask のタイムアウトは何秒\n\n## Decision\n\nWe keep the timeouts as they are.\n",
	"docs/measurements/learning.md", "# Learning\n\n## 14. change-reaches (impact): changing the VNet reaches its subnet\n\nWeak: what a change reaches is plain from the containment.\n",
}

// A question that asks what a change breaks starts from what it names: a constant whose words
// are the words of the question is a line of its file, and the impact is that of the file. A
// section of a note of measurements is never where it starts, and when nothing the question
// names is found, it asks for where to start and says no count (ADR 0176).
func TestAChangeStartsFromWhatTheQuestionNames(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	question := "ask のタイムアウトを変えると何が壊れるか"
	_, data := p.json("context", question)
	if got := at(data, "summary.changeImpact.targetId"); got != "file:internal/cli/ask.go" {
		t.Errorf("starts from %v: %v", got, at(data, "summary"))
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question)
	if !strings.Contains(text, "直接の答え：internal/cli/ask.go を変えると") {
		t.Errorf("says:\n%s", text)
	}

	question = "VNet を変えると何が壊れるか"
	_, data = p.json("context", question)
	if at(data, "summary.changeImpact") != nil || at(data, "summary.reason") != "start_not_found" {
		t.Errorf("a note of measurements is a start: %v", at(data, "summary"))
	}
	_, text, _ = p.atlas("--lang", "ja", "context", question)
	if !strings.Contains(text, "直接の答え：起点を指定してください") || strings.Contains(text, "件に影響します") {
		t.Errorf("says:\n%s", text)
	}
}

// builtProject is a project of files indexed with the domains the command line has.
func builtProject(t *testing.T, files ...string) *testProject {
	t.Helper()
	p := newProject(t, "", files...)
	p.catalog = BuiltInDomains
	for _, argv := range [][]string{{"init", "--adapter", "filesystem"}, {"index"}} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	return p
}

// A question that asks how long or how many is answered by the value of a constant or a setting
// that has every word of the question, even where a document quotes the question whole and search
// finds the document first (ADR 0176).
func TestAQuestionOfHowLongIsAnsweredByTheValue(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	_, data := p.json("context", "ask のタイムアウトは何秒", "--full")
	if got := strings.Join(texts(at(data, "summary.answerClaimIds")), ","); got != "claim:const:internal/cli/ask.go/defaultAskTimeout/value" || at(data, "summary.answer") != "found" {
		t.Errorf("answered by %q: %v", got, at(data, "summary"))
	}
	held := false
	for _, claim := range at(data, "claims").([]any) {
		held = held || at(claim, "id") == "claim:const:internal/cli/ask.go/defaultAskTimeout/value"
	}
	if !held {
		t.Error("the claim that answers is not in the context")
	}
}

// The tests of an impact are split (ADR 0176): first those to look at first, each with why (the
// ninth interviews), then the others of the same package, then those elsewhere.
func TestAnImpactSaysWhichTestsToLookAtFirst(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	_, data := p.json("impact", "internal/cli/ask.go")
	if got := strings.Join(firstTestIDsOf(data), ","); got != "file:internal/cli/cli_ask_timeout_test.go,file:internal/cli/cli_serve_test.go" {
		t.Errorf("first tests %q", got)
	}
	_, text, _ := p.atlas("--lang", "ja", "impact", "internal/cli/ask.go")
	for _, want := range []string{"  まず見るテスト（2 件、使っているものが近い順）：\n    internal/cli/cli_ask_timeout_test.go（同じ package）\n    internal/cli/cli_serve_test.go（同じ package）"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not said:\n%s", want, text)
		}
	}
	_, data = p.json("context", "ask のタイムアウトを変えると何が壊れるか")
	if got := strings.Join(texts(at(data, "summary.changeImpact.firstTests")), ","); got != "internal/cli/cli_ask_timeout_test.go,internal/cli/cli_serve_test.go" {
		t.Errorf("the context names %q first", got)
	}
}

// The constants of a package take no part of the walk of an impact (ADR 0176): a package with
// more constants than the walk holds entities still reaches the document that names the file.
func TestTheConstantsOfAPackageDoNotFillTheWalkOfAnImpact(t *testing.T) {
	var constants strings.Builder
	constants.WriteString("package cli\n\nconst (\n")
	for i := range 250 {
		constants.WriteString("\tlimit" + strconv.Itoa(i) + " = " + strconv.Itoa(i) + "\n")
	}
	constants.WriteString(")\n")
	files := append(slices.Clone(changeStartFiles),
		"internal/cli/limits.go", constants.String(),
		"docs/guide.md", "# Guide\n\nThe questions are asked in `internal/cli/ask.go`.\n")
	p := builtProject(t, files...)
	_, data := p.json("impact", "internal/cli/ask.go")
	if hit := texts(at(data, "truncation.limitsHit")); len(hit) > 0 {
		t.Errorf("the walk was cut by %v", hit)
	}
	documents := strings.Join(texts(at(data, "groups.document")), ",")
	if !strings.Contains(documents, "file:docs/guide.md") {
		t.Errorf("the document that names the file is not reached: %s", documents)
	}
}

// firstTestIDsOf are the IDs of the tests an impact says to look at first.
func firstTestIDsOf(data any) []string {
	var out []string
	tests, _ := at(data, "firstTests").([]any)
	for _, test := range tests {
		if id, ok := at(test, "id").(string); ok {
			out = append(out, id)
		}
	}
	return out
}
