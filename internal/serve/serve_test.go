package serve

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

const testKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type running struct {
	address   string
	stop      chan struct{}
	done      chan error
	mu        sync.Mutex
	asked     []string
	forgotten []string
	// Closed to let an answer that waits end.
	gate chan struct{}
	// What the server says of itself to the page (ADR 0073).
	events *Events
	page   string
}

func start(t *testing.T) *running {
	t.Helper()
	r := &running{stop: make(chan struct{}), done: make(chan error, 1), gate: make(chan struct{}), page: "<!doctype html><p>the page</p>"}
	r.events = NewEvents(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: "watching"}})
	ready := make(chan string, 1)
	go func() {
		r.done <- Run(Options{
			Port: 0, Key: testKey, Site: Site{Events: r.events,
				Page: func() string { r.mu.Lock(); defer r.mu.Unlock(); return r.page },
				Data: func() string {
					r.mu.Lock()
					defer r.mu.Unlock()
					return `{"format":1,"page":` + jsonx.Stringify(r.page, 0) + `}`
				},
				Ask: func(conversation, question string, emit func(jsonx.Object)) jsonx.Object {
					r.mu.Lock()
					r.asked = append(r.asked, conversation+"|"+question)
					r.mu.Unlock()
					if question == "wait" {
						emit(jsonx.Object{{Key: "type", Value: "start"}})
						<-r.gate
						emit(jsonx.Object{{Key: "type", Value: "sentence"}})
					}
					return jsonx.Object{{Key: "conversation", Value: "c1"}, {Key: "question", Value: question}}
				},
				Threads: func() jsonx.Object {
					return jsonx.Object{{Key: "threads", Value: []any{jsonx.Object{{Key: "conversation", Value: "c1"}}}}}
				},
				Forget: func(conversation string) {
					r.mu.Lock()
					defer r.mu.Unlock()
					r.forgotten = append(r.forgotten, conversation)
				}},
			Ready: func(address string) { ready <- address },
			Stop:  r.stop,
		})
	}()
	select {
	case r.address = <-ready:
	case err := <-r.done:
		t.Fatalf("the server did not start: %v", err)
	}
	t.Cleanup(func() {
		close(r.stop)
		if err := <-r.done; err != nil {
			t.Errorf("the server stopped with %v", err)
		}
	})
	return r
}

func (r *running) post(t *testing.T, body string, header map[string]string) (int, string) {
	t.Helper()
	return r.send(t, http.MethodPost, AskPath, body, header)
}

func (r *running) send(t *testing.T, method, path, body string, header map[string]string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(method, "http://"+r.address+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(KeyHeader, testKey)
	for name, value := range header {
		if name == "Host" {
			request.Host = value
			continue
		}
		if value == "" {
			request.Header.Del(name)
		} else {
			request.Header.Set(name, value)
		}
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

// The server listens on the loopback address and nowhere else.
func TestItListensOnThisMachineOnly(t *testing.T) {
	r := start(t)
	if !strings.HasPrefix(r.address, "127.0.0.1:") {
		t.Errorf("listening on %s", r.address)
	}
	response, err := http.Get("http://" + r.address + "/")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || string(data) != "<!doctype html><p>the page</p>" || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Errorf("%d %q %v", response.StatusCode, data, response.Header)
	}
	if response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers %v", response.Header)
	}
	for _, path := range []string{"/../.atlas/config.json", "/source/main.tf", "/api/other"} {
		response, err := http.Get("http://" + r.address + path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, response.StatusCode)
		}
	}
}

