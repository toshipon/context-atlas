package languages

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

// A project for the resolvers: what exists, and what packages it has.
var projectFiles = map[string]bool{
	"a.ts": true, "b.js": true, "src/index.ts": true, "src/multi/index.tsx": true, "src/d.cjs": true, "src/e.ts": true,
	"src/types.d.ts": true, "src/all.json": true, "packages/shared/src/index.ts": true, "packages/shared/src/validate.ts": true,
	"packages/web/src/main.ts": true, "packages/web/index.js": true, "services/worker/worker/__init__.py": true,
	"services/worker/worker/jobs.py": true, "services/worker/worker/util.py": true, "services/worker/worker/sibling.py": true,
	"services/worker/main.py": true, "pkg/__init__.py": true, "pkg/name.pyi": true, "lazy.py": true,
}

var project = domaincode.ProjectView{
	HasFile: func(path string) bool { return projectFiles[path] },
	Packages: []domaincode.ProjectPackage{
		{Name: "inventory", Directory: ""},
		{Name: "@inventory/shared", Directory: "packages/shared", Entry: "src/index.ts"},
		{Name: "@inventory/web", Directory: "packages/web"},
	},
}

var fromPaths = []string{"src/main.ts", "packages/web/src/main.ts", "a.ts", "services/worker/worker/jobs.py", "services/worker/main.py", "pkg/x.py"}

func resolved(extractor domaincode.ImportExtractor, input string) any {
	statements := extractor.FindImports(core.UntrustedText(input))
	listed := make([]any, len(statements))
	for i, statement := range statements {
		listed[i] = jsonx.Object{{Key: "specifier", Value: statement.Specifier}, {Key: "line", Value: statement.Line}}
	}
	resolutions := make([]any, len(fromPaths))
	for i, from := range fromPaths {
		row := make([]any, len(statements))
		for j, statement := range statements {
			switch resolution := extractor.Resolve(statement, from, project); resolution.Kind {
			case domaincode.ResolvedFile:
				row[j] = jsonx.Object{{Key: "kind", Value: "file"}, {Key: "path", Value: resolution.Path}}
			case domaincode.ResolvedExternal:
				row[j] = jsonx.Object{{Key: "kind", Value: "external"}}
			default:
				row[j] = jsonx.Object{{Key: "kind", Value: "unresolved"}}
			}
		}
		resolutions[i] = row
	}
	return jsonx.Object{{Key: "statements", Value: listed}, {Key: "resolutions", Value: resolutions}}
}

func TestEcmascriptImportsEqualTheReference(t *testing.T) {
	paritytest.Check(t, "domains.json", "ecmascript", func(input string) any { return resolved(EcmascriptImports{}, input) })
}

func TestPythonImportsEqualTheReference(t *testing.T) {
	paritytest.Check(t, "domains.json", "python", func(input string) any { return resolved(PythonImports{}, input) })
}

func manifestJSON(info domaincode.ManifestInfo, ok bool) any {
	if !ok {
		return nil
	}
	out := jsonx.Object{{Key: "name", Value: info.Name}}
	if info.NameLine != 0 {
		out = append(out, jsonx.Member{Key: "nameLine", Value: info.NameLine})
	}
	if info.Entry != "" {
		out = append(out, jsonx.Member{Key: "entry", Value: info.Entry})
	}
	dependencies := make([]any, len(info.Dependencies))
	for i, dependency := range info.Dependencies {
		object := jsonx.Object{{Key: "name", Value: dependency.Name}}
		if dependency.Line != 0 {
			object = append(object, jsonx.Member{Key: "line", Value: dependency.Line})
		}
		dependencies[i] = object
	}
	return append(out, jsonx.Member{Key: "dependencies", Value: dependencies})
}

func TestManifestReadersEqualTheReference(t *testing.T) {
	paritytest.Check(t, "domains.json", "npm", func(input string) any {
		// The input is members of a manifest; the braces go around them.
		return manifestJSON(NpmManifest{}.Read(core.UntrustedText("{\n  " + input + "\n}")))
	})
	paritytest.Check(t, "domains.json", "pyproject", func(input string) any {
		// Most inputs would name no project without a table to name it in.
		return manifestJSON(PythonManifest{}.Read(core.UntrustedText("[project]\n" + input)))
	})
}
