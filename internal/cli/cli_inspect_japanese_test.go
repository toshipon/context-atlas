package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// multiEnvironmentCopy is the multi-environment fixture with a sensitive variable set in prod,
// indexed: the copy of the interviews of 2026-11-30.
func multiEnvironmentCopy(t *testing.T) *testProject {
	t.Helper()
	root := filepath.Join("..", "..", "examples", "synthetic-multi-environment-project", "source")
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
	p.write("infra/envs/prod/variables.tf", p.read("infra/envs/prod/variables.tf")+"\nvariable \"db_admin_password\" {\n  type      = string\n  sensitive = true\n}\n")
	p.write("infra/envs/prod/terraform.tfvars", p.read("infra/envs/prod/terraform.tfvars")+"db_admin_password  = \"invented-not-a-secret\"\n")
	for _, argv := range [][]string{{"init", "--adapter", "filesystem"}, {"index"}} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	return p
}

// atlas inspect says in Japanese what an extractor wrote in its own voice, by the patterns the
// explorer says it with, and the status in the words of internal/terms (ADR 0106).
func TestInspectSaysTheSentencesOfAnExtractorInJapanese(t *testing.T) {
	p := multiEnvironmentCopy(t)
	for _, c := range []struct {
		id        string
		want, not []string
	}{
		{"file:infra/envs/prod/terraform.tfvars",
			[]string{"ファイル infra/envs/prod/terraform.tfvars。", "infra/envs/prod/terraform.tfvars の import は解析していません。読める抽出器がありません。", "状態：確定した事実", "[不明]", "[確定した事実]"},
			[]string{"File infra/", "The imports of", "confirmed_fact", "[unknown]"}},
		{"config:infra/envs/prod/terraform.tfvars/db_admin_password",
			[]string{"db_admin_password は infra/envs/prod/terraform.tfvars で設定されていますが、値は示しません。その名前の変数が sensitive と宣言されているためです。"},
			[]string{"to a value that is withheld", "confirmed_fact", "invented-not-a-secret"}},
		{"config:infra/envs/prod/terraform.tfvars/log_retention_days",
			[]string{"infra/envs/prod/terraform.tfvars では log_retention_days は 365。"},
			[]string{"is 365 in", "confirmed_fact"}},
	} {
		code, text, stderr := p.atlas("--lang", "ja", "inspect", c.id)
		if code != 0 {
			t.Fatalf("%s: %s", c.id, stderr)
		}
		for _, want := range c.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q:\n%s", c.id, want, text)
			}
		}
		for _, not := range c.not {
			if strings.Contains(text, not) {
				t.Errorf("%s says %q:\n%s", c.id, not, text)
			}
		}
		// English is unchanged.
		_, english, _ := p.atlas("--lang", "en", "inspect", c.id)
		if strings.Contains(english, "確定した事実") {
			t.Errorf("%s in English:\n%s", c.id, english)
		}
	}
}
