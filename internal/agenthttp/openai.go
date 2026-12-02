package agenthttp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
)

// What the providers of the Chat Completions API read from the environment (ADR 0071): OpenAI,
// or a service that speaks as it does, and Azure OpenAI, which names a deployment instead of a
// model and takes its key in a header of its own.
const (
	OpenAIKeyVariable       = "OPENAI_API_KEY"
	OpenAIAddressVariable   = "ATLAS_OPENAI_URL"
	OpenAIModelVariable     = "ATLAS_OPENAI_MODEL"
	DefaultOpenAIAddress    = "https://api.openai.com/v1"
	AzureEndpointVariable   = "AZURE_OPENAI_ENDPOINT"
	AzureKeyVariable        = "AZURE_OPENAI_API_KEY"
	AzureDeploymentVariable = "ATLAS_AZURE_OPENAI_DEPLOYMENT"
	AzureVersionVariable    = "ATLAS_AZURE_OPENAI_API_VERSION"
	DefaultAzureAPIVersion  = "2024-10-21"
)

// OpenAI asks the Chat Completions API.
type OpenAI struct {
	id, address string
	header      http.Header
	// Empty for Azure OpenAI: the deployment is in the address.
	model  string
	client *http.Client
}

func required(getenv func(string) string, names ...string) ([]string, error) {
	values := make([]string, len(names))
	var missing []string
	for i, name := range names {
		if values[i] = strings.TrimSpace(getenv(name)); values[i] == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, errors.New(strings.Join(missing, " and ") + " not set")
	}
	return values, nil
}

// NewOpenAI returns the provider of OpenAI, or of a service that answers as it does at the
// address of ATLAS_OPENAI_URL. The error names what is missing and holds no value.
func NewOpenAI(getenv func(string) string) (*OpenAI, error) {
	values, err := required(getenv, OpenAIKeyVariable, OpenAIModelVariable)
	if err != nil {
		return nil, err
	}
	address := strings.TrimRight(strings.TrimSpace(getenv(OpenAIAddressVariable)), "/")
	if address == "" {
		address = DefaultOpenAIAddress
	}
	if !allowedAddress(address) {
		return nil, errors.New(OpenAIAddressVariable + " must be an https address, or http on this machine")
	}
	header := http.Header{}
	header.Set("authorization", "Bearer "+values[0])
	return &OpenAI{id: "openai:" + idSafe(values[1]), address: address + "/chat/completions", header: header, model: values[1], client: newClient()}, nil
}

// NewAzureOpenAI returns the provider of a deployment of Azure OpenAI.
func NewAzureOpenAI(getenv func(string) string) (*OpenAI, error) {
	values, err := required(getenv, AzureEndpointVariable, AzureKeyVariable, AzureDeploymentVariable)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(values[0], "/")
	if !allowedAddress(endpoint + "/") {
		return nil, errors.New(AzureEndpointVariable + " must be an https address, or http on this machine")
	}
	version := strings.TrimSpace(getenv(AzureVersionVariable))
	if version == "" {
		version = DefaultAzureAPIVersion
	}
	header := http.Header{}
	header.Set("api-key", values[1])
	address := endpoint + "/openai/deployments/" + url.PathEscape(values[2]) + "/chat/completions?api-version=" + url.QueryEscape(version)
	return &OpenAI{id: "azure-openai:" + idSafe(values[2]), address: address, header: header, client: newClient()}, nil
}

// ProviderID names the provider and its model or deployment.
func (p *OpenAI) ProviderID() string { return p.id }

// Capabilities: the prompt leaves this machine.
func (p *OpenAI) Capabilities() agent.Capabilities { return agent.Capabilities{Network: true} }

type chatRequest struct {
	Model    string    `json:"model,omitempty"`
	Messages []message `json:"messages"`
	Stream   bool      `json:"stream,omitempty"`
}

func (p *OpenAI) post(ctx context.Context, request agent.Request, stream bool) (*http.Response, error) {
	return send(ctx, p.client, p.address, p.header, chatRequest{Model: p.model, Messages: []message{{Role: "user", Content: request.Prompt}}, Stream: stream})
}

// Generate sends the prompt as one user message and returns the text of the answer. Its error
// says what kind of failure it was and repeats nothing the service said.
func (p *OpenAI) Generate(ctx context.Context, request agent.Request) (string, error) {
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
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &parsed) != nil || len(parsed.Choices) == 0 {
		return "", errors.New("the answer is not what the API returns")
	}
	if parsed.Choices[0].FinishReason == "content_filter" {
		return "", errors.New("the model declined")
	}
	return parsed.Choices[0].Message.Content, nil
}

// Stream asks for the answer as events and hands over its text as it arrives.
func (p *OpenAI) Stream(ctx context.Context, request agent.Request, written func(piece string)) (string, error) {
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
	read, done := 0, false
	for !done {
		line, err := reader.ReadString('\n')
		if read += len(line); read > maxAnswerBytes {
			return "", errors.New("the answer could not be read")
		}
		if data, isData := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); isData {
			data = strings.TrimSpace(data)
			if data == "[DONE]" {
				done = true
				continue
			}
			var event struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(data), &event) != nil {
				return "", errors.New("the answer is not what the API returns")
			}
			for _, choice := range event.Choices {
				if choice.FinishReason == "content_filter" {
					return "", errors.New("the model declined")
				}
				if choice.Delta.Content != "" {
					text.WriteString(choice.Delta.Content)
					written(choice.Delta.Content)
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("the answer could not be read")
		}
	}
	if !done {
		return "", errors.New("the answer ended before the model did")
	}
	return text.String(), nil
}

// Destination is where a prompt is sent: the scheme and the host of the address (ADR 0072).
func (p *OpenAI) Destination() string { return destinationOf(p.address) }
