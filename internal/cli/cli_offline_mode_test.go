package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// ATLAS_OFFLINE=1 in the environment of whoever runs atlas forbids every connection to a
// service and every prompt to a model, whatever a command line says (ADR 0071).
func TestOfflineForbidsTheNetworkAndEveryModel(t *testing.T) {
	p := newRemoteProject(t)
	p.env["ATLAS_OFFLINE"] = "1"
	before := p.requests()
	for _, argv := range [][]string{
		{"index", "--allow-network"},
		{"status", "--verify", "--allow-network"},
	} {
		code, data := p.json(argv...)
		if code == 0 || at(data, "error.code") != "offline" {
			t.Errorf("atlas %s: exit %d %v", strings.Join(argv, " "), code, data)
		}
	}
	if p.requests() != before {
		t.Errorf("%d requests were made offline", p.requests()-before)
	}
	// Without --allow-network a run is what it is: the remote sources are not asked.
	if code, _ := p.json("index"); code != 0 {
		t.Errorf("index offline: exit %d", code)
	}

	// No model is asked, not even one the environment says is on this machine.
	s := summarizeProject(t, true)
	s.with(nil, "index")
	offline := func(env map[string]string, argv ...string) (int, string) {
		var stdout strings.Builder
		code := Main(append(argv, "--json"), IO{Cwd: s.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
			Now: func() string { return s.now }, Catalog: BuiltInDomains, Getenv: func(name string) string { return env[name] }})
		return code, stdout.String()
	}
	local := map[string]string{"ATLAS_OFFLINE": "1", envModelProvider: "command", envModelCommand: "ollama run x", envModelLocal: "1"}
	for _, argv := range [][]string{
		{"summarize", "--provider", "anthropic", "--allow-network"},
		{"summarize", "--provider", "azure-openai", "--dry-run", "--allow-network"},
		{"ask", "where are orders sent"},
		{"serve"},
	} {
		if code, printed := offline(local, argv...); code == 0 || !strings.Contains(printed, `"code": "offline"`) {
			t.Errorf("atlas %s offline: exit %d %s", strings.Join(argv, " "), code, printed)
		}
	}
	// A dry run sends nothing, so it runs offline: it says what would go where (ADR 0109, decision 7).
	for _, argv := range [][]string{
		{"summarize", "--dry-run"},
		{"summarize", "--provider", "azure-openai", "--dry-run"},
		{"ask", "where are orders sent", "--dry-run"},
	} {
		if code, printed := offline(local, argv...); code != 0 || !strings.Contains(printed, `"dryRun": true`) && !strings.Contains(printed, `"excerpts"`) {
			t.Errorf("atlas %s offline: exit %d %s", strings.Join(argv, " "), code, printed)
		}
	}
	// The fake asks nothing and stays.
	if code, printed := offline(map[string]string{"ATLAS_OFFLINE": "1"}, "summarize", "--provider", "fake", "--dry-run"); code != 0 {
		t.Errorf("the fake offline: exit %d %s", code, printed)
	}
	// Any other value is not offline.
	if code, printed := offline(map[string]string{"ATLAS_OFFLINE": "0"}, "summarize", "--provider", "fake", "--dry-run"); code != 0 {
		t.Errorf("ATLAS_OFFLINE=0: exit %d %s", code, printed)
	}
	_ = agent.NewFakeExplainer
}

// doctor says whether the run is offline, and that ATLAS_MODEL_LOCAL is a word atlas does not
// check (ADR 0071). It names variables, never their values.
func TestDoctorSaysWhatMayLeaveThisMachine(t *testing.T) {
	p := indexed(t, "")
	doctor := func(env map[string]string) map[string]string {
		var stdout strings.Builder
		Main([]string{"doctor", "--json"}, IO{Cwd: p.directory, Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {},
			Now: func() string { return p.now }, Catalog: notesCatalog, Getenv: func(name string) string { return env[name] }})
		checks := map[string]string{}
		parsed, _ := jsonx.Parse(stdout.String())
		for _, c := range at(parsed, "checks").([]any) {
			checks[at(c, "id").(string)] = at(c, "status").(string) + ": " + at(c, "message").(string)
		}
		return checks
	}
	on := doctor(map[string]string{"ATLAS_OFFLINE": "1"})
	if !strings.HasPrefix(on["offline"], "ok: ") || !strings.Contains(on["offline"], "ATLAS_OFFLINE=1") {
		t.Errorf("offline: %q", on["offline"])
	}
	off := doctor(nil)
	if !strings.HasPrefix(off["offline"], "warning: ") || !strings.Contains(off["offline"], "--allow-network") {
		t.Errorf("not offline: %q", off["offline"])
	}
	local := doctor(map[string]string{envModelProvider: "command", envModelCommand: "ollama run secret-model", envModelLocal: "1"})
	if !strings.HasPrefix(local["model"], "warning: ") || !strings.Contains(local["model"], envModelLocal) || strings.Contains(local["model"], "secret-model") {
		t.Errorf("model: %q", local["model"])
	}
	if _, said := off["model"]; !said {
		t.Error("doctor says nothing of the model when none is named")
	}
}

// The watcher of `atlas serve --refresh` (ADR 0073) runs the index with the network allowed and
// without Main: offline refuses that run too, and `serve --refresh` itself (ADR 0071).
func TestOfflineStopsTheRefreshOfServe(t *testing.T) {
	p := newRemoteProject(t)
	p.env["ATLAS_OFFLINE"] = "1"
	before := p.requests()
	io := IO{Cwd: p.directory, Stdout: func(string) {}, Stderr: func(string) {}, Now: func() string { return p.now }, Catalog: BuiltInDomains,
		Getenv: func(name string) string { return p.env[name] }}
	opened, failure := openProject(p.directory, io)
	if failure != nil {
		t.Fatal(failure)
	}
	run := input{directory: p.directory, io: io, project: opened,
		arguments: &parsed{flags: map[string]bool{"allow-network": true}, values: map[string]string{}, lists: map[string][]string{}}}
	if _, failure := indexCommand.run(run); failure == nil || failure.Code != "offline" {
		t.Errorf("an index run with the network allowed, offline: %v", failure)
	}
	if code, data := p.json("serve", "--provider", "fake", "--refresh", "1h", "--allow-network"); code == 0 || at(data, "error.code") != "offline" {
		t.Errorf("serve --refresh offline: exit %d %v", code, data)
	}
	if p.requests() != before {
		t.Errorf("%d requests were made offline", p.requests()-before)
	}
}
