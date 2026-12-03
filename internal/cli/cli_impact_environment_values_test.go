package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The impact of a module called with git:: did not say that stg calls the same repository at
// another version, nor that dev does not call it (the eighth interviews). It names the other
// environments that use the same source, each with its version, and those that do not use it.
func TestAnImpactOfARemoteModuleNamesTheEnvironmentsOfTheSameSource(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	stg := p.read("infra/envs/stg/main.tf")
	p.write("infra/envs/stg/main.tf", strings.Replace(stg, "dns?ref=v1.4.0", "dns?ref=v1.3.0", 1))
	dev := p.read("infra/envs/dev/main.tf")
	start := strings.Index(dev, `module "dns" {`)
	end := start + strings.Index(dev[start:], "\n}\n") + 3
	p.write("infra/envs/dev/main.tf", dev[:start]+dev[end:])
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	id := "module:infra/envs/prod/module.dns"
	_, text, _ := p.atlas("impact", id)
	if !strings.Contains(text, "Environments that use the same source: stg (v1.3.0); dev does not use it") {
		t.Errorf("the impact:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", id)
	if !strings.Contains(ja, "同じ取得元を使う環境：stg（v1.3.0）。dev は使っていません") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, data := p.json("impact", id)
	if got := jsonx.Stringify(at(data, "sameSource"), 0); got != `{"repository":"https://git.example.invalid/kumo/infra.git","path":"infra/modules/dns","ref":"v1.4.0","using":[{"environment":"stg","ref":"v1.3.0"}],"notUsing":["dev"]}` {
		t.Errorf("sameSource = %s", got)
	}
}

// The impact of a variable did not tell the environments that set it from those that take its
// default (the eighth interviews). It says, for each environment it reaches, the value set there
// or the default taken.
func TestAnImpactOfAVariableSaysItsValueInEachEnvironment(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	id := "config:infra/modules/monitoring/var.log_retention_days"
	_, text, _ := p.atlas("impact", id)
	if !strings.Contains(text, "\nValues by environment: dev: default 30, stg: set 30 by infra/envs/stg/terraform.tfvars, prod: set 365 by infra/envs/prod/terraform.tfvars (overrides the default 30)\n") {
		t.Errorf("the impact:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", id)
	if !strings.Contains(ja, "\n環境ごとの値：dev：既定値 30、stg：infra/envs/stg/terraform.tfvars で 30、prod：infra/envs/prod/terraform.tfvars で 365（既定値 30 を上書き）\n") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, data := p.json("impact", id)
	if got := jsonx.Stringify(at(data, "values"), 0); got != `[{"environment":"dev","state":"default","value":"30"},{"environment":"stg","state":"set","value":"30","by":"config:infra/envs/stg/terraform.tfvars/log_retention_days","path":"infra/envs/stg/terraform.tfvars"},{"environment":"prod","state":"set","value":"365","by":"config:infra/envs/prod/terraform.tfvars/log_retention_days","path":"infra/envs/prod/terraform.tfvars","overrides":"30"}]` {
		t.Errorf("values = %s", got)
	}
	// A variable of one environment says the value there.
	if _, text, _ = p.atlas("impact", "config:infra/envs/prod/var.log_retention_days"); !strings.Contains(text, "\nValues by environment: prod: set 365 by infra/envs/prod/terraform.tfvars (overrides the default 30)\n") {
		t.Errorf("a variable of prod:\n%s", text)
	}
}
