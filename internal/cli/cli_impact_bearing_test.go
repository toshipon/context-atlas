package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// bearingSection is the section of the text of an impact that says what bears on the change.
func bearingSection(text string) string {
	_, after, found := strings.Cut(text, "What bears on the change:\n")
	if !found {
		_, after, found = strings.Cut(text, "この変更に関わる決定・チケット・矛盾：\n")
	}
	if !found {
		return ""
	}
	var lines []string
	for _, line := range strings.Split(after, "\n") {
		if !strings.HasPrefix(line, "  ") {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// What bears on a change is what a path of dependencies leads to (the eighth interviews): the
// impact of the security group said the decision of the backups, the ticket that asks for 35
// days and the disagreement of the runbook "bear on this change", which they do not; and the
// impacts of the database and of the variable of its retention did not say ORD-57, the open
// proposal of 35 days, where a reader deciding the retention most wants it. A decision, a ticket
// or a disagreement is said when it is about the target, a setting of it, or what depends on it
// in the code; an open ticket that proposes a value is said as a proposal, after the decisions.
func TestWhatBearsOnAChangeIsWhatItsDependenciesLeadTo(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	proposal := "  Open proposal “ORD-57”: ORD-57 asks for 35 days and is not closed; the configuration sets 14."
	for _, target := range []string{"aws_db_instance.orders", "var.backup_retention_days"} {
		_, text, _ := p.atlas("impact", target)
		said := bearingSection(text)
		decided := strings.Index(said, "  Decided in “ADR 0003: Database backup retention”")
		proposed := strings.Index(said, proposal)
		if decided < 0 || proposed < decided || !strings.Contains(said, "  Disagreement: docs/runbook.md says 7 days") {
			t.Errorf("%s: what bears on the change:\n%s", target, text)
		}
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "var.backup_retention_days")
	if !strings.Contains(bearingSection(ja), "  未クローズの提案「ORD-57」：ORD-57 は 35 days を求めていて、閉じていません。設定は 14 です。") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, text, _ := p.atlas("impact", "aws_security_group.db")
	for _, line := range strings.Split(bearingSection(text), "\n") {
		if (strings.Contains(line, "ADR 0003") || strings.Contains(line, "ORD-57") || strings.Contains(line, "runbook")) && !strings.HasPrefix(line, "  Through ") {
			t.Errorf("the security group is said to bear on the backups as if directly:\n%s", text)
		}
	}
	// The JSON, and so the tool of the server, names them too.
	_, data := p.json("impact", "var.backup_retention_days")
	if got := strings.Join(texts(at(data, "bearing.decisions")), ","); got != "decision:adr-0003" {
		t.Errorf("bearing.decisions = %v", at(data, "bearing"))
	}
	if got := strings.Join(texts(at(data, "bearing.proposals")), ","); got != "issue:ORD-57" {
		t.Errorf("bearing.proposals = %v", at(data, "bearing"))
	}
	if got := texts(at(data, "bearing.conflicts")); len(got) != 1 {
		t.Errorf("bearing.conflicts = %v", at(data, "bearing"))
	}
}

// What bears on a change through what depends on it is said, marked with the way it is reached
// (the ninth interviews): the impact of the security group said in its text the decision of the
// backups, ORD-57 and the disagreement of the runbook, and its JSON, which is what the tool of the
// server returns to an agent, said none of them.
func TestWhatBearsOnAChangeThroughWhatDependsOnItIsSaidWithItsWay(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	_, text, _ := p.atlas("impact", "aws_security_group.db")
	said := bearingSection(text)
	for _, want := range []string{
		"  Through aws_db_instance.orders (infra/main.tf) → Accidental deletion of the orders database: Decided in “ADR 0003: Database backup retention”",
		"  Through aws_db_instance.orders (infra/main.tf) → backup_retention_period (infra/main.tf): Open proposal “ORD-57”",
		"  Through aws_db_instance.orders (infra/main.tf) → backup_retention_period (infra/main.tf): Disagreement: docs/runbook.md says 7 days",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("no %q in what bears on the change:\n%s", want, text)
		}
	}
	_, data := p.json("impact", "aws_security_group.db")
	if got := strings.Join(texts(at(data, "bearing.decisions")), ","); got != "decision:adr-0003" {
		t.Errorf("bearing.decisions = %v", at(data, "bearing"))
	}
	if got := strings.Join(texts(at(data, "bearing.proposals")), ","); got != "issue:ORD-57" {
		t.Errorf("bearing.proposals = %v", at(data, "bearing"))
	}
	if got := texts(at(data, "bearing.conflicts")); len(got) != 1 {
		t.Errorf("bearing.conflicts = %v", at(data, "bearing"))
	}
	if got := texts(at(data, "bearing.through.decision:adr-0003")); len(got) == 0 || got[0] != "resource:infra/aws_db_instance.orders" {
		t.Errorf("bearing.through = %v", at(data, "bearing.through"))
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "aws_security_group.db")
	if !strings.Contains(bearingSection(ja), "  aws_db_instance.orders (infra/main.tf) → Accidental deletion of the orders database 経由：決定「ADR 0003: Database backup retention」") {
		t.Errorf("in Japanese:\n%s", ja)
	}
}

// The text and the JSON of an impact say the same things bear on the change: every record the
// JSON names under bearing is a line of the text, and every line of the text is a record of the
// JSON (the ninth interviews).
func TestTheTextAndTheJSONOfAnImpactSayTheSameBearing(t *testing.T) {
	for _, fixture := range []string{"synthetic-aws-project", "synthetic-japanese-project", "synthetic-variable-files-project"} {
		p := exampleProject(t, fixture)
		index, _ := jsonx.Parse(p.read(".atlas/atlas-index.json"))
		entities, _ := at(index, "entities").([]any)
		for _, entity := range entities {
			id, _ := at(entity, "id").(string)
			_, text, _ := p.atlas("impact", id)
			_, data := p.json("impact", id)
			said := bearingSection(text)
			lines := 0
			for _, line := range strings.Split(said, "\n") {
				if line != "" && line != "  nothing recorded" && !strings.Contains(line, "more decision records") && !strings.HasPrefix(line, "  What the configuration sets") {
					lines++
				}
			}
			named := 0
			for _, key := range []string{"decisions", "tickets", "proposals", "conflicts"} {
				named += len(texts(at(data, "bearing."+key)))
			}
			if lines != named {
				t.Errorf("%s %s: the text says %d, the JSON %d:\n%s\n%v", fixture, id, lines, named, said, at(data, "bearing"))
			}
		}
	}
}
