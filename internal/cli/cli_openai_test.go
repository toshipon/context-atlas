package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The providers of the Chat Completions API (ADR 0071) pass the same checks as anthropic: they
// are not asked without --allow-network, they are sent only what sources that opted in hold,
// and every prompt is in the log of the run. A local server stands in for the service.
func TestAzureOpenAIIsAskedLikeEveryProviderThatReachesTheNetwork(t *testing.T) {
	var mu sync.Mutex
	var prompts []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &body)
		mu.Lock()
		prompts = append(prompts, body.Messages[0].Content)
		mu.Unlock()
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"sentences\":[]}"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	p := summarizeProject(t, true)
	p.with(nil, "index")
	env := map[string]string{"AZURE_OPENAI_ENDPOINT": server.URL, "AZURE_OPENAI_API_KEY": "test-key-not-real", "ATLAS_AZURE_OPENAI_DEPLOYMENT": "internal-gpt"}
	run := func(argv ...string) (int, string) {
		var stdout strings.Builder
		code := Main(append(argv, "--json"), IO{Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
			Now: func() string { return p.now }, Catalog: BuiltInDomains, Getenv: func(name string) string { return env[name] }})
		return code, stdout.String()
	}
	if code, printed := run("summarize", "--provider", "azure-openai"); code == 0 || !strings.Contains(printed, "network_not_allowed") || len(prompts) != 0 {
		t.Fatalf("without --allow-network: exit %d %s, %d prompts", code, printed, len(prompts))
	}
	code, printed := run("summarize", "--provider", "azure-openai", "--allow-network")
	if code != 0 || len(prompts) == 0 || !strings.Contains(printed, `"provider": "azure-openai:internal-gpt"`) {
		t.Fatalf("exit %d %s, %d prompts", code, printed, len(prompts))
	}
	for _, prompt := range prompts {
		if strings.Contains(prompt, "azurerm_servicebus_queue") {
			t.Error("what a source that did not opt in holds was sent")
		}
	}
	logs, _ := filepath.Glob(filepath.Join(p.directory, ".atlas", "summarize-log", "*"))
	if len(logs) != 1 {
		t.Fatalf("logs %v", logs)
	}
	log, _ := os.ReadFile(logs[0])
	if strings.Count(string(log), `"provider":"azure-openai:internal-gpt"`) != len(prompts) {
		t.Errorf("%d prompts, the log holds\n%s", len(prompts), log)
	}
	// The environment names it too; the key is never printed.
	env["ATLAS_MODEL_PROVIDER"] = "azure-openai"
	if code, printed := run("ask", "where are orders sent", "--allow-network"); code != 0 || strings.Contains(printed, "test-key-not-real") {
		t.Errorf("ask: exit %d %s", code, printed)
	}
	delete(env, "AZURE_OPENAI_API_KEY")
	if code, printed := run("ask", "where", "--allow-network"); code == 0 || !strings.Contains(printed, "provider_not_ready") || !strings.Contains(printed, "AZURE_OPENAI_API_KEY") {
		t.Errorf("no key: exit %d %s", code, printed)
	}
}
