package agenthttp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// A stand-in for the Chat Completions API of OpenAI and of Azure OpenAI (ADR 0071): it records
// what it was sent and answers with made-up text.
type chatServer struct {
	path, query string
	header      http.Header
	body        map[string]any
	answer      string
}

func (c *chatServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.path, c.query, c.header = r.URL.Path, r.URL.RawQuery, r.Header.Clone()
	data, _ := io.ReadAll(r.Body)
	json.Unmarshal(data, &c.body)
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if c.body["stream"] == true {
		w.Header().Set("content-type", "text/event-stream")
		for _, piece := range []string{`{\"sentences\":`, `[]}`} {
			io.WriteString(w, `data: {"choices":[{"delta":{"content":"`+piece+`"}}]}`+"\n\n")
		}
		io.WriteString(w, "data: [DONE]\n\n")
		return
	}
	io.WriteString(w, c.answer)
}

func TestOpenAIPostsThePromptAndReadsTheText(t *testing.T) {
	service := &chatServer{answer: `{"choices":[{"message":{"role":"assistant","content":"{\"sentences\":[]}"},"finish_reason":"stop"}]}`}
	server := httptest.NewServer(service)
	defer server.Close()
	if _, err := NewOpenAI(environment(map[string]string{OpenAIAddressVariable: server.URL + "/v1", OpenAIModelVariable: "m"})); err == nil || !strings.Contains(err.Error(), OpenAIKeyVariable) {
		t.Errorf("no key: %v", err)
	}
	provider, err := NewOpenAI(environment(map[string]string{OpenAIKeyVariable: "test-key-not-real", OpenAIAddressVariable: server.URL + "/v1", OpenAIModelVariable: "local-model"}))
	if err != nil {
		t.Fatal(err)
	}
	text, err := provider.Generate(context.Background(), agent.Request{Prompt: "the prompt"})
	if err != nil || text != `{"sentences":[]}` {
		t.Fatalf("%q %v", text, err)
	}
	messages, _ := service.body["messages"].([]any)
	if service.path != "/v1/chat/completions" || service.body["model"] != "local-model" || len(messages) != 1 || service.header.Get("authorization") != "Bearer test-key-not-real" {
		t.Errorf("%s %v %v", service.path, service.body, service.header)
	}
	if provider.ProviderID() != "openai:local-model" || !provider.Capabilities().Network {
		t.Error("the provider does not say what it is")
	}
	var pieces []string
	streamed, err := provider.Stream(context.Background(), agent.Request{Prompt: "p"}, func(piece string) { pieces = append(pieces, piece) })
	if err != nil || streamed != `{"sentences":[]}` || len(pieces) != 2 {
		t.Errorf("streamed %q %v %v", streamed, pieces, err)
	}
}

func TestAzureOpenAIAsksTheDeploymentWithItsKey(t *testing.T) {
	service := &chatServer{answer: `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`}
	server := httptest.NewServer(service)
	defer server.Close()
	env := map[string]string{AzureEndpointVariable: server.URL, AzureKeyVariable: "test-key-not-real", AzureDeploymentVariable: "gpt-internal"}
	provider, err := NewAzureOpenAI(environment(env))
	if err != nil {
		t.Fatal(err)
	}
	if text, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"}); err != nil || text != "ok" {
		t.Fatalf("%q %v", text, err)
	}
	if service.path != "/openai/deployments/gpt-internal/chat/completions" || service.query != "api-version="+DefaultAzureAPIVersion ||
		service.header.Get("api-key") != "test-key-not-real" || service.header.Get("authorization") != "" || service.body["model"] != nil {
		t.Errorf("%s?%s %v %v", service.path, service.query, service.header, service.body)
	}
	if provider.ProviderID() != "azure-openai:gpt-internal" {
		t.Errorf("id %s", provider.ProviderID())
	}
	// What is missing is named, never a value; an address off this machine must be https.
	delete(env, AzureDeploymentVariable)
	if _, err := NewAzureOpenAI(environment(env)); err == nil || !strings.Contains(err.Error(), AzureDeploymentVariable) {
		t.Errorf("no deployment: %v", err)
	}
	env[AzureDeploymentVariable], env[AzureEndpointVariable] = "d", "http://example.invalid"
	if _, err := NewAzureOpenAI(environment(env)); err == nil {
		t.Error("an http address off this machine was taken")
	}
}

func TestAnOpenAIFailureRepeatsNothingTheServiceSaid(t *testing.T) {
	for _, answer := range []string{
		`{"choices":[{"message":{"content":""},"finish_reason":"content_filter"}]}`,
		`not json secret-detail-from-the-service`,
	} {
		server := httptest.NewServer(&chatServer{answer: answer})
		provider, _ := NewOpenAI(environment(map[string]string{OpenAIKeyVariable: "k", OpenAIAddressVariable: server.URL, OpenAIModelVariable: "m"}))
		if _, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"}); err == nil || strings.Contains(err.Error(), "secret-detail") {
			t.Errorf("%s: %v", answer, err)
		}
		server.Close()
	}
}
