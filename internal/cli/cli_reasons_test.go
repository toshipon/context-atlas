package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// recordsOfReasons are the records a list of reasons names, as the JSON of a summary, of inspect
// or of the plan of the wiki lists them.
func recordsOfReasons(value any) []string {
	var out []string
	listed, _ := value.([]any)
	for _, reason := range listed {
		records, _ := at(reason, "records").([]any)
		for _, record := range records {
			out = append(out, record.(string))
		}
	}
	return out
}

// A context says a reason that a comment next to the value gives, as the wiki and the explorer
// say it, with its status and its line; "none" only when nothing at all is recorded (ADR 0171).
func TestAContextSaysTheReasonACommentGives(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	for _, asked := range []struct{ question, record, line string }{
		{"prod の enable_overseer はなぜ true なのですか", "claim:config:infra/envs/prod/terraform.tfvars/enable_overseer/comment",
			"理由（推測）：Audit requirement (WI #9001, invented): production keeps Overseer on.（出典 infra/envs/prod/terraform.tfvars:5）"},
		{"stg の log_retention_days はなぜ 30 なのですか", "claim:config:infra/envs/stg/terraform.tfvars/log_retention_days/comment",
			"理由（推測）：Staging keeps logs as long as dev does.（出典 infra/envs/stg/terraform.tfvars:5）"},
	} {
		_, data := p.json("context", asked.question, "--full")
		if got := at(data, "summary.answer"); got != "inferred" {
			t.Errorf("%s: the answer is %v", asked.question, got)
		}
		if got := recordsOfReasons(at(data, "summary.reasons")); !slices.Equal(got, []string{asked.record}) {
			t.Errorf("%s: the reasons are %v", asked.question, got)
		}
		_, text, _ := p.atlas("--lang", "ja", "context", asked.question)
		lines := strings.Split(text, "\n")
		if len(lines) < 4 || lines[3] != asked.line {
			t.Errorf("%s: the first lines:\n%s", asked.question, text)
		}
		if strings.Contains(text, "理由：なし") {
			t.Errorf("%s: says there is no reason:\n%s", asked.question, text)
		}
		server := p.mcp(BuiltInDomains)
		result := server.call("context", jsonx.Object{{Key: "question", Value: asked.question}})
		server.end()
		if got := recordsOfReasons(at(result.data, "summary.reasons")); !slices.Equal(got, []string{asked.record}) {
			t.Errorf("%s: the server says the reasons are %v", asked.question, got)
		}
	}
}

// Where nothing is recorded, a context and inspect say where to write a reason, as the wiki does.
func TestWhereToWriteAReasonIsSaidWhenNoneIsRecorded(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	hint := "値の行（infra/envs/prod/terraform.tfvars:7）の直前にコメントを書くと（例：# 理由: …）、次の atlas index で理由（推測）として出ます。"
	_, text, _ := p.atlas("--lang", "ja", "context", "prod の log_retention_days はなぜ 365 なのですか")
	lines := strings.Split(text, "\n")
	if len(lines) < 5 || lines[3] != "理由：なし（理由の記録なし）" || lines[4] != hint {
		t.Errorf("the context:\n%s", text)
	}
	_, text, _ = p.atlas("--lang", "ja", "inspect", "config:infra/envs/prod/var.log_retention_days")
	if !strings.Contains(text, "\n理由：なし（理由の記録なし）\n"+hint+"\n") {
		t.Errorf("inspect:\n%s", text)
	}
	_, text, _ = p.atlas("--lang", "ja", "inspect", "config:infra/envs/prod/terraform.tfvars/enable_overseer")
	if !strings.Contains(text, "\n理由（推測）：Audit requirement (WI #9001, invented): production keeps Overseer on.（出典 infra/envs/prod/terraform.tfvars:5）\n") {
		t.Errorf("inspect:\n%s", text)
	}
}

// The invariant (ADR 0171): every reason the wiki gives a row of the comparison of environments
// is said by inspect of the setting it is about and by a context that asks why of that setting;
// neither says that no reason is recorded.
func TestNoSurfaceSaysNoneWhereTheWikiGivesAReason(t *testing.T) {
	// The families of variable files are compared by the explorer alone (ADR 0060), whose reasons
	// packages/explorer/test/reasons.test.ts holds to the same rule.
	for _, fixture := range []string{"synthetic-multi-environment-project", "synthetic-azure-project"} {
		t.Run(fixture, func(t *testing.T) {
			p := exampleProject(t, fixture)
			if code, _, stderr := p.atlas("export", "--out", "explorer.html"); code != 0 {
				t.Fatal(stderr)
			}
			data := dataOfPage(t, p.read("explorer.html"))
			checked := 0
			families, _ := at(data, "wiki.environments.families").([]any)
			for _, family := range families {
				rows, _ := at(family, "rows").([]any)
				for _, row := range rows {
					reasons, _ := at(row, "reasons").([]any)
					for _, reason := range reasons {
						entity := at(reason, "entity").(string)
						for _, record := range recordsOfReasons([]any{reason}) {
							if !strings.HasPrefix(entity, "config:") {
								continue
							}
							checked++
							_, inspected := p.json("inspect", entity)
							if got := recordsOfReasons(at(inspected, "reasons")); !slices.Contains(got, record) {
								t.Errorf("inspect %s says the reasons are %v, the wiki %s", entity, got, record)
							}
							_, context := p.json("context", "なぜこの値なのですか", "--seed", entity, "--full")
							if got := recordsOfReasons(at(context, "summary.reasons")); !slices.Contains(got, record) {
								t.Errorf("a context of %s says the reasons are %v, the wiki %s", entity, got, record)
							}
							if at(context, "summary.reason") == "no_rationale_recorded" {
								t.Errorf("a context of %s says no reason is recorded", entity)
							}
						}
					}
				}
			}
			if checked == 0 {
				t.Fatal("the wiki gives no reason of a setting to check")
			}
		})
	}
}
