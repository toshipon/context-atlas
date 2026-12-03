// Package storage reads and writes the index file. A load never returns an unvalidated index,
// and a save replaces the file in one step (ADR 0003).
package storage

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// IndexFileName is the name of the index file inside its directory.
const IndexFileName = "atlas-index.json"

// MaxIndexBytes is the size above which a file is refused unread (ADR 0005, ADR 0028). A load
// reads the whole file and parses it, and that takes about eight times its size in memory: a
// search on an index of 53 MB took about 440 MB. The limit keeps a planted or runaway file from
// taking more than about 2 GB of a machine, while a project of 30,000 entities and 9,000
// sections writes an index of 53 MB, so it leaves room for about five times that.
const MaxIndexBytes = 256 * 1024 * 1024

// lstatIfPresent uses Lstat, so a symbolic link is seen as a link and not as whatever it
// points to.
func lstatIfPresent(file string) (fs.FileInfo, error) {
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

// LoadIndex reads and validates the index in a directory. The failure codes are not_found,
// not_a_regular_file, too_large, invalid_json and invalid_index. An error is returned only
// when the file could not be read at all.
func LoadIndex(directory string) (*core.Index, *core.Failure, error) {
	file := filepath.Join(directory, IndexFileName)
	info, err := lstatIfPresent(file)
	if err != nil {
		return nil, nil, err
	}
	if info == nil {
		return nil, &core.Failure{Code: "not_found", Message: "No " + IndexFileName + " in the index directory"}, nil
	}
	if !info.Mode().IsRegular() {
		return nil, &core.Failure{Code: "not_a_regular_file", Message: IndexFileName + " is not a regular file"}, nil
	}
	if info.Size() > MaxIndexBytes {
		return nil, &core.Failure{Code: "too_large", Message: IndexFileName + " is larger than " + strconv.Itoa(MaxIndexBytes) + " bytes"}, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	index, failure := core.ParseIndex(jstext.BufferToString(data))
	return index, failure, nil
}

// SaveIndex writes the index to a directory in canonical form. The new text goes to a
// temporary file that is then renamed over the old one, so a reader sees the old index or the
// new one, never a part. It fails if the index is invalid or the target is not a regular file;
// the old index then stays.
func SaveIndex(directory string, index *core.Index) error {
	text, err := core.SerializeIndex(index)
	if err != nil {
		return err
	}
	return replaceFile(directory, IndexFileName, text)
}

// replaceFile writes a file of the index directory in one step: the new text goes to a
// temporary file that is then renamed over the old one. It refuses a target that is not a
// regular file.
func replaceFile(directory, name, text string) error {
	file := filepath.Join(directory, name)
	if err := os.MkdirAll(directory, 0o777); err != nil {
		return err
	}
	existing, err := lstatIfPresent(file)
	if err != nil {
		return err
	}
	if existing != nil && !existing.Mode().IsRegular() {
		return errors.New("refusing to replace " + name + ": it is not a regular file")
	}

	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temporary := file + "." + hex.EncodeToString(random[:]) + ".tmp"
	// Owner-only: what is kept here summarizes sources that may be private. O_EXCL: never
	// through a link that someone put where the temporary file goes.
	handle, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = handle.WriteString(text)
	if closeErr := handle.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary, file)
	}
	if err != nil {
		os.Remove(temporary)
	}
	return err
}

// StateFileName is the name of the file that holds what the last run remembered, next to the
// index it belongs to. It is two JSON documents, one to a line.
const StateFileName = "atlas-state.jsonl"

// MaxStateBytes is the size above which a state file is not read. What is remembered is about
// as large as the index.
const MaxStateBytes = 256 * 1024 * 1024

// SaveState writes what a run remembered, in one step and for its owner only.
func SaveState(directory, text string) error {
	return replaceFile(directory, StateFileName, text)
}

// LoadState returns what the last run remembered, as text. The second result is false when
// there is nothing to read: no file, something that is not a regular file, or one too large.
// Nothing here is an error to report: a run without a state works everything through.
func LoadState(directory string) (string, bool) {
	file := filepath.Join(directory, StateFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxStateBytes {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// LoadStateHeader returns the first line of what the last run remembered: its header, which says
// by which rules it was written. False when there is no such line to read.
func LoadStateHeader(directory string) (string, bool) {
	file, err := os.Open(filepath.Join(directory, StateFileName))
	if err != nil {
		return "", false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	reader := bufio.NewReaderSize(file, 64*1024)
	line, err := reader.ReadString('\n')
	if err != nil || len(line) > maxStateHeaderBytes {
		return "", false
	}
	return line, true
}

// The longest header of a state file read.
const maxStateHeaderBytes = 16 * 1024 * 1024

// RemoveState removes what the last run remembered, when there is something.
func RemoveState(directory string) {
	file := filepath.Join(directory, StateFileName)
	if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() {
		os.Remove(file)
	}
}

// IndexStamp says which index file a directory holds now, by its size and the time it was
// written, without reading it: a save writes a new file, so a stamp that changed is an index
// written since. It is "" when there is none.
func IndexStamp(directory string) string {
	info, err := os.Stat(filepath.Join(directory, IndexFileName))
	if err != nil {
		return ""
	}
	return strconv.FormatInt(info.Size(), 10) + "/" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// WordsFileName is the name of the file that holds the hashed words of the texts behind the
// evidence of the index next to it (ADR 0102).
const WordsFileName = "atlas-words.json"

// SaveWords writes the words of the texts, in one step and for its owner only.
func SaveWords(directory, text string) error {
	return replaceFile(directory, WordsFileName, text)
}

// LoadWords returns the words of the texts, as text; false when there is nothing to read.
func LoadWords(directory string) (string, bool) {
	file := filepath.Join(directory, WordsFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxStateBytes {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// RemoveWords removes the words of the texts, when there is a file of them.
func RemoveWords(directory string) {
	file := filepath.Join(directory, WordsFileName)
	if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() {
		os.Remove(file)
	}
}
