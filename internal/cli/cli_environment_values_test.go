package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The ninth interviews: a copy of the AWS fixture to which two environments are added. prod calls
// the directory infra of a remote repository at v1.4.0 and passes 30 days of backups; its file
// of values sets 7 for a variable of its own and a value for a variable no file declares. stg
// calls the same directory at v1.2.0 and passes nothing for the backups. The default of the
// variable is 21.
func environmentsProject(t *testing.T) *testProject {
	t.Helper()
	p := exampleProject(t, "synthetic-aws-project")
	p.write("infra/variables.tf", strings.Replace(p.read("infra/variables.tf"), "default     = 14", "default     = 21", 1))
	call := func(ref, extra string) string {
		return "module \"orders\" {\n" +
			"  source = \"git::https://git.example.invalid/orders/infra.git//infra?ref=" + ref + "\"\n\n" +
			extra +
			"  vpc_id                  = var.vpc_id\n" +
			"  api_security_group_id   = var.api_security_group_id\n" +
			"  ecs_cluster_arn         = var.ecs_cluster_arn\n" +
			"  api_task_definition_arn = var.api_task_definition_arn\n" +
			"}\n"
	}
	variables := "variable \"vpc_id\" {\n  type = string\n}\n\nvariable \"api_security_group_id\" {\n  type = string\n}\n\n" +
		"variable \"ecs_cluster_arn\" {\n  type = string\n}\n\nvariable \"api_task_definition_arn\" {\n  type = string\n}\n"
	p.write("envs/prod/main.tf", call("v1.4.0", "  backup_retention_days   = 30\n"))
	p.write("envs/prod/variables.tf", "variable \"backup_retention_days\" {\n  type = number\n}\n\n"+variables)
	p.write("envs/prod/prod.tfvars", "backup_retention_days = 7\nunknown_var           = 3\nvpc_id                = \"vpc-0prod\"\n")
	p.write("envs/stg/main.tf", call("v1.2.0", ""))
	p.write("envs/stg/variables.tf", variables)
	p.write("envs/stg/stg.tfvars", "vpc_id = \"vpc-0stg\"\n")
	return p
}

// 【黙って消える】 A second setting of the name of the backups, the argument of the call of prod,
// untied the open proposal ORD-57 and the done ticket ORD-42 from the setting they are about:
// impact, status and inspect lost them, with a full rebuild too, and nothing said so.
func TestASecondSettingOfOneNameDoesNotUntieATicket(t *testing.T) {
	p := environmentsProject(t)
	for _, argv := range [][]string{{"index"}, {"index", "--full"}} {
		code, said, stderr := p.atlas(argv...)
		if code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
		// The proposal is said again of both settings: nothing it said is gone.
		if strings.Contains(said, "Gone since") {
			t.Errorf("%v: a proposal said again is said to be gone:\n%s", argv, said)
		}
		if _, status, _ := p.atlas("status"); !strings.Contains(status, "Decisions: 2 confirmed, 1 proposal not decided") {
			t.Errorf("%v: status:\n%s", argv, status)
		}
		_, impact := p.json("impact", "config:infra/var.backup_retention_days")
		if got := strings.Join(texts(at(impact, "bearing.proposals")), ","); got != "issue:ORD-57" {
			t.Errorf("%v: bearing = %v", argv, at(impact, "bearing"))
		}
		_, text, _ := p.atlas("inspect", "issue:ORD-42")
		if !strings.Contains(text, "affects config:infra/aws_db_instance.orders/backup_retention_period") {
			t.Errorf("%v: ORD-42 is untied:\n%s", argv, text)
		}
	}
	_, text, _ := p.atlas("impact", "config:infra/var.backup_retention_days")
	if !strings.Contains(bearingSection(text), "  Open proposal “ORD-57”: ORD-57 asks for 35 days and is not closed; 2 settings answer to its words: 30 (envs/prod/main.tf), 21 (infra/main.tf).") {
		t.Errorf("the proposal:\n%s", text)
	}
}

