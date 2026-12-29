package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

const (
	revisitRecord = "docs/adr/0001-orders-database.md"
	revisitValues = "infra/env/prod.tfvars"
)

// Decision records that say when to look at them again (ADR 0192): a setting set through a
// variable, a constant, a decision, a file, and a name nothing has.
var revisitFiles = []string{
	"infra/main.tf", "resource \"aws_db_instance\" \"orders\" {\n  backup_retention_period = var.backup_days\n  multi_az                = false\n}\n",
	"infra/variables.tf", "variable \"backup_days\" {\n  type    = number\n  default = 7\n}\n",
	revisitValues, "backup_days = 35\n",
	"src/go.mod", "module example.com/shop\n\ngo 1.26\n",
	"src/queue/queue.go", "package queue\n\n// MaxMessages is how many wait.\nconst MaxMessages = 100\n",
	"docs/runbook.md", "# Runbook\n\nRestore from the last backup.\n",
	revisitRecord, "---\nstatus: accepted\nrevisit:\n" +
		"  - when: Backups are kept for less than four weeks\n    about: aws_db_instance.orders.backup_retention_period\n" +
		"  - when: The queue grows, or its decision does not stand\n    about: [MaxMessages, adr-0002]\n" +
		"  - when: The way to restore is another\n    about:\n      - docs/runbook.md\n      - aws_elasticache_cluster.orders\n" +
		"  - about: MaxMessages\n" +
		"---\n\n# ADR 0001: The orders database\n\n## Context\n\nOrders must survive.\n\n## Decision\n\nKeep the backups of production for 35 days.\n",
	"docs/adr/0002-queue.md", "---\nstatus: accepted\n---\n\n# ADR 0002: The queue\n\n## Context\n\nLoad.\n\n## Decision\n\nA queue stands in front.\n",
}

// revisits are the lines of `atlas status --changes` on the conditions, joined.
func (p *testProject) revisits() string {
	p.t.Helper()
	_, text, _ := p.atlas("status", "--changes")
	_, said, _ := strings.Cut(text, "Conditions to look at a decision again that may have been touched ")
	return said
}

func (p *testProject) replace(path, old, next string) {
	p.t.Helper()
	text := p.read(path)
	if !strings.Contains(text, old) {
		p.t.Fatalf("%s does not hold %q", path, old)
	}
	p.write(path, strings.Replace(text, old, next, 1))
}

func TestTheConditionsOfARecordAreClaims(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	index, err := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]string{}
	for _, claim := range at(index, "claims").([]any) {
		claims[at(claim, "id").(string)] = at(claim, "status").(string) + ": " + at(claim, "statement").(string)
	}
	const record = "claim:decision:adr-0001/"
	for id, want := range map[string]string{
		"revisit/1":                "confirmed_fact: The record says to look at it again, about `aws_db_instance.orders.backup_retention_period`, when: Backups are kept for less than four weeks",
		"revisit/2":                "confirmed_fact: The record says to look at it again, about `MaxMessages`, `adr-0002`, when: The queue grows, or its decision does not stand",
		"revisit/3/not-followed/2": "unknown: The record says to look at it again about `aws_elasticache_cluster.orders`, which is not followed: nothing in the index is `aws_elasticache_cluster.orders`.",
		"revisit-unread/12":        "unknown: An entry of `revisit` in the front matter, on line 12, was not read: it has no `when`.",
		"revisit/3/not-followed/1": "",
		"revisit/4":                "",
	} {
		if claims[record+id] != want {
			t.Errorf("%s: %q, want %q", id, claims[record+id], want)
		}
	}
	if said := p.revisits(); said != "" {
		t.Errorf("nothing changed, and it says %s", said)
	}
}

