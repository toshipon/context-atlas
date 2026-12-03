package cli

import (
	"strings"
	"testing"
)

// The impact of the security group counted 17 of code and the context of "セキュリティグループを
// 変えると何が壊れるか" 0 (the eighth interviews): the context started from a setting of the
// database whose name holds the words. A question that names a kind of resource starts from the
// resource of that kind, as atlas impact of it does, and the context says first how its start was
// chosen. Of its seeds, only the start is said.
func TestAChangeOfAKindStartsFromTheResourceOfThatKind(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	question := "セキュリティグループを変えると何が壊れるか"
	_, data := p.json("context", question)
	if got := at(data, "summary.changeImpact.targetId"); got != "resource:infra/aws_security_group.db" {
		t.Fatalf("starts from %v", got)
	}
	_, impact := p.json("impact", "resource:infra/aws_security_group.db")
	if at(data, "summary.changeImpact.code") != at(impact, "counts.code") || at(data, "summary.changeImpact.documents") != at(impact, "counts.document") {
		t.Errorf("the context counts %v, the impact %v", at(data, "summary.changeImpact"), at(impact, "counts"))
	}
	if got := at(data, "summary.changeImpact.start"); got != "kind" {
		t.Errorf("how the start was chosen: %v", got)
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question)
	lines := strings.Split(text, "\n")
	if len(lines) < 3 || lines[1] != "起点：aws_security_group.db (infra/main.tf)（質問が名指しした種類のリソース）" || !strings.HasPrefix(lines[2], "直接の答え：aws_security_group.db を変えると") {
		t.Errorf("the start is not said first:\n%s", text)
	}
	if strings.Count(text, "起点：") != 1 {
		t.Errorf("seeds other than the start are said:\n%s", text)
	}
	_, english, _ := p.atlas("context", "What breaks if I change the security group?")
	if !strings.Contains(english, "\nStart: aws_security_group.db (infra/main.tf) (a resource of the kind the question names)\n") {
		t.Errorf("in English:\n%s", english)
	}
}

// A constant starts from the file that declares it, and the start says so.
func TestTheStartOfAChangeOfAConstantSaysItsFile(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	_, text, _ := p.atlas("--lang", "ja", "context", "ask のタイムアウトを変えると何が壊れるか")
	if !strings.Contains(text, "\n起点：internal/cli/ask.go（名前が質問の語をすべて含む定数 defaultAskTimeout を宣言したファイル）\n") {
		t.Errorf("the start:\n%s", text)
	}
	if strings.Contains(text, "learning.md:1") {
		t.Errorf("a section of a note is said:\n%s", text)
	}
}
