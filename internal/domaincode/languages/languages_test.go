package languages

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
)

func dependencies(info domaincode.ManifestInfo) string {
	var out []string
	for _, dependency := range info.Dependencies {
		out = append(out, fmt.Sprintf("%s:%d", dependency.Name, dependency.Line))
	}
	return strings.Join(out, " ")
}

func TestNpmManifestReader(t *testing.T) {
	reader := NpmManifest{}
	for path, want := range map[string]bool{"package.json": true, "packages/web/package.json": true, "package.json5": false, "my-package.json": false, "package.json/x": false} {
		if reader.AppliesTo(path) != want {
			t.Errorf("%s: applies = %v", path, !want)
		}
	}
	info, ok := reader.Read(core.UntrustedText(`{
  "name": "@inventory/web",
  "main": "./dist/index.js",
  "exports": { ".": { "import": "./src/main.ts" } },
  "dependencies": {
    "@inventory/shared": "workspace:*",
    "zod": "^4.0.0"
  },
  "devDependencies": { "vitest": "^5", "zod": "^4.0.0" }
}`))
	if !ok || info.Name != "@inventory/web" || info.NameLine != 2 || info.Entry != "src/main.ts" || dependencies(info) != "@inventory/shared:6 zod:7 vitest:9" {
		t.Errorf("name, entry and every declared dependency with its line: %+v", info)
	}
	for manifest, want := range map[string]string{
		`{"name":"a","main":"index.js"}`:                       "index.js",
		`{"name":"a","exports":"./lib/a.js"}`:                  "lib/a.js",
		`{"name":"a","exports":{"default":"./d.js"}}`:          "d.js",
		`{"name":"a","main":"../outside.js"}`:                  "",
		`{"name":"a","main":"/etc/passwd"}`:                    "",
		`{"name":"a","exports":{".":{"import":"../../x.js"}}}`: "",
		`{"name":"a"}`: "",
	} {
		if info, ok := reader.Read(core.UntrustedText(manifest)); !ok || info.Entry != want {
			t.Errorf("%s: entry %q, want %q", manifest, info.Entry, want)
		}
	}
	info, _ = reader.Read(core.UntrustedText("{\n  \"name\": \"kura\",\n  \"description\": \"Stock keeping\"\n}"))
	if info.Description != "Stock keeping" || info.DescriptionLine != 3 {
		t.Errorf("what the manifest says the package is, with its line: %+v", info)
	}
	for _, manifest := range []string{`{"name":"a","description":42}`, `{"name":"a","description":""}`, `{"name":"a"}`} {
		if info, _ := reader.Read(core.UntrustedText(manifest)); info.Description != "" || info.DescriptionLine != 0 {
			t.Errorf("%s describes nothing: %+v", manifest, info)
		}
	}
	for _, manifest := range []string{"not json", "[]", `{"version": "1.0.0"}`, `{"name": 42}`, `{"name": ""}`} {
		if _, ok := reader.Read(core.UntrustedText(manifest)); ok {
			t.Errorf("%s is read as a manifest", manifest)
		}
	}
}

func TestPythonManifestReader(t *testing.T) {
	reader := PythonManifest{}
	if !reader.AppliesTo("pyproject.toml") || !reader.AppliesTo("services/worker/pyproject.toml") || reader.AppliesTo("setup.py") {
		t.Error("applies to pyproject.toml files")
	}
	info, ok := reader.Read("[build-system]\nrequires = [\"hatchling\"]\n\n[project]\nname = \"worker\"\nversion = \"0.1.0\"\ndependencies = [\n  \"requests>=2 ; python_version > '3'\",\n  \"inventory-shared\",\n]\n")
	if !ok || info.Name != "worker" || info.NameLine != 5 || dependencies(info) != "requests:8 inventory-shared:9" {
		t.Errorf("the project table: %+v", info)
	}
	// It is not a TOML parser: a bracket on a line ends the list there, as it did in the
	// reference. What follows is not read, and nothing is invented in its place.
	info, _ = reader.Read("[project]\nname = \"w\"\ndependencies = [\n  \"requests[socks]>=2\",\n  \"after\",\n]\n")
	if dependencies(info) != "requests:4" {
		t.Errorf("a list with a bracket inside: %+v", info)
	}
	info, _ = reader.Read("[project]\nname = 'one-line'\ndependencies = [\"a>=1\", 'b']\n")
	if info.Name != "one-line" || dependencies(info) != "a:3 b:3" {
		t.Errorf("dependencies written on one line: %+v", info)
	}
	info, _ = reader.Read("[tool.poetry]\nname = \"poet\"\n\n[tool.poetry.dependencies]\npython = \"^3.12\"\nhttpx = \"^0.27\"\nlocal_pkg = { path = \"../shared\" }\n")
	if info.Name != "poet" || info.NameLine != 2 || dependencies(info) != "httpx:6 local_pkg:7" {
		t.Errorf("the Poetry tables: %+v", info)
	}
	for _, manifest := range []string{"", "[tool.black]\nline-length = 100\n", "[project]\nversion = \"1\"\n"} {
		if _, ok := reader.Read(core.UntrustedText(manifest)); ok {
			t.Errorf("%q is read as a manifest", manifest)
		}
	}
}