func TestAChangedValueMayTouchACondition(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	const change = "`aws_db_instance.orders.backup_retention_period`: backup_days 35 → 14 (infra/env/prod.tfvars:1)"
	p.replace(revisitValues, "35", "14")
	// Before the next run: the document changed, and to what is not said.
	if said := p.revisits(); !strings.Contains(said, "its document changed since the index was built (infra/env/prod.tfvars:1)") || strings.Contains(said, "→") {
		t.Errorf("before the run: %s", said)
	}
	p.settle()
	p.index()
	said := p.revisits()
	if !strings.HasPrefix(said, "(1):") || !strings.Contains(said, "adr-0001, when: Backups are kept for less than four weeks") || !strings.Contains(said, change) ||
		!strings.Contains(said, "Whether a condition is met is not judged.") {
		t.Errorf("after the run: %s", said)
	}
	_, japanese, _ := p.atlas("--lang", "ja", "status", "--changes")
	for _, want := range []string{
		"決定を見直す条件に触れたかもしれないもの（1 件）：",
		"adr-0001 の見直す条件：Backups are kept for less than four weeks",
		"`aws_db_instance.orders.backup_retention_period`：backup_days 35 → 14（infra/env/prod.tfvars:1）",
		"条件を満たしたかどうかは判定していません。",
	} {
		if !strings.Contains(japanese, want) {
			t.Errorf("in Japanese it does not say %q: %s", want, japanese)
		}
	}
	// It stays run after run, a full one too, and on the page of what is open.
	p.write("docs/other.md", "# Other\n\nA line.\n")
	p.index()
	p.index("--full")
	if said := p.revisits(); !strings.Contains(said, change) {
		t.Errorf("after two more runs: %s", said)
	}
	p.atlas("explore")
	want := `[{"claimId":"claim:decision:adr-0001/revisit/1","about":"aws_db_instance.orders.backup_retention_period","kind":"value","at":"infra/env/prod.tfvars:1","setting":"backup_days","from":"35","to":"14"}]`
	if got := jsonx.Stringify(at(dataOfPage(t, p.read(".atlas/explorer.html")), "audit.lastRun.revisit"), 0); got != want {
		t.Errorf("the page holds %s", got)
	}
	_, data := p.json("status", "--changes")
	if got := jsonx.Stringify(at(data, "changes.revisit"), 0); got != want {
		t.Errorf("--json: %s", got)
	}
	// The value goes on: what it was is what it was when the condition was last quiet.
	p.replace(revisitValues, "14", "10")
	p.index()
	if said := p.revisits(); !strings.Contains(said, "backup_days 35 → 10") {
		t.Errorf("after another change: %s", said)
	}
	// It goes back, and nothing is left to look at.
	p.replace(revisitValues, "10", "35")
	p.index()
	if said := p.revisits(); said != "" {
		t.Errorf("after it went back: %s", said)
	}
}

func TestAConditionLookedAtLeavesTheList(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	p.replace("src/queue/queue.go", "100", "500")
	p.replace(revisitValues, "35", "14")
	p.index()
	if said := p.revisits(); !strings.HasPrefix(said, "(2):") || !strings.Contains(said, "`MaxMessages`: MaxMessages 100 → 500 (src/queue/queue.go:4)") {
		t.Errorf("after the run: %s", said)
	}
	// A comment under the entry is enough, and a new entry before it takes nothing with it.
	p.replace(revisitRecord, "    about: [MaxMessages, adr-0002]\n", "    about: [MaxMessages, adr-0002]\n    # looked at 2026-12-23, it stands\n")
	p.replace(revisitRecord, "revisit:\n", "revisit:\n  - when: The runbook is written again\n    about: docs/runbook.md\n")
	p.index()
	if said := p.revisits(); !strings.HasPrefix(said, "(1):") || !strings.Contains(said, "backup_days 35 → 14") || strings.Contains(said, "MaxMessages") {
		t.Errorf("after one was looked at: %s", said)
	}
	// A record another supersedes asks for nothing any more.
	p.write("docs/adr/0003-orders-elsewhere.md", "---\nstatus: accepted\nsupersedes: [adr-0001]\n---\n\n# ADR 0003: Orders elsewhere\n\n## Decision\n\nOrders move.\n")
	p.index()
	if said := p.revisits(); said != "" {
		t.Errorf("of a superseded record: %s", said)
	}
}

func TestADecisionAFileAndANameThatIsGoneMayTouchACondition(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	p.replace("docs/adr/0002-queue.md", "\n# ADR 0002: The queue", "\n# ADR 0002: The queue, in front")
	p.index()
	if said := p.revisits(); said != "" {
		t.Errorf("the title of a decision is not what it decides: %s", said)
	}
	p.write("docs/adr/0003-no-queue.md", "---\nstatus: accepted\nsupersedes: [adr-0002]\n---\n\n# ADR 0003: No queue\n\n## Decision\n\nNo queue.\n")
	p.replace("docs/runbook.md", "the last backup", "the backup of the day before")
	p.replace("infra/main.tf", "  backup_retention_period = var.backup_days\n", "")
	p.index()
	said := p.revisits()
	for _, want := range []string{
		"(3):", "`adr-0002`: replaced by adr-0003", "`docs/runbook.md`: its lines changed (docs/runbook.md)",
		"`aws_db_instance.orders.backup_retention_period`: nothing in the index has this name any more",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("does not say %q: %s", want, said)
		}
	}
}

