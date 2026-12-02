package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/learning"
)

// LearningFileName is the name of a learner's file. It is kept apart from the index and from
// the project: the index is knowledge of a project and may be shared; this is the state of one
// person on one machine and is never exported (ADR 0004, ADR 0097).
const LearningFileName = "atlas-learning.json"

// MaxLearningBytes is the size above which a learner's file is refused unread.
const MaxLearningBytes = 16 * 1024 * 1024

// LoadLearning reads and validates the learner's file in a directory. The failure codes are
// not_found, not_a_regular_file, too_large and invalid_progress. An error is returned only
// when the file could not be read at all.
func LoadLearning(directory string) (*learning.State, *core.Failure, error) {
	file := filepath.Join(directory, LearningFileName)
	info, err := lstatIfPresent(file)
	if err != nil {
		return nil, nil, err
	}
	if info == nil {
		return nil, &core.Failure{Code: "not_found", Message: "No " + LearningFileName + " in the index directory"}, nil
	}
	if !info.Mode().IsRegular() {
		return nil, &core.Failure{Code: "not_a_regular_file", Message: LearningFileName + " is not a regular file"}, nil
	}
	if info.Size() > MaxLearningBytes {
		return nil, &core.Failure{Code: "too_large", Message: LearningFileName + " is larger than " + strconv.Itoa(MaxLearningBytes) + " bytes"}, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	state, failure := learning.ParseState(jstext.BufferToString(data))
	return state, failure, nil
}

// SaveLearning writes the learner's file in one step, for its owner only, in a directory made
// for its owner only. A state that would not load again is not written; the old file then stays.
func SaveLearning(directory string, state *learning.State) error {
	text := learning.SerializeState(state)
	if _, failure := learning.ParseState(text); failure != nil {
		return errors.New(failure.Message)
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	return replaceFile(directory, LearningFileName, text)
}

// RemoveLearning removes the learner's file of a directory, once what it held was written
// elsewhere. A directory left empty is removed with it.
func RemoveLearning(directory string) error {
	if err := os.Remove(filepath.Join(directory, LearningFileName)); err != nil {
		return err
	}
	if entries, err := os.ReadDir(directory); err == nil && len(entries) == 0 {
		return os.Remove(directory)
	}
	return nil
}
