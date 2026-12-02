package agentcmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// script writes a program that stands in for a model: it reads the prompt and prints an answer.
func script(t *testing.T, body string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "model.sh")
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestTheProgramIsGivenThePromptAndItsAnswerIsRead(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "prompt.txt")
	program := script(t, "cat > "+seen+"\nprintf '```json\\n{\"sentences\":[]}\\n```\\n'")
	provider, err := New(program + " -p")
	if err != nil {
		t.Fatal(err)
	}
	text, err := provider.Generate(context.Background(), agent.Request{Prompt: "the prompt; $(not run)"})
	// What it printed, fence and all: the agent takes the JSON out of it.
	if err != nil || text != "```json\n{\"sentences\":[]}\n```\n" {
		t.Fatalf("%q %v", text, err)
	}
	if data, _ := os.ReadFile(seen); string(data) != "the prompt; $(not run)" {
		t.Errorf("the program read %q", data)
	}
	if provider.ProviderID() != "command:model.sh" || !provider.Capabilities().Network {
		t.Errorf("%s", provider.ProviderID())
	}
}

func TestAProgramThatFailsGivesNoAnswer(t *testing.T) {
	provider, _ := New(script(t, "echo secret-detail >&2; exit 3"))
	_, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"})
	if err == nil || strings.Contains(err.Error(), "secret-detail") {
		t.Errorf("%v", err)
	}
	if _, err := New("   "); err == nil {
		t.Error("an empty command is taken")
	}
}

// A program's answer is handed over as the program prints it (ADR 0052): the first piece
// arrives before the program has ended.
func TestWhatAProgramPrintsIsHandedOverAsItIsPrinted(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	program := script(t, "cat > /dev/null\nprintf 'first'\nwhile [ ! -f "+gate+" ]; do sleep 0.01; done\nprintf ' second'")
	provider, _ := New(program)
	var pieces []string
	text, err := provider.Stream(context.Background(), agent.Request{Prompt: "p"}, func(piece string) {
		if len(pieces) == 0 {
			// The program waits for this file: it cannot have printed the rest yet.
			os.WriteFile(gate, nil, 0o600)
		}
		pieces = append(pieces, piece)
	})
	if err != nil || text != "first second" || len(pieces) < 2 || pieces[0] != "first" {
		t.Fatalf("%q %q %v", text, pieces, err)
	}
}

// Claude Code asked for a stream of events (`--output-format stream-json`) prints events, not
// the answer: the provider reads the text of the answer out of them, piece by piece, and the
// result at the end is the answer.
func TestTheEventsOfClaudeCodeAreReadForTheTextOfTheAnswer(t *testing.T) {
	events := strings.Join([]string{
		`{"type":"system","subtype":"init"}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hmm"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"{\"sentences\":"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"[]}"}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"{\"sentences\":[]}"}]}}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"{\"sentences\":[]}"}`,
	}, "\n")
	program := script(t, "cat > /dev/null\ncat <<'END'\n"+events+"\nEND")
	provider, _ := New(program + " -p --output-format stream-json --verbose --include-partial-messages")
	var pieces []string
	text, err := provider.Stream(context.Background(), agent.Request{Prompt: "p"}, func(piece string) { pieces = append(pieces, piece) })
	if err != nil || text != `{"sentences":[]}` || strings.Join(pieces, "|") != `{"sentences":|[]}` {
		t.Fatalf("%q %q %v", text, pieces, err)
	}
	// Asked without a stream, it answers the same.
	if text, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"}); err != nil || text != `{"sentences":[]}` {
		t.Fatalf("%q %v", text, err)
	}
	// A result that is an error is no answer.
	failing, _ := New(script(t, "cat > /dev/null\necho '{\"type\":\"result\",\"is_error\":true,\"result\":\"secret-detail\"}'") + " --output-format stream-json")
	if _, err := failing.Generate(context.Background(), agent.Request{Prompt: "p"}); err == nil || strings.Contains(err.Error(), "secret-detail") {
		t.Errorf("%v", err)
	}
}
