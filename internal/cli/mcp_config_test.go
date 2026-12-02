package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// `atlas mcp --print-config` writes the entry a client needs to start the server of one project
// (ADR 0070): with the project named by --dir, so that the entries of several projects can stand
// in one configuration, each under a name of its own.
func TestTheEntryOfAProjectForAClient(t *testing.T) {
	p := indexed(t, "")
	elsewhere := &testProject{t: t, directory: t.TempDir(), now: testNow, build: p.build}
	name := "context-atlas-" + strings.ToLower(filepath.Base(p.directory))

	code, stdout, stderr := elsewhere.atlas("mcp", "--print-config", "--dir", p.directory)
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var entry struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(stdout), &entry); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	server, found := entry.Servers[name]
	if !found || server.Command != "atlas" || strings.Join(server.Args, " ") != "mcp --dir "+p.directory {
		t.Errorf("the entry for Claude Code: %s", stdout)
	}

	// Codex reads TOML; a name of one's own is kept as it is given.
	_, stdout, _ = elsewhere.atlas("mcp", "--print-config", "--client", "codex", "--name", "acme", "--dir", p.directory)
	want := "[mcp_servers.acme]\ncommand = \"atlas\"\nargs = [\"mcp\", \"--dir\", \"" + p.directory + "\"]\n"
	if stdout != want {
		t.Errorf("the entry for Codex:\n%s\nwant\n%s", stdout, want)
	}

	// The directory must be a project; a name and a client must be ones a client reads.
	for _, argv := range [][]string{
		{"mcp", "--print-config"},
		{"mcp", "--print-config", "--client", "vim", "--dir", p.directory},
		{"mcp", "--print-config", "--name", "a b", "--dir", p.directory},
		{"mcp", "--client", "codex", "--dir", p.directory},
	} {
		if code, _, _ := elsewhere.atlas(argv...); code == 0 {
			t.Errorf("atlas %s: exit 0", strings.Join(argv, " "))
		}
	}
}
