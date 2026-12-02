package cli

import (
	"strings"
	"testing"
)

// A dry run asks no credential: it says where a prompt would go and what it would hold, with or
// without a key in the environment (ADR 0085). The run that sends still needs one.
func TestADryRunNeedsNoCredential(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	env := map[string]string{}
	run := func(argv ...string) (int, string) {
		var stdout strings.Builder
		code := Main(argv, IO{Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(text string) { stdout.WriteString(text) },
			Now: func() string { return p.now }, Catalog: BuiltInDomains, Getenv: func(name string) string { return env[name] }})
		return code, stdout.String()
	}
	for _, provider := range []string{"azure-openai", "openai", "anthropic"} {
		code, printed := run("ask", "api は注文をどこに送るか", "--provider", provider, "--dry-run", "--report", provider+".md", "--json")
		if code != 0 || !strings.Contains(printed, `"dryRun": true`) || !strings.Contains(printed, `"destination"`) {
			t.Errorf("%s: exit %d %s", provider, code, printed)
		}
		if sheet := p.read(provider + ".md"); !strings.Contains(sheet, "| src:docs | spec.md | ") {
			t.Errorf("%s: the sheet\n%s", provider, sheet)
		}
		if code, printed := run("summarize", "--provider", provider, "--dry-run"); code != 0 {
			t.Errorf("summarize %s: exit %d %s", provider, code, printed)
		}
	}
	_, printed := run("ask", "api は注文をどこに送るか", "--provider", "azure-openai", "--dry-run")
	if !strings.Contains(printed, "Sent to: Azure OpenAI, at the address AZURE_OPENAI_ENDPOINT names (not set)") {
		t.Errorf("where it would go:\n%s", printed)
	}
	env["AZURE_OPENAI_ENDPOINT"] = "https://example-resource.openai.azure.com"
	if _, printed := run("ask", "api は注文をどこに送るか", "--provider", "azure-openai", "--dry-run"); !strings.Contains(printed, "Sent to: https://example-resource.openai.azure.com") {
		t.Errorf("where it would go:\n%s", printed)
	}
	// Sending needs the key, and says so in the language of the run.
	if code, printed := run("ask", "where", "--provider", "azure-openai", "--allow-network", "--lang", "ja"); code == 0 || !strings.Contains(printed, "環境変数 AZURE_OPENAI_API_KEY、ATLAS_AZURE_OPENAI_DEPLOYMENT が設定されていません") {
		t.Errorf("without a key: exit %d %s", code, printed)
	}
}
