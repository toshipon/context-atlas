package integration

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain runs the tests with XDG_CONFIG_HOME in a directory of their own, so that a command, a
// program or a script a test runs keeps what it keeps for a person (the file of projects, a
// learner's file; ADR 0083, ADR 0097) there and never in the home of whoever runs the tests. The
// run fails when what atlas keeps in that real home changed while the tests ran.
func TestMain(m *testing.M) {
	real := realAtlasHome()
	before := filesUnderHome(real)
	home, err := os.MkdirTemp("", "atlas-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("XDG_CONFIG_HOME", home)
	code := m.Run()
	os.RemoveAll(home)
	if after := filesUnderHome(real); after != before {
		fmt.Fprintf(os.Stderr, "the tests changed %s, the home of whoever runs them:\nbefore:\n%s\nafter:\n%s\n", real, before, after)
		code = 1
	}
	os.Exit(code)
}

// realAtlasHome is where atlas keeps what is a person's, as the environment the tests were started
// in says it.
func realAtlasHome() string {
	if config := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(config) {
		return filepath.Join(config, "context-atlas")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "context-atlas")
}

// filesUnderHome is every file under a directory with its size and the time it was written.
func filesUnderHome(directory string) string {
	var lines []string
	_ = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := entry.Info(); err == nil && !entry.IsDir() {
			lines = append(lines, fmt.Sprintf("%s %d %d", path, info.Size(), info.ModTime().UnixNano()))
		}
		return nil
	})
	return strings.Join(lines, "\n")
}
