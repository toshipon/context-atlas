package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// An invented production root whose settings are the default of an object variable, dozens of
// lines after its type, aligned as Terraform is written (ADR 0051).
func defaultsProject(t *testing.T) *testProject {
	t.Helper()
	var fields, defaults strings.Builder
	for i := range 30 {
		fields.WriteString("    alpha_" + strconv.Itoa(i) + " = optional(string)\n")
		defaults.WriteString("    alpha_" + strconv.Itoa(i) + " = \"v" + strconv.Itoa(i) + "\"\n")
	}
	return newProject(t, `{"version":1,"sources":[{"id":"src:infra","adapter":"filesystem","root":".","description":"Ledger (synthetic)","agentExtraction":true}]}`,
		"env/prod/variables.tf", "variable \"ledger_api\" {\n  description = \"Settings of the ledger api\"\n  type = object({\n    cpu    = number\n    memory = string\n"+fields.String()+"  })\n  default = {\n"+defaults.String()+"    cpu    = 0.5\n    memory = \"1Gi\"\n  }\n}\n",
		"env/prod/main.tf", "resource \"azurerm_container_app\" \"ledger_api\" {\n  name = \"ledger-api\"\n  template {\n    container {\n      cpu    = var.ledger_api.cpu\n      memory = var.ledger_api.memory\n    }\n  }\n}\n",
	)
}

// valueReader is a model that answers as a person writes a value: "CPU は 0.5", quoting the line
// with its spaces squeezed, citing the excerpt that holds it.
func valueReader() *agent.Fake {
	return &agent.Fake{ID: "fake:reader", Answer: func(request agent.Request) (string, error) {
		start := strings.Index(request.Prompt, query.DataOpen+"\n")
		end := strings.LastIndex(request.Prompt, "\n"+query.DataClose)
		data, err := jsonx.Parse(request.Prompt[start+len(query.DataOpen)+1 : end])
		if err != nil {
			return "", err
		}
		var sentences []string
		for _, excerpt := range at(data, "excerpts").([]any) {
			for _, line := range at(excerpt, "lines").([]any) {
				said := at(line, "text").(string)
				n := strconv.Itoa(int(at(line, "n").(float64)))
				cite := `"citations":[{"excerpt":"` + at(excerpt, "id").(string) + `","start":` + n + `,"end":` + n
				switch strings.Join(strings.Fields(said), " ") {
				case "cpu = 0.5":
					sentences = append(sentences, `{"text":"本番の ledger api は、CPU が 0.5 です。",`+cite+`,"quote":"cpu = 0.5"}]}`)
				case `memory = "1Gi"`:
					sentences = append(sentences, `{"text":"本番の ledger api は、メモリが 1Gi です。",`+cite+`,"quote":"memory = \"1Gi\""}]}`)
				}
			}
			if len(sentences) == 2 {
				break
			}
		}
		return `{"sentences":[` + strings.Join(sentences, ",") + `]}`, nil
	}}
}

// The values in the default of an object variable are sent, and a sentence that says them as a
// person does passes the check.
func TestAValueInTheDefaultOfAnObjectIsAnswered(t *testing.T) {
	p := defaultsProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(valueReader(), "ask", "本番の ledger api の CPU とメモリは？")
	if code != 0 || at(data, "found") != true || len(at(data, "sentences").([]any)) != 2 {
		t.Fatalf("exit %d %v", code, data)
	}
	// Shown as prose: the subject said once.
	_, text := p.withText(valueReader(), "ask", "本番の ledger api の CPU とメモリは？")
	if !strings.Contains(text, "  本番の ledger api は、CPU が 0.5 です。 [1] メモリが 1Gi です。 [2]") {
		t.Errorf("not shown as prose:\n%s", text)
	}
}

// When excerpts were sent and nothing written from them passed, the answer says so, and how many
// sentences were dropped: it is not that no record answers the question.
func TestAnAnswerOfWhichNothingPassedSaysSo(t *testing.T) {
	p := defaultsProject(t)
	p.with(nil, "index")
	guessing := &agent.Fake{ID: "fake:guess", Answer: func(agent.Request) (string, error) {
		return `{"sentences":[{"text":"It is large.","citations":[{"excerpt":"e1","start":1,"end":1,"quote":"large"}]}]}`, nil
	}}
	code, data, _ := p.with(guessing, "ask", "本番の ledger api の CPU とメモリは？")
	if code != 0 || at(data, "found") != false || at(data, "unverified") != true {
		t.Fatalf("exit %d %v", code, data)
	}
	_, text := p.withText(guessing, "ask", "本番の ledger api の CPU とメモリは？")
	if strings.Contains(text, "No record answers this question.") || !strings.Contains(text, "No sentence of the answer could be checked: 1 sentences were dropped") {
		t.Errorf("text:\n%s", text)
	}
	_, japanese := p.withText(guessing, "ask", "本番の ledger api の CPU とメモリは？", "--lang", "ja")
	if !strings.Contains(japanese, "確かめられた文がありません") {
		t.Errorf("not said in Japanese:\n%s", japanese)
	}
}
