package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// valueChangesOf are the changes of values a diff lists, as their lines say them.
func valueChangesOf(t *testing.T, output jsonx.Object) []string {
	t.Helper()
	var out []string
	changed, _ := at(output, "records.changed").([]any)
	for _, entry := range changed {
		value, given := at(entry, "value").(jsonx.Object)
		if !given {
			continue
		}
		if withheld, _ := value.Get("withheld"); withheld == true {
			out = append(out, at(entry, "at").(string)+" "+at(entry, "setting").(string)+" withheld")
			continue
		}
		out = append(out, at(entry, "at").(string)+" "+at(entry, "setting").(string)+" "+at(value, "from").(string)+" → "+at(value, "to").(string))
	}
	return out
}

// A value that changed is said where a change is said (ADR 0172): by diff of two snapshots, by
// the run of index that took it in, and in the data of the page, with its old and new value.
func TestAChangedValueIsSaidWithItsOldAndNewValue(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/a.json")
	p.write("infra/envs/prod/terraform.tfvars", strings.Replace(p.read("infra/envs/prod/terraform.tfvars"), "app_replicas  = 4", "app_replicas  = 6", 1))
	_, text, _ := p.atlas("index")
	if !strings.Contains(text, "\n  infra/envs/prod/terraform.tfvars:4 app_replicas 4 → 6\n") {
		t.Errorf("index:\n%s", text)
	}
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/b.json")
	_, output := p.json("diff", ".atlas/a.json", ".atlas/b.json")
	if got := valueChangesOf(t, output); strings.Join(got, "\n") != "infra/envs/prod/terraform.tfvars:4 app_replicas 4 → 6" {
		t.Errorf("diff: %v", got)
	}
	_, text, _ = p.atlas("--lang", "ja", "diff", ".atlas/a.json", ".atlas/b.json")
	for _, want := range []string{"記録：追加 0 件、削除 0 件、状態の変化 0 件、値の変化 1 件", "  ~ infra/envs/prod/terraform.tfvars:4 app_replicas 4 → 6"} {
		if !strings.Contains(text, want) {
			t.Errorf("diff in Japanese lacks %q:\n%s", want, text)
		}
	}
	p.atlas("export", "--out", ".atlas/page.html")
	data := dataOfPage(t, p.read(".atlas/page.html"))
	values, _ := at(data, "audit.lastRun.values").([]any)
	if len(values) != 1 || at(values[0], "from") != "4" || at(values[0], "to") != "6" || at(values[0], "at") != "infra/envs/prod/terraform.tfvars:4" {
		t.Errorf("the page: %v", values)
	}
}

// The values of the AWS fixture, as 山本 changed them: a count and a class of instance.
func TestTheValuesOfAResourceThatChangedAreSaid(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/a.json")
	main := p.read("infra/main.tf")
	main = strings.Replace(main, "desired_count   = 2", "desired_count   = 5", 1)
	main = strings.Replace(main, `"db.t4g.medium"`, `"db.t4g.large"`, 1)
	p.write("infra/main.tf", main)
	p.atlas("index")
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/b.json")
	_, output := p.json("diff", ".atlas/a.json", ".atlas/b.json")
	got := strings.Join(valueChangesOf(t, output), "\n")
	for _, want := range []string{"infra/main.tf:32 desired_count 2 → 5", `infra/main.tf:19 instance_class "db.t4g.medium" → "db.t4g.large"`} {
		if !strings.Contains(got, want) {
			t.Errorf("diff lacks %q: %s", want, got)
		}
	}
}

// A value that is withheld is said to have changed, and neither its old nor its new value is
// written anywhere: not in a snapshot, not by diff, not by index (ADR 0099, 0172).
func TestAWithheldValueIsSaidToHaveChangedAndNotSaid(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	p.write("infra/envs/prod/variables.tf", p.read("infra/envs/prod/variables.tf")+"\nvariable \"db_admin_password\" {\n  type      = string\n  sensitive = true\n}\n")
	p.write("infra/envs/prod/terraform.tfvars", p.read("infra/envs/prod/terraform.tfvars")+"db_admin_password = \"Invented-Old-1\"\n")
	p.atlas("index")
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/a.json")
	p.write("infra/envs/prod/terraform.tfvars", strings.Replace(p.read("infra/envs/prod/terraform.tfvars"), "Invented-Old-1", "Invented-New-2", 1))
	_, indexed, _ := p.atlas("index")
	p.atlas("export", "--format", "snapshot", "--out", ".atlas/b.json")
	_, output := p.json("diff", ".atlas/a.json", ".atlas/b.json")
	if got := strings.Join(valueChangesOf(t, output), "\n"); !strings.Contains(got, "db_admin_password withheld") {
		t.Errorf("diff: %s", got)
	}
	_, text, _ := p.atlas("diff", ".atlas/a.json", ".atlas/b.json")
	if !strings.Contains(text, "db_admin_password changed (the value is withheld)") {
		t.Errorf("diff:\n%s\nindex:\n%s", text, indexed)
	}
	// The index holds no hash of a line with a secret, so the run that wrote it cannot tell: it says
	// nothing of the value, and the snapshots do (ADR 0189).
	if strings.Contains(indexed, "db_admin_password") {
		t.Errorf("index: %s", indexed)
	}
	// The hash that stands for it is keyed with a key of the project that is never exported: the
	// value cannot be guessed from a snapshot by whoever lacks the key.
	if !strings.Contains(p.read(".atlas/b.json"), `"valueHash": "hmac-sha256:`) {
		t.Errorf("the snapshot holds no keyed hash of the value")
	}
	if info, err := os.Stat(filepath.Join(p.directory, ".atlas", "snapshot-key")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the key of the project: %v %v", info, err)
	}
	for name, said := range map[string]string{"a.json": p.read(".atlas/a.json"), "b.json": p.read(".atlas/b.json"), "diff": text + jsonx.Stringify(output, 0), "index": indexed} {
		if strings.Contains(said, "Invented-Old") || strings.Contains(said, "Invented-New") {
			t.Errorf("%s says the value", name)
		}
	}
}
