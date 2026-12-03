package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
)

// The wiki of the multi-environment fixture draws which environment calls which module, and its
// page 6 lists the environments, the settings whose values differ between them with whether a
// record says why, and the roots it does not take for environments with the rule that left each
// out (ADR 0091). With --confirmed-only a reason that is an inference is not counted.
func TestTheWikiOfTheMultiEnvironmentFixtureSaysItsEnvironments(t *testing.T) {
	directory := copyFixture(t, multiEnvironmentFixture, multiEnvironmentConfig)
	run := func(argv ...string) {
		t.Helper()
		var errors []string
		code := cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(text string) { errors = append(errors, text) }, Now: func() string { return now },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }, Getenv: configHome(t)})
		if code != 0 {
			t.Fatalf("%v: %d %v", argv, code, errors)
		}
	}
	run("index")
	run("export", "--format", "wiki", "--lang", "ja", "--out", "wiki")
	run("export", "--format", "wiki", "--lang", "ja", "--confirmed-only", "--out", "confirmed")
	run("export", "--format", "wiki", "--out", "english")
	read := func(name string) string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}

	overview := read("wiki/1-概要.md")
	for _, want := range []string{
		"## 環境と呼び出すモジュール",
		`subgraph envs["環境"]`,
		`subgraph modules["呼び出すモジュール"]`,
		`e1["dev<br/>infra/envs/dev"]`,
		`m1["app<br/>infra/modules/app"]`,
		"e2 --> m6", // prod calls waf
		"線は、各環境のモジュール呼び出しの記録です。",
		"| モジュール | dev | prod | stg |",
		"| waf |  | ✓ |  |",
		"| app | ✓ | ✓ | ✓ |",
	} {
		if !strings.Contains(overview, want) {
			t.Errorf("the Overview does not hold %q:\n%s", want, overview)
		}
	}
	if strings.Count(overview, " --> m") != 16 {
		t.Errorf("the drawing has %d lines from an environment to a module, want 16 (5 calls in dev and stg, 6 in prod)", strings.Count(overview, " --> m"))
	}
	if strings.Contains(overview, "e1 --> m6") || strings.Contains(overview, "e3 --> m6") {
		t.Error("dev or stg is drawn calling waf, which only prod calls")
	}

	operations := read("wiki/6-環境と運用.md")
	for _, want := range []string{
		"## 環境",
		"- `infra/envs/dev`（dev）",
		"## 環境と呼び出すモジュール",
		"## 環境ごとの値の違い（infra/envs）",
		"| 設定 | dev | prod | stg | 理由の記録 |",
		// A cell is the value, with where it is set in small type (2026-11-30 interview).
		"| `var.app_replicas` | `1` <sub>infra/envs/dev/terraform.tfvars:4</sub> | `4` <sub>infra/envs/prod/terraform.tfvars:4</sub> | `2` <sub>infra/envs/stg/terraform.tfvars:4</sub> | なし |",
		"| `var.enable_overseer` | 既定値：`false` <sub>infra/envs/dev/variables.tf:17</sub> | `true` <sub>infra/envs/prod/terraform.tfvars:6</sub> | 既定値：`false` <sub>infra/envs/stg/variables.tf:17</sub> | あり（推測 1） |",
		// Where a reason can be written, when none is recorded.
		"理由が「なし」の行は、値の行の直前にコメントを書くと（例：`# 理由: …`）、次の `atlas index` で理由（推測）として出ます。",
		// dev declares no such variable and calls the module without it: the module's default
		// applies (the eighth interviews).
		"| `var.log_retention_days` | 既定値：`30` <sub>infra/modules/monitoring/variables.tf:23</sub>（モジュールの既定値） |",
		"比較の全体は explorer の「環境の比較」（`atlas explore`、`#/environments`）で見られます。",
		"## 環境として扱わなかったもの",
		"- `bootstrap`：環境のしるし（モジュールの呼び出し、値ファイル、段階の名前、環境のディレクトリ）がないルートです。",
		"- `infra/envs/edge`：同じディレクトリの環境と共通の宣言が少なく、単独で適用するルートです。",
	} {
		if !strings.Contains(operations, want) {
			t.Errorf("page 6 does not hold %q:\n%s", want, operations)
		}
	}
	confirmed := read("confirmed/6-環境と運用.md")
	if !strings.Contains(confirmed, "| `var.enable_overseer` |") || strings.Contains(confirmed, "推測") {
		t.Errorf("page 6 with --confirmed-only counts a reason that is an inference:\n%s", confirmed)
	}
	english := read("english/6-Environments-and-operations.md")
	for _, want := range []string{
		"## How the values differ between the environments (infra/envs)",
		"| Setting | dev | prod | stg | A record of why |",
		"| `var.enable_overseer` | default: `false` <sub>infra/envs/dev/variables.tf:17</sub> |",
		"A row whose reason is none gets one when a comment is written on the line before its value (for example `# Reason: …`): the next `atlas index` shows it as a reason, an inference.",
		"| yes (inference 1) |",
		"- `infra/envs/edge`: a root applied on its own: it shares few declarations with the environments of its directory.",
	} {
		if !strings.Contains(english, want) {
			t.Errorf("page 6 in English does not hold %q:\n%s", want, english)
		}
	}
}

// With "tfvars": false the files of values are not read, and page 6 says so above the table, as
// the comparison does (ADR 0084): "the same in every environment" is not the last word.
func TestPageSixSaysWhichFilesOfValuesItDidNotRead(t *testing.T) {
	directory := copyFixture(t, multiEnvironmentFixture, `{"version":1,"sources":[{"id":"src:kumo","adapter":"filesystem","root":".","description":"Kumo platform","tfvars":false}]}`)
	for _, argv := range [][]string{{"index"}, {"export", "--format", "wiki", "--lang", "ja", "--out", "wiki"}} {
		if code := cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(string) {}, Now: func() string { return now },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }, Getenv: configHome(t)}); code != 0 {
			t.Fatalf("%v: %d", argv, code)
		}
	}
	text, err := os.ReadFile(filepath.Join(directory, "wiki", "6-環境と運用.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "この環境の値ファイルを読んでいません（ソースの \"tfvars\": false を外すと読めます）：`infra/envs/dev/terraform.tfvars`、`infra/envs/prod/terraform.tfvars`、`infra/envs/stg/terraform.tfvars`。"
	if !strings.Contains(string(text), want) {
		t.Errorf("page 6 does not say the files of values it did not read:\n%s", text)
	}
}
