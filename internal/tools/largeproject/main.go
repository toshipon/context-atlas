// Command largeproject writes the large synthetic project of internal/largeproject into an
// empty directory, with the configuration atlas reads it by:
//
//	go run ./internal/tools/largeproject -out <directory> [-scale <n>] [-sections <n>]
//
// With -sections it adds specifications in Japanese of at least that many sections, and the
// configuration records them and lets their text be sent to a model (atlas summarize).
//
// It refuses a directory that holds anything, so that it never writes over a project.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/toshipon/context-atlas/internal/largeproject"
)

func main() {
	out := flag.String("out", "", "the directory to write the project into; it must be empty or missing")
	scale := flag.Int("scale", 1, "1 holds a little over 500 resources; each step adds twelve services")
	sections := flag.Int("sections", 0, "add specifications of at least this many sections, recorded as sections")
	flag.Parse()
	if err := write(*out, *scale, *sections); err != nil {
		fmt.Fprintln(os.Stderr, "largeproject:", err)
		os.Exit(1)
	}
}

func write(out string, scale, sections int) error {
	if out == "" {
		return fmt.Errorf("-out is required")
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	files := largeproject.Files(scale)
	files[".atlas/config.json"] = largeproject.Config
	if sections > 0 {
		for path, text := range largeproject.Specifications(sections) {
			files[path] = text
		}
		files[".atlas/config.json"] = largeproject.SpecificationsConfig
	}
	for _, path := range largeproject.Paths(files) {
		target := filepath.Join(out, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(files[path]), 0o644); err != nil {
			return err
		}
	}
	return nil
}