func imports(extractor domaincode.ImportExtractor, content string) string {
	var out []string
	for _, statement := range extractor.FindImports(core.UntrustedText(content)) {
		out = append(out, fmt.Sprintf("%d %s", statement.Line, statement.Specifier))
	}
	return strings.Join(out, " | ")
}

func resolution(extractor domaincode.ImportExtractor, specifier, from string, view domaincode.ProjectView) string {
	switch result := extractor.Resolve(domaincode.ImportStatement{Specifier: specifier, Line: 1}, from, view); result.Kind {
	case domaincode.ResolvedFile:
		return result.Path
	case domaincode.ResolvedExternal:
		return "external"
	}
	return "unresolved"
}

func TestEcmascriptImports(t *testing.T) {
	extractor := EcmascriptImports{}
	for path, want := range map[string]bool{"a.ts": true, "a.tsx": true, "a.mjs": true, "a.cjs": true, "a.jsx": true, "a.d.ts": true, "a.py": false, "a.json": false, "ts": false} {
		if extractor.AppliesTo(path) != want {
			t.Errorf("%s: applies = %v", path, !want)
		}
	}
	found := imports(extractor, strings.Join([]string{
		"import a from './a';",
		"import type { T } from \"./types\";",
		"import './side-effect';",
		"export * from './all';",
		"export { x as y } from '../up';",
		"const lazy = await import('./lazy');",
		"const old = require('./old');",
		"import {",
		"  one,",
		"  two,",
		"} from './multi';",
	}, "\n"))
	if want := "1 ./a | 2 ./types | 3 ./side-effect | 4 ./all | 5 ../up | 6 ./lazy | 7 ./old | 11 ./multi"; found != want {
		t.Errorf("static, type-only, side-effect, re-export, dynamic and require imports:\n got %s\nwant %s", found, want)
	}
	notImports := strings.Join([]string{
		"// import a from './commented';",
		"/* import b from './block';",
		"   import c from './block2'; */",
		"const s = \"import d from './string'\";",
		"const t = `import e from './template'`;",
		"obj.require('./method');",
		"myimport('./suffix');",
		"$require('./dollar');",
		"import real from './real';",
	}, "\n")
	if got := imports(extractor, notImports); got != "9 ./real" {
		t.Errorf("comments, strings and template text are taken for imports: %s", got)
	}

	for specifier, want := range map[string]string{
		// Relative: the file, the source of a compiled name, an index.
		"./a":           "src/a.ts",
		"./a.js":        "src/a.ts",
		"./b.js":        "src/b.js",
		"./dir":         "src/dir/index.tsx",
		"../root":       "root.mjs",
		"./types":       "src/types.d.ts",
		"./data":        "src/data.json",
		"./missing":     "unresolved",
		"../../outside": "unresolved",
		".":             "src/index.ts",
		// A package of the project, by its entry, a path inside it, or an index.
		"@inventory/shared":          "packages/shared/src/index.ts",
		"@inventory/shared/validate": "packages/shared/validate.ts",
		"@inventory/shared/nothing":  "unresolved",
		"plain":                      "packages/plain/index.js",
		// Outside the project.
		"react":                        "external",
		"node:fs":                      "external",
		"@types/x":                     "external",
		"https://example.invalid/x.js": "external",
		// An alias or a root-relative path: only the build configuration can locate it.
		"@/components/button": "unresolved",
		"~/lib/util":          "unresolved",
		"#internal/thing":     "unresolved",
		"/abs/path":           "unresolved",
	} {
		view := domaincode.ProjectView{
			HasFile: func(path string) bool {
				return map[string]bool{
					"src/a.ts": true, "src/b.js": true, "src/dir/index.tsx": true, "root.mjs": true, "src/types.d.ts": true, "src/data.json": true,
					"src/index.ts": true, "packages/shared/src/index.ts": true, "packages/shared/validate.ts": true, "packages/plain/index.js": true,
				}[path]
			},
			Packages: []domaincode.ProjectPackage{
				{Name: "@inventory/shared", Directory: "packages/shared", Entry: "src/index.ts"},
				{Name: "plain", Directory: "packages/plain"},
			},
		}
		if got := resolution(extractor, specifier, "src/main.ts", view); got != want {
			t.Errorf("%s resolves to %s, want %s", specifier, got, want)
		}
	}
}

