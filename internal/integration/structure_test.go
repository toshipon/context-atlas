package integration

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// A toy manifest format and a toy language, so that the layer is tested without any real one:
// `manifest.pkg` holds `name X`, `entry F` and `dep Y` lines; a `.src` file holds `use <path>`,
// `ext` (something outside the project) and `bad` (meant to be inside, not found) lines.
type toyManifest struct{}

func (toyManifest) ReaderID() string           { return "toy-manifest" }
func (toyManifest) AppliesTo(path string) bool { return strings.HasSuffix(path, "manifest.pkg") }
func (toyManifest) Read(content core.UntrustedText) (domaincode.ManifestInfo, bool) {
	var info domaincode.ManifestInfo
	for position, line := range strings.Split(string(content), "\n") {
		kind, value, _ := strings.Cut(line, " ")
		switch kind {
		case "name":
			info.Name, info.NameLine = value, position+1
		case "entry":
			info.Entry = value
		case "description":
			info.Description, info.DescriptionLine = value, position+1
		case "dep":
			info.Dependencies = append(info.Dependencies, domaincode.Dependency{Name: value, Line: position + 1})
		case "panic":
			panic("the reader failed on " + value)
		}
	}
	return info, info.Name != ""
}

type toyLanguage struct {
	id, extension string
	// What the extractor was told about the project, the last time it resolved something.
	seen *[]string
}

func (l toyLanguage) ExtractorID() string        { return l.id }
func (l toyLanguage) AppliesTo(path string) bool { return strings.HasSuffix(path, l.extension) }
func (l toyLanguage) FindImports(content core.UntrustedText) []domaincode.ImportStatement {
	var statements []domaincode.ImportStatement
	for position, line := range strings.Split(string(content), "\n") {
		if line == "panic" {
			panic("the extractor failed")
		}
		if line != "" {
			statements = append(statements, domaincode.ImportStatement{Specifier: line, Line: position + 1})
		}
	}
	return statements
}
func (l toyLanguage) Resolve(statement domaincode.ImportStatement, _ string, project domaincode.ProjectView) domaincode.ImportResolution {
	if l.seen != nil {
		*l.seen = nil
		for _, pkg := range project.Packages {
			*l.seen = append(*l.seen, pkg.Name+"@"+pkg.Directory+">"+pkg.Entry)
		}
	}
	if path, ok := strings.CutPrefix(statement.Specifier, "use "); ok {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedFile, Path: path}
	}
	if path, ok := strings.CutPrefix(statement.Specifier, "dir "); ok {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedDirectory, Path: path}
	}
	if statement.Specifier == "ext" {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedExternal}
	}
	return domaincode.ImportResolution{Kind: domaincode.Unresolved}
}

func indexStructure(t *testing.T, options domaincode.Options, mediaTypes map[string]string, files ...string) *core.Index {
	t.Helper()
	domain, linker := domaincode.New(options)
	adapter := &mediaAdapter{memsource.Adapter{SourceID: "src:repo", Files: map[string]string{}}, mediaTypes}
	for i := 0; i+1 < len(files); i += 2 {
		adapter.Files[files[i]] = files[i+1]
	}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: core.Source{ID: "src:repo", Adapter: "memory", Description: "Test source", Availability: "available"}, Adapter: adapter}},
		Domains: []core.DomainAdapter{domain},
		Linkers: []pipeline.Linker{linker},
		Now:     now,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	if len(report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", report.Diagnostics)
	}
	return index
}

// mediaAdapter lists some of its paths as something other than files of the tree.
type mediaAdapter struct {
	memsource.Adapter
	mediaTypes map[string]string
}

func (a *mediaAdapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	return a.Adapter.Discover(ctx, func(item core.SourceItem) bool {
		item.MediaType = a.mediaTypes[item.Locator.Path]
		return yield(item)
	})
}

func cited(index *core.Index, evidenceIDs []string) string {
	var out []string
	for _, id := range evidenceIDs {
		for _, evidence := range index.Evidence {
			if evidence.ID != id {
				continue
			}
			locator := evidence.Locator.Path
			if lines := evidence.Locator.Lines; lines != nil {
				locator += ":" + number(lines.Start)
			}
			out = append(out, locator)
		}
	}
	return strings.Join(out, ",")
}

func edgesWith(index *core.Index, kind string) []string {
	out := []string{}
	for _, edge := range index.Relationships {
		if edge.Type == kind {
			out = append(out, edge.From+" -> "+edge.To+" ["+cited(index, edge.EvidenceIDs)+"]")
		}
	}
	sort.Strings(out)
	return out
}

