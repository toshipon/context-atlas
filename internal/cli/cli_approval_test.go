package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// A dry run says what would be sent, where to and when, and --report writes it as a sheet to
// put in front of whoever approves it (ADR 0072). Nothing is sent to make it.
func TestADryRunWritesTheSheetOfWhatWouldBeSent(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	remote := &agent.Fake{ID: "fake:remote", Network: true, Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}

	code, data, _ := p.with(remote, "summarize", "--dry-run", "--report", "approval.md")
	if code != 0 || len(remote.Requests) != 0 {
		t.Fatalf("exit %d, %d requests %v", code, len(remote.Requests), data)
	}
	if at(data, "plannedAt") != testNow || at(data, "destination") == nil || at(data, "report") != "approval.md" {
		t.Errorf("%v", data)
	}
	sheet := p.read("approval.md")
	for _, want := range []string{
		"# What atlas would send to a model", "atlas summarize --dry-run", testNow, "fake:remote",
		"| src:docs | spec.md | ", "src:infra", "--allow-network", "ATLAS_OFFLINE=1", "agentExtraction",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, sheet)
		}
	}
	if strings.Contains(sheet, p.directory) || strings.Contains(sheet, "azurerm_servicebus_queue") {
		t.Errorf("the sheet holds a path of the machine or text of a source:\n%s", sheet)
	}

	// ask says the same of one question, and asks nothing.
	code, data, _ = p.with(remote, "ask", "api は注文をどこに送るか", "--dry-run", "--report", "ask.md")
	if code != 0 || len(remote.Requests) != 0 || at(data, "dryRun") != true || at(data, "excerpts.0.path") == nil {
		t.Fatalf("ask: exit %d, %d requests %v", code, len(remote.Requests), data)
	}
	if sheet := p.read("ask.md"); !strings.Contains(sheet, "api は注文をどこに送るか") || !strings.Contains(sheet, "| src:docs | spec.md | ") {
		t.Errorf("the sheet of ask:\n%s", sheet)
	}

	// A sheet is of a dry run; and the language of the run is that of the sheet.
	if code, _, _ := p.atlas("summarize", "--provider", "fake", "--report", "x.md"); code != exitUsage {
		t.Error("--report without --dry-run was taken")
	}
	if _, err := os.Stat(filepath.Join(p.directory, "x.md")); err == nil {
		t.Error("a sheet was written for a run that sends")
	}
	p.with(remote, "summarize", "--dry-run", "--report", "ja.md", "--lang", "ja")
	if sheet := p.read("ja.md"); !strings.Contains(sheet, "# モデルに送る内容") {
		t.Errorf("the sheet in Japanese:\n%s", sheet)
	}
}
