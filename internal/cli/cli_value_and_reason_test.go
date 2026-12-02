package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// exampleProject is a project of the files of a fixture's source, indexed.
func exampleProject(t *testing.T, fixture string) *testProject {
	t.Helper()
	root := filepath.Join("..", "..", "examples", fixture, "source")
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(relative), string(text))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	p := newProject(t, "", files...)
	p.catalog = BuiltInDomains
	for _, argv := range [][]string{{"init", "--adapter", "filesystem"}, {"index"}} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	return p
}

// A question that asks a value and why says the value first, as the line that sets it says,
// and that no reason is recorded (ADR 0105).
func TestAValueIsSaidFirstApartFromItsReason(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	question := "prod の log_retention_days は何日で、なぜですか"
	_, data := p.json("context", question, "--full")
	if got := at(data, "summary.value.answer"); got != "found" {
		t.Fatalf("the value: %v", at(data, "summary"))
	}
	ids := at(data, "summary.value.claimIds").([]any)
	if len(ids) != 1 || ids[0] != "claim:config:infra/envs/prod/terraform.tfvars/log_retention_days/value" {
		t.Errorf("the claims of the value: %v", ids)
	}
	if got := at(data, "summary.reason"); got != "no_rationale_recorded" {
		t.Errorf("the reason: %v", got)
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question)
	lines := strings.Split(text, "\n")
	want := []string{
		"値（事実）：あり",
		"  claim:config:infra/envs/prod/terraform.tfvars/log_retention_days/value  log_retention_days is 365 in infra/envs/prod/terraform.tfvars.",
		"理由：なし（理由の記録なし）",
	}
	if len(lines) < 4 || strings.Join(lines[1:4], "\n") != strings.Join(want, "\n") {
		t.Errorf("the first lines:\n%s", text)
	}
	server := p.mcp(BuiltInDomains)
	result := server.call("context", jsonx.Object{{Key: "question", Value: question}})
	server.end()
	if got := at(result.data, "summary.value.answer"); got != "found" {
		t.Errorf("the server says %v", at(result.data, "summary"))
	}
}

// Whatever the budget, the answer to why the backup retention was decided is the same, or says
// that the budget did not hold it; never that no reason is recorded (ADR 0105).
func TestTheBudgetDoesNotDecideTheAnswer(t *testing.T) {
	p := awsFixtureProject(t)
	question := "RDS のバックアップ保持期間はなぜ決まった?"
	answers := map[string][]int{}
	bothFound := false
	for budget := 300; budget <= 3000; budget += 100 {
		_, data := p.json("context", question, "--full", "--max-tokens", strconv.Itoa(budget))
		answer, _ := at(data, "summary.answer").(string)
		reason, _ := at(data, "summary.reason").(string)
		if reason == "no_rationale_recorded" {
			t.Errorf("%d: no reason is said to be recorded: entities %v, truncation %v", budget, len(at(data, "entities").([]any)), at(data, "truncation"))
		}
		answers[answer+" "+reason] = append(answers[answer+" "+reason], budget)
		// A budget too small for both says the reason first; once it holds both, a larger one
		// holds both too.
		value, _ := at(data, "summary.value.answer").(string)
		if bothFound && (value != "found" || answer != "found") {
			t.Errorf("%d: the value is %s and the answer %s, and a smaller budget found both", budget, value, answer)
		}
		bothFound = bothFound || value == "found" && answer == "found"
	}
	t.Logf("the answers by budget: %v", answers)
	if len(answers["found "]) == 0 || len(answers) > 2 {
		t.Errorf("the answers by budget: %v", answers)
	}
	if over := answers["not_found over_budget"]; len(over) > 0 && over[len(over)-1] > answers["found "][0] {
		t.Errorf("a larger budget said less: %v", answers)
	}
	// The file of the ADR scores best; the value is that of the setting, through its variable.
	_, data := p.json("context", question, "--full", "--max-tokens", "3000")
	if got := at(data, "summary.value"); got == nil || at(data, "summary.value.answer") != "found" {
		t.Errorf("the value at 3000: %v", got)
	} else if ids := at(data, "summary.value.claimIds").([]any); len(ids) != 1 || ids[0] != "claim:config:infra/var.backup_retention_days/default" {
		t.Errorf("the claims of the value at 3000: %v", ids)
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question, "--full", "--max-tokens", "300")
	if !strings.Contains(text, "理由：あり") && !strings.Contains(text, "理由：予算不足で入れられませんでした") {
		t.Errorf("at 300:\n%s", text)
	}
}

// A value that is withheld is said to be withheld (ADR 0105).
func TestAWithheldValueIsNotADirectAnswer(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	p.write("infra/envs/prod/variables.tf", p.read("infra/envs/prod/variables.tf")+"\nvariable \"db_admin_password\" {\n  type      = string\n  sensitive = true\n}\n")
	p.write("infra/envs/prod/terraform.tfvars", p.read("infra/envs/prod/terraform.tfvars")+"db_admin_password  = \"invented-not-a-secret\"\n")
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	question := "prod の db_admin_password の値は何ですか"
	_, data := p.json("context", question, "--full")
	if got := at(data, "summary.answer"); got != "withheld" {
		t.Errorf("the answer: %v", at(data, "summary"))
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question, "--full")
	if !strings.Contains(text, "直接の答え：値は非公開（sensitive と宣言されています）") || strings.Contains(text, "直接の答え：あり") {
		t.Errorf("the text:\n%s", text)
	}
	if strings.Contains(text, "invented-not-a-secret") {
		t.Errorf("the value is said:\n%s", text)
	}
}
