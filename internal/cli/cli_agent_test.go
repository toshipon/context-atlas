package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const adrText = "# ADR 0001: Retention\n\nStatus: accepted\n\n## Context\n\nREQ-001 asks for 14 days.\n\n## Decision\n\nKeep backups for 14 days.\n"

const optedIn = `{"version":1,"sources":[
  {"id":"src:open","adapter":"filesystem","root":"open","description":"Open","agentExtraction":true},
  {"id":"src:closed","adapter":"filesystem","root":"closed","description":"Closed"}]}`

const notOptedIn = `{"version":1,"sources":[
  {"id":"src:open","adapter":"filesystem","root":"open","description":"Open"},
  {"id":"src:closed","adapter":"filesystem","root":"closed","description":"Closed"}]}`

func proposing() *agent.Fake {
	return &agent.Fake{ID: "fake:scripted", Answer: func(agent.Request) (string, error) {
		return `{"claims":[{"subjectId":"decision:adr-0001","statement":"The period follows from REQ-001.","lines":{"start":7,"end":7}}]}`, nil
	}}
}

func agentProject(t *testing.T, config string) *testProject {
	t.Helper()
	return newProject(t, config,
		"open/docs/adr/0001-retention.md", adrText,
		"closed/docs/adr/0002-queue.md", strings.Replace(strings.Replace(adrText, "0001", "0002", 1), "Keep backups", "Keep the closed queue", 1),
	)
}

// with runs the CLI with the domains of this build and a provider.
func (p *testProject) with(provider agent.Provider, argv ...string) (int, jsonx.Object, string) {
	p.t.Helper()
	var stdout, stderr strings.Builder
	code := Main(append(argv, "--json"), IO{
		Cwd:      p.directory,
		Stdout:   func(text string) { stdout.WriteString(text) },
		Stderr:   func(text string) { stderr.WriteString(text) },
		Now:      func() string { return p.now },
		Catalog:  BuiltInDomains,
		Provider: provider,
		Getenv:   p.getenv,
		Build:    func() string { return p.build },
	})
	value, err := jsonx.Parse(stdout.String())
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q %q", argv, stdout.String(), stderr.String())
	}
	return code, value.(jsonx.Object), stdout.String()
}

// withText runs the CLI with a provider and returns what it prints for a reader.
func (p *testProject) withText(provider agent.Provider, argv ...string) (int, string) {
	p.t.Helper()
	var stdout strings.Builder
	code := Main(argv, IO{
		Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
		Now: func() string { return p.now }, Catalog: BuiltInDomains, Provider: provider, Build: func() string { return p.build },
	})
	return code, stdout.String()
}

func agentClaims(p *testProject) []any {
	index, _ := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	var out []any
	for _, claim := range at(index, "claims").([]any) {
		if at(claim, "assertedBy.kind") == "agent" {
			out = append(out, claim)
		}
	}
	return out
}

func TestNoModelIsAskedUnlessASourceOptedIn(t *testing.T) {
	// A provider is there, and no source asks for it: this is how every project starts.
	p := agentProject(t, notOptedIn)
	fake := proposing()
	code, data, _ := p.with(fake, "index")
	if code != 0 || len(fake.Requests) != 0 || data.Has("agentExtraction") || len(agentClaims(p)) != 0 {
		t.Errorf("exit %d, %d requests, %v", code, len(fake.Requests), at(data, "agentExtraction"))
	}
}

