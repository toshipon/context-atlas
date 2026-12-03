package cli

import (
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
)

// serving runs `atlas serve` on a free port until the test ends, and returns its address.
func serving(t *testing.T, p *testProject, provider agent.Provider, argv ...string) string {
	t.Helper()
	return servingWith(t, p, nil, provider, argv...)
}

// servingWith runs `atlas serve` with an environment.
func servingWith(t *testing.T, p *testProject, getenv func(string) string, provider agent.Provider, argv ...string) string {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan int, 1)
	var mu sync.Mutex
	var stdout strings.Builder
	keys := 0
	if getenv == nil {
		getenv = p.getenv
	}
	go func() {
		done <- Main(append([]string{"serve", "--port", "0"}, argv...), IO{
			Cwd: p.directory, Now: func() string { return p.now }, Catalog: BuiltInDomains, Provider: provider,
			Build: func() string { return p.build }, Getenv: getenv,
			Stdout: func(text string) { mu.Lock(); stdout.WriteString(text); mu.Unlock() },
			Stderr: func(text string) { mu.Lock(); stdout.WriteString(text); mu.Unlock() },
			// The key of the run first, then a key for each new conversation.
			NewKey: func() (string, error) {
				mu.Lock()
				defer mu.Unlock()
				keys++
				if keys == 1 {
					return testLearningKey, nil
				}
				return strings.Repeat(string(rune('a'+keys%6)), 64), nil
			},
			Stop: stop,
		})
	}()
	address := regexp.MustCompile(`http://(127\.0\.0\.1:\d+)/`)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		mu.Lock()
		printed := stdout.String()
		mu.Unlock()
		if found := address.FindStringSubmatch(printed); found != nil {
			t.Cleanup(func() {
				close(stop)
				if code := <-done; code != 0 {
					t.Errorf("serve ended with %d", code)
				}
			})
			return found[1]
		}
		select {
		case code := <-done:
			t.Fatalf("serve ended with %d: %s", code, printed)
		default:
		}
	}
	t.Fatal("serve did not start")
	return ""
}

// askServer asks a question of the server and returns the answer, the last line it sent.
func askServer(t *testing.T, address, body string) jsonx.Object {
	t.Helper()
	lines := askServerLines(t, address, body)
	return lines[len(lines)-1]
}

// askServerLines is every line the server sent for a question (ADR 0052).
func askServerLines(t *testing.T, address, body string) []jsonx.Object {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, "http://"+address+serve.AskPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(serve.KeyHeader, testLearningKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 {
		t.Fatalf("%d %s", response.StatusCode, data)
	}
	var lines []jsonx.Object
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		value, err := jsonx.Parse(line)
		if err != nil {
			t.Fatalf("a line is not JSON: %q", line)
		}
		lines = append(lines, value.(jsonx.Object))
	}
	return lines
}

func serverGet(t *testing.T, address, path string) jsonx.Object {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, "http://"+address+path, nil)
	request.Header.Set(serve.KeyHeader, testLearningKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	value, err := jsonx.Parse(string(data))
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("%d %s", response.StatusCode, data)
	}
	return value.(jsonx.Object)
}

// The page `atlas serve` serves is the explorer with the key in its data and a policy that lets
// it ask its own origin; a conversation is answered with its turns before.
func TestServeAnswersTheQuestionsOfItsPage(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	address := serving(t, p, fake)
	response, err := http.Get("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if !strings.Contains(string(page), `"chat":{"key":"`+testLearningKey+`"}`) || !strings.Contains(string(page), "connect-src 'self'") {
		t.Error("the served page does not carry the key or may not ask its origin")
	}
	first := askServer(t, address, `{"question":"What are invoices?"}`)
	conversation, _ := at(first, "conversation").(string)
	// Each answer is asked for, then written again once for the sentences the fake plants.
	if at(first, "found") != true || conversation == "" || len(fake.Requests) != 2 {
		t.Fatalf("%v", first)
	}
	second := askServer(t, address, `{"question":"And when?","conversation":"`+conversation+`"}`)
	if at(second, "found") != true || at(second, "conversation") != conversation || !strings.Contains(fake.Requests[2].Prompt, `"question":"What are invoices?"`) {
		t.Errorf("the second question was not asked with the first: %v", second)
	}
	// A new conversation starts with nothing before it.
	askServer(t, address, `{"question":"What are retries?"}`)
	if strings.Contains(fake.Requests[4].Prompt, `"question":"What are invoices?"`) {
		t.Error("a new conversation was asked with the turns of another")
	}
}

// The default provider reaches the network: the server does not start without it allowed.
func TestServeNeedsTheNetworkForItsDefaultModel(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "serve", "--port", "0")
	if code == 0 || at(data, "error.code") != "network_not_allowed" {
		t.Errorf("exit %d %v", code, data)
	}
	if code, _, stderr := p.atlas("serve", "--port", "70000"); code != exitUsage {
		t.Errorf("exit %d %s", code, stderr)
	}
}

