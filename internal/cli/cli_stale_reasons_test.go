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

// A reason that may be out of date was said by context, inspect and the wiki, and not by status or
// diff; a comment that says to keep Overseer on next to a value that is false was said nowhere (the
// eighth interviews). status counts both, diff marks the change of a value whose comment did not
// change, and the mark goes when the comment is written again or the value goes back.
func TestStatusAndDiffSayAReasonMayBeOutOfDate(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	const stg = "infra/envs/stg/terraform.tfvars"
	const prod = "infra/envs/prod/terraform.tfvars"
	const comment = "claim:config:infra/envs/stg/terraform.tfvars/log_retention_days/comment"
	status := func(when string, stale, odds int) {
		t.Helper()
		_, text, _ := p.atlas("--lang", "ja", "status")
		line := ""
		for _, one := range strings.Split(text, "\n") {
			if strings.HasPrefix(one, "理由：") {
				line = one
			}
		}
		want := ""
		if stale+odds > 0 {
			want = "理由：古い可能性 " + number(stale) + " 件、値と食い違うコメント（要確認）" + number(odds) + " 件（explorer の #/gaps に一覧があります）。"
		}
		if line != want {
			t.Errorf("%s: status says %q, want %q", when, line, want)
		}
		_, data := p.json("status")
		if got := jsonx.Stringify(at(data, "reasons"), 0); (stale+odds == 0 && got != "null") || (stale+odds > 0 && got != `{"stale":`+number(stale)+`,"atOdds":`+number(odds)+`}`) {
			t.Errorf("%s: --json reasons %s", when, got)
		}
	}
	snapshot := func(name string) string {
		t.Helper()
		if code, _, stderr := p.atlas("export", "--format", "snapshot", "--out", name); code != 0 {
			t.Fatal(stderr)
		}
		return name
	}
	marked := func(when, before, after string, want bool) {
		t.Helper()
		_, text, _ := p.atlas("--lang", "ja", "diff", before, after)
		line := ""
		for _, one := range strings.Split(text, "\n") {
			if strings.Contains(one, "log_retention_days") && strings.Contains(one, "→") {
				line = one
			}
		}
		if line == "" {
			t.Fatalf("%s: diff names no change of log_retention_days:\n%s", when, text)
		}
		if strings.Contains(line, "理由が古い可能性") != want {
			t.Errorf("%s: %q", when, line)
		}
		_, data := p.json("diff", before, after)
		found := false
		for _, change := range at(data, "records.changed").([]any) {
			if at(change, "setting") == "log_retention_days" {
				found = found || at(change, "staleReason") == comment
			}
		}
		if found != want {
			t.Errorf("%s: --json staleReason %v", when, found)
		}
	}
	status("before any change", 0, 0)
	first := snapshot("s1.json")
	p.write(stg, strings.Replace(p.read(stg), "log_retention_days = 30", "log_retention_days = 60", 1))
	p.atlas("index")
	status("after the value changed", 1, 0)
	marked("the value changed and the comment did not", first, snapshot("s2.json"), true)
	p.write(prod, strings.Replace(p.read(prod), "enable_overseer    = true", "enable_overseer    = false", 1))
	p.atlas("index")
	// The comment of the flag did not change while its value did: it may be out of date too.
	status("after the value at odds with its comment", 2, 1)
	p.atlas("explore")
	if got := jsonx.Stringify(at(dataOfPage(t, p.read(".atlas/explorer.html")), "audit.atOdds"), 0); !strings.Contains(got, "enable_overseer") {
		t.Errorf("the page lists %s", got)
	}
	p.write(stg, strings.Replace(p.read(stg), "as long as dev does.", "twice as long as dev does.", 1))
	p.write(prod, strings.Replace(p.read(prod), "enable_overseer    = false", "enable_overseer    = true", 1))
	p.atlas("index")
	status("after the comment was written again and the value went back", 0, 0)
	marked("the comment was written again", first, snapshot("s3.json"), false)
}
