package languages

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

var dependencySections = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

// insidePackage returns a path inside the package, or false: an entry may not point outside
// it.
func insidePackage(value any, present bool) (string, bool) {
	text, ok := value.(string)
	if !present || !ok {
		return "", false
	}
	path := strings.TrimPrefix(text, "./")
	if path == "" || strings.HasPrefix(path, "/") {
		return "", false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == ".." {
			return "", false
		}
	}
	return path, true
}

// entryOf returns the file an import of the package itself resolves to, from `exports` or
// `main`.
func entryOf(manifest jsonx.Object) (string, bool) {
	exports, hasExports := manifest.Get("exports")
	root, hasRoot := exports, hasExports
	if object, ok := exports.(jsonx.Object); ok && object.Has(".") {
		root, hasRoot = object.Get(".")
	}
	if conditions, ok := root.(jsonx.Object); ok {
		for _, condition := range []string{"import", "default", "require", "types"} {
			value, present := conditions.Get(condition)
			if path, ok := insidePackage(value, present); ok {
				return path, true
			}
		}
	}
	if path, ok := insidePackage(root, hasRoot); ok {
		return path, true
	}
	main, hasMain := manifest.Get("main")
	return insidePackage(main, hasMain)
}

// NpmManifest reads `package.json`, the manifest of npm packages.
type NpmManifest struct{}

// ReaderID returns "npm-manifest".
func (NpmManifest) ReaderID() string { return "npm-manifest" }

// AppliesTo reports whether a path is a package.json.
func (NpmManifest) AppliesTo(path string) bool {
	return path == "package.json" || strings.HasSuffix(path, "/package.json")
}

// Read reads a manifest.
func (NpmManifest) Read(untrusted core.UntrustedText) (domaincode.ManifestInfo, bool) {
	content := string(untrusted)
	parsed, err := jsonx.Parse(content)
	if err != nil {
		return domaincode.ManifestInfo{}, false
	}
	manifest, ok := parsed.(jsonx.Object)
	if !ok {
		return domaincode.ManifestInfo{}, false
	}
	nameValue, _ := manifest.Get("name")
	name, ok := nameValue.(string)
	if !ok || name == "" {
		return domaincode.ManifestInfo{}, false
	}

	// The manifest is parsed as JSON; lines are found afterwards, by looking for the key as it
	// is written. A manifest on one line gives line 1 for everything, which is still true.
	lines := strings.Split(content, "\n")
	lineOf := func(key string, value *string) int {
		quoted := jsonx.Stringify(key, 0)
		wanted := ""
		if value != nil {
			wanted = jsonx.Stringify(*value, 0)
		}
		for position, line := range lines {
			if !strings.Contains(line, quoted+":") && !strings.Contains(line, quoted+" :") {
				continue
			}
			if value == nil || strings.Contains(line, wanted) {
				return position + 1
			}
		}
		return 0
	}

	info := domaincode.ManifestInfo{Name: name, Dependencies: []domaincode.Dependency{}}
	seen := map[string]bool{}
	for _, section := range dependencySections {
		value, _ := manifest.Get(section)
		declared, ok := value.(jsonx.Object)
		if !ok {
			continue
		}
		for _, member := range declared {
			if seen[member.Key] {
				continue
			}
			seen[member.Key] = true
			info.Dependencies = append(info.Dependencies, domaincode.Dependency{Name: member.Key, Line: lineOf(member.Key, nil)})
		}
	}
	info.NameLine = lineOf("name", &name)
	info.Entry, _ = entryOf(manifest)
	if value, _ := manifest.Get("description"); value != nil {
		if description, ok := value.(string); ok && description != "" {
			info.Description, info.DescriptionLine = description, lineOf("description", &description)
		}
	}
	return info, true
}
