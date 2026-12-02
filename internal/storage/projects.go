package storage

import (
	"errors"
	"os"
	"path/filepath"
)

// ProjectsFileName is the file of the projects a person registered (ADR 0083), in their home and
// not in a project: the name and the directory of each, and nothing else.
const ProjectsFileName = "projects.json"

const maxProjectsBytes = 1024 * 1024

// SaveProjects writes the file of projects, in one step and for its owner only, in a directory
// that is its owner's only.
func SaveProjects(directory, text string) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	return replaceFile(directory, ProjectsFileName, text)
}

// LoadProjects returns the file of projects as text; false when there is none. An error says that
// there is something there that cannot be read as the file: not a regular file, too large, or
// unreadable.
func LoadProjects(directory string) (string, bool, error) {
	file := filepath.Join(directory, ProjectsFileName)
	info, err := lstatIfPresent(file)
	if err != nil {
		return "", false, err
	}
	if info == nil {
		return "", false, nil
	}
	if !info.Mode().IsRegular() || info.Size() > maxProjectsBytes {
		return "", false, errors.New(ProjectsFileName + " must be a regular file of at most 1 MiB")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}
