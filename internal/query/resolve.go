package query

import (
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
)

// maxCandidates is how many entities an ambiguous name lists.
const maxCandidates = 10

// ResolveEntity is the ID of the entity a person named (Y4): the ID itself; else the entity whose
// ID, past its kind, or whose name is the path given (`internal/wiki/architecture.go`); else the
// one whose last part is the name given (`architecture.go`, `wiki`). A name that fits several at
// the first step that finds any is refused with them; one that fits none is handed back as given,
// for the command to refuse as it did.
func ResolveEntity(index *core.Index, given string) (string, *core.Failure) {
	want := strings.TrimSuffix(strings.TrimPrefix(given, "./"), "/")
	byPath, byLast := []string{}, []string{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		if entity.ID == given {
			return given, nil
		}
		_, path, _ := strings.Cut(entity.ID, ":")
		switch {
		case want == "":
		case path == want || entity.Name == want:
			byPath = append(byPath, entity.ID)
		case !strings.Contains(want, "/") && (last(path) == want || last(entity.Name) == want):
			byLast = append(byLast, entity.ID)
		}
	}
	for _, found := range [][]string{byPath, byLast} {
		switch {
		case len(found) == 1:
			return found[0], nil
		case len(found) > 1:
			listed := strings.Join(found[:min(len(found), maxCandidates)], ", ")
			if len(found) > maxCandidates {
				listed += ", …"
			}
			return "", &core.Failure{Code: "ambiguous_entity", Message: `"` + given + `" names ` + strconv.Itoa(len(found)) + " entities: " + listed + ". Give one of their IDs"}
		}
	}
	// Nothing fits: what was given goes on as an ID, refused as before.
	return given, nil
}

// last is what follows the last slash of a path.
func last(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }
