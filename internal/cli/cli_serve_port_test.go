package cli

import (
	"net"
	"regexp"
	"strconv"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// A port in use is answered with the next one that is free (the interviews of 2026-11-30).
func TestServeOnAPortInUseSaysAFreeOne(t *testing.T) {
	p := askProject(t, true)
	p.with(nil, "index")
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no port to take:", err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port
	code, data, _ := p.with(agent.NewFakeExplainer(), "serve", "--port", strconv.Itoa(port))
	message, _ := at(data, "error.message").(string)
	found := regexp.MustCompile(`is in use; port (\d+) is free: atlas serve --port (\d+)`).FindStringSubmatch(message)
	if code == 0 || found == nil || found[1] != found[2] || found[1] == strconv.Itoa(port) {
		t.Fatalf("exit %d: %q", code, message)
	}
	p.catalog = BuiltInDomains
	_, _, stderr := p.atlas("serve", "--port", strconv.Itoa(port), "--provider", "fake", "--lang", "ja")
	if !regexp.MustCompile(`は使用中です。ポート \d+ が空いています：atlas serve --port \d+`).MatchString(stderr) {
		t.Errorf("in Japanese: %q", stderr)
	}
}