func TestAWithheldValueUnderAConditionIsNotSaid(t *testing.T) {
	p := builtProject(t,
		"infra/main.tf", "variable \"partner_region\" {\n  type      = string\n  sensitive = true\n  default   = \"north-side\"\n}\n",
		"docs/adr/0001-orders.md", "---\nstatus: accepted\nrevisit:\n  - when: The partner moves\n    about: var.partner_region\n---\n\n# ADR 0001: Orders\n\n## Decision\n\nOne partner.\n")
	p.replace("infra/main.tf", "north-side", "south-side")
	p.index()
	_, status, _ := p.atlas("status", "--changes", "--json")
	for name, text := range map[string]string{"status": status, "state": p.read(".atlas/atlas-state.jsonl"), "said": p.revisits()} {
		if strings.Contains(text, "north-side") || strings.Contains(text, "south-side") {
			t.Errorf("%s says a value that is withheld: %s", name, text)
		}
	}
	if said := p.revisits(); !strings.Contains(said, "`var.partner_region`: var.partner_region changed; its value is not shown") {
		t.Errorf("it does not say that it changed: %s", said)
	}
}

// A change an earlier run kept holds values: when they are withheld later, or other rules say what
// a secret is, neither what the value was nor what it is stays anywhere.
func TestAValueWithheldLaterLeavesTheConditionsKept(t *testing.T) {
	files := []string{
		"infra/main.tf", "variable \"partner_region\" {\n  type    = string\n  default = \"north-side\"\n}\n",
		"docs/adr/0001-orders.md", "---\nstatus: accepted\nrevisit:\n  - when: The partner moves\n    about: var.partner_region\n---\n\n# ADR 0001: Orders\n\n## Decision\n\nOne partner.\n",
	}
	for name, change := range map[string]func(p *testProject){
		"declared sensitive": func(p *testProject) { p.replace("infra/main.tf", "= string\n", "= string\n  sensitive = true\n") },
		"no longer stated":   func(p *testProject) { p.replace("infra/main.tf", "  default = \"south-side\"\n", "") },
		"other rules of secrets": func(p *testProject) {
			p.replace(".atlas/atlas-state.jsonl", `"secretRules":"`, `"secretRules":"before-`)
		},
	} {
		p := builtProject(t, files...)
		p.replace("infra/main.tf", "north-side", "south-side")
		p.index()
		if said := p.revisits(); !strings.Contains(said, "north-side") {
			t.Fatalf("%s: a value that is not withheld is said: %s", name, said)
		}
		change(p)
		p.index()
		said, state := p.revisits(), strings.SplitN(p.read(".atlas/atlas-state.jsonl"), "\n", 2)[0]
		if !strings.Contains(said, "its value is not shown") || strings.Contains(said+state, "north-side") || strings.Contains(said+state, "south-side") {
			t.Errorf("%s: %s\n%s", name, said, state)
		}
	}
}

// The same when the setting no longer reads the variable that is withheld now.
func TestAValueWithheldAndNoLongerReadIsNotSaid(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	p.replace(revisitValues, "35", "14")
	p.replace("infra/variables.tf", "default = 7", "default = 8")
	p.index()
	if said := p.revisits(); !strings.Contains(said, "35 → 14") || !strings.Contains(said, "7 → 8") {
		t.Fatalf("before: %s", said)
	}
	p.replace("infra/variables.tf", "  type    = number\n", "  type    = number\n  sensitive = true\n")
	p.replace("infra/main.tf", "var.backup_days", "30")
	p.index()
	said, state := p.revisits(), strings.SplitN(p.read(".atlas/atlas-state.jsonl"), "\n", 2)[0]
	_, kept, _ := strings.Cut(state, `"revisit":`)
	for _, value := range []string{"35", "14", `"7"`, `"8"`, "was 7"} {
		if strings.Contains(said, value) || strings.Contains(kept, value) {
			t.Errorf("a value that is withheld is said (%s): %s\n%s", value, said, kept)
		}
	}
}

func TestAnUpdateOfConditionsWritesWhatAFullRebuildWrites(t *testing.T) {
	p := builtProject(t, revisitFiles...)
	p.settle()
	p.index()
	p.replace("infra/main.tf", "  backup_retention_period = var.backup_days\n", "")
	p.settle()
	if got := p.index(); got.mode != "incremental" {
		t.Errorf("%+v", got)
	}
	p.equalsFull()
}
