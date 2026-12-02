// Package languages holds what the code structure layer leaves to others: readers for specific
// manifest formats and import extractors for specific languages.
package languages

import "strings"

// Path arithmetic on source-relative paths, shared by the import extractors. The root of the
// source is the empty string.

func directoryOf(path string) string {
	if at := strings.LastIndexByte(path, '/'); at >= 0 {
		return path[:at]
	}
	return ""
}

// joinPath joins and normalizes. It returns false when the result would leave the source.
func joinPath(directory, relative string) (string, bool) {
	var segments []string
	if directory != "" {
		segments = strings.Split(directory, "/")
	}
	for _, segment := range strings.Split(relative, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(segments) == 0 {
				return "", false
			}
			segments = segments[:len(segments)-1]
		default:
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/"), true
}

// ancestorsOf returns a directory and each directory above it, nearest first, ending with the
// root.
func ancestorsOf(directory string) []string {
	ancestors := []string{directory}
	for current := directory; current != ""; {
		current = directoryOf(current)
		ancestors = append(ancestors, current)
	}
	return ancestors
}