func unknowns(index *core.Index) []string {
	out := []string{}
	for _, claim := range index.Claims {
		if claim.Status == core.Unknown {
			out = append(out, claim.ID+": "+claim.Statement)
		}
	}
	sort.Strings(out)
	return out
}

func TestCodeStructureFilesAndDirectories(t *testing.T) {
	if !core.Valid(core.DomainDefinitionSchema, domaincode.Definition().JSON()) {
		t.Error("the definition is not valid")
	}
	index := indexStructure(t, domaincode.Options{}, map[string]string{"message": "text/x-message"},
		"README.md", "# hi", "src/app/main.x", "m", "src/app/util.x", "u", "src/lib.x", "l", "my docs/a b.txt", "x", "message", "not a file")

	same(t, "every file and every directory above it, up to the root", entityKeys(index.Entities, nil), []string{
		"code:directory dir:.", "code:directory dir:my_docs@" + keyHash(t, index, "dir:my_docs@"), "code:directory dir:src", "code:directory dir:src/app",
		"code:file file:README.md", "code:file file:my_docs/a_b.txt@" + keyHash(t, index, "file:my_docs/a_b.txt@"),
		"code:file file:src/app/main.x", "code:file file:src/app/util.x", "code:file file:src/lib.x",
	})
	partOf := strings.Join(edgesWith(index, "part_of"), "\n")
	for _, want := range []string{
		"file:src/app/main.x -> dir:src/app [src/app/main.x]", "file:README.md -> dir:. [README.md]",
		// A directory is backed by the first file under it.
		"dir:src/app -> dir:src [src/app/main.x]", "dir:src -> dir:. [src/app/main.x]",
	} {
		if !strings.Contains(partOf, want) {
			t.Errorf("missing edge %s in\n%s", want, partOf)
		}
	}
	for _, entity := range index.Entities {
		switch entity.ID {
		case "file:src/lib.x":
			if entity.Name != "src/lib.x" || entity.Description != "File src/lib.x." || cited(index, entity.EvidenceIDs) != "src/lib.x" {
				t.Errorf("a file: %+v", entity)
			}
		case "dir:.":
			if entity.Name != "." || entity.Description != "Root directory of the source." || cited(index, entity.EvidenceIDs) != "README.md" {
				t.Errorf("the root: %+v, backed by %s", entity, cited(index, entity.EvidenceIDs))
			}
		case "dir:src/app":
			if entity.Description != "Directory src/app." || cited(index, entity.EvidenceIDs) != "src/app/main.x" {
				t.Errorf("a directory: %+v", entity)
			}
		}
		if !core.Valid(core.IDSchema, entity.ID) {
			t.Errorf("%q is not a valid ID", entity.ID)
		}
	}
}

// keyHash returns the fingerprint of the ID that starts with a prefix.
func keyHash(t *testing.T, index *core.Index, prefix string) string {
	t.Helper()
	for _, entity := range index.Entities {
		if rest, ok := strings.CutPrefix(entity.ID, prefix); ok && len(rest) == 16 {
			return rest
		}
	}
	t.Fatalf("no ID starts with %s", prefix)
	return ""
}

func TestCodeStructurePackages(t *testing.T) {
	files := []string{
		"manifest.pkg", "name root\ndep web\ndep outside\n",
		"packages/web/manifest.pkg", "name web\nentry main.x\ndep Shared_Lib\ndep shared-lib\n",
		"packages/shared/manifest.pkg", "version 1\nname shared.lib\n",
		"packages/broken/manifest.pkg", "panic here\n",
		"packages/nameless/manifest.pkg", "dep web\n",
		"packages/web/main.x", "m",
	}
	index := indexStructure(t, domaincode.Options{ManifestReaders: []domaincode.ManifestReader{toyManifest{}}}, nil, files...)
	packages := entityKeys(index.Entities, func(entity *core.Entity) bool { return entity.Type == "code:package" })
	same(t, "packages come from manifests a registered reader understands", packages, []string{"code:package package:root", "code:package package:shared.lib", "code:package package:web"})
	for _, entity := range index.Entities {
		if entity.ID == "package:shared.lib" && (entity.Description != "Package declared by packages/shared/manifest.pkg." || cited(index, entity.EvidenceIDs) != "packages/shared/manifest.pkg:2") {
			t.Errorf("a package cites the line that names it: %+v, %s", entity, cited(index, entity.EvidenceIDs))
		}
	}
	partOf := strings.Join(edgesWith(index, "part_of"), "\n")
	for _, want := range []string{"dir:packages/web -> package:web [packages/web/manifest.pkg:1]", "dir:. -> package:root [manifest.pkg:1]"} {
		if !strings.Contains(partOf, want) {
			t.Errorf("a package owns the directory its manifest is in: missing %s", want)
		}
	}
	// Only dependencies on packages of the project, by name or by the name most ecosystems
	// take for the same, each citing the lines that declare it.
	same(t, "dependencies", edgesWith(index, "depends_on"), []string{
		"package:root -> package:web [manifest.pkg:2]",
		"package:web -> package:shared.lib [packages/web/manifest.pkg:3,packages/web/manifest.pkg:4]",
	})

	without := indexStructure(t, domaincode.Options{}, nil, files...)
	if got := entityKeys(without.Entities, func(entity *core.Entity) bool { return entity.Type == "code:package" }); len(got) != 0 {
		t.Errorf("packages without a reader: %v", got)
	}
}

func TestCodeStructureImports(t *testing.T) {
	files := []string{
		"a.src", "use b.src\next\nuse b.src\nuse a.src\nbad\nuse missing.src\n",
		"b.src", "",
		"c.other", "use a.src",
		"d.src", "panic",
		"manifest.pkg", "name root\nentry a.src\n",
	}
	none := indexStructure(t, domaincode.Options{}, nil, files...)
	if len(edgesWith(none, "code:imports")) != 0 || len(unknowns(none)) != 5 {
		t.Errorf("with no extractor every file is reported as not analysed: %v", unknowns(none))
	}
	if !strings.Contains(unknowns(none)[0], "The imports of a.src were not analysed: no import extractor covers it.") {
		t.Errorf("the gap: %s", unknowns(none)[0])
	}

	var seen []string
	language := toyLanguage{id: "toy-imports", extension: ".src", seen: &seen}
	shadowed := toyLanguage{id: "never-used", extension: ".src"}
	index := indexStructure(t, domaincode.Options{
		ManifestReaders:  []domaincode.ManifestReader{toyManifest{}},
		ImportExtractors: []domaincode.ImportExtractor{language, shadowed},
	}, nil, files...)
	// An edge cites each statement when a file imports another more than once. An import of
	// the file itself, and of something outside the project, is no edge.
	same(t, "imports", edgesWith(index, "code:imports"), []string{"file:a.src -> file:b.src [a.src:1,a.src:3]"})
	for _, edge := range index.Relationships {
		if edge.Type == "code:imports" && edge.AssertedBy.ID != "toy-imports" {
			t.Errorf("the first extractor that applies was not the one used: %s", edge.AssertedBy.ID)
		}
	}
	same(t, "the gap is cleared for covered files only, and what could not be resolved is recorded", unknowns(index), []string{
		"claim:file:a.src/unresolved-imports: 2 imports of a.src could not be resolved to a file of the project: bad (line 5), use missing.src (line 6).",
		"claim:file:c.other/imports-not-analysed: The imports of c.other were not analysed: no import extractor covers it.",
		// An extractor that fails: the file keeps its gap.
		"claim:file:d.src/imports-not-analysed: The imports of d.src were not analysed: its import extractor could not read it.",
		"claim:file:manifest.pkg/imports-not-analysed: The imports of manifest.pkg were not analysed: no import extractor covers it.",
	})
	same(t, "an extractor is given the packages of the project to resolve against", seen, []string{"root@>a.src"})
}

// A language whose unit of import is a directory (a package of files) resolves to the directory,
// and the edge leads from the file to the directory's entity.
func TestCodeStructureImportsOfADirectory(t *testing.T) {
	language := toyLanguage{id: "toy-imports", extension: ".src"}
	index := indexStructure(t, domaincode.Options{ImportExtractors: []domaincode.ImportExtractor{language}}, nil,
		"cmd/main.src", "dir lib/store\ndir lib/store\ndir \ndir lib/missing\ndir cmd\n",
		"lib/store/store.src", "",
		"lib/store/store_test.src", "dir lib/store\n",
	)
	same(t, "imports of directories", edgesWith(index, "code:imports"), []string{
		// The root of the source is the empty path, as in every other resolution.
		"file:cmd/main.src -> dir:. [cmd/main.src:3]",
		// A file may import the directory it is in: in some languages a test of a package is
		// a package of its own in the same directory.
		"file:cmd/main.src -> dir:cmd [cmd/main.src:5]",
		"file:cmd/main.src -> dir:lib/store [cmd/main.src:1,cmd/main.src:2]",
		"file:lib/store/store_test.src -> dir:lib/store [lib/store/store_test.src:1]",
	})
	same(t, "a directory with no indexed file under it is not resolved", unknowns(index), []string{
		"claim:file:cmd/main.src/unresolved-imports: 1 import of cmd/main.src could not be resolved to a file of the project: dir lib/missing (line 4).",
	})
}

