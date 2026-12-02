// Package agenthttp holds the providers that ask a model over HTTP: the Anthropic Messages API
// (ADR 0027) and the Chat Completions API of OpenAI or of Azure OpenAI (ADR 0071, openai.go).
// It is the one package besides internal/sourcehttp that opens a connection, and the one
// request it builds (send) is a POST of a prompt to the address it is given. The key and the address
// come from the environment of whoever runs the command, never from a configuration; a run
// uses it only when the command names it and was allowed the network.
package agenthttp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
)

// What the provider reads from the environment.
const (
	KeyVariable     = "ANTHROPIC_API_KEY"
	AddressVariable = "ATLAS_ANTHROPIC_URL"
	ModelVariable   = "ATLAS_MODEL"
	DefaultAddress  = "https://api.anthropic.com/v1/messages"
	DefaultModel    = "claude-opus-5-5"
	apiVersion      = "2023-06-01"
	maxOutputTokens = 16000
	// The longest answer read, in bytes.
	maxAnswerBytes = 4 << 20
)

// Provider asks the Messages API.
type Provider struct {
	key, address, model string
	client              *http.Client
}

// New returns the provider for an environment, or an error that names what is missing. The
// error holds no value of the environment.
func New(getenv func(string) string) (*Provider, error) {
	key := strings.TrimSpace(getenv(KeyVariable))
	if key == "" {
		return nil, errors.New(KeyVariable + " is not set")
	}
	address := strings.TrimSpace(getenv(AddressVariable))
	if address == "" {
		address = DefaultAddress
	}
	if !allowedAddress(address) {
		return nil, errors.New(AddressVariable + " must be an https address, or http on this machine")
	}
	model := strings.TrimSpace(getenv(ModelVariable))
	if model == "" {
		model = DefaultModel
	}
	return &Provider{key: key, address: address, model: model, client: newClient()}, nil
}

// ProviderID names the provider and its model, as records use IDs.
func (p *Provider) ProviderID() string { return "anthropic:" + idSafe(p.model) }

// Capabilities: the prompt leaves this machine.
func (p *Provider) Capabilities() agent.Capabilities { return agent.Capabilities{Network: true} }

func idSafe(text string) string {
	var out strings.Builder
	for _, r := range text {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type requestBody struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []message `json:"messages"`
	Stream    bool      `json:"stream,omitempty"`
}

type responseBody struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
}

// post sends the prompt as one user message: the one request of the provider.
func (p *Provider) post(ctx context.Context, request agent.Request, stream bool) (*http.Response, error) {
	header := http.Header{}
	header.Set("x-api-key", p.key)
	header.Set("anthropic-version", apiVersion)
	return send(ctx, p.client, p.address, header, requestBody{Model: p.model, MaxTokens: maxOutputTokens, Messages: []message{{Role: "user", Content: request.Prompt}}, Stream: stream})
}

// send is the one request of this package, for every provider of it: a POST of a JSON body to
// an address the environment gave.
func send(ctx context.Context, client *http.Client, address string, header http.Header, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	asked, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("the request could not be built")
	}
	for name, values := range header {
		asked.Header[name] = values
	}
	asked.Header.Set("content-type", "application/json")
	response, err := client.Do(asked)
	if err != nil {
		return nil, errors.New("the service could not be reached")
	}
	return response, nil
}

// newClient is the client of a provider: a redirect could carry the key somewhere else.
func newClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// allowedAddress says whether a provider may post to an address: https, or http on this machine.
func allowedAddress(address string) bool {
	return strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://127.0.0.1:") || strings.HasPrefix(address, "http://localhost:")
}

// Stream asks for the answer as events (ADR 0052) and hands over its text as it arrives. Its
// error says what kind of failure it was and repeats nothing the service said.
func (p *Provider) Stream(ctx context.Context, request agent.Request, written func(piece string)) (string, error) {
	response, err := p.post(ctx, request, true)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errors.New("the service answered with status " + http.StatusText(response.StatusCode))
	}
	reader := bufio.NewReaderSize(io.LimitReader(response.Body, maxAnswerBytes+1), 64<<10)
	var text strings.Builder
	read, stopped := 0, false
	for {
		line, err := reader.ReadString('\n')
		if read += len(line); read > maxAnswerBytes {
			return "", errors.New("the answer could not be read")
		}
		if data, isData := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); isData {
			var event struct {
				Type  string `json:"type"`
				Delta struct {
					Type       string `json:"type"`
					Text       string `json:"text"`
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
			}
			if json.Unmarshal([]byte(strings.TrimSpace(data)), &event) != nil {
				return "", errors.New("the answer is not what the API returns")
			}
			switch event.Type {
			case "content_block_delta":
				if event.Delta.Type == "text_delta" {
					text.WriteString(event.Delta.Text)
					written(event.Delta.Text)
				}
			case "message_delta":
				if event.Delta.StopReason == "refusal" {
					return "", errors.New("the model declined")
				}
			case "message_stop":
				stopped = true
			case "error":
				return "", errors.New("the service reported a failure")
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("the answer could not be read")
		}
	}
	if !stopped {
		return "", errors.New("the answer ended before the model did")
	}
	return text.String(), nil
}

// Generate sends the prompt as one user message and returns the text of the answer. Its error
// says what kind of failure it was and repeats nothing the service said.
func (p *Provider) Generate(ctx context.Context, request agent.Request) (string, error) {
	response, err := p.post(ctx, request, false)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes+1))
	if err != nil || len(data) > maxAnswerBytes {
		return "", errors.New("the answer could not be read")
	}
	if response.StatusCode != http.StatusOK {
		return "", errors.New("the service answered with status " + http.StatusText(response.StatusCode))
	}
	var parsed responseBody
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", errors.New("the answer is not what the API returns")
	}
	if parsed.StopReason == "refusal" {
		return "", errors.New("the model declined")
	}
	var text strings.Builder
	for _, block := range parsed.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String(), nil
}

// Destination is where a prompt is sent: the scheme and the host of the address, for a sheet
// that asks for approval (ADR 0072).
func (p *Provider) Destination() string { return destinationOf(p.address) }

func destinationOf(address string) string {
	scheme, rest, _ := strings.Cut(address, "://")
	host, _, _ := strings.Cut(rest, "/")
	// A user and a password written into the address are not said.
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	return scheme + "://" + host
}

// Planned is what a dry run says of a provider of this package (ADR 0085): its ID and where a
// prompt would be sent, as far as the environment says, whether or not it holds the key. The
// address is empty when the environment does not name one and the provider has none of its own.
// Kind is anthropic, openai or azure-openai. Nothing is sent, and no value but an address and a
// model is read.
func Planned(kind string, getenv func(string) string) (id, destination string) {
	value := func(name, otherwise string) string {
		if set := strings.TrimSpace(getenv(name)); set != "" {
			return set
		}
		return otherwise
	}
	named := func(prefix, model string) string {
		if model == "" {
			return prefix
		}
		return prefix + ":" + idSafe(model)
	}
	address := ""
	switch kind {
	case "anthropic":
		id, address = named("anthropic", value(ModelVariable, DefaultModel)), value(AddressVariable, DefaultAddress)
	case "openai":
		id, address = named("openai", value(OpenAIModelVariable, "")), value(OpenAIAddressVariable, DefaultOpenAIAddress)
	case "azure-openai":
		id, address = named("azure-openai", value(AzureDeploymentVariable, "")), value(AzureEndpointVariable, "")
	}
	if address == "" || !allowedAddress(strings.TrimRight(address, "/")+"/") {
		return id, ""
	}
	return id, destinationOf(address)
}