func TestASourceThatOptedInIsReadByTheModelAndWhatItProposesIsAnInference(t *testing.T) {
	p := agentProject(t, optedIn)
	fake := proposing()
	code, data, _ := p.with(fake, "index")
	if code != 0 || len(fake.Requests) != 1 {
		t.Fatalf("exit %d, %d requests", code, len(fake.Requests))
	}
	if prompt := fake.Requests[0].Prompt; !strings.Contains(prompt, "Keep backups for 14 days.") || strings.Contains(prompt, "closed queue") {
		t.Errorf("the prompt:\n%s", prompt)
	}
	expect(t, "what the run says", jsonx.Stringify(at(data, "agentExtraction"), 0),
		`{"state":"ran","sources":["src:open"],"provider":"fake:scripted","documents":1,"claims":1,"relationships":0,"skipped":{},"dropped":{}}`)

	claims := agentClaims(p)
	if len(claims) != 1 {
		t.Fatalf("%d claims by an agent", len(claims))
	}
	expect(t, "status", at(claims[0], "status"), "inference")
	expect(t, "asserted by", at(claims[0], "assertedBy.id"), "fake:scripted")

	// Everything that reads the index shows the claim as what it is.
	_, inspected, _ := p.with(nil, "inspect", "decision:adr-0001")
	shown := false
	for _, claim := range at(inspected, "claims").([]any) {
		if at(claim, "assertedBy.kind") == "agent" {
			shown = true
			expect(t, "status when inspected", at(claim, "status"), "inference")
		}
	}
	if !shown {
		t.Error("the claim is not shown with its entity")
	}
	// And a question is never written from it.
	material := p.mcp(BuiltInDomains).call("quiz_material", jsonx.Object{{Key: "limit", Value: 100.0}})
	if strings.Contains(material.text, "follows from REQ-001") || at(material.data, "excluded.inference") != 1.0 {
		t.Errorf("quiz material:\n%s", material.text)
	}

	// The same answers give the same index, to the byte.
	first := p.read(".atlas/atlas-index.json")
	if code, _, _ := p.with(proposing(), "index"); code != 0 || p.read(".atlas/atlas-index.json") != first {
		t.Error("a second run with the same answers wrote another index")
	}
	// Without a provider the next run drops what the model proposed: nothing vouches for it.
	if code, data, _ := p.with(nil, "index"); code != 0 || len(agentClaims(p)) != 0 || at(data, "agentExtraction.state") != "no_provider" {
		t.Errorf("exit %d, %d claims by an agent, %v", code, len(agentClaims(p)), at(data, "agentExtraction"))
	}
}

func TestAgentExtractionSaysWhyItDidNotRun(t *testing.T) {
	p := agentProject(t, optedIn)
	// This build has no provider. The run succeeds and says that nothing was asked.
	code, data, _ := p.with(nil, "index")
	expect(t, "exit", code, 0)
	expect(t, "without a provider", jsonx.Stringify(at(data, "agentExtraction"), 0), `{"state":"no_provider","sources":["src:open"]}`)
	if len(agentClaims(p)) != 0 {
		t.Error("a claim by an agent without a provider")
	}

	remote := proposing()
	remote.Network = true
	code, data, _ = p.with(remote, "index")
	expect(t, "exit", code, 0)
	expect(t, "a provider on the network", jsonx.Stringify(at(data, "agentExtraction"), 0), `{"state":"network_not_allowed","sources":["src:open"],"provider":"fake:scripted"}`)
	if len(remote.Requests) != 0 {
		t.Errorf("%d requests to a provider on the network that was not allowed", len(remote.Requests))
	}
	code, data, _ = p.with(remote, "index", "--allow-network")
	if code != 0 || at(data, "agentExtraction.state") != "ran" || len(remote.Requests) != 1 {
		t.Errorf("with the network allowed: exit %d, %v, %d requests", code, at(data, "agentExtraction"), len(remote.Requests))
	}

	// In text, for a person.
	var stdout strings.Builder
	Main([]string{"index"}, IO{Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {}, Now: func() string { return p.now }, Catalog: BuiltInDomains})
	if !strings.Contains(stdout.String(), "Agent extraction: not run. src:open asks for it, and this build has no model provider.") {
		t.Errorf("the text:\n%s", stdout.String())
	}
	stdout.Reset()
	Main([]string{"index"}, IO{Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {}, Now: func() string { return p.now }, Catalog: BuiltInDomains, Provider: proposing()})
	if !strings.Contains(stdout.String(), "Agent extraction by fake:scripted: asked about 1 document(s) of src:open; 1 claim(s) recorded as inference, 0 dropped.") {
		t.Errorf("the text:\n%s", stdout.String())
	}
}

func TestTheCommandLineOfThisBuildHasNoProvider(t *testing.T) {
	if DefaultIO().Provider != nil {
		t.Error("the command line was built with a model provider")
	}
}

func TestAgentExtractionMustBeAFlag(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:open","adapter":"filesystem","description":"Open","agentExtraction":"yes"}]}`)
	code, data, _ := p.with(proposing(), "index")
	if code != 1 || at(data, "error.code") != "invalid_config" {
		t.Errorf("exit %d, %v", code, data)
	}
}