// A question with the key is answered; one without it, from another host or from another
// origin, is refused and never asked.
func TestOnlyThePageOfTheServerMayAsk(t *testing.T) {
	r := start(t)
	status, body := r.post(t, `{"question":"Who sends invoices?","conversation":"c1"}`, nil)
	if status != 200 || !strings.Contains(body, `"question":"Who sends invoices?"`) {
		t.Fatalf("%d %s", status, body)
	}
	for name, header := range map[string]map[string]string{
		"no key":         {KeyHeader: ""},
		"a wrong key":    {KeyHeader: strings.Repeat("0", 64)},
		"another host":   {"Host": "rebound.example:80"},
		"another origin": {"Origin": "http://elsewhere.example"},
		"not JSON":       {"Content-Type": "text/plain"},
	} {
		if status, _ := r.post(t, `{"question":"leak"}`, header); status < 400 {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, _ := r.post(t, `{"question":"same origin"}`, map[string]string{"Origin": "http://" + r.address}); status != 200 {
		t.Errorf("the page's own origin: %d", status)
	}
	if status, _ := r.post(t, `{"question":"by name"}`, map[string]string{"Host": "localhost:" + r.address[strings.LastIndexByte(r.address, ':')+1:]}); status != 200 {
		t.Errorf("localhost: %d", status)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Contains(strings.Join(r.asked, "\n"), "leak") || len(r.asked) != 3 {
		t.Errorf("asked %q", r.asked)
	}
}

// What a page sends is checked before anything is asked.
func TestARequestIsCheckedAtTheBoundary(t *testing.T) {
	r := start(t)
	for name, body := range map[string]string{
		"no question":         `{}`,
		"an empty question":   `{"question":"  "}`,
		"a question too long": `{"question":"` + strings.Repeat("x", 1001) + `"}`,
		"not an object":       `["question"]`,
		"a bad conversation":  `{"question":"q","conversation":"../x"}`,
		"another key":         `{"question":"q","prompt":"x"}`,
		"too large":           `{"question":"q","conversation":"` + strings.Repeat("a", 20_000) + `"}`,
	} {
		if status, _ := r.post(t, body, nil); status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, _ := r.post(t, `{"question":"ok"}`, nil); status != 200 {
		t.Errorf("a question with no conversation: %d", status)
	}
}

// An answer is sent a line of JSON at a time, each as soon as it is handed over (ADR 0052): the
// first line arrives while the answer is still being written, and the last is the answer.
func TestAnAnswerIsSentAsItIsWritten(t *testing.T) {
	r := start(t)
	request, _ := http.NewRequest(http.MethodPost, "http://"+r.address+AskPath, strings.NewReader(`{"question":"wait"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(KeyHeader, testKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if media := response.Header.Get("Content-Type"); media != "application/x-ndjson; charset=utf-8" {
		t.Errorf("Content-Type %q", media)
	}
	reader := bufio.NewReader(response.Body)
	first, err := reader.ReadString('\n')
	if err != nil || first != `{"type":"start"}`+"\n" {
		t.Fatalf("%q %v", first, err)
	}
	close(r.gate)
	rest, _ := io.ReadAll(reader)
	if string(rest) != `{"type":"sentence"}`+"\n"+`{"conversation":"c1","question":"wait"}`+"\n" {
		t.Errorf("%q", rest)
	}
}

// The threads the server holds are listed to the page, and forgotten when it asks; only the page
// of the server may do either (ADR 0052).
func TestThePageListsAndForgetsTheThreads(t *testing.T) {
	r := start(t)
	status, body := r.send(t, http.MethodGet, ThreadsPath, "", map[string]string{"Content-Type": ""})
	if status != 200 || body != `{"threads":[{"conversation":"c1"}]}` {
		t.Fatalf("%d %s", status, body)
	}
	for name, header := range map[string]map[string]string{
		"no key":         {KeyHeader: "", "Content-Type": ""},
		"another host":   {"Host": "rebound.example:80", "Content-Type": ""},
		"another origin": {"Origin": "http://elsewhere.example", "Content-Type": ""},
	} {
		if status, _ := r.send(t, http.MethodGet, ThreadsPath, "", header); status < 400 {
			t.Errorf("listing, %s: %d", name, status)
		}
		if status, _ := r.send(t, http.MethodPost, ForgetPath, `{"conversation":"leak"}`, header); status < 400 {
			t.Errorf("forgetting, %s: %d", name, status)
		}
	}
	if status, _ := r.send(t, http.MethodPost, ThreadsPath, "{}", nil); status != http.StatusMethodNotAllowed {
		t.Errorf("a POST of the list: %d", status)
	}
	for name, body := range map[string]string{
		"no conversation":    `{}`,
		"a bad conversation": `{"conversation":"../x"}`,
		"another key":        `{"conversation":"c1","all":true}`,
	} {
		if status, _ := r.send(t, http.MethodPost, ForgetPath, body, nil); status != http.StatusBadRequest {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, body := r.send(t, http.MethodPost, ForgetPath, `{"conversation":"c1"}`, nil); status != 200 || body != `{"forgotten":"c1"}` {
		t.Errorf("%d %s", status, body)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Join(r.forgotten, ",") != "c1" {
		t.Errorf("forgot %q", r.forgotten)
	}
}

// The page hears what the server does as it does it (ADR 0073): its state first, then each
// change, on a stream that stays open; and it reads the data document of the page served now.
// Only the page of the server may do either.
func TestThePageHearsOfANewPageAndReadsIt(t *testing.T) {
	r := start(t)
	request, _ := http.NewRequest(http.MethodGet, "http://"+r.address+EventsPath, nil)
	request.Header.Set(KeyHeader, testKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if media := response.Header.Get("Content-Type"); response.StatusCode != 200 || media != "application/x-ndjson; charset=utf-8" {
		t.Fatalf("%d %q", response.StatusCode, media)
	}
	reader := bufio.NewReader(response.Body)
	line := func() string {
		t.Helper()
		text, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(text, "\n")
	}
	if first := line(); first != `{"type":"status","state":"watching"}` {
		t.Errorf("first %s", first)
	}
	r.events.Status(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: "indexing"}})
	if next := line(); next != `{"type":"status","state":"indexing"}` {
		t.Errorf("next %s", next)
	}
	r.mu.Lock()
	r.page = "<!doctype html><p>the new page</p>"
	r.mu.Unlock()
	r.events.Send(jsonx.Object{{Key: "type", Value: "updated"}})
	if next := line(); next != `{"type":"updated"}` {
		t.Errorf("then %s", next)
	}
	if status, body := r.send(t, http.MethodGet, DataPath, "", map[string]string{"Content-Type": ""}); status != 200 || body != `{"format":1,"page":"<!doctype html><p>the new page</p>"}` {
		t.Errorf("data %d %s", status, body)
	}
	if status, body := r.send(t, http.MethodGet, "/", "", nil); status != 200 || body != "<!doctype html><p>the new page</p>" {
		t.Errorf("page %d %s", status, body)
	}
	// A page that comes later hears the last state first.
	late, _ := http.NewRequest(http.MethodGet, "http://"+r.address+EventsPath, nil)
	late.Header.Set(KeyHeader, testKey)
	second, err := http.DefaultClient.Do(late)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	if text, _ := bufio.NewReader(second.Body).ReadString('\n'); text != `{"type":"status","state":"indexing"}`+"\n" {
		t.Errorf("late %q", text)
	}
	for _, path := range []string{EventsPath, DataPath} {
		for name, header := range map[string]map[string]string{
			"no key":         {KeyHeader: "", "Content-Type": ""},
			"another host":   {"Host": "rebound.example:80", "Content-Type": ""},
			"another origin": {"Origin": "http://elsewhere.example", "Content-Type": ""},
		} {
			if status, _ := r.send(t, http.MethodGet, path, "", header); status < 400 {
				t.Errorf("%s, %s: %d", path, name, status)
			}
		}
		if status, _ := r.send(t, http.MethodPost, path, "{}", nil); status != http.StatusMethodNotAllowed {
			t.Errorf("a POST of %s: %d", path, status)
		}
	}
}
