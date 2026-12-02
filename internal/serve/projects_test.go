package serve

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Several projects on one port (ADR 0083): each at its own path, its requests under it and
// answered by it alone; the root sends a browser to the first.
func TestEachProjectIsServedUnderItsOwnPath(t *testing.T) {
	asked := map[string][]string{}
	site := func(name string) Site {
		return Site{
			Page: func() string { return "<p>" + name + "</p>" },
			Data: func() string { return `{"format":1,"project":"` + name + `"}` },
			Ask: func(_, question string, _ func(jsonx.Object)) jsonx.Object {
				asked[name] = append(asked[name], question)
				return jsonx.Object{{Key: "project", Value: name}}
			},
			Threads: func() jsonx.Object { return jsonx.Object{{Key: "threads", Value: []any{name}}} },
			Forget:  func(string) {},
		}
	}
	stop, ready, done := make(chan struct{}), make(chan string, 1), make(chan error, 1)
	go func() {
		done <- Run(Options{Key: testKey, Projects: []Project{{"alpha", site("alpha")}, {"beta", site("beta")}}, Ready: func(a string) { ready <- a }, Stop: stop})
	}()
	address := <-ready
	defer func() { close(stop); <-done }()
	r := &running{address: address}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "/p/alpha/" {
		t.Errorf("the root: %d %q", response.StatusCode, response.Header.Get("Location"))
	}
	// What the address asks of the page, such as its language, goes with it (Y4).
	response, err = client.Get("http://" + address + "/?lang=ja")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.Header.Get("Location") != "/p/alpha/?lang=ja" {
		t.Errorf("the root with a query: %q", response.Header.Get("Location"))
	}
	get := func(path string) (int, string) {
		response, err := http.Get("http://" + address + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(data)
	}
	if code, page := get("/p/beta/"); code != 200 || page != "<p>beta</p>" {
		t.Errorf("the page of beta: %d %s", code, page)
	}
	// A project named without the slash after it is sent to its page, with what the address asks.
	for path, to := range map[string]string{"/p/beta": "/p/beta/", "/p/alpha?lang=ja": "/p/alpha/?lang=ja"} {
		response, err := client.Get("http://" + address + path)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusFound || response.Header.Get("Location") != to {
			t.Errorf("%s: %d %q, want %q", path, response.StatusCode, response.Header.Get("Location"), to)
		}
	}
	for _, path := range []string{"/p/gamma/", "/p/gamma", "/api/data", "/p/", "/x/beta/"} {
		if code, _ := get(path); code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code, data := r.send(t, http.MethodGet, "/p/beta"+DataPath, "", nil); code != 200 || !strings.Contains(data, `"beta"`) {
		t.Errorf("the data of beta: %d %s", code, data)
	}
	if code, answer := r.send(t, http.MethodPost, "/p/beta"+AskPath, `{"question":"what?"}`, nil); code != 200 || !strings.Contains(answer, `"project":"beta"`) {
		t.Errorf("a question of beta: %d %s", code, answer)
	}
	if len(asked["alpha"]) != 0 || len(asked["beta"]) != 1 {
		t.Errorf("asked of: %v", asked)
	}
	// The key is still asked for under a project.
	if code, _ := r.send(t, http.MethodGet, "/p/alpha"+ThreadsPath, "", map[string]string{KeyHeader: ""}); code != http.StatusForbidden {
		t.Errorf("without the key: %d", code)
	}
}
