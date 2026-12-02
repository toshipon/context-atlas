package languages

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jstext"
)

var (
	tomlTable = jstext.MustCompile(`^\s*\[([^\]]+)\]\s*$`, "")
	// `name = "..."`: the value runs to the next quote of the kind that opened it.
	tomlName = jstext.MustCompile(`^\s*name\s*=\s*(?:"(.+?)"|'(.+?)')`, "")
	tomlKey  = jstext.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*=`, "")
	// A string in either kind of quotes. It does not run over a line terminator.
	tomlString = regexp.MustCompile(`"([^"\n\r\x{2028}\x{2029}]*)"|'([^'\n\r\x{2028}\x{2029}]*)'`)
	// The distribution name at the start of a requirement such as `requests[socks]>=2 ; ...`.
	requirementName   = jstext.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)`, "")
	dependenciesArray = jstext.MustCompile(`^\s*dependencies\s*=\s*\[`, "")
)

// PythonManifest reads `pyproject.toml`, line by line, for the three things the code structure
// needs: the name of the project, where it is stated, and the names of its dependencies. It
// covers the `[project]` table and Poetry's tables. It is not a TOML parser.
type PythonManifest struct{}

// ReaderID returns "python-manifest".
func (PythonManifest) ReaderID() string { return "python-manifest" }

// AppliesTo reports whether a path is a pyproject.toml.
func (PythonManifest) AppliesTo(path string) bool {
	return path == "pyproject.toml" || strings.HasSuffix(path, "/pyproject.toml")
}

// firstGroup returns the group that took part in a match of two alternatives.
func firstGroup(found []string) string {
	if found[1] != "" {
		return found[1]
	}
	return found[2]
}

// Read reads a manifest.
func (PythonManifest) Read(content core.UntrustedText) (domaincode.ManifestInfo, bool) {
	table := ""
	info := domaincode.ManifestInfo{Dependencies: []domaincode.Dependency{}}
	named := false
	inDependencyArray := false
	seen := map[string]bool{}
	add := func(name string, line int) {
		if !seen[name] {
			seen[name] = true
			info.Dependencies = append(info.Dependencies, domaincode.Dependency{Name: name, Line: line})
		}
	}

	for position, raw := range strings.Split(string(content), "\n") {
		line := position + 1
		if header := tomlTable.FindStringSubmatch(raw); header != nil {
			table = jstext.Trim(header[1])
			inDependencyArray = false
			continue
		}
		isProject := table == "project" || table == "tool.poetry"

		if isProject && !named {
			if found := tomlName.FindStringSubmatch(raw); found != nil {
				info.Name, info.NameLine, named = firstGroup(found), line, true
				continue
			}
		}

		if table == "project" && dependenciesArray.MatchString(raw) {
			inDependencyArray = true
		}
		if inDependencyArray {
			for _, found := range tomlString.FindAllStringSubmatchIndex(raw, -1) {
				requirement := ""
				if found[2] >= 0 {
					requirement = raw[found[2]:found[3]]
				} else {
					requirement = raw[found[4]:found[5]]
				}
				if dependency := requirementName.FindStringSubmatch(requirement); dependency != nil {
					add(dependency[1], line)
				}
			}
			if strings.Contains(raw, "]") {
				inDependencyArray = false
			}
			continue
		}

		if table == "tool.poetry.dependencies" {
			if found := tomlKey.FindStringSubmatch(raw); found != nil && found[1] != "python" {
				add(found[1], line)
			}
		}
	}

	if !named {
		return domaincode.ManifestInfo{}, false
	}
	return info, true
}
