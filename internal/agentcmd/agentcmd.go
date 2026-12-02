// Package agentcmd is a provider that is a program on this machine, such as `claude -p` or
// `codex exec` (ADR 0027): the prompt is written to its standard input, and what it prints is
// the answer. No shell is used, and the program is the one the user named. Such a program
// sends the prompt to a model, so the provider says it reaches the network.
package agentcmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
)

// The longest answer read, in bytes.
const maxAnswerBytes = 4 << 20

// Provider runs a program.
type Provider struct {
	argv []string
	// The owner's word that the program sends what it is given to nothing outside this machine
	// (ADR 0048).
	local bool
}

// Local is the provider for a program the owner says sends nothing off this machine, such as a
// model run by Ollama.
func Local(command string) (*Provider, error) {
	provider, err := New(command)
	if err == nil {
		provider.local = true
	}
	return provider, err
}

// New returns the provider for a command line, split on spaces: `claude -p`.
func New(command string) (*Provider, error) {
	return Args(strings.Fields(command))
}

// Args returns the provider for a program and its arguments as they are, an empty one among
// them.
func Args(argv []string) (*Provider, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, errors.New("no command")
	}
	return &Provider{argv: slices.Clone(argv)}, nil
}

// ProviderID names the provider by its program.
func (p *Provider) ProviderID() string {
	name := p.argv[0]
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	var out strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "command:program"
	}
	return "command:" + out.String()
}

// Capabilities: what such a program is for is sending the prompt to a model, which is off this
// machine unless the owner said it is not.
func (p *Provider) Capabilities() agent.Capabilities { return agent.Capabilities{Network: !p.local} }

// Generate runs the program with the prompt on its standard input and returns what it printed;
// the agent takes the JSON out of a fence or of sentences around it (ADR 0029). Its error
// repeats nothing the program printed.
func (p *Provider) Generate(ctx context.Context, request agent.Request) (string, error) {
	return p.Stream(ctx, request, func(string) {})
}

// Stream runs the program as Generate does and hands over what it prints as it prints it
// (ADR 0052). A program asked for the events of Claude Code (`--output-format stream-json`)
// prints events: the pieces are the text of the answer they hold, and the answer is the result
// of the last.
func (p *Provider) Stream(ctx context.Context, request agent.Request, written func(piece string)) (string, error) {
	command := exec.CommandContext(ctx, p.argv[0], p.argv[1:]...)
	command.Stdin = strings.NewReader(request.Prompt)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return "", errors.New("the program could not be run")
	}
	if err := command.Start(); err != nil {
		return "", errors.New("the program could not be run")
	}
	var text string
	if p.events() {
		text, err = readEvents(stdout, written)
	} else {
		text, err = readText(stdout, written)
	}
	if err != nil {
		command.Process.Kill()
		command.Wait()
		return "", err
	}
	if err := command.Wait(); err != nil {
		return "", errors.New("the program failed or was stopped")
	}
	return text, nil
}

// events says whether the program prints the events of Claude Code.
func (p *Provider) events() bool {
	for i, argument := range p.argv {
		if argument == "--output-format=stream-json" || argument == "--output-format" && i+1 < len(p.argv) && p.argv[i+1] == "stream-json" {
			return true
		}
	}
	return false
}

func readText(stdout io.Reader, written func(string)) (string, error) {
	var out strings.Builder
	buffer := make([]byte, 4096)
	for {
		n, err := stdout.Read(buffer)
		if n > 0 {
			if out.Len()+n > maxAnswerBytes {
				return "", errors.New("the program printed too much")
			}
			out.Write(buffer[:n])
			written(string(buffer[:n]))
		}
		if err == io.EOF {
			return out.String(), nil
		}
		if err != nil {
			return "", errors.New("what the program printed could not be read")
		}
	}
}

// event is what is read of an event of Claude Code.
type event struct {
	Type    string `json:"type"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	Event   struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
}

func readEvents(stdout io.Reader, written func(string)) (string, error) {
	reader := bufio.NewReaderSize(stdout, 64<<10)
	total := 0
	result, ended := "", false
	for {
		line, err := reader.ReadBytes('\n')
		if total += len(line); total > maxAnswerBytes {
			return "", errors.New("the program printed too much")
		}
		var read event
		if len(bytes.TrimSpace(line)) > 0 && json.Unmarshal(line, &read) == nil {
			switch {
			case read.Type == "stream_event" && read.Event.Type == "content_block_delta" && read.Event.Delta.Type == "text_delta":
				written(read.Event.Delta.Text)
			case read.Type == "result":
				if read.IsError {
					return "", errors.New("the program reported a failure")
				}
				result, ended = read.Result, true
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("what the program printed could not be read")
		}
	}
	if !ended {
		return "", errors.New("the program printed no result")
	}
	return result, nil
}

// Destination says where a prompt goes (ADR 0072): to a program of this machine, which sends it
// to the model it uses unless the owner said it sends nothing off this machine.
func (p *Provider) Destination() string {
	name := strings.TrimPrefix(p.ProviderID(), "command:")
	if p.local {
		return "the program " + name + " of this machine, which ATLAS_MODEL_LOCAL=1 says sends nothing off it (not checked)"
	}
	return "the program " + name + " of this machine, and the model it sends the prompt to"
}
