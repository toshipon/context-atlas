package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `atlas hooks install` writes two hooks of Git that bring the explorer file up to date after a
// merge and a checkout (ADR 0073). It writes a hook only where there is none or where the one
// there is its own.
func TestHooksInstallWritesItsOwnHooksAndLeavesOthersAlone(t *testing.T) {
	p := newProject(t, defaultConfig, "a.notes", "entity component:a Alpha\n")
	if code, _ := p.json("hooks", "install"); code == 0 {
		t.Error("hooks were written for a directory that is not a repository")
	}
	if output, err := exec.Command("git", "-C", p.directory, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	hooks := filepath.Join(p.directory, ".git", "hooks")
	foreign := "#!/bin/sh\necho someone else's\n"
	p.write(".git/hooks/post-checkout", foreign)

	code, data := p.json("hooks", "install")
	expect(t, "exit code", code, 0)
	expect(t, "merge", at(data, "hooks.0.name"), "post-merge")
	expect(t, "written", at(data, "hooks.0.written"), true)
	expect(t, "checkout", at(data, "hooks.1.name"), "post-checkout")
	expect(t, "left alone", at(data, "hooks.1.written"), false)
	expect(t, "why", at(data, "hooks.1.reason"), "not_ours")

	written, err := os.ReadFile(filepath.Join(hooks, "post-merge"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(written)
	for _, part := range []string{hookMarker, "atlas index --dir '" + p.directory + "'", "atlas explore --dir '" + p.directory + "'", "command -v atlas"} {
		if !strings.Contains(script, part) {
			t.Errorf("the hook does not hold %q:\n%s", part, script)
		}
	}
	if output, err := exec.Command("sh", "-n", filepath.Join(hooks, "post-merge")).CombinedOutput(); err != nil {
		t.Errorf("the hook is not a script the shell reads: %v %s", err, output)
	}
	if info, _ := os.Stat(filepath.Join(hooks, "post-merge")); info.Mode().Perm()&0o100 == 0 {
		t.Error("the hook cannot be run")
	}
	if kept := p.read(".git/hooks/post-checkout"); kept != foreign {
		t.Errorf("a hook of someone else was changed: %q", kept)
	}

	// Its own hooks are written again; once the other is gone, that one too.
	os.Remove(filepath.Join(hooks, "post-checkout"))
	_, data = p.json("hooks", "install")
	expect(t, "merge again", at(data, "hooks.0.written"), true)
	expect(t, "checkout now", at(data, "hooks.1.written"), true)
	if checkout := p.read(".git/hooks/post-checkout"); !strings.Contains(checkout, `[ "$3" = "1" ] || exit 0`) {
		t.Errorf("the checkout hook runs for a checkout of files too:\n%s", checkout)
	}
	if code, _, _ := p.atlas("hooks", "remove"); code != exitUsage {
		t.Errorf("an unknown action: %d", code)
	}
}

// What a hook runs is the command line as it is: the commands it names exist.
func TestTheHooksNameCommandsThatExist(t *testing.T) {
	for _, name := range []string{"index", "explore"} {
		if _, found := findCommand(name); !found {
			t.Errorf("no command %s", name)
		}
	}
}
