package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/learning"
)

const learningKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

func sampleState() *learning.State {
	elapsed := 900
	fingerprint := strings.Repeat("ab", 16)
	return &learning.State{Key: learningKey, Progress: learning.Progress{Entries: []learning.Entry{{
		QuestionID: "q:describe:0123456789abcdef", Fingerprint: fingerprint, EvidenceIDs: []string{"ev:a"}, Box: 1, DueAt: "2026-06-02T00:00:00.000Z",
		Attempts: []learning.Attempt{{At: "2026-06-01T00:00:00.000Z", Answer: "a", Correct: true, Confidence: learning.ConfidenceHigh, ElapsedMs: &elapsed, Fingerprint: fingerprint}},
	}}}}
}

func TestSaveLearning(t *testing.T) {
	directory := filepath.Join(t.TempDir(), ".atlas")
	if err := SaveLearning(directory, sampleState()); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(directory, LearningFileName)
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the learner's file: %v, mode %v", err, info.Mode().Perm())
	}
	if got := names(t, directory); !reflect.DeepEqual(got, []string{LearningFileName}) {
		t.Errorf("files left in the directory: %v", got)
	}
	loaded, failure, err := LoadLearning(directory)
	if err != nil || failure != nil || !reflect.DeepEqual(loaded, sampleState()) {
		t.Errorf("loaded %v, %v, %v", loaded, failure, err)
	}
	// It is a file of its own. The index is not touched and not needed.
	if _, failure, _ := LoadIndex(directory); failure == nil || failure.Code != "not_found" {
		t.Errorf("an index appeared: %v", failure)
	}

	t.Run("a state that would not load again is not written", func(t *testing.T) {
		broken := sampleState()
		broken.Key = "not a key"
		before := read(t, file)
		if err := SaveLearning(directory, broken); err == nil {
			t.Error("an invalid state was written")
		}
		if read(t, file) != before {
			t.Error("the file changed")
		}
	})

	t.Run("a link is refused, not followed", func(t *testing.T) {
		directory := t.TempDir()
		target := filepath.Join(t.TempDir(), "elsewhere.json")
		if err := os.WriteFile(target, []byte("kept"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(directory, LearningFileName)); err != nil {
			t.Skip("cannot make a symbolic link here")
		}
		if err := SaveLearning(directory, sampleState()); err == nil || read(t, target) != "kept" {
			t.Errorf("wrote through a link: %v", err)
		}
		if _, failure, err := LoadLearning(directory); err != nil || failure == nil || failure.Code != "not_a_regular_file" {
			t.Errorf("read through a link: %v %v", failure, err)
		}
	})
}

func TestLoadLearning(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, LearningFileName)
	if state, failure, err := LoadLearning(directory); state != nil || err != nil || failure == nil || failure.Code != "not_found" {
		t.Errorf("no file: %v %v %v", state, failure, err)
	}
	for name, text := range map[string]string{
		"not JSON":       "{",
		"another shape":  `{"format":1,"key":"` + learningKey + `"}`,
		"an unknown key": `{"format":1,"key":"` + learningKey + `","questions":[],"extra":true}`,
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if state, failure, err := LoadLearning(directory); state != nil || err != nil || failure == nil || failure.Code != "invalid_progress" {
			t.Errorf("%s: %v %v %v", name, state, failure, err)
		}
	}
	if err := os.WriteFile(file, []byte(strings.Repeat(" ", MaxLearningBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, failure, _ := LoadLearning(directory); failure == nil || failure.Code != "too_large" {
		t.Errorf("a file over the limit: %v", failure)
	}
}
