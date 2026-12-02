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
