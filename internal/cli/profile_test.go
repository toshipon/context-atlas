package cli

import (
	"os"
	"strconv"
	"testing"
)

// Indexes the project named by ATLAS_PROFILE_PROJECT, for profiling:
//
//	ATLAS_PROFILE_PROJECT=/path go test ./internal/cli -run ProfileIndex -cpuprofile cpu.out
//
// ATLAS_PROFILE_RUNS says how often, 1 when it is not set. The first run works everything
// through, because what the project remembers was written by another build; every run after it
// is an update. ATLAS_PROFILE_FULL makes every run a full rebuild.
func TestProfileIndex(t *testing.T) {
	directory := os.Getenv("ATLAS_PROFILE_PROJECT")
	if directory == "" {
		t.Skip("ATLAS_PROFILE_PROJECT is not set")
	}
	runs, _ := strconv.Atoi(os.Getenv("ATLAS_PROFILE_RUNS"))
	argv := []string{"index"}
	if os.Getenv("ATLAS_PROFILE_FULL") != "" {
		argv = append(argv, "--full")
	}
	io := DefaultIO()
	io.Cwd = directory
	io.Stdout = func(string) {}
	for run := 0; run < max(runs, 1); run++ {
		if code := Main(argv, io); code != 0 {
			t.Fatalf("exit %d", code)
		}
	}
}
