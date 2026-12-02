package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/sourcefs"
)

// Fixtures and recorded test data (ADR 0021). A repository may hold more made-up material than
// material of its own: synthetic projects to test against, recorded outputs, golden files. Their
// entities then crowd out the project's in the explorer and in search. Whether a directory is
// one is a guess from its name, so nothing is left out unless the owner asks: `atlas init` says
// what it found, `atlas init --ignore-fixtures` writes it into the source's ignore list, and
// `atlas doctor` warns when most entities come from such places.

// fixtureDirectoryNames are names of directories that, by the conventions of common tools, hold
// fixtures or test data: Go's `testdata`, the `__fixtures__` and `__snapshots__` of test
// runners, `golden` files, and `examples`.
var fixtureDirectoryNames = map[string]bool{
	"examples": true, "example": true, "testdata": true, "test-data": true, "fixtures": true,
	"fixture": true, "__fixtures__": true, "__snapshots__": true, "golden": true,
}

const (
	// Directories looked at by init, at most, and how deep.
	maxFixtureWalk  = 20000
	maxFixtureDepth = 8
	// Fixture directories named in one message.
	maxFixturesNamed = 8
)

// findFixtures returns the directories under a project that look like fixtures or test data,
// relative and ending in `/`, in code-unit order. A directory inside one is not listed again.
// What no filesystem source reads is not looked at, and neither are links, which a source does
// not follow. A Go package is not taken for one, whatever its name (holdsGoPackage).
func findFixtures(projectDirectory string) []string {
	ignored := sourcefs.NewIgnoreMatcher(sourcefs.DefaultIgnore)
	found := []string{}
	visited := 0
	var walk func(relative string, depth int)
	walk = func(relative string, depth int) {
		if depth > maxFixtureDepth || visited >= maxFixtureWalk {
			return
		}
		visited++
		entries, err := os.ReadDir(filepath.Join(projectDirectory, filepath.FromSlash(relative)))
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			path := name
			if relative != "" {
				path = relative + "/" + name
			}
			if ignored(path, true) || !printable(path) {
				continue
			}
			if fixtureDirectoryNames[jstext.ToLower(name)] && !holdsGoPackage(filepath.Join(projectDirectory, filepath.FromSlash(path))) {
				found = append(found, path+"/")
				continue
			}
			walk(path, depth+1)
		}
	}
	walk("", 0)
	sort.Slice(found, func(i, j int) bool { return jstext.Less(found[i], found[j]) })
	return found
}

// printable reports whether a path is one a source would list, and one that prints as itself:
// valid as a locator, and with no control or formatting character, which could write to the
// terminal or turn the text around.
func printable(path string) bool {
	if !utf8.ValidString(path) || !core.Valid(core.LocatorSchema, core.Locator{SourceID: defaultSourceID, Path: path}.JSON()) {
		return false
	}
	for _, r := range path {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}

// holdsGoPackage reports whether a directory holds a Go file that is not a test: then it is a
// package of the project's code whatever its name, since Go compiles every directory but
// `testdata`.
func holdsGoPackage(directory string) bool {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type().IsRegular() && isGoSource(name) {
			return true
		}
	}
	return false
}

// isGoSource reports whether a path is a Go file that is not a test.
func isGoSource(path string) bool {
	return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
}

// fixtureOf returns the directory of a source-relative path that looks like fixtures or test
// data, ending in `/`, or false. A directory in goPackages is code, whatever its name.
func fixtureOf(path string, goPackages map[string]bool) (string, bool) {
	segments := strings.Split(path, "/")
	for i, segment := range segments[:len(segments)-1] {
		directory := strings.Join(segments[:i+1], "/")
		if fixtureDirectoryNames[jstext.ToLower(segment)] && !goPackages[directory] {
			return directory + "/", true
		}
	}
	return "", false
}

// entitiesFromFixtures counts the entities whose first evidence lies in such a directory, and
// names the directories.
func entitiesFromFixtures(index *core.Index) (int, []string) {
	paths := make(map[string]string, len(index.Evidence))
	// The directories that hold a Go file that is not a test, as init tells them (holdsGoPackage).
	goPackages := map[string]bool{}
	for _, evidence := range index.Evidence {
		paths[evidence.ID] = evidence.Locator.Path
		if path := evidence.Locator.Path; isGoSource(path) && strings.Contains(path, "/") {
			goPackages[path[:strings.LastIndexByte(path, '/')]] = true
		}
	}
	count := 0
	seen := map[string]bool{}
	directories := []string{}
	for _, entity := range index.Entities {
		if len(entity.EvidenceIDs) == 0 {
			continue
		}
		directory, found := fixtureOf(paths[entity.EvidenceIDs[0]], goPackages)
		if !found {
			continue
		}
		count++
		// The index holds only locators a source listed; a name that would not print as itself
		// is counted and not named all the same.
		if !seen[directory] && printable(strings.TrimSuffix(directory, "/")) {
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	sort.Slice(directories, func(i, j int) bool { return jstext.Less(directories[i], directories[j]) })
	return count, directories
}

// namedFixtures lists directories for a message, bounded.
func namedFixtures(directories []string) string {
	if len(directories) <= maxFixturesNamed {
		return strings.Join(directories, ", ")
	}
	return strings.Join(directories[:maxFixturesNamed], ", ") + " and " + number(len(directories)-maxFixturesNamed) + " more"
}