func TestPythonImports(t *testing.T) {
	extractor := PythonImports{}
	if !extractor.AppliesTo("a.py") || !extractor.AppliesTo("stubs/a.pyi") || extractor.AppliesTo("a.pyc") || extractor.AppliesTo("py") {
		t.Error("applies to Python files")
	}
	found := imports(extractor, strings.Join([]string{
		"import os, sys as system",
		"import a.b.c",
		"from . import sibling",
		"from .pkg import name, other as o",
		"from worker.util import (",
		"    helper,",
		"    other,",
		")",
		"import late; from x import y",
		"from long import \\",
		"    wrapped",
		"    from indented import thing",
	}, "\n"))
	want := "1 import os | 1 import sys | 2 import a.b.c | 3 from . import sibling | 4 from .pkg import name | 4 from .pkg import other | " +
		"5 from worker.util import helper | 5 from worker.util import other | 9 import late | 9 from x import y | 10 from long import wrapped | 12 from indented import thing"
	if found != want {
		t.Errorf("import and from-import statements, one per module or name:\n got %s\nwant %s", found, want)
	}
	notImports := "# import commented\n\"\"\"\nimport in_docstring\n\"\"\"\ntext = 'import in_string'\nimport real\n"
	if got := imports(extractor, notImports); got != "6 import real" {
		t.Errorf("comments and strings are taken for imports: %s", got)
	}

	view := domaincode.ProjectView{HasFile: func(path string) bool {
		return map[string]bool{
			"services/worker/worker/__init__.py": true, "services/worker/worker/jobs.py": true, "services/worker/worker/util.py": true,
			"services/worker/worker/sub/__init__.py": true, "services/worker/worker/sub/deep.py": true, "services/worker/main.py": true, "lib.pyi": true,
		}[path]
	}}
	for specifier, want := range map[string]string{
		// Relative to the package of the importing file.
		"from . import util":       "services/worker/worker/util.py",
		"from . import missing":    "services/worker/worker/__init__.py",
		"from .util import helper": "services/worker/worker/util.py",
		"from .sub import deep":    "services/worker/worker/sub/deep.py",
		"from .sub import *":       "services/worker/worker/sub/__init__.py",
		"from .. import main":      "services/worker/main.py",
		"from .nothing import x":   "unresolved",
		"from ..... import x":      "unresolved",
		// Absolute: looked for under each directory above the importing file.
		"import worker.util":            "services/worker/worker/util.py",
		"from worker import jobs":       "services/worker/worker/jobs.py",
		"from worker.sub.deep import f": "services/worker/worker/sub/deep.py",
		"import lib":                    "lib.pyi",
		// Ours and missing, or not ours.
		"import worker.gone":       "unresolved",
		"import os":                "external",
		"from requests import get": "external",
		"not a statement":          "unresolved",
	} {
		if got := resolution(extractor, specifier, "services/worker/worker/jobs.py", view); got != want {
			t.Errorf("%q resolves to %s, want %s", specifier, got, want)
		}
	}
}

// Files built to be slow. Each of these takes a moment; none may take much longer.
func TestFilesBuiltToBeSlow(t *testing.T) {
	within := func(name string, limit time.Duration, run func()) {
		started := time.Now()
		run()
		if elapsed := time.Since(started); elapsed > limit {
			t.Errorf("%s took %s", name, elapsed)
		}
	}
	within("ECMAScript: many statements that never reach a specifier", 5*time.Second, func() {
		EcmascriptImports{}.FindImports(core.UntrustedText(strings.Repeat("import { a, b, c } fro\n", 40_000)))
		EcmascriptImports{}.FindImports(core.UntrustedText("import {" + strings.Repeat(" a,", 300_000)))
		EcmascriptImports{}.FindImports(core.UntrustedText(strings.Repeat("import {\n", 50_000)))
	})
	within("ECMAScript: many imports, each needing its line number", 5*time.Second, func() {
		var source strings.Builder
		for n := 0; n < 50_000; n++ {
			fmt.Fprintf(&source, "import x%d from './m%d';\n", n, n)
		}
		if found := (EcmascriptImports{}).FindImports(core.UntrustedText(source.String())); len(found) != 2000 || found[1999].Line != 2000 {
			t.Errorf("%d statements", len(found))
		}
	})
	within("an import list longer than its bound is no statement", time.Second, func() {
		long := "import {" + strings.Repeat("a,", 3000) + "} from './big';\nimport ok from './ok';\n"
		if got := imports(EcmascriptImports{}, long); got != "2 ./ok" {
			t.Errorf("got %.80s", got)
		}
		fits := "import {" + strings.Repeat("a,", 2400) + "} from './fits';\n"
		if got := imports(EcmascriptImports{}, fits); got != "1 ./fits" {
			t.Errorf("got %.80s", got)
		}
	})
	within("Python: a parenthesis that is never closed", 5*time.Second, func() {
		PythonImports{}.FindImports(core.UntrustedText(strings.Repeat("from a import (\n", 100_000)))
	})
	within("Python: many statements", 5*time.Second, func() {
		if found := (PythonImports{}).FindImports(core.UntrustedText(strings.Repeat("import a, b, c\n", 100_000))); len(found) != 2000 {
			t.Errorf("%d statements", len(found))
		}
	})
}
