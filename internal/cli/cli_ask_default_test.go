package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The default model is Claude Code asked apart from the environment of whoever runs it
// (ADR 0052): no tools, no MCP server, no settings and no CLAUDE.md of theirs, a system prompt of
// its own, and its events streamed. ATLAS_MODEL names the model, as it does for the Messages API.
// A `claude` on the path stands in for it and writes down what it was run with, an argument a
// line.
func TestTheDefaultModelIsAskedApartFromTheEnvironmentOfItsUser(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	bin := t.TempDir()
	seen := filepath.Join(bin, "argv.txt")
	answer := `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"{\"sentences\":[]}"}}}` + "\n" +
		`{"type":"result","is_error":false,"result":"{\"sentences\":[]}"}`
	script := "#!/bin/sh\ncat > /dev/null\nfor argument in \"$@\"; do printf '[%s]\\n' \"$argument\"; done > " + seen + "\ncat <<'END'\n" + answer + "\nEND\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	code, data := p.withEnvironment(nil, "ask", "invoices", "--allow-network")
	if code != 0 || at(data, "generatedBy.id") != "command:claude" || at(data, "found") != false {
		t.Fatalf("exit %d %v", code, data)
	}
	argv, _ := os.ReadFile(seen)
	got := string(argv)
	for _, want := range []string{
		"[-p]\n", "[--tools]\n[]\n", "[--strict-mcp-config]\n", "[--setting-sources]\n[]\n", "[--disable-slash-commands]\n",
		"[--no-session-persistence]\n", "[--system-prompt]\n", "[--effort]\n[low]\n", "[--output-format]\n[stream-json]\n", "[--include-partial-messages]\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not among the arguments:\n%s", want, got)
		}
	}
	if strings.Contains(got, "[--model]") {
		t.Errorf("a model was named when none was:\n%s", got)
	}
	code, data = p.withEnvironment(map[string]string{"ATLAS_MODEL": "sonnet"}, "ask", "invoices", "--allow-network")
	if argv, _ := os.ReadFile(seen); code != 0 || !strings.Contains(string(argv), "[--model]\n[sonnet]\n") {
		t.Errorf("exit %d %v, ran with\n%s", code, data, argv)
	}
}