// The server says first which thread an answer is for, then hands over each sentence the check
// kept as soon as the model wrote it, and last the answer, whose sentences begin with those
// (ADR 0052). It keeps each thread with its answers, lists them, and forgets one when asked.
func TestServeStreamsTheSentencesAndKeepsTheThreads(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	fake.Pieces = 11
	address := serving(t, p, fake)
	lines := askServerLines(t, address, `{"question":"What are invoices?"}`)
	if len(lines) < 3 || at(lines[0], "type") != "start" || at(lines[len(lines)-1], "type") != "answer" {
		t.Fatalf("%v", lines)
	}
	conversation := at(lines[0], "conversation")
	answer := lines[len(lines)-1]
	sentences := at(answer, "sentences").([]any)
	// What it is doing while the reader waits, before the sentences (ADR 0076).
	var steps []any
	for len(lines) > 1 && at(lines[1], "type") == "progress" {
		if at(lines[1], "conversation") != conversation {
			t.Fatalf("progress of another thread: %v", lines[1])
		}
		steps = append(steps, at(lines[1], "step"))
		lines = append(lines[:1], lines[2:]...)
	}
	if want := []any{"searching", "reading", "asking"}; !reflect.DeepEqual(steps, want) {
		t.Errorf("the steps told: %v, want %v", steps, want)
	}
	for i, line := range lines[1 : len(lines)-1] {
		if at(line, "type") != "sentence" || at(line, "conversation") != conversation {
			t.Fatalf("line %d: %v", i+1, line)
		}
		if i >= len(sentences) || jsonx.Stringify(at(line, "sentence"), 0) != jsonx.Stringify(sentences[i], 0) {
			t.Errorf("sentence %d handed over is not the one the answer gives: %v", i+1, line)
		}
	}
	askServer(t, address, `{"question":"And when?","conversation":"`+conversation.(string)+`"}`)
	other := at(askServer(t, address, `{"question":"What are retries?"}`), "conversation")
	listed := at(serverGet(t, address, serve.ThreadsPath), "threads").([]any)
	if len(listed) != 2 || at(listed[0], "conversation") != other || at(listed[1], "conversation") != conversation || len(at(listed[1], "answers").([]any)) != 2 {
		t.Fatalf("%v", listed)
	}
	if first := at(listed[1], "answers").([]any)[0]; at(first, "question") != "What are invoices?" {
		t.Errorf("%v", first)
	}
	request, _ := http.NewRequest(http.MethodPost, "http://"+address+serve.ForgetPath, strings.NewReader(`{"conversation":"`+conversation.(string)+`"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(serve.KeyHeader, testLearningKey)
	if response, err := http.DefaultClient.Do(request); err != nil || response.StatusCode != 200 {
		t.Fatalf("%v %v", response, err)
	}
	listed = at(serverGet(t, address, serve.ThreadsPath), "threads").([]any)
	if len(listed) != 1 || at(listed[0], "conversation") != other {
		t.Errorf("%v", listed)
	}
	// A forgotten thread asked again starts with nothing before it.
	before := len(fake.Requests)
	askServer(t, address, `{"question":"What are retries?","conversation":"`+conversation.(string)+`"}`)
	if strings.Contains(fake.Requests[before].Prompt, `"question":"What are invoices?"`) {
		t.Error("a forgotten thread was asked with its turns")
	}
}

// `serve --projects --lang ja` served every page as <html lang="en">, opened in English (the eighth
// interviews). The language a server is started with is the language its pages open in, unless
// the address or the switch of the viewer says otherwise; without --lang a page says none.
func TestThePagesOfAServerOpenInTheLanguageItWasStartedWith(t *testing.T) {
	config := home(t)
	orders := fixture(t, "synthetic-aws-project", "")
	orders.catalog = BuiltInDomains
	if code, _, stderr := orders.inHome(config, "projects", "add", "orders"); code != 0 {
		t.Fatal(stderr)
	}
	for lang, want := range map[string]string{"ja": "ja", "en": "en", "": ""} {
		argv := []string{"--projects", "--watch", "0"}
		if lang != "" {
			argv = append(argv, "--lang", lang)
		}
		address := servingWith(t, newProject(t, ""), inHomeEnv(config), agent.NewFakeExplainer(), argv...)
		if got, _ := at(serverGet(t, address, "/p/orders"+serve.DataPath), "language").(string); got != want {
			t.Errorf("--lang %q: the data says %q", lang, got)
		}
		response, err := http.Get("http://" + address + "/p/orders/")
		if err != nil {
			t.Fatal(err)
		}
		page, _ := io.ReadAll(response.Body)
		response.Body.Close()
		html := `<html lang="en">`
		if want != "" {
			html = `<html lang="` + want + `">`
		}
		if !strings.Contains(string(page), html) {
			t.Errorf("--lang %q: the page is not %s", lang, html)
		}
	}
}
