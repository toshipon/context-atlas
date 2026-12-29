package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What does not agree and what is not recorded, as questions to send to a person (ADR 0193).
var questionFiles = []string{
	"infra/main.tf", "resource \"aws_db_instance\" \"orders\" {\n  backup_retention_period = var.backup_retention_days\n  multi_az                = false\n}\n\nmodule \"dns\" {\n  source = \"./missing\"\n}\n",
	"infra/variables.tf", "variable \"backup_retention_days\" {\n  description = \"How long automated database backups are kept.\"\n  default     = 14\n}\n",
	"docs/runbook.md", "# Runbook\n\nAutomated backups are kept for 7 days.\n",
	"docs/adr/0001-zones.md", "---\nid: adr-0001\nstatus: accepted\nrules:\n" +
		"  - id: multi-az\n    quote: in two zones\n    subject: aws_db_instance.orders\n    attribute: multi_az\n    op: '='\n    value: true\n" +
		"---\n\n# ADR 0001: Zones <img src=x> [here](http://example.com)\n\n## Context\n\nOrders must survive.\n\n## Decision\n\nThe database runs in two zones.\n",
	"docs/adr/0002-cache.md", "# ADR 0002: A cache\n\n- Status: accepted\n\n## Decision\n\nA cache stands in front.\n",
}

func TestTheOpenRecordsAsQuestions(t *testing.T) {
	p := builtProject(t, questionFiles...)
	index := p.read(".atlas/atlas-index.json")
	code, data := p.json("export", "--format", "questions", "--out", "questions.md")
	expect(t, "exit code", code, 0)
	expect(t, "disagreements", at(data, "conflicts"), 2.0)
	sheet := p.read("questions.md")
	for _, want := range []string{
		"- What is written: docs/runbook.md: 7 days (`docs/runbook.md:3`)\n- What the configuration or the code holds: `14` (`infra/main.tf:2`, `infra/variables.tf:1-4`)\n",
		"- What is written: Rule `multi-az`: `multi_az` of `aws_db_instance.orders` `=` `true`. (`docs/adr/0001-zones.md:21`)\n- What the configuration or the code holds: `false` (`infra/main.tf:3`)\n",
		"Is the difference meant? If it is, what is the reason? If it is not, which of the two is to change?\n- Whom to ask:\n- Answer:\n- Answered by, and when:\n",
		"- What the records say: This decision record has no context section. Why it was decided is not recorded.",
		"module.dns",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("the sheet does not hold %q", want)
		}
	}
	// What an extractor could not read is no question for a person, and a title is text.
	for _, never := range []string{"were not analysed", " <img", "[here](http"} {
		if strings.Contains(sheet, never) {
			t.Errorf("the sheet holds %q", never)
		}
	}
	if t.Failed() {
		t.Log(sheet)
	}
	expect(t, "the index after the export", p.read(".atlas/atlas-index.json"), index)

	code, text, _ := p.atlas("export", "--format", "questions", "--out", "ja.md", "--lang", "ja")
	expect(t, "exit code", code, 0)
	if !strings.Contains(text, "一致していないこと 2 件") || !strings.Contains(p.read("ja.md"), "- 聞く相手：\n- 回答：\n") {
		t.Errorf("in Japanese: %s\n%s", text, p.read("ja.md"))
	}
	for _, option := range []string{"--confirmed-only", "--evidence-text"} {
		if code, _, stderr := p.atlas("export", "--format", "questions", "--out", "x.md", option); code != 2 {
			t.Errorf("%s: exit %d %s", option, code, stderr)
		}
	}
}

func TestADecisionAndItsRuleAskOnce(t *testing.T) {
	p := builtProject(t,
		"infra/main.tf", "resource \"aws_db_instance\" \"orders\" {\n  backup_retention_period = var.backup_retention_days\n}\n",
		"infra/variables.tf", "variable \"backup_retention_days\" {\n  description = \"How long automated database backups are kept.\"\n  default     = 14\n}\n",
		"docs/adr/0001-backups.md", "---\nid: adr-0001\nstatus: accepted\nrules:\n"+
			"  - id: backups\n    quote: of the database to 35 days\n    subject: aws_db_instance.orders\n    attribute: backup_retention_period\n    op: '='\n    value: 35\n    unit: days\n"+
			"---\n\n# ADR 0001: Backups\n\n## Context\n\nOrders must survive.\n\n## Decision\n\nSet the backup retention period of the database to 35 days.\n")
	_, data := p.json("export", "--format", "questions", "--out", "questions.md")
	expect(t, "disagreements", at(data, "conflicts"), 1.0)
	if sheet := p.read("questions.md"); strings.Count(sheet, "- What is written: ") != 2 || strings.Count(sheet, "`14`") != 1 {
		t.Errorf("one question, both ways it is written and the value once:\n%s", sheet)
	}
}

func TestNoSheetIsWrittenWithASecret(t *testing.T) {
	p := builtProject(t, questionFiles...)
	planted := "password" + ": hunter2" + "Zq81xWm40Lk"
	index := p.read(".atlas/atlas-index.json")
	changed := strings.Replace(index, "Why it was decided is not recorded.", planted, 1)
	if changed == index {
		t.Fatal("nothing was planted")
	}
	p.write(".atlas/atlas-index.json", changed)
	code, _, stderr := p.atlas("export", "--format", "questions", "--out", "questions.md")
	if code == 0 || !strings.Contains(stderr, "detected secret") || strings.Contains(stderr, "hunter2") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(p.directory, "questions.md")); err == nil {
		t.Error("the sheet was written")
	}
	// A name and a value that make a secret only in one line of the sheet.
	if failure := sheetToSend("# Questions\n\n- What is set: " + planted + "\n"); failure == nil || failure.Code != "secret_detected" || !strings.Contains(failure.Message, "line 3") || strings.Contains(failure.Message, "hunter2") {
		t.Errorf("the sheet itself: %v", failure)
	}
}

func TestAProjectWithNothingToAsk(t *testing.T) {
	p := builtProject(t, "README.md", "# Shop\n\nA shop.\n")
	code, data := p.json("export", "--format", "questions", "--out", "questions.md")
	expect(t, "exit code", code, 0)
	expect(t, "unknowns", at(data, "unknowns"), 0.0)
	if !strings.Contains(p.read("questions.md"), "No disagreement is recorded") {
		t.Error(p.read("questions.md"))
	}
}
