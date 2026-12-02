package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

// The files under integrations/ are instructions for agents and for the people who set them
// up. They are prose, so nothing compiles them: this test reads them and fails when one names a
// command, an option, a tool or an argument that is not there.

var (
	commandInText = regexp.MustCompile("(?:^|[\\s`(])atlas ([a-z][a-z-]*)")
	optionInText  = regexp.MustCompile(`--[a-z][a-z-]*`)
	toolInText    = regexp.MustCompile(`mcp__context-atlas__([a-z_]+)`)
)

func integrationFiles(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join(paritytest.Root(), "integrations")
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"README.md", "claude-code/README.md", "claude-code/mcp.json", "claude-code/skills/context-atlas/SKILL.md",
		"codex/README.md", "codex/config.toml", "codex/AGENTS.snippet.md",
	} {
		if _, found := files[expected]; !found {
			t.Errorf("integrations/%s is missing", expected)
		}
	}
	return files
}

func TestTheIntegrationsNameOnlyWhatExists(t *testing.T) {
	everyOption := map[string]bool{}
	for name := range globalOptions {
		everyOption[name] = true
	}
	for _, candidate := range commands {
		for name := range candidate.options {
			everyOption[name] = true
		}
	}
	tools := map[string]bool{}
	for _, tool := range append([]agentTool{listProjectsTool}, agentTools...) {
		tools[tool.name] = true
	}

	commandsNamed, optionsNamed := 0, 0
	for name, text := range integrationFiles(t) {
		for position, line := range strings.Split(text, "\n") {
			where := "integrations/" + name + ":" + number(position+1)
			// A line about another program's command line says nothing about this one.
			if strings.Contains(line, "claude mcp add") || strings.Contains(line, "codex mcp add") {
				continue
			}
			named := commandInText.FindAllStringSubmatch(line, -1)
			var onLine *command
			for _, match := range named {
				found, known := findCommand(match[1])
				if !known {
					t.Errorf("%s names the command %q, which atlas does not have", where, match[1])
					continue
				}
				commandsNamed++
				onLine = &found
			}
			for _, option := range optionInText.FindAllString(line, -1) {
				optionsNamed++
				option = strings.TrimPrefix(option, "--")
				switch _, global := globalOptions[option]; {
				case !everyOption[option]:
					t.Errorf("%s names the option --%s, which no command has", where, option)
				case len(named) == 1 && !global:
					if _, has := onLine.options[option]; !has {
						t.Errorf("%s gives --%s to atlas %s, which does not take it", where, option, onLine.name)
					}
				}
			}
			for _, match := range toolInText.FindAllStringSubmatch(line, -1) {
				if !tools[match[1]] {
					t.Errorf("%s names the tool %q, which the server does not have", where, match[1])
				}
			}
		}
	}
	if commandsNamed < 15 || optionsNamed < 15 {
		t.Errorf("only %d commands and %d options were found in the files: the test reads too little", commandsNamed, optionsNamed)
	}
}

func TestTheIntegrationsNameEveryTool(t *testing.T) {
	files := integrationFiles(t)
	for _, name := range []string{"README.md", "claude-code/README.md", "claude-code/skills/context-atlas/SKILL.md", "codex/README.md", "codex/AGENTS.snippet.md"} {
		for _, tool := range agentTools {
			if !strings.Contains(files[name], "`"+tool.name+"`") && !strings.Contains(files[name], "mcp__context-atlas__"+tool.name) {
				t.Errorf("integrations/%s does not name the tool %s", name, tool.name)
			}
		}
	}
	// Arguments the instructions tell an agent to give.
	arguments := map[string]bool{}
	for _, tool := range agentTools {
		for _, field := range tool.arguments.Fields() {
			arguments[field.Key] = true
		}
	}
	for _, name := range []string{"README.md", "claude-code/skills/context-atlas/SKILL.md"} {
		for _, argument := range []string{"evidenceText", "seedIds", "limits"} {
			if strings.Contains(files[name], argument) && !arguments[argument] {
				t.Errorf("integrations/%s names the argument %s, which no tool takes", name, argument)
			}
		}
	}
	if !arguments["evidenceText"] || !arguments["seedIds"] || !arguments["limits"] {
		t.Errorf("the tools take %v", arguments)
	}
}

func TestTheConfigurationSnippetsStartTheServer(t *testing.T) {
	files := integrationFiles(t)

	parsed, err := jsonx.Parse(files["claude-code/mcp.json"])
	if err != nil {
		t.Fatal("claude-code/mcp.json is not JSON")
	}
	expect(t, "the command for Claude Code", at(parsed, "mcpServers.context-atlas.command"), "atlas")
	arguments, _ := at(parsed, "mcpServers.context-atlas.args").([]any)
	argv := make([]string, len(arguments))
	for i, argument := range arguments {
		argv[i], _ = argument.(string)
	}
	// The README repeats the file.
	if !strings.Contains(files["claude-code/README.md"], strings.TrimSpace(files["claude-code/mcp.json"])) {
		t.Error("claude-code/README.md does not show mcp.json as it is")
	}
	if !strings.Contains(files["codex/README.md"], strings.TrimSpace(files["codex/config.toml"])) {
		t.Error("codex/README.md does not show config.toml as it is")
	}
	expect(t, "the entry for Codex", strings.TrimSpace(files["codex/config.toml"]), "[mcp_servers.context-atlas]\ncommand = \"atlas\"\nargs = [\"mcp\"]")

	// Run what the snippet says, in a project: it is a server that answers.
	p := indexed(t, "")
	s := p.mcp(notesCatalog, argv[1:]...)
	if len(argv) == 0 || argv[0] != "mcp" {
		t.Fatalf("the snippet runs atlas %v", argv)
	}
	if result := s.call("search", jsonx.Object{{Key: "query", Value: "alpha"}}); result.isError || at(result.data, "hits.0.id") != "component:a" {
		t.Errorf("the server the snippet starts answered:\n%s", result.text)
	}
}
