package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// An invented project: a document of billing whose headings search finds, and Terraform of a
// source that did not opt in.
const askSpec = "# Billing\n\n## Invoices\n\nInvoices are sent by `invoice-mailer` every night.\n\n## Retries\n\nThe mailer reads the queue `billing-events`.\n"

func askProject(t *testing.T, optIn bool) *testProject {
	t.Helper()
	extraction := ""
	if optIn {
		extraction = `,"agentExtraction":true`
	}
	return newProject(t, `{"version":1,"sources":[
  {"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs","sections":true`+extraction+`},
  {"id":"src:infra","adapter":"filesystem","root":"infra","description":"Infra"}]}`,
		"docs/billing.md", askSpec,
		"infra/env/dev/main.tf", "resource \"azurerm_servicebus_queue\" \"invoices\" {\n  name = \"invoices\"\n}\n",
	)
}

// What `atlas ask` answers (ADR 0048): from the lines search finds, of sources that opted in
// only, every sentence cited and checked.
func TestAskAnswersFromWhatItFindsWithCitations(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	code, data, _ := p.with(fake, "ask", "invoices")
	// The fake plants sentences the check drops: its answer is written again once (ADR 0050).
	if code != 0 || at(data, "found") != true || len(fake.Requests) != 2 {
		t.Fatalf("exit %d, %d requests: %v", code, len(fake.Requests), data)
	}
	if at(data, "status") != "inference" || at(data, "dropped.term_not_in_cited_lines") == nil {
		t.Errorf("not an inference, or what was dropped is not said: %v", data)
	}
	for _, sentence := range at(data, "sentences").([]any) {
		if strings.Contains(at(sentence, "text").(string), "made-up-term") {
			t.Errorf("a sentence the check must drop is shown: %v", sentence)
		}
		for _, citation := range at(sentence, "citations").([]any) {
			if at(citation, "sourceId") != "src:docs" {
				t.Errorf("a citation of a source that did not opt in: %v", citation)
			}
		}
	}
	for _, excerpt := range at(data, "excerpts").([]any) {
		if at(excerpt, "sourceId") != "src:docs" {
			t.Errorf("an excerpt of a source that did not opt in was sent: %v", excerpt)
		}
	}
	if prompt := fake.Requests[0].Prompt; strings.Contains(prompt, "azurerm_servicebus_queue") || !strings.Contains(prompt, "invoice-mailer") {
		t.Errorf("the text of a source that did not opt in is in the prompt, or the docs are not: %s", prompt)
	}
	// For a reader: the sentences with their marks, the citations numbered, the mark of an inference.
	_, text := p.withText(agent.NewFakeExplainer(), "ask", "invoices")
	for _, want := range []string{"[1]", "Citations:", "  [1] src:docs billing.md:", "not a record"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	// The index is not changed and nothing of the answer is written.
	entries, _ := os.ReadDir(filepath.Join(p.directory, ".atlas"))
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "ask") || strings.Contains(entry.Name(), "conversation") {
			t.Errorf("ask wrote %s", entry.Name())
		}
	}
}

// A question nothing matches is said to have no record, and no model is asked.
func TestAQuestionNothingMatchesIsNotAsked(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	code, data, _ := p.with(fake, "ask", "zebracorn")
	if code != 0 || at(data, "found") != false || len(fake.Requests) != 0 {
		t.Fatalf("exit %d, %d requests: %v", code, len(fake.Requests), data)
	}
	_, text := p.withText(fake, "ask", "zebracorn")
	if !strings.Contains(text, "No record answers this question.") {
		t.Errorf("text %q", text)
	}
}

// An answer whose every sentence the check drops has found no record.
func TestAnAnswerWithNothingThatPassesIsNotFound(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	guessing := &agent.Fake{ID: "fake:guess", Answer: func(agent.Request) (string, error) {
		return `{"sentences":[{"text":"It is ` + "`kafka`" + `.","citations":[{"excerpt":"e2","start":1,"end":1}]}]}`, nil
	}}
	code, data, _ := p.with(guessing, "ask", "invoices")
	if code != 0 || at(data, "found") != false || len(at(data, "sentences").([]any)) != 0 || at(data, "dropped.term_not_in_cited_lines") != 1.0 {
		t.Fatalf("exit %d %v", code, data)
	}
}

