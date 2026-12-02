package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/svgicon"
)

// An icon pack is a directory a person fills with icons they downloaded themselves, and a
// manifest that says which icon is for which type: a resource type as a source names it
// (`aws_db_instance`, `AWS::RDS::DBInstance`) or an entity type (`aws:db_instance`). No icon is
// in this repository: whether one may be passed on is for its licence to say (ADR 0020), so a
// pack goes only into the page `atlas explore` writes on this machine.
const (
	iconManifest = "icons.json"
	maxIcons     = 300
	maxIconBytes = 256 << 10
)

type iconPack struct {
	document         any
	shapes, entities int
}

func invalidIcons(message string) *core.Failure { return fail("invalid_icons", message) }

// readIconPack reads the icons the entities of the index have in the pack. Errors name the
// manifest and the file names it holds, never where the pack is.
func readIconPack(directory string, index *core.Index) (*iconPack, *core.Failure) {
	text, err := readSmall(filepath.Join(directory, iconManifest))
	if err != nil {
		return nil, invalidIcons("The icon pack has no " + iconManifest + " that can be read")
	}
	parsed, err := jsonx.Parse(text)
	manifest, isObject := parsed.(jsonx.Object)
	if err != nil || !isObject {
		return nil, invalidIcons(iconManifest + " must be an object from a type to the name of an SVG file beside it")
	}
	if len(manifest) > maxIcons {
		return nil, invalidIcons(iconManifest + " names more than " + number(maxIcons) + " icons")
	}
	files := map[string]string{}
	for _, entry := range manifest {
		file, isText := entry.Value.(string)
		if !isText || file == "" || file == "." || file == ".." || strings.ContainsAny(file, `/\`) || filepath.IsAbs(file) {
			return nil, invalidIcons(iconManifest + ": the icon for " + strconv.Quote(entry.Key) + " must be the name of a file in the pack, not a path")
		}
		files[entry.Key] = file
	}

	typeOf := resourceTypeOf()
	shapes := jsonx.Object{}
	used := map[string]bool{}
	entities := jsonx.Object{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		key := typeOf(entity)
		if _, known := files[key]; !known {
			key = entity.Type
		}
		file, known := files[key]
		if !known {
			continue
		}
		if !used[key] {
			text, err := readSmall(filepath.Join(directory, file))
			if err != nil {
				return nil, invalidIcons("The icon " + strconv.Quote(file) + " is not a file of the pack that can be read")
			}
			icon, err := svgicon.Parse(text, "icon"+strconv.Itoa(len(shapes)+1)+"-")
			if err != nil {
				return nil, invalidIcons("The icon " + strconv.Quote(file) + " cannot be drawn: " + err.Error())
			}
			used[key] = true
			shapes = append(shapes, jsonx.Member{Key: key, Value: icon.JSON()})
		}
		entities = append(entities, jsonx.Member{Key: entity.ID, Value: key})
	}
	return &iconPack{
		document: jsonx.Object{{Key: "shapes", Value: shapes}, {Key: "entities", Value: entities}},
		shapes:   len(shapes), entities: len(entities),
	}, nil
}

// readSmall reads a regular file of at most maxIconBytes. A link is not followed.
func readSmall(file string) (string, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxIconBytes {
		return "", os.ErrInvalid
	}
	data, err := os.ReadFile(file)
	return string(data), err
}
