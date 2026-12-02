package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A reason next to a value that changed while the reason did not may be out of date (ADR 0176):
// context, inspect and the page say so beside the reason, with what the value was and is, run
// after run, until the reason is written again or the value goes back.
func TestAReasonWhoseValueChangedMayBeOutOfDate(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	const file = "infra/envs/stg/terraform.tfvars"
	const setting = "config:infra/envs/stg/terraform.tfvars/log_retention_days"
	const comment = "claim:" + setting + "/comment"
	question := "stg の log_retention_days はなぜ 60 なのですか"
	stale := "（理由が古い可能性：値が 30 → 60 に変わった）"
	says := func(when string, want bool) {
		t.Helper()
		_, text, _ := p.atlas("--lang", "ja", "context", question)
		if got := strings.Contains(text, "理由（推測）：Staging keeps logs as long as dev does.（出典 "+file+":5）"+stale); got != want {
			t.Errorf("%s: the context says it may be out of date: %v\n%s", when, got, text)
		}
		_, text, _ = p.atlas("--lang", "ja", "inspect", setting)
		if got := strings.Contains(text, stale); got != want {
			t.Errorf("%s: inspect says it may be out of date: %v\n%s", when, got, text)
		}
		_, data := p.json("context", question)
		if got := jsonx.Stringify(at(data, "summary.staleReasons"), 0); (got == `[{"claimId":"`+comment+`","setting":"log_retention_days","from":"30","to":"60"}]`) != want {
			t.Errorf("%s: --json %s", when, got)
		}
		p.atlas("export", "--format", "wiki", "--out", "wiki", "--lang", "ja")
		if page := wikiLineWith(t, p, "| `var.log_retention_days` |"); strings.Contains(page, stale) != want {
			t.Errorf("%s: the wiki says it may be out of date: %v\n%s", when, !want, page)
		}
		p.atlas("explore")
		document := dataOfPage(t, p.read(".atlas/explorer.html"))
		if got := jsonx.Stringify(at(document, "audit.lastRun.staleReasons"), 0); strings.Contains(got, comment) != want {
			t.Errorf("%s: the page holds %s", when, got)
		}
	}
	says("before the change", false)
	p.write(file, strings.Replace(p.read(file), "log_retention_days = 30", "log_retention_days = 60", 1))
	p.atlas("index")
	says("after the value changed", true)
	p.write("README.md", p.read("README.md")+"\nA line more.\n")
	p.atlas("index")
	says("after a run that changed something else", true)
	p.write(file, strings.Replace(p.read(file), "as long as dev does.", "twice as long as dev does.", 1))
	p.atlas("index")
	says("after the reason was written again", false)
}

// wikiLineWith is the line of a page of the wiki written into wiki/ that holds a text.
func wikiLineWith(t *testing.T, p *testProject, text string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(p.directory, "wiki"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		for _, line := range strings.Split(p.read("wiki/"+entry.Name()), "\n") {
			if strings.Contains(line, text) {
				return line
			}
		}
	}
	t.Fatalf("no page of the wiki holds %q", text)
	return ""
}
