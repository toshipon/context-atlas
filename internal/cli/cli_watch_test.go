package cli

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
)

// events reads the stream of what a server does, a line at a time, until the test ends.
func events(t *testing.T, address string) func() jsonx.Object {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, "http://"+address+serve.EventsPath, nil)
	request.Header.Set(serve.KeyHeader, testLearningKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("%v %v", response, err)
	}
	t.Cleanup(func() { response.Body.Close() })
	lines := make(chan string, 64)
	go func() {
		reader := bufio.NewReader(response.Body)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				close(lines)
				return
			}
			lines <- line
		}
	}()
	return func() jsonx.Object {
		t.Helper()
		select {
		case line, open := <-lines:
			if !open {
				t.Fatal("the stream ended")
			}
			value, err := jsonx.Parse(line)
			if err != nil {
				t.Fatalf("not JSON: %q", line)
			}
			return value.(jsonx.Object)
		case <-time.After(20 * time.Second):
			t.Fatal("nothing was heard")
			return nil
		}
	}
}

// The server brings itself up to date (ADR 0073): a document that changed is indexed again, the
// page is built again, and the page that listens hears it and reads the new data, without being
// opened again.
func TestServeIndexesAChangedDocumentAndTellsThePage(t *testing.T) {
	p := askProject(t, true)
	p.settle()
	p.index()
	address := serving(t, p, agent.NewFakeExplainer(), "--watch", "50ms")
	next := events(t, address)
	if first := next(); at(first, "type") != "status" || at(first, "state") != "watching" {
		t.Fatalf("first %v", first)
	}
	before := jsonx.Stringify(serverGet(t, address, serve.DataPath), 0)
	if strings.Contains(before, "Refunds") {
		t.Fatal("the fixture already names what the test adds")
	}

	p.write("docs/billing.md", askSpec+"\n## Refunds\n\nRefunds are sent by `refund-mailer`.\n")
	indexing := next()
	if at(indexing, "state") != "indexing" || at(indexing, "changes.changed") != float64(1) {
		t.Fatalf("indexing %v", indexing)
	}
	if updated := next(); at(updated, "type") != "updated" {
		t.Fatalf("updated %v", updated)
	}
	if watching := next(); at(watching, "state") != "watching" {
		t.Fatalf("then %v", watching)
	}
	after := serverGet(t, address, serve.DataPath)
	if !strings.Contains(jsonx.Stringify(after, 0), "Refunds") {
		t.Error("the data of the page does not hold what was added")
	}
	if at(after, "freshness.changes.changed") != float64(0) || at(after, "chat.key") != testLearningKey {
		t.Errorf("the new page is not up to date, or cannot ask: %v %v", at(after, "freshness"), at(after, "chat"))
	}
	// The page itself is the new one too, for a page opened again.
	response, err := http.Get("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	page := new(strings.Builder)
	bufio.NewReader(response.Body).WriteTo(page)
	if !strings.Contains(page.String(), "Refunds") {
		t.Error("the page served is not the new one")
	}
	// A question is answered from the new index.
	answer := askServer(t, address, `{"question":"Who sends refunds?"}`)
	if !strings.Contains(jsonx.Stringify(at(answer, "excerpts"), 0), `"start":11`) {
		t.Errorf("the answer does not rest on the new index: %v", answer)
	}
}

// A file whose time changed and whose text did not runs nothing: the next the page hears is of the
// document that did change.
func TestServeRunsNothingForAFileThatOnlyLooksChanged(t *testing.T) {
	p := askProject(t, true)
	p.settle()
	p.index()
	address := serving(t, p, agent.NewFakeExplainer(), "--watch", "50ms")
	next := events(t, address)
	next()
	touched := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(p.directory, "infra", "env", "dev", "main.tf"), touched, touched); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	p.write("docs/billing.md", askSpec+"\n## Refunds\n")
	if indexing := next(); at(indexing, "state") != "indexing" || at(indexing, "changes.changed") != float64(1) {
		t.Fatalf("indexing %v", indexing)
	}
}

// A remote source is asked again only with --refresh, which needs the network and an interval
// of a minute at the least; --watch takes a duration.
func TestServeRefusesARefreshItMayNotMake(t *testing.T) {
	p := askProject(t, true)
	p.index()
	for _, argv := range [][]string{
		{"--refresh", "1h"},
		{"--refresh", "10s", "--allow-network"},
		{"--refresh", "often", "--allow-network"},
		{"--watch", "soon"},
		{"--watch", "-1s"},
	} {
		if code, _, stderr := p.atlas(append([]string{"serve", "--port", "0", "--provider", "fake"}, argv...)...); code != exitUsage {
			t.Errorf("%v: exit %d %s", argv, code, stderr)
		}
	}
}

// An index written by a run of `atlas index` by hand is what the server serves next (Y4): the
// documents it indexed are no longer changes the server would index itself, and the page is read
// again from the index as it is on disk.
func TestServeReadsAgainAnIndexWrittenByHand(t *testing.T) {
	p := askProject(t, true)
	p.settle()
	p.index()
	address := serving(t, p, agent.NewFakeExplainer(), "--watch", "1s")
	next := events(t, address)
	next()
	p.write("docs/billing.md", askSpec+"\n## Refunds\n\nRefunds are sent by `refund-mailer`.\n")
	p.index()
	for {
		if event := next(); at(event, "type") == "updated" {
			break
		}
	}
	after := serverGet(t, address, serve.DataPath)
	if !strings.Contains(jsonx.Stringify(after, 0), "Refunds") {
		t.Error("the page does not hold what the index written by hand holds")
	}
	if at(after, "freshness.changes.changed") != float64(0) {
		t.Errorf("the page says it is behind: %v", at(after, "freshness"))
	}
}