// Questions read one a line are a conversation: the second is asked with the first, and is
// answered from what the first found when its own words find nothing.
func TestTheSecondQuestionOfAConversation(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	var stdout strings.Builder
	code := Main([]string{"ask", "--json"}, IO{
		Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Now: func() string { return p.now }, Catalog: BuiltInDomains, Provider: fake,
		Stdin: strings.NewReader("What are invoices?\n\nAnd when?\n"),
	})
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	// Each answer is asked for, then written again once for the sentences the fake plants.
	if code != 0 || len(lines) != 2 || len(fake.Requests) != 4 {
		t.Fatalf("exit %d, %d requests: %q", code, len(fake.Requests), stdout.String())
	}
	second, err := jsonx.Parse(lines[1])
	if err != nil || at(second, "found") != true || at(second, "question") != "And when?" {
		t.Fatalf("%v %v", err, second)
	}
	prompt := fake.Requests[2].Prompt
	block := prompt[strings.Index(prompt, query.DataOpen):]
	if !strings.Contains(block, `"question":"What are invoices?"`) || !strings.Contains(block, "set out in these lines") {
		t.Errorf("the first turn is not in the data of the second prompt")
	}
}

func TestAskNeedsASourceThatOptedIn(t *testing.T) {
	p := askProject(t, false)
	p.with(nil, "index")
	code, data, _ := p.with(agent.NewFakeExplainer(), "ask", "invoices")
	if code == 0 || at(data, "error.code") != "no_source_opted_in" {
		t.Errorf("exit %d %v", code, data)
	}
}

// withEnvironment runs the CLI with no provider handed in and the environment given.
func (p *testProject) withEnvironment(environment map[string]string, argv ...string) (int, jsonx.Object) {
	p.t.Helper()
	var stdout strings.Builder
	code := Main(append(argv, "--json"), IO{
		Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Now: func() string { return p.now }, Catalog: BuiltInDomains,
		Getenv: func(name string) string { return environment[name] },
	})
	value, err := jsonx.Parse(stdout.String())
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q", argv, stdout.String())
	}
	return code, value.(jsonx.Object)
}

// The default is `claude -p`, which reaches the network. The environment of whoever runs the
// command may name another model, and say that its program is local; the configuration of the
// project, which a repository can carry, cannot name a program at all.
func TestTheModelOfAskAndWhetherItNeedsTheNetwork(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	code, data := p.withEnvironment(nil, "ask", "invoices")
	if code == 0 || at(data, "error.code") != "network_not_allowed" {
		t.Errorf("the default provider was asked without the network: exit %d %v", code, data)
	}
	program := filepath.Join(p.directory, "local-model.sh")
	if err := os.WriteFile(program, []byte("#!/bin/sh\ncat >/dev/null\necho '{\"sentences\":[]}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	local := map[string]string{"ATLAS_MODEL_PROVIDER": "command", "ATLAS_MODEL_COMMAND": program, "ATLAS_MODEL_LOCAL": "1"}
	code, data = p.withEnvironment(local, "ask", "invoices")
	if code != 0 || at(data, "generatedBy.id") != "command:local-model.sh" || at(data, "found") != false {
		t.Errorf("the local program was not asked: exit %d %v", code, data)
	}
	// A program named on the command line is not the one the environment said is local.
	code, data = p.withEnvironment(local, "ask", "invoices", "--command", program)
	if code == 0 || at(data, "error.code") != "network_not_allowed" {
		t.Errorf("exit %d %v", code, data)
	}
	// Without the word that it is local, the program of the environment needs the network.
	delete(local, "ATLAS_MODEL_LOCAL")
	if code, data = p.withEnvironment(local, "ask", "invoices"); code == 0 || at(data, "error.code") != "network_not_allowed" {
		t.Errorf("exit %d %v", code, data)
	}
	// The environment names the model of summarize too.
	code, data = p.withEnvironment(map[string]string{"ATLAS_MODEL_PROVIDER": "fake"}, "summarize", "--dry-run")
	if code != 0 || at(data, "provider") != agent.FakeExplainerID {
		t.Errorf("summarize did not use the model of the environment: exit %d %v", code, data)
	}
	// A configuration that names a model is refused, not followed.
	config := p.read(".atlas/config.json")
	p.write(".atlas/config.json", strings.Replace(config, `{"version":1,`, `{"version":1,"model":{"provider":"command","command":"`+program+`","local":true},`, 1))
	if code, data = p.withEnvironment(nil, "ask", "invoices"); code == 0 || at(data, "error.code") != "invalid_config" {
		t.Errorf("exit %d %v", code, data)
	}
}
