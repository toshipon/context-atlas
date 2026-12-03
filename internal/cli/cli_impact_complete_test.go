package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// An impact of a constant said "0 of code, 0 tests and 0 documents. Complete" while the file that
// declares it used it (the eighth interviews): where a constant is used is not analysed. The
// impact names the lines of its file that name it, says that its uses elsewhere are not analysed,
// points to the impact of its file, and is never complete.
func TestAnImpactOfAConstantIsNotComplete(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	id := "const:internal/cli/ask.go/defaultAskTimeout"
	_, text, _ := p.atlas("impact", id)
	for _, want := range []string{
		"Used in internal/cli/ask.go: line 9",
		"Not complete.",
		"  where a constant is used outside the file that declares it is not analysed",
		"    To resolve: atlas impact file:internal/cli/ask.go",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the impact does not say %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Complete:") || strings.Contains(text, "No test is recorded") {
		t.Errorf("the impact of a constant says it is complete, or that no test is recorded:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", id)
	for _, want := range []string{
		"internal/cli/ask.go での使用箇所：9 行目",
		"  宣言したファイルの外での定数の使用箇所は解析していません",
		"    解消するには：atlas impact file:internal/cli/ask.go",
	} {
		if !strings.Contains(ja, want) {
			t.Errorf("in Japanese, the impact does not say %q:\n%s", want, ja)
		}
	}
	if strings.Contains(ja, "完全です") {
		t.Errorf("in Japanese, complete:\n%s", ja)
	}
	_, data := p.json("impact", id)
	if at(data, "complete") != false {
		t.Errorf("complete = %v", at(data, "complete"))
	}
	if got := jsonx.Stringify(at(data, "usedAt"), 0); got != `[{"path":"internal/cli/ask.go","line":9}]` {
		t.Errorf("usedAt = %s", got)
	}
	reasons, _ := at(data, "incomplete").([]any)
	if len(reasons) != 1 || at(reasons[0], "reason") != "usage_not_analysed" || at(reasons[0], "resolve") != "atlas impact file:internal/cli/ask.go" {
		t.Errorf("incomplete = %v", at(data, "incomplete"))
	}
}

// A line of a file of values that sets a variable no root declares was "complete" with nothing
// affected (the eighth interviews): what reads the value is not known. The impact says, as an
// unknown, that the variable it sets is not found.
func TestAValueWhoseVariableIsNotFoundIsUnknown(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	p.write("infra/envs/prod/terraform.tfvars", p.read("infra/envs/prod/terraform.tfvars")+"orphan_days = 5\n")
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	id := "config:infra/envs/prod/terraform.tfvars/orphan_days"
	_, text, _ := p.atlas("impact", id)
	if !strings.Contains(text, "  unknown: the variable it sets is not found (no variable orphan_days is declared), so what reads the value is not known") || strings.Contains(text, "Complete:") {
		t.Errorf("the impact of a value whose variable is not found:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", id)
	if !strings.Contains(ja, "  不明：宣言先の変数が見つかりません（変数 orphan_days の宣言がありません）。値を読むものが分かりません") || strings.Contains(ja, "完全です") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, data := p.json("impact", id)
	reasons, _ := at(data, "incomplete").([]any)
	if at(data, "complete") != false || len(reasons) != 1 || at(reasons[0], "reason") != "variable_not_found" {
		t.Errorf("complete = %v, incomplete = %v", at(data, "complete"), at(data, "incomplete"))
	}
	// A value whose variable is declared is not said to be unknown.
	if _, text, _ = p.atlas("impact", "config:infra/envs/prod/terraform.tfvars/log_retention_days"); strings.Contains(text, "is not found") {
		t.Errorf("a value whose variable is declared:\n%s", text)
	}
}
