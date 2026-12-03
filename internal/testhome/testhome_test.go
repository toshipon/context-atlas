package testhome

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// realHome makes a stand-in for the home of whoever runs the tests, who sets no XDG_CONFIG_HOME,
// and restores the environment Start changes when the test ends.
func realHome(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"GOCACHE", "GOPATH", "GOENV"} {
		t.Setenv(name, os.Getenv(name))
	}
	real := t.TempDir()
	t.Setenv("HOME", real)
	t.Setenv("XDG_CONFIG_HOME", "")
	return real
}

func TestAnotherProgramWritingTheRealHomeFailsNothing(t *testing.T) {
	real := realHome(t)
	h, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	// Another atlas of the same machine, started by someone else, registers a project while the
	// tests run: it was given the real home, not the one of the run.
	write := exec.Command("sh", "-c", `mkdir -p "$1/.config/context-atlas" && echo '{"version":1,"projects":[]}' > "$1/.config/context-atlas/projects.json"`, "sh", real)
	write.Env = append(os.Environ(), "HOME="+real)
	if output, err := write.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if err := h.Finish(); err != nil {
		t.Errorf("a write by another program failed the run: %v", err)
	}
}

func TestWhatIsKeptUnderXDGConfigHomeFailsNothing(t *testing.T) {
	realHome(t)
	h, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("XDG_CONFIG_HOME") != h.Config || os.Getenv("HOME") != h.Home {
		t.Fatalf("the environment is not the home of the run: %q %q", os.Getenv("XDG_CONFIG_HOME"), os.Getenv("HOME"))
	}
	keep(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "context-atlas", "projects.json"))
	if err := h.Finish(); err != nil {
		t.Errorf("a file kept where it belongs failed the run: %v", err)
	}
	if _, err := os.Stat(h.root); !os.IsNotExist(err) {
		t.Errorf("the home of the run is still there: %v", err)
	}
}

func TestWhatIsKeptUnderHomeDespiteXDGConfigHomeFailsTheRun(t *testing.T) {
	real := realHome(t)
	h, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	keep(t, filepath.Join(os.Getenv("HOME"), ".config", "context-atlas", "learning", "directories", "0", "atlas-learning.json"))
	err = h.Finish()
	if err == nil || !strings.Contains(err.Error(), "atlas-learning.json") {
		t.Errorf("a file kept under HOME although XDG_CONFIG_HOME was set: %v", err)
	}
	if entries, _ := os.ReadDir(real); len(entries) != 0 {
		t.Errorf("the real home was written: %v", entries)
	}
}

func TestGoKeepsItsCacheWhereItWas(t *testing.T) {
	real := realHome(t)
	t.Setenv("GOCACHE", "")
	t.Setenv("GOPATH", "")
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	h, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Finish()
	if got := os.Getenv("GOCACHE"); got != filepath.Join(cache, "go-build") {
		t.Errorf("GOCACHE = %q", got)
	}
	if got := os.Getenv("GOPATH"); got != filepath.Join(real, "go") {
		t.Errorf("GOPATH = %q", got)
	}
}

func keep(t *testing.T, file string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
}
