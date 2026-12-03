package cli

import (
	"strings"
	"testing"
)

// A context of what a change breaks counts the disagreements its impact reaches (the ninth
// interviews): the context of the security group of the AWS fixture said 「これについての矛盾：なし」
// where the impact of the same start said one.
func TestAContextOfAChangeSaysTheConflictsItsImpactReaches(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	_, text, _ := p.atlas("--lang", "ja", "context", "セキュリティグループを変えると何が壊れるか")
	want := "影響の先に矛盾 1 件（docs/runbook.md"
	if !strings.Contains(text, want) || !strings.Contains(text, "atlas impact resource:infra/aws_security_group.db で確認") {
		t.Errorf("no %q:\n%s", want, text)
	}
	_, en, _ := p.atlas("context", "what breaks if I change the security group")
	if !strings.Contains(en, "Conflicts in what it affects (1): docs/runbook.md") {
		t.Errorf("in English:\n%s", en)
	}
	_, data := p.json("context", "セキュリティグループを変えると何が壊れるか")
	if got := texts(at(data, "summary.changeImpact.conflicts")); len(got) != 1 {
		t.Errorf("summary.changeImpact.conflicts = %v", got)
	}
}
