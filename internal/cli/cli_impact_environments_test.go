package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// An impact says first the environments the change reaches and how many calls reach them, as
// page 6 of the wiki names the environments (ADR 0173).
func TestAnImpactSaysFirstTheEnvironmentsItReaches(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	_, text, _ := p.atlas("--lang", "ja", "impact", "infra/modules/network")
	if first := strings.SplitN(text, "\n", 2)[0]; first != "影響する環境：dev・stg・prod（呼び出し元 3 件）" {
		t.Errorf("the first line: %q\n%s", first, text)
	}
	_, text, _ = p.atlas("impact", "infra/modules/network")
	if first := strings.SplitN(text, "\n", 2)[0]; first != "Environments it reaches: dev, stg, prod (3 callers)" {
		t.Errorf("the first line in English: %q", first)
	}
	_, data := p.json("impact", "infra/modules/network")
	if got := jsonx.Stringify(at(data, "environments"), 0); got != `{"names":["dev","stg","prod"],"callers":3}` {
		t.Errorf("the environments: %s", got)
	}
	// What no environment calls says none.
	_, text, _ = p.atlas("impact", "bootstrap/main.tf")
	if strings.Contains(text, "Environments it reaches") {
		t.Errorf("an impact that reaches no environment:\n%s", text)
	}
}

// A file or a variable reaches environments too (ADR 0175): one in an environment reaches that
// environment, and one of a module reaches the environments that call the module.
func TestAnImpactOfAFileOrAVariableSaysTheEnvironmentsItReaches(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	_, module := p.json("impact", "infra/modules/monitoring")
	callers := texts(at(module, "environments.names"))
	if len(callers) == 0 {
		t.Fatalf("the module reaches no environment: %v", at(module, "environments"))
	}
	_, data := p.json("impact", "config:infra/modules/monitoring/var.log_retention_days")
	if got := strings.Join(texts(at(data, "environments.names")), ","); got != strings.Join(callers, ",") {
		t.Errorf("a variable of the module reaches %q, the module %q", got, callers)
	}
	_, text, _ := p.atlas("--lang", "ja", "impact", "config:infra/modules/monitoring/var.log_retention_days")
	if first := strings.SplitN(text, "\n", 2)[0]; !strings.HasPrefix(first, "影響する環境："+strings.Join(callers, "・")) {
		t.Errorf("the first line: %q", first)
	}
	_, data = p.json("impact", "infra/envs/prod/variables.tf")
	if got := strings.Join(texts(at(data, "environments.names")), ","); got != "prod" {
		t.Errorf("a file of prod reaches %q", got)
	}
	_, text, _ = p.atlas("--lang", "ja", "impact", "infra/envs/prod/variables.tf")
	if first := strings.SplitN(text, "\n", 2)[0]; first != "影響する環境：prod" {
		t.Errorf("the first line: %q", first)
	}
}
