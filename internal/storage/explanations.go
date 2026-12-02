package storage

import (
	"os"
	"path/filepath"
	"strings"
)

// ExplanationsFileName is the file of the explanations a model wrote (ADR 0027), next to the
// index and apart from it: what is in it is never evidence, and nothing that reads the index
// reads it.
const ExplanationsFileName = "atlas-explanations.json"

// SummarizeLogDirectory is where `atlas summarize` keeps what it sent and what came back.
const SummarizeLogDirectory = "summarize-log"

const maxExplanationsBytes = 64 * 1024 * 1024

// SaveExplanations writes the file of explanations, in one step and for its owner only.
func SaveExplanations(directory, text string) error {
	return replaceFile(directory, ExplanationsFileName, text)
}

// LoadExplanations returns the file of explanations as text, or false when there is none to
// read.
func LoadExplanations(directory string) (string, bool) {
	file := filepath.Join(directory, ExplanationsFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxExplanationsBytes {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// SaveSummarizeLog writes the log of one run, named for the time it began, for its owner only.
// It returns the name of the file, relative to the index directory.
func SaveSummarizeLog(directory, startedAt, text string) (string, error) {
	logs := filepath.Join(directory, SummarizeLogDirectory)
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return "", err
	}
	name := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '-' {
			return r
		}
		return '-'
	}, startedAt) + ".jsonl"
	return SummarizeLogDirectory + "/" + name, replaceFile(logs, name, text)
}
