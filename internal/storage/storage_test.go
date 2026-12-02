package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const timestamp = "2026-01-01T00:00:00Z"

func sampleIndex(description string) *core.Index {
	return &core.Index{
		Sources:  []core.Source{},
		Evidence: []core.Evidence{},
		Entities: []core.Entity{{
			ID: "a", Type: "component", Name: "A", Description: description,
			Assertion: core.Assertion{
				Status: core.Inference, EvidenceIDs: []string{}, Confidence: 0.5,
				AssertedBy: core.Asserter{Kind: "human", ID: "tester"}, CreatedAt: timestamp, UpdatedAt: timestamp,
			},
		}},
		Relationships: []core.Relationship{},
		Claims:        []core.Claim{},
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func names(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range entries {
		out = append(out, entry.Name())
	}
	return out
}

func TestSaveIndex(t *testing.T) {
	t.Run("writes the canonical serialization, readable only by the owner", func(t *testing.T) {
		directory := t.TempDir()
		file := filepath.Join(directory, IndexFileName)
		if err := SaveIndex(directory, sampleIndex("A component")); err != nil {
			t.Fatal(err)
		}
		want, _ := core.SerializeIndex(sampleIndex("A component"))
		if read(t, file) != want {
			t.Error("not the canonical serialization")
		}
		if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o", info.Mode().Perm())
		}
	})
	t.Run("creates the directory when it does not exist", func(t *testing.T) {
		nested := filepath.Join(t.TempDir(), "nested", ".atlas")
		if err := SaveIndex(nested, sampleIndex("A component")); err != nil {
			t.Fatal(err)
		}
		if _, failure, err := LoadIndex(nested); failure != nil || err != nil {
			t.Error(failure, err)
		}
	})
	t.Run("replaces an existing index and leaves no temporary file behind", func(t *testing.T) {
		directory := t.TempDir()
		for _, description := range []string{"first", "second"} {
			if err := SaveIndex(directory, sampleIndex(description)); err != nil {
				t.Fatal(err)
			}
		}
		if !strings.Contains(read(t, filepath.Join(directory, IndexFileName)), "second") {
			t.Error("the index was not replaced")
		}
		if got := names(t, directory); !reflect.DeepEqual(got, []string{IndexFileName}) {
			t.Errorf("left behind: %v", got)
		}
	})
	t.Run("keeps the previous index when the new one is invalid", func(t *testing.T) {
		directory := t.TempDir()
		if err := SaveIndex(directory, sampleIndex("first")); err != nil {
			t.Fatal(err)
		}
		invalid := sampleIndex("second")
		invalid.Entities[0].Status = core.ConfirmedFact
		if err := SaveIndex(directory, invalid); err == nil || !strings.Contains(err.Error(), "evidence items") {
			t.Errorf("an invalid index was saved: %v", err)
		}
		if !strings.Contains(read(t, filepath.Join(directory, IndexFileName)), "first") {
			t.Error("the previous index is gone")
		}
		if got := names(t, directory); !reflect.DeepEqual(got, []string{IndexFileName}) {
			t.Errorf("left behind: %v", got)
		}
	})
	t.Run("refuses to replace something that is not a regular file", func(t *testing.T) {
		directory := t.TempDir()
		elsewhere := filepath.Join(directory, "elsewhere.json")
		if err := os.WriteFile(elsewhere, []byte("untouched"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, filepath.Join(directory, IndexFileName)); err != nil {
			t.Fatal(err)
		}
		if err := SaveIndex(directory, sampleIndex("x")); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Errorf("a link was replaced: %v", err)
		}
		if read(t, elsewhere) != "untouched" {
			t.Error("the file behind the link was written")
		}
	})
}

func TestLoadIndex(t *testing.T) {
	code := func(t *testing.T, directory string) string {
		t.Helper()
		_, failure, err := LoadIndex(directory)
		if err != nil {
			t.Fatal(err)
		}
		if failure == nil {
			return ""
		}
		return failure.Code
	}
	write := func(t *testing.T, directory, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, IndexFileName), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("returns what SaveIndex wrote", func(t *testing.T) {
		directory := t.TempDir()
		if err := SaveIndex(directory, sampleIndex("A component")); err != nil {
			t.Fatal(err)
		}
		index, failure, err := LoadIndex(directory)
		if err != nil || failure != nil || !reflect.DeepEqual(index, sampleIndex("A component")) {
			t.Errorf("got %+v, %v, %v", index, failure, err)
		}
	})
	t.Run("reports a missing index", func(t *testing.T) {
		if got := code(t, t.TempDir()); got != "not_found" {
			t.Error(got)
		}
	})
	t.Run("reports invalid JSON and schema violations without returning an index", func(t *testing.T) {
		directory := t.TempDir()
		write(t, directory, "{")
		if got := code(t, directory); got != "invalid_json" {
			t.Error(got)
		}
		other := sampleIndex("x").JSON().(jsonx.Object)
		other[0].Value = 99.0
		write(t, directory, jsonx.Stringify(other, 0))
		if got := code(t, directory); got != "invalid_index" {
			t.Error(got)
		}
		// A byte order mark is not JSON, as it was not for the reference.
		valid, _ := core.SerializeIndex(sampleIndex("x"))
		write(t, directory, "\xEF\xBB\xBF"+valid)
		if got := code(t, directory); got != "invalid_json" {
			t.Error(got)
		}
	})
	t.Run("refuses a symbolic link and a directory", func(t *testing.T) {
		directory := t.TempDir()
		elsewhere := filepath.Join(directory, "elsewhere.json")
		valid, _ := core.SerializeIndex(sampleIndex("x"))
		if err := os.WriteFile(elsewhere, []byte(valid), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, filepath.Join(directory, IndexFileName)); err != nil {
			t.Fatal(err)
		}
		if got := code(t, directory); got != "not_a_regular_file" {
			t.Error(got)
		}
		directory = t.TempDir()
		if err := os.Mkdir(filepath.Join(directory, IndexFileName), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := code(t, directory); got != "not_a_regular_file" {
			t.Error(got)
		}
	})
	t.Run("reads an index larger than 64 MiB, as a real project writes (ADR 0028)", func(t *testing.T) {
		directory := t.TempDir()
		text, _ := core.SerializeIndex(sampleIndex("A component"))
		write(t, directory, text+strings.Repeat(" ", 65*1024*1024))
		if _, failure, err := LoadIndex(directory); failure != nil || err != nil {
			t.Fatal(failure, err)
		}
	})
	t.Run("refuses a file over the size limit without reading it", func(t *testing.T) {
		directory := t.TempDir()
		write(t, directory, "")
		if err := os.Truncate(filepath.Join(directory, IndexFileName), MaxIndexBytes+1); err != nil {
			t.Fatal(err)
		}
		if got := code(t, directory); got != "too_large" {
			t.Error(got)
		}
	})
}

func TestState(t *testing.T) {
	directory := t.TempDir()
	if _, found := LoadState(directory); found {
		t.Fatal("a state was read from an empty directory")
	}
	if err := SaveState(directory, "{}\n{}\n"); err != nil {
		t.Fatal(err)
	}
	text, found := LoadState(directory)
	if !found || text != "{}\n{}\n" {
		t.Fatalf("%q %v", text, found)
	}
	info, err := os.Lstat(filepath.Join(directory, StateFileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the state is readable by others: %v %v", info.Mode(), err)
	}
	if err := SaveState(directory, "again\n"); err != nil {
		t.Fatal(err)
	}
	if text, _ := LoadState(directory); text != "again\n" {
		t.Errorf("%q", text)
	}
	entries, _ := os.ReadDir(directory)
	if len(entries) != 1 {
		t.Errorf("%d files are left", len(entries))
	}
	RemoveState(directory)
	if _, found := LoadState(directory); found {
		t.Error("the state is still there")
	}

	// Never through a link, to read or to write.
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(elsewhere, []byte("not a state"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(directory, StateFileName)); err != nil {
		t.Skip("links are not available")
	}
	if _, found := LoadState(directory); found {
		t.Error("a state was read through a link")
	}
	if err := SaveState(directory, "written"); err == nil {
		t.Error("a state was written through a link")
	}
	RemoveState(directory)
	if data, _ := os.ReadFile(elsewhere); string(data) != "not a state" {
		t.Errorf("the file the link points at was changed: %q", data)
	}
	if _, err := os.Lstat(filepath.Join(directory, StateFileName)); err != nil {
		t.Error("the link was removed")
	}
}
