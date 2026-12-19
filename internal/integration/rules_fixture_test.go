package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The rules of the decision records of three fixtures (ADR 0191), held to what their files say:
// ground-truth/rules.json of each, written by hand from the configuration. Then the same rules
// after the configuration changed under them: a value that no longer holds, a subject that is
// gone, and an update that writes what a full rebuild writes.

type ruleTruth struct{ record, rule, outcome, value string }

func rulesTruth(t *testing.T, fixture string) []ruleTruth {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, fixture, "ground-truth", "rules.json")))
	if err != nil {
		t.Fatal(err)
	}
	var out []ruleTruth
	rules, _ := member(parsed.(jsonx.Object), "rules").([]any)
	for _, one := range rules {
		entry := one.(jsonx.Object)
		out = append(out, ruleTruth{member(entry, "record").(string), member(entry, "rule").(string), member(entry, "outcome").(string), member(entry, "value").(string)})
	}
	return out
}

// outcomesOf is what `atlas rules` says of each rule: its outcome and the value it was held to,
// by the record and the ID of the rule.
func outcomesOf(t *testing.T, directory string) (map[string]string, jsonx.Object) {
	t.Helper()
	printed := atlasIn(t, directory, "rules")
	out := map[string]string{}
	rules, _ := member(printed, "rules").([]any)
	for _, one := range rules {
		entry := one.(jsonx.Object)
		out[member(entry, "record").(string)+" "+member(entry, "id").(string)] = member(entry, "outcome").(string) + " " + stringOf(member(entry, "said"))
	}
	return out, printed
}

func stringOf(value any) string {
	text, _ := value.(string)
	return text
}

func TestTheRulesOfTheFixturesHoldAsTheirFilesSay(t *testing.T) {
	for _, fixture := range []struct{ name, config string }{
		{variableFilesFixture, variableFilesConfig},
		{awsTerraformFixture, awsTerraformConfig},
		{cloudFormationFixture, cloudFormationConfig},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			directory := copyFixture(t, fixture.name, fixture.config)
			if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
				t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
			}
			got, printed := outcomesOf(t, directory)
			truth := rulesTruth(t, fixture.name)
			if len(got) != len(truth) {
				t.Errorf("%d rules, want %d: %v", len(got), len(truth), got)
			}
			for _, want := range truth {
				said := got[want.record+" "+want.rule]
				if !strings.HasPrefix(said, want.outcome+" ") || !strings.Contains(said, "the index states `"+want.value+"`") {
					t.Errorf("%s %s: %q, want %s with %s", want.record, want.rule, said, want.outcome, want.value)
				}
			}
			counts := member(printed, "counts").(jsonx.Object)
			if member(counts, "unread") != 0.0 || member(counts, "cannotBothHold") != 0.0 {
				t.Errorf("counts: %s", jsonx.Stringify(counts, 0))
			}
		})
	}
}

// When the configuration changes under a rule, the rule says so: production keeps backups for 14
// days, which ADR 0002 does not allow; then the database is gone, and nothing is left to check.
// An update writes what a full rebuild writes at each step.
func TestARuleOfTheFixtureAfterTheConfigurationChanged(t *testing.T) {
	edit := func(directory, file, from, to string) {
		path := filepath.Join(directory, filepath.FromSlash(file))
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), from) {
			t.Fatalf("%s does not hold %q: %v", file, from, err)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), from, to, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	steps := []struct {
		change func(directory string)
		said   string
	}{
		{func(directory string) {
			edit(directory, "infra/env/prod.tfvars", "backup_retention_days = 35", "backup_retention_days = 14")
		}, "conflict Rule `prod-backups` of adr-0002 does not hold: the index states `14` for `prod`."},
		{func(directory string) {
			edit(directory, "infra/main.tf", `resource "aws_db_instance" "ledger"`, `resource "aws_db_instance" "journal"`)
		}, "unchecked Rule `prod-backups` of adr-0002 was not checked: nothing in the index is `aws_db_instance.ledger`."},
	}
	updated := copyFixture(t, variableFilesFixture, variableFilesConfig)
	if report := atlasIn(t, updated, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	rebuilt := copyFixture(t, variableFilesFixture, variableFilesConfig)
	for i, step := range steps {
		step.change(updated)
		step.change(rebuilt)
		report := atlasIn(t, updated, "index")
		if update, _ := member(report, "update").(jsonx.Object); member(report, "ok") != true || member(update, "mode") != "incremental" {
			t.Fatalf("step %d was not an update: %s", i, jsonx.Stringify(member(report, "update"), 0))
		}
		if report := atlasIn(t, rebuilt, "index", "--full"); member(report, "ok") != true {
			t.Fatalf("atlas index --full: %s", jsonx.Stringify(report, 0))
		}
		if readText(t, filepath.Join(updated, ".atlas", storage.IndexFileName)) != readText(t, filepath.Join(rebuilt, ".atlas", storage.IndexFileName)) {
			t.Errorf("step %d: an update differs from a full rebuild", i)
		}
		got, _ := outcomesOf(t, updated)
		if said := got["decision:adr-0002 prod-backups"]; said != step.said {
			t.Errorf("step %d: %q, want %q", i, said, step.said)
		}
	}
}
