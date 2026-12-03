// Package testhome runs the tests of a package in a home of their own (ADR 0097, decision 7), so
// that a command, a program or a script a test runs keeps what it keeps for a person (the file of
// projects, a learner's file) there and never in the home of whoever runs the tests.
//
// It sets both XDG_CONFIG_HOME and HOME to directories of the run, so a test cannot reach the real
// home through either. What another program of the same machine writes into the real home is not
// the tests' doing and fails nothing. The run fails when something kept a file under the HOME of
// the run although XDG_CONFIG_HOME was set: atlas must keep it under XDG_CONFIG_HOME, and one that
// ignored it would write into the real home of a person who sets it.
package testhome

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Home is the home of one run of the tests.
type Home struct {
	root string
	// Config is XDG_CONFIG_HOME of the run, and Home its HOME.
	Config, Home string
}

// Start makes the home of a run and points the environment of this process, and so of every
// program it starts, at it. Go keeps its caches where they were, so that a test that builds a
// program does not build the standard library again.
func Start() (*Home, error) {
	root, err := os.MkdirTemp("", "atlas-test-home-")
	if err != nil {
		return nil, err
	}
	h := &Home{root: root, Config: filepath.Join(root, "config"), Home: filepath.Join(root, "home")}
	for _, directory := range []string{h.Config, h.Home} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			os.RemoveAll(root)
			return nil, err
		}
	}
	keepGoWhereItIs()
	os.Setenv("XDG_CONFIG_HOME", h.Config)
	os.Setenv("HOME", h.Home)
	return h, nil
}

// Finish says whether something kept a file under the HOME of the run instead of under its
// XDG_CONFIG_HOME, and removes the home of the run.
func (h *Home) Finish() error {
	defer os.RemoveAll(h.root)
	ignored := filepath.Join(h.Home, ".config", "context-atlas")
	var kept []string
	_ = filepath.WalkDir(ignored, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			kept = append(kept, path)
		}
		return nil
	})
	if len(kept) > 0 {
		return fmt.Errorf("something kept %v under HOME although XDG_CONFIG_HOME was set: run as a person who sets it, it would have written into their real home", kept)
	}
	return nil
}

// Run runs the tests of a package in a home of their own, for TestMain.
func Run(m *testing.M) int {
	h, err := Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	code := m.Run()
	if err := h.Finish(); err != nil {
		fmt.Fprintln(os.Stderr, "testhome:", err)
		code = 1
	}
	return code
}

// keepGoWhereItIs names, where the environment does not, the cache, the path and the file of
// settings Go derives from HOME and the configuration directory, as they are before both move.
func keepGoWhereItIs() {
	set := func(name, value string, err error) {
		if err == nil && os.Getenv(name) == "" {
			os.Setenv(name, value)
		}
	}
	cache, err := os.UserCacheDir()
	set("GOCACHE", filepath.Join(cache, "go-build"), err)
	home, err := os.UserHomeDir()
	set("GOPATH", filepath.Join(home, "go"), err)
	config, err := os.UserConfigDir()
	set("GOENV", filepath.Join(config, "go", "env"), err)
}
