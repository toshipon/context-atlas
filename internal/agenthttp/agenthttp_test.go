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

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestTheProviderPostsThePromptAndReadsTheText(t *testing.T) {
	var got requestBody
	var headers http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &got); err != nil {
			t.Error(err)
		}
		w.Write([]byte(`{"content":[{"type":"thinking","thinking":""},{"type":"text","text":"{\"sentences\":"},{"type":"text","text":"[]}"}],"stop_reason":"end_turn"}`))
	}))
	defer server.Close()
	provider, err := New(environment(map[string]string{KeyVariable: "test-key-not-real", AddressVariable: server.URL}))
	if err != nil {
		t.Fatal(err)
	}
	text, err := provider.Generate(context.Background(), agent.Request{Prompt: "the prompt"})
	if err != nil || text != `{"sentences":[]}` {
		t.Fatalf("%q %v", text, err)
	}
	if got.Model != DefaultModel || len(got.Messages) != 1 || got.Messages[0].Content != "the prompt" || got.Messages[0].Role != "user" {
		t.Errorf("%+v", got)
	}
	if headers.Get("x-api-key") != "test-key-not-real" || headers.Get("anthropic-version") != apiVersion {
		t.Errorf("headers %v", headers)
	}
	if provider.ProviderID() != "anthropic:"+DefaultModel || !provider.Capabilities().Network {
		t.Error("the provider does not say what it is")
	}
}

func TestAFailureRepeatsNothingTheServiceSaid(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"message":"secret-detail-from-the-service"}}`))
	}))
	defer server.Close()
	provider, _ := New(environment(map[string]string{KeyVariable: "k", AddressVariable: server.URL}))
	_, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"})
	if err == nil || strings.Contains(err.Error(), "secret-detail") {
		t.Errorf("%v", err)
	}
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"content":[],"stop_reason":"refusal"}`))
	}))
	defer refusing.Close()
	provider, _ = New(environment(map[string]string{KeyVariable: "k", AddressVariable: refusing.URL}))
	if _, err := provider.Generate(context.Background(), agent.Request{Prompt: "p"}); err == nil {
		t.Error("a refusal is an answer")
	}
}

func TestTheProviderNeedsAKeyAndASafeAddress(t *testing.T) {
	if _, err := New(environment(nil)); err == nil || !strings.Contains(err.Error(), KeyVariable) {
		t.Errorf("%v", err)
	}
	if _, err := New(environment(map[string]string{KeyVariable: "k", AddressVariable: "http://example.invalid/v1"})); err == nil {
		t.Error("a plain http address elsewhere is taken")
	}
	provider, err := New(environment(map[string]string{KeyVariable: "k", ModelVariable: "claude-sonnet-5-5"}))
	if err != nil || provider.address != DefaultAddress || provider.ProviderID() != "anthropic:claude-sonnet-5-5" {
		t.Errorf("%v %+v", err, provider)
	}
}

// Streamed (ADR 0052), the answer is asked for as events and its text is handed over piece by
// piece; it is still one POST of the prompt.
func TestTheProviderStreamsTheTextOfTheAnswer(t *testing.T) {
	var got requestBody
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &got)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\"}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"x\"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"text_delta\",\"text\":\"{\\\"sentences\\\":\"}}\n\n" +
			"event: ping\ndata: {\"type\":\"ping\"}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"text_delta\",\"text\":\"[]}\"}}\n\n" +
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n" +
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer server.Close()
	provider, _ := New(environment(map[string]string{KeyVariable: "test-key-not-real", AddressVariable: server.URL}))
	var pieces []string
	text, err := provider.Stream(context.Background(), agent.Request{Prompt: "the prompt"}, func(piece string) { pieces = append(pieces, piece) })
	if err != nil || text != `{"sentences":[]}` || strings.Join(pieces, "|") != `{"sentences":|[]}` {
		t.Fatalf("%q %q %v", text, pieces, err)
	}
	if !got.Stream || got.Messages[0].Content != "the prompt" {
		t.Errorf("%+v", got)
	}
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("event: error\ndata: {\"type\":\"error\",\"error\":{\"message\":\"secret-detail\"}}\n\n"))
	}))
	defer failing.Close()
	provider, _ = New(environment(map[string]string{KeyVariable: "k", AddressVariable: failing.URL}))
	if _, err := provider.Stream(context.Background(), agent.Request{Prompt: "p"}, func(string) {}); err == nil || strings.Contains(err.Error(), "secret-detail") {
		t.Errorf("%v", err)
	}
}

// An address is said by its scheme and host only: a user and a password written into it are never
// repeated, by a dry run or by doctor (ADR 0108).
func TestPlannedSaysNoCredentialOfAnAddress(t *testing.T) {
	env := map[string]string{AddressVariable: "https://someone:invented-password@models.example.invalid/v1"}
	_, destination := Planned("anthropic", func(name string) string { return env[name] })
	if destination != "https://models.example.invalid" {
		t.Errorf("destination: %q", destination)
	}
}