// When a run keeps two records and loses the link between them, the end of what index prints
// says which: a count that goes down says what went.
func TestARunThatLosesALinkSaysWhich(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	p.write("issues/ORD-57.json", strings.Replace(p.read("issues/ORD-57.json"), "Raise database backup retention to 35 days", "Keep a month of history", 1))
	code, text, stderr := p.atlas("index")
	if code != 0 {
		t.Fatal(stderr)
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	from := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "Gone since the last run, of what is still recorded (") {
			from = i
		}
	}
	if from < 0 || !strings.Contains(strings.Join(lines[from:], "\n"), "  ORD-57 affects backup_retention_period (infra/main.tf)") ||
		!strings.Contains(strings.Join(lines[from:], "\n"), "  ORD-57 asks for 35 days and is not closed; the configuration sets 14.") {
		t.Errorf("what index printed:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "index")
	if strings.Contains(ja, "Gone since") {
		t.Errorf("a second run said again what the first lost:\n%s", ja)
	}
	_, data := p.json("index")
	if gone := at(data, "gone"); gone != nil {
		t.Errorf("gone = %v", gone)
	}
}

// The value of a variable in each environment, with what sets it, from one place: an argument of
// a call of the module from a remote repository at the path of the variable is what sets it in
// that environment, and the impact counts it.
func TestTheValueOfAVariableInEachEnvironment(t *testing.T) {
	p := environmentsProject(t)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	_, text, _ := p.atlas("impact", "config:infra/var.backup_retention_days")
	if !strings.Contains(text, "Values by environment: stg: default 21 (as declared here; fetches v1.2.0), prod: set 30 by envs/prod/main.tf (overrides the default 21; fetches v1.4.0)") {
		t.Errorf("the values:\n%s", text)
	}
	if !strings.Contains(text, "affects 2 of code") || !strings.Contains(text, "  1  module.orders (envs/prod/main.tf): 1 settings (backup_retention_days)") {
		t.Errorf("the argument of prod is not counted:\n%s", text)
	}
	// What a proposal and a disagreement are set against is said by environment, from the same
	// values (佐々木: 「設定は 21」 while prod is 30).
	if !strings.Contains(bearingSection(text), "  What the configuration sets in each environment: stg: default 21 (as declared here; fetches v1.2.0), prod: set 30 by envs/prod/main.tf (overrides the default 21; fetches v1.4.0)") {
		t.Errorf("what bears on the change:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "config:infra/var.backup_retention_days")
	if !strings.Contains(ja, "環境ごとの値：stg：既定値 21（ここで宣言された値。v1.2.0 を取得）、prod：envs/prod/main.tf で 30（既定値 21 を上書き。v1.4.0 を取得）") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, data := p.json("impact", "config:infra/var.backup_retention_days")
	if got := at(data, "values.1.by"); got != "config:envs/prod/module.orders/backup_retention_days" {
		t.Errorf("values = %v", at(data, "values"))
	}
	// A variable both environments set through a file of values is not complete: what the
	// remote versions declare is not read.
	_, text, _ = p.atlas("impact", "config:infra/var.vpc_id")
	if strings.Contains(text, "Complete:") || !strings.Contains(text, "prod: set (not shown) by envs/prod/prod.tfvars (fetches v1.4.0)") ||
		!strings.Contains(text, "  what v1.2.0 and v1.4.0 of https://git.example.invalid/orders/infra.git declare is not read: the values above are of the calls, the defaults of this source") {
		t.Errorf("vpc_id:\n%s", text)
	}
	// The explorer is given the same values.
	if code, _, stderr := p.atlas("explore"); code != 0 {
		t.Fatal(stderr)
	}
	_, document := p.embedded(".atlas/explorer.html")
	values, _ := at(document, "environmentValues").(jsonx.Object)
	variable, _ := values.Get("config:infra/var.backup_retention_days")
	if got := at(variable, "1.by"); got != "config:envs/prod/module.orders/backup_retention_days" {
		t.Errorf("environmentValues = %v", at(document, "environmentValues"))
	}
}

// A file of values: each line whose variable is not declared is said by name.
func TestAFileOfValuesSaysEachLineWhoseVariableIsNotDeclared(t *testing.T) {
	p := environmentsProject(t)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	_, text, _ := p.atlas("impact", "file:envs/prod/prod.tfvars")
	if !strings.Contains(text, "  unknown: unknown_var: no variable unknown_var is declared, so what reads the value is not known") {
		t.Errorf("the file of values:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "file:envs/prod/prod.tfvars")
	if !strings.Contains(ja, "  不明：unknown_var は宣言された変数がありません。値を読むものが分かりません") {
		t.Errorf("in Japanese:\n%s", ja)
	}
}

// The impact of a call of a module from a remote repository says the repository and the version.
func TestTheImpactOfARemoteModuleSaysItsRepositoryAndVersion(t *testing.T) {
	p := environmentsProject(t)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	_, text, _ := p.atlas("impact", "module:envs/prod/module.orders")
	for _, want := range []string{
		"Fetched from: the repository https://git.example.invalid/orders/infra.git, path infra, fixed at v1.4.0",
		"Environments that use the same source: stg (v1.2.0)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not said:\n%s", want, text)
		}
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "module:envs/prod/module.orders")
	if !strings.Contains(ja, "取得元：リポジトリ https://git.example.invalid/orders/infra.git、パス infra、固定版 v1.4.0") {
		t.Errorf("in Japanese:\n%s", ja)
	}
}

// The table of the environments of the wiki has a row for a setting only some environments
// declare, from the rows the comparison of the explorer is drawn from: 「prod のみ」.
func TestTheWikiSaysASettingOnlySomeEnvironmentsDeclare(t *testing.T) {
	p := environmentsProject(t)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	if code, _, stderr := p.atlas("export", "--format", "wiki", "--out", "wiki"); code != 0 {
		t.Fatal(stderr)
	}
	page := p.read("wiki/6-Environments-and-operations.md")
	if !strings.Contains(page, "| `var.backup_retention_days` | `7` <sub>envs/prod/prod.tfvars:1</sub> | not declared |") {
		t.Errorf("page 6:\n%s", page)
	}
}
