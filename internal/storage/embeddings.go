package storage

import (
	"os"
	"path/filepath"
)

// EmbeddingsFileName is the file of the vectors of records (ADR 0188), next to the index and
// apart from it: derived from the index, never evidence, and read only by a semantic search.
const EmbeddingsFileName = "atlas-embeddings.json"

const maxEmbeddingsBytes = 256 * 1024 * 1024

// SaveEmbeddings writes the file of vectors, in one step and for its owner only.
func SaveEmbeddings(directory, text string) error {
	return replaceFile(directory, EmbeddingsFileName, text)
}

// LoadEmbeddings returns the file of vectors as text, or false when there is none to read.
func LoadEmbeddings(directory string) (string, bool) {
	file := filepath.Join(directory, EmbeddingsFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxEmbeddingsBytes {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return string(data), true
}