// indexWithDocuments indexes files with the documentation domain and the code structure, as
// the command line wires them: the README's project is extracted before the linker runs.
func indexWithDocuments(t *testing.T, files ...string) *core.Index {
	t.Helper()
	domain, linker := domaincode.New(domaincode.Options{ManifestReaders: []domaincode.ManifestReader{toyManifest{}}})
	adapter := &memsource.Adapter{SourceID: "src:repo", Files: map[string]string{}}
	for i := 0; i+1 < len(files); i += 2 {
		adapter.Files[files[i]] = files[i+1]
	}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: core.Source{ID: "src:repo", Adapter: "memory", Description: "Test source", Availability: "available"}, Adapter: adapter}},
		Domains: []core.DomainAdapter{domaindocs.Domain(), domain},
		Linkers: []pipeline.Linker{linker},
		Now:     now,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	if len(report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", report.Diagnostics)
	}
	return index
}

func entitiesOfType(index *core.Index, kind string) []string {
	out := []string{}
	for _, entity := range index.Entities {
		if entity.Type == kind {
			out = append(out, entity.ID+" "+entity.Status+" "+jsonx.Number(entity.Confidence)+" ["+cited(index, entity.EvidenceIDs)+"] "+entity.Name+": "+entity.Description)
		}
	}
	sort.Strings(out)
	return out
}

// The package a manifest at the root of the source declares is part of the project the README
// there names. That the two are one project is an inference: neither file says so.
func TestCodeStructureThePackagesOfTheProject(t *testing.T) {
	index := indexWithDocuments(t,
		"README.md", "# Toy\n\nA toy project.\n",
		"manifest.pkg", "name root\ndescription The root package\n",
		"sub/manifest.pkg", "name sub\n",
	)
	same(t, "the project of the README", entitiesOfType(index, "project"), []string{"project:toy confirmed_fact 1 [README.md:1] Toy: A toy project."})
	same(t, "a manifest's description describes its package, and is cited", entitiesOfType(index, "code:package"), []string{
		"package:root confirmed_fact 1 [manifest.pkg:1,manifest.pkg:2] root: The root package",
		"package:sub confirmed_fact 1 [sub/manifest.pkg:1] sub: Package declared by sub/manifest.pkg.",
	})
	var parts []string
	for _, edge := range index.Relationships {
		if edge.Type == "part_of" && strings.HasPrefix(edge.To, "project:") {
			parts = append(parts, edge.From+" -> "+edge.To+" "+edge.Status+" ["+cited(index, edge.EvidenceIDs)+"]")
		}
	}
	same(t, "only the package at the root is part of the project", parts, []string{"package:root -> project:toy inference [manifest.pkg:1,README.md:1]"})
}

// Without a README that names it, the package at the root names the project, as an inference.
func TestCodeStructureAProjectNamedByItsManifest(t *testing.T) {
	index := indexWithDocuments(t, "manifest.pkg", "name root\ndescription The root package\n", "lib/manifest.pkg", "name lib\n")
	same(t, "the project of the root manifest", entitiesOfType(index, "project"), []string{
		"project:root inference 0.8 [manifest.pkg:1,manifest.pkg:2] root: The root package",
	})
	same(t, "and its package is part of it", edgesWith(index, "part_of")[0:1], []string{"dir:. -> package:root [manifest.pkg:1]"})
	found := false
	for _, edge := range index.Relationships {
		found = found || (edge.Type == "part_of" && edge.From == "package:root" && edge.To == "project:root")
	}
	if !found {
		t.Error("the package at the root is not part of the project it names")
	}
	if projects := entitiesOfType(indexWithDocuments(t, "lib/manifest.pkg", "name lib\n", "README.md", "No title.\n"), "project"); len(projects) != 0 {
		t.Errorf("a manifest below the root names no project, nor does a README without a title: %v", projects)
	}
	if projects := entitiesOfType(indexWithDocuments(t, "manifest.pkg", "name root\n"), "project"); len(projects) != 1 || !strings.HasSuffix(projects[0], "root: Project whose manifest at the root is manifest.pkg.") {
		t.Errorf("a manifest with no description: %v", projects)
	}
}
