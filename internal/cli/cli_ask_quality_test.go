package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// An invented project whose settings are declared in a module and given their values in each
// environment: by a variable file in prod, by the arguments of the call in dev.
func valuesProject(t *testing.T) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[{"id":"src:infra","adapter":"filesystem","root":".","description":"Ledger (synthetic)","tfvars":true,"agentExtraction":true}]}`,
		"modules/app/variables.tf", "variable \"cpu\" {\n  type        = number\n  description = \"vCPU of the ledger api\"\n}\n\nvariable \"memory\" {\n  type        = number\n  description = \"Memory of the ledger api in GiB\"\n  default     = 1\n}\n",
		"modules/app/main.tf", "resource \"azurerm_container_app\" \"ledger_api\" {\n  name = \"ledger-api\"\n  template {\n    container {\n      cpu    = var.cpu\n      memory = \"${var.memory}Gi\"\n    }\n  }\n}\n",
		"env/prod/main.tf", "module \"ledger_api\" {\n  source = \"../../modules/app\"\n  cpu    = var.ledger_api_cpu\n  memory = var.ledger_api_memory\n}\n\nvariable \"ledger_api_cpu\" {\n  type = number\n}\n\nvariable \"ledger_api_memory\" {\n  type = number\n}\n",
		"env/prod/terraform.tfvars", "ledger_api_cpu    = 2\nledger_api_memory = 4\n",
		"env/dev/main.tf", "module \"ledger_api\" {\n  source = \"../../modules/app\"\n  cpu    = 0.5\n  memory = 1\n}\n",
	)
}

// A question of the value of a setting is shown the lines that give it its value in each
// environment, following what sets it from the declaration, and not only the declaration.
func TestAQuestionOfAValueIsShownTheLinesThatSetIt(t *testing.T) {
	p := valuesProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(agent.NewFakeExplainer(), "ask", "本番の vCPU と GiB はいくつ？")
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	var sent []string
	for _, excerpt := range at(data, "excerpts").([]any) {
		lines := at(excerpt, "lines")
		sent = append(sent, at(excerpt, "path").(string)+":"+number(int(at(lines, "start").(float64)))+"-"+number(int(at(lines, "end").(float64))))
	}
	for _, want := range []string{"env/prod/terraform.tfvars:1-1", "env/prod/terraform.tfvars:2-2", "env/dev/main.tf:3-3", "env/dev/main.tf:4-4"} {
		if !slices.Contains(sent, want) {
			t.Errorf("the line that sets the value, %s, was not sent: %v", want, sent)
		}
	}
	// The lines of values come before the declarations.
	if at, declared := slices.Index(sent, "env/prod/terraform.tfvars:1-1"), slices.Index(sent, "modules/app/variables.tf:1-4"); at < 0 || declared >= 0 && at > declared {
		t.Errorf("the declaration came before the value: %v", sent)
	}
}

// What was decided comes before a study made before the decision, and a citation says what its
// document is.
func TestADecidedSpecificationComesBeforeAStudy(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs","sections":true,"agentExtraction":true}]}`,
		"docs/事前調査/permissions.md", "# Permissions study\n\n## Auditors\n\nAuditors should not export ledgers, we recommend.\n",
		"docs/要件定義/permissions.md", "# Permissions\n\n## Auditors\n\nAuditors cannot export ledgers.\n",
	)
	p.with(nil, "index")
	code, data, _ := p.with(agent.NewFakeExplainer(), "ask", "What can auditors not do?")
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	excerpts := at(data, "excerpts").([]any)
	if len(excerpts) < 2 || !strings.HasPrefix(at(excerpts[0], "path").(string), "要件定義/") || at(excerpts[0], "kind") != "requirement" {
		t.Errorf("the requirement does not come first: %v", excerpts)
	}
	kinds := map[any]bool{}
	for _, sentence := range at(data, "sentences").([]any) {
		for _, citation := range at(sentence, "citations").([]any) {
			kinds[at(citation, "kind")] = true
		}
	}
	if !kinds["requirement"] {
		t.Errorf("a citation does not say what its document is: %v", at(data, "sentences"))
	}
	_, text := p.withText(agent.NewFakeExplainer(), "ask", "What can auditors not do?")
	if !strings.Contains(text, "[requirement]") || !strings.Contains(text, "[research]") {
		t.Errorf("the citations do not say what their documents are:\n%s", text)
	}
	_, japanese := p.withText(agent.NewFakeExplainer(), "ask", "What can auditors not do?", "--lang", "ja")
	if !strings.Contains(japanese, "[要件]") || !strings.Contains(japanese, "[事前調査]") || !strings.Contains(japanese, "回答の一部しか確かめられませんでした") {
		t.Errorf("not said in Japanese:\n%s", japanese)
	}
	// The fake always plants sentences the check drops: the answer says only a part was checked.
	if at(data, "partial") != true || !strings.Contains(text, "Only part of the answer could be checked") {
		t.Errorf("a partial answer is not said to be partial: %v\n%s", at(data, "partial"), text)
	}
}
