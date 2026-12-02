// Package domaincode reads the structure of a code base without knowing what it is written in:
// directories, files, packages and which file imports which. Everything specific to a manifest
// format or to a language is supplied from outside as a reader or an extractor (ADR 0007). This
// package names none of them, and an architecture test keeps it that way; they are in the
// languages package beneath it.
package domaincode

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// Dependency is one dependency a manifest declares.
type Dependency struct {
	Name string
	// 1-based line that declares it; zero when the reader cannot tell.
	Line int
}

// ManifestInfo is what a manifest says about the package it declares.
type ManifestInfo struct {
	Name string
	// 1-based line that states the name; zero when the reader cannot tell.
	NameLine int
	// The file an import of the package itself resolves to, relative to the manifest; empty
	// when the manifest names none.
	Entry string
	// Every dependency the manifest declares, inside the project or not.
	Dependencies []Dependency
	// What the manifest says the package is, in its own words; empty when it says nothing.
	Description string
	// 1-based line that states the description; zero when the reader cannot tell.
	DescriptionLine int
}

// ManifestReader reads one manifest format.
type ManifestReader interface {
	ReaderID() string
	AppliesTo(path string) bool
	// Read returns false when the text is not a manifest this reader understands.
	Read(content core.UntrustedText) (ManifestInfo, bool)
}

// ImportStatement is one import, as an extractor found it.
type ImportStatement struct {
	// What the statement names, as written.
	Specifier string
	// 1-based line of the statement.
	Line int
}

// ProjectPackage is a package of the project.
type ProjectPackage struct {
	Name string
	// The directory of its manifest; empty for the root of the source.
	Directory string
	// Empty when its manifest names none.
	Entry string
	// The reader of its manifest, so that a language can tell its own manifests from others.
	Reader string
}

// ProjectView is what an import extractor may know about the project when it resolves a
// statement.
type ProjectView struct {
	HasFile  func(path string) bool
	Packages []ProjectPackage
}

// What an import resolves to.
const (
	// A file of the project.
	ResolvedFile = iota
	// Something outside the project: a standard library, an installed dependency.
	ResolvedExternal
	// Meant to be in the project, and not found.
	Unresolved
	// A directory of the project, for a language whose unit of import is a package of the
	// files in one directory. The root of the source is the empty path.
	ResolvedDirectory
)

// ImportResolution is where an import leads.
type ImportResolution struct {
	Kind int
	// Set when Kind is ResolvedFile or ResolvedDirectory.
	Path string
}

// ImportExtractor is import analysis for one language. How it finds statements is its own
// business. The layer turns what it returns into edges and evidence, so every language yields
// the same records.
type ImportExtractor interface {
	ExtractorID() string
	AppliesTo(path string) bool
	FindImports(content core.UntrustedText) []ImportStatement
	Resolve(statement ImportStatement, fromPath string, project ProjectView) ImportResolution
}

// DirectoryDescriber reads what a file says its directory is for (ADR 0065): the first
// sentence, and the lines from where it begins to where it ends; the last result is false when
// the file says nothing of it. Of the files of a directory that say something, the one of the
// lowest rank is taken. From is where the sentence comes from, as its claim names it.
type DirectoryDescriber interface {
	AppliesTo(path string) bool
	Describe(content core.UntrustedText) (text string, start, end int, ok bool)
	Rank(path string) int
	From() string
}

// FileDescriber reads what a file says of itself and what it declares (ADR 0081). About is the
// first sentence of the file's first comment, the lines from where it begins to where it ends,
// and where it comes from as its claim names it; the last result is false when the file says
// nothing of itself. Declares are the names other code can use, in the order of the file.
type FileDescriber interface {
	AppliesTo(path string) bool
	About(content core.UntrustedText) (text string, start, end int, from string, ok bool)
	Declares(content core.UntrustedText) []Declared
}

// Declared is a name a file declares, and the line it is declared on.
type Declared struct {
	Name string
	Line int
}

// Constant is a named value a file declares, the source text of its value and its line (ADR 0175).
type Constant struct {
	Name, Value string
	Line        int
}

// ConstantReader finds the constants of the files of a language: the values a reader looks up
// by name, such as how long something waits.
type ConstantReader interface {
	AppliesTo(path string) bool
	Constants(content core.UntrustedText) []Constant
}

// Options says which manifest formats and languages a code structure understands.
type Options struct {
	ManifestReaders  []ManifestReader
	ImportExtractors []ImportExtractor
	Describers       []DirectoryDescriber
	FileDescribers   []FileDescriber
	ConstantReaders  []ConstantReader
}

// Definition is the vocabulary of the code structure domain.
func Definition() *core.DomainDefinition {
	return &core.DomainDefinition{
		ID:          "code",
		Version:     "0.1.0",
		Description: "The structure of a code base: directories, files, packages and imports",
		EntityTypes: []core.EntityTypeDefinition{
			{
				Name: "code:directory", Description: "A directory of the source tree",
				Visualization: &core.VisualizationHint{Group: "Structure", Shape: "round-rectangle", Color: "#8c8c8c"},
			},
			{
				Name: "code:file", Description: "A file of the source tree",
				Visualization: &core.VisualizationHint{Group: "Structure", Shape: "rectangle", Color: "#4c78a8"},
			},
			{
				Name: "code:package", Extends: "component", Description: "A package declared by a manifest file",
				Visualization: &core.VisualizationHint{Group: "Packages", Shape: "hexagon", Color: "#f58518"},
			},
		},
		RelationshipTypes: []core.RelationshipTypeDefinition{
			{Name: "code:imports", Description: "A file imports another file, or the package in a directory, of the project"},
		},
	}
}

// TypesWithoutText are types that are located by a file without being what the file says: a
// directory is backed by the first file under it, a package by a line of its manifest. A
// linker that reads documents for references must not take them for the author of the text.
var TypesWithoutText = []string{"code:directory", "code:package"}

const (
	filesExtractorID     = "code-files"
	linkerID             = "code-structure"
	root                 = "."
	maxStatementsPerFile = 2000
	// The names of a file its claim lists, and how many of them it cites (ADR 0081).
	maxDeclaredNames    = 8
	citedNames          = 5
	maxEvidencePerEdge  = 5
	maxListedUnresolved = 5
)

func fileID(path string) string      { return "file:" + pipeline.RecordKey(path) }
func directoryID(path string) string { return "dir:" + pipeline.RecordKey(path) }
func packageID(name string) string   { return "package:" + pipeline.RecordKey(name) }

func parentOf(path string) string {
	if at := strings.LastIndexByte(path, '/'); at >= 0 {
		return path[:at]
	}
	return root
}

var separators = regexp.MustCompile(`[-_.]+`)

// normalized folds what most ecosystems fold: names that differ only in case or in `-`, `_`
// and `.` are one name.
func normalized(name string) string {
	return separators.ReplaceAllString(jstext.ToLower(name), "-")
}

// fileExtractor makes every file an entity, backed by its whole content. A source gives a
// media type only to what is not a file of its tree (a message, a ticket); those are not part
// of the structure.
type fileExtractor struct{}

func (fileExtractor) ExtractorID() string { return filesExtractorID }

func (fileExtractor) AppliesTo(item core.SourceItem) bool { return item.MediaType == "" }

func (fileExtractor) Extract(item core.SourceItem, content core.UntrustedText) (core.ExtractionResult, error) {
	path := item.Locator.Path
	records := pipeline.NewRecordBuilder(filesExtractorID, item, string(content))
	records.Entity(fileID(path), "code:file", pipeline.SafeText(path, 200), pipeline.SafeText("File "+path+".", 500), "",
		pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(nil, "")}})
	return records.Result(), nil
}

const constantsExtractorID = "code-constants"

// constantType is the type of a constant (ADR 0175).
var constantType = core.EntityTypeDefinition{
	Name: "code:constant", Description: "A named value a file declares, such as how long something waits",
	Visualization: &core.VisualizationHint{Group: "Structure", Shape: "ellipse", Color: "#72b7b2"},
}

// The most constants of one file the index keeps.
const maxConstantsPerFile = 200

// constantExtractor makes every constant a reader finds an entity of its file, with the value
// as a confirmed fact cited at its line (ADR 0175): "defaultAskTimeout is 120 in
// internal/cli/ask". The description holds the words of a name written in camel case, so
// that a search for "ask timeout" finds defaultAskTimeout.
type constantExtractor struct{ readers []ConstantReader }

func (constantExtractor) ExtractorID() string { return constantsExtractorID }

func (e constantExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == "" && slices.ContainsFunc(e.readers, func(reader ConstantReader) bool { return reader.AppliesTo(item.Locator.Path) })
}

func (e constantExtractor) Extract(item core.SourceItem, content core.UntrustedText) (core.ExtractionResult, error) {
	path := item.Locator.Path
	records := pipeline.NewRecordBuilder(constantsExtractorID, item, string(content))
	for _, reader := range e.readers {
		if !reader.AppliesTo(path) {
			continue
		}
		constants, ok := guarded(func() []Constant { return reader.Constants(content) })
		if !ok {
			continue
		}
		for _, constant := range constants[:min(len(constants), maxConstantsPerFile)] {
			id := ConstantID(path, constant.Name)
			evidence := records.Evidence(&core.Lines{Start: constant.Line, End: constant.Line}, "")
			asserted := pipeline.Asserted{Evidence: []core.Evidence{evidence}}
			name := pipeline.SafeText(constant.Name, 200)
			description := "Constant " + name + " of " + path + "."
			if words := wordsOfName(constant.Name); words != jstext.ToLower(constant.Name) {
				description = "Constant " + name + " (" + words + ") of " + path + "."
			}
			records.Entity(id, "code:constant", name, pipeline.SafeText(description, 500), "", asserted)
			records.Relationship("part_of", id, fileID(path), asserted)
			records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(name+" is "+constant.Value+" in "+path+".", 500), asserted)
		}
		break
	}
	return records.Result(), nil
}

// ConstantID is the ID of a constant of a file.
func ConstantID(path, name string) string { return "const:" + pipeline.RecordKey(path+"/"+name) }

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z]+)([A-Z][a-z])`)

// wordsOfName are the words of a name in camel case or with underscores, in lower case:
// defaultAskTimeout is "default ask timeout", HTTPTimeout "http timeout".
func wordsOfName(name string) string {
	spaced := camelBoundary.ReplaceAllString(name, "$1$3 $2$4")
	return jstext.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(spaced, "_", " ")), " "))
}

func cite(list []core.Evidence, evidence core.Evidence) []core.Evidence {
	for _, known := range list {
		if known.ID == evidence.ID {
			return list
		}
	}
	return append(list, evidence)
}

func capped(list []core.Evidence) []core.Evidence {
	if len(list) > maxEvidencePerEdge {
		return list[:maxEvidencePerEdge]
	}
	return list
}

type structureLinker struct {
	manifestReaders  []ManifestReader
	importExtractors []ImportExtractor
	describers       []DirectoryDescriber
	fileDescribers   []FileDescriber
}

// New builds the code structure domain: a per-file extractor, and a linker for what needs the
// whole project (directories, packages, imports).
//
// A file that no registered import extractor covers gets an `unknown` claim saying its imports
// were not analysed, so that "nothing imports this" is never read from "nobody looked".
func New(options Options) (core.DomainAdapter, pipeline.Linker) {
	definition, extractors := Definition(), []core.Extractor{fileExtractor{}}
	if len(options.ConstantReaders) > 0 {
		// A constant is a type of the vocabulary only where something reads constants.
		definition.EntityTypes = append(definition.EntityTypes, constantType)
		extractors = append(extractors, constantExtractor{readers: options.ConstantReaders})
	}
	return core.DomainAdapter{Definition: definition, Extractors: extractors},
		&structureLinker{manifestReaders: options.ManifestReaders, importExtractors: options.ImportExtractors, describers: options.Describers, fileDescribers: options.FileDescribers}
}

func (*structureLinker) LinkerID() string { return linkerID }

// guarded runs a reader or an extractor that is supplied from outside. One that fails on a
// file is treated as one that could not read it.
func guarded[T any](run func() T) (result T, ok bool) {
	defer func() {
		if recover() != nil {
			var zero T
			result, ok = zero, false
		}
	}()
	return run(), true
}

// What the linker keeps of one file: what its manifest reader and its import extractor found in
// it, with the hash of every line that will be cited. Names and line numbers, never the text.
type keptLine struct {
	text string
	line int
	hash string
}

type keptFile struct {
	// Nil when no reader applies, or the file is not a manifest its reader understands.
	manifest *keptManifest
	// Whether an import extractor read the file, and what it found.
	analysed   bool
	statements []keptLine
	// What the file says its directory is for (ADR 0065), or nil.
	role *keptRole
	// What the file says of itself, or nil, and the first names it declares (ADR 0081).
	about    *keptRole
	declared []keptLine
	// How many names it declares in all.
	declaredCount int
}

// keptRole is a sentence a file says of its directory, and the lines it is said on.
type keptRole struct {
	text, from, hash string
	start, end       int
}

type keptManifest struct {
	name         keptLine
	entry        string
	dependencies []keptLine
	// Nil when the manifest describes nothing.
	description *keptLine
}

// scanFile works a file through with the reader and the extractor that apply to it. Either may
// be nil.
func scanFile(reader ManifestReader, extractor ImportExtractor, describe func(core.UntrustedText) (string, int, int, bool), from string, file FileDescriber) func(text core.UntrustedText) any {
	return func(content core.UntrustedText) any {
		lines := strings.Split(string(content), "\n")
		// The line as evidence cites it: without its line break, and nothing beyond the end.
		kept := func(text string, line int) []any {
			cited := ""
			if line >= 1 && line <= len(lines) {
				cited = lines[line-1]
			}
			return []any{text, line, core.ContentHashOf(cited)}
		}
		out := jsonx.Object{}
		if reader != nil {
			type read struct {
				info ManifestInfo
				ok   bool
			}
			manifestRead, ok := guarded(func() read {
				info, ok := reader.Read(content)
				return read{info, ok}
			})
			if info := manifestRead.info; ok && manifestRead.ok && !jstext.IsBlank(info.Name) {
				dependencies := make([]any, len(info.Dependencies))
				for i, dependency := range info.Dependencies {
					dependencies[i] = kept(dependency.Name, dependency.Line)
				}
				manifest := jsonx.Object{
					{Key: "name", Value: kept(info.Name, info.NameLine)},
					{Key: "entry", Value: info.Entry},
					{Key: "dependencies", Value: dependencies},
				}
				if !jstext.IsBlank(info.Description) {
					manifest = append(manifest, jsonx.Member{Key: "description", Value: kept(info.Description, info.DescriptionLine)})
				}
				out = append(out, jsonx.Member{Key: "manifest", Value: manifest})
			}
		}
		if extractor != nil {
			if statements, found := guarded(func() []ImportStatement { return extractor.FindImports(content) }); found {
				if len(statements) > maxStatementsPerFile {
					statements = statements[:maxStatementsPerFile]
				}
				imports := make([]any, len(statements))
				for i, statement := range statements {
					imports[i] = kept(statement.Specifier, statement.Line)
				}
				out = append(out, jsonx.Member{Key: "imports", Value: imports})
			}
		}
		if describe != nil {
			type said struct {
				text       string
				start, end int
				ok         bool
			}
			if found, ok := guarded(func() said {
				text, start, end, ok := describe(content)
				return said{text, start, end, ok}
			}); ok && found.ok && !jstext.IsBlank(found.text) && found.start >= 1 && found.end >= found.start && found.end <= len(lines) {
				hash := core.ContentHashOf(strings.Join(lines[found.start-1:found.end], "\n"))
				out = append(out, jsonx.Member{Key: "role", Value: []any{pipeline.SafeText(found.text, 300), found.start, found.end, hash, from}})
			}
		}
		if file != nil {
			type said struct {
				text, from string
				start, end int
				ok         bool
			}
			if found, ok := guarded(func() said {
				text, start, end, from, ok := file.About(content)
				return said{text, from, start, end, ok}
			}); ok && found.ok && !jstext.IsBlank(found.text) && found.start >= 1 && found.end >= found.start && found.end <= len(lines) {
				hash := core.ContentHashOf(strings.Join(lines[found.start-1:found.end], "\n"))
				out = append(out, jsonx.Member{Key: "about", Value: []any{pipeline.SafeText(found.text, 300), found.start, found.end, hash, found.from}})
			}
			if names, ok := guarded(func() []Declared { return file.Declares(content) }); ok {
				declared := []any{}
				for _, name := range names {
					if len(declared) == maxDeclaredNames {
						break
					}
					if name.Line >= 1 && name.Line <= len(lines) && !jstext.IsBlank(name.Name) {
						declared = append(declared, kept(pipeline.SafeText(name.Name, 100), name.Line))
					}
				}
				out = append(out, jsonx.Member{Key: "declares", Value: []any{declared, len(names)}})
			}
		}
		return out
	}
}

// keptFrom reads what scanFile returned, as a run hands it back. The second result is false
// for anything else.
func keptFrom(value any) (out keptFile, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = keptFile{}, false
		}
	}()
	line := func(value any) keptLine {
		fields := value.([]any)
		return keptLine{text: fields[0].(string), line: int(fields[1].(float64)), hash: fields[2].(string)}
	}
	object := value.(jsonx.Object)
	if found, present := object.Get("manifest"); present {
		manifest := found.(jsonx.Object)
		name, _ := manifest.Get("name")
		entry, _ := manifest.Get("entry")
		dependencies, _ := manifest.Get("dependencies")
		out.manifest = &keptManifest{name: line(name), entry: entry.(string)}
		for _, dependency := range dependencies.([]any) {
			out.manifest.dependencies = append(out.manifest.dependencies, line(dependency))
		}
		if description, described := manifest.Get("description"); described {
			kept := line(description)
			out.manifest.description = &kept
		}
	}
	if found, present := object.Get("imports"); present {
		out.analysed = true
		for _, statement := range found.([]any) {
			out.statements = append(out.statements, line(statement))
		}
	}
	if found, present := object.Get("role"); present {
		fields := found.([]any)
		out.role = &keptRole{text: fields[0].(string), start: int(fields[1].(float64)), end: int(fields[2].(float64)), hash: fields[3].(string), from: fields[4].(string)}
	}
	if found, present := object.Get("about"); present {
		fields := found.([]any)
		out.about = &keptRole{text: fields[0].(string), start: int(fields[1].(float64)), end: int(fields[2].(float64)), hash: fields[3].(string), from: fields[4].(string)}
	}
	if found, present := object.Get("declares"); present {
		fields := found.([]any)
		for _, name := range fields[0].([]any) {
			out.declared = append(out.declared, line(name))
		}
		out.declaredCount = int(fields[1].(float64))
	}
	return out, true
}

// rootPackage is a package whose manifest is at the root of the source.
type rootPackage struct {
	name, path  string
	description *keptLine
	// The line that names it, and the line that describes it when there is one.
	evidence []core.Evidence
}

const (
	// That the package at the root of a source and the project its README names are one is
	// read from where the two files are, not from what either says.
	confidenceSameProject = 0.9
	// That the package at the root names the project, when nothing else does.
	confidenceNamedProject = 0.8
)

// linkProject says which project the packages at the root of the source are part of (ADR
// 0019). A project that something else recorded, located at the root of the same source, is
// theirs. When there is none, the first of them in path order names the project. Both are
// inferences: no manifest says that it is the project.
func (*structureLinker) linkProject(structure *pipeline.RecordBuilder, records core.ExtractionResult, atRoot []rootPackage) {
	if len(atRoot) == 0 {
		return
	}
	evidenceByID := make(map[string]core.Evidence, len(records.Evidence))
	for _, evidence := range records.Evidence {
		evidenceByID[evidence.ID] = evidence
	}
	source := atRoot[0].evidence[0].Locator.SourceID
	type located struct {
		id       string
		evidence core.Evidence
	}
	var projects []located
	for _, entity := range records.Entities {
		if entity.Type != "project" || len(entity.EvidenceIDs) == 0 {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		if found && evidence.Locator.SourceID == source && !strings.Contains(evidence.Locator.Path, "/") {
			projects = append(projects, located{entity.ID, evidence})
		}
	}
	if len(projects) == 0 {
		named := atRoot[0]
		id := "project:" + pipeline.RecordKey(named.name)
		description := pipeline.SafeText("Project whose manifest at the root is "+named.path+".", 500)
		if named.description != nil {
			description = pipeline.SafeText(named.description.text, 500, description)
		}
		structure.Entity(id, "project", pipeline.SafeText(named.name, 200), description, "",
			pipeline.Asserted{Evidence: named.evidence, Status: core.Inference, Confidence: confidenceNamedProject})
		for _, entry := range atRoot {
			structure.Relationship("part_of", packageID(entry.name), id,
				pipeline.Asserted{Evidence: entry.evidence[:1], Status: core.Inference, Confidence: confidenceNamedProject})
		}
		return
	}
	for _, project := range projects {
		for _, entry := range atRoot {
			structure.Relationship("part_of", packageID(entry.name), project.id,
				pipeline.Asserted{Evidence: []core.Evidence{entry.evidence[0], project.evidence}, Status: core.Inference, Confidence: confidenceSameProject})
		}
	}
}

// linkRepositories says which project the packages at the top of a workspace are part of (ADR
// 0026): the project whose README is in the directory of the manifest, in the same source. It
// is an inference for the same reason as at the root. A package with no such project is part of
// none.
func (*structureLinker) linkRepositories(structure *pipeline.RecordBuilder, records core.ExtractionResult, atTop []rootPackage) {
	if len(atTop) == 0 {
		return
	}
	evidenceByID := make(map[string]core.Evidence, len(records.Evidence))
	for _, evidence := range records.Evidence {
		evidenceByID[evidence.ID] = evidence
	}
	type located struct {
		id       string
		evidence core.Evidence
	}
	projects := map[string][]located{}
	for _, entity := range records.Entities {
		if entity.Type != "project" || len(entity.EvidenceIDs) == 0 {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		if directory, file, nested := strings.Cut(evidence.Locator.Path, "/"); found && nested && !strings.Contains(file, "/") {
			key := evidence.Locator.SourceID + "\n" + directory
			projects[key] = append(projects[key], located{entity.ID, evidence})
		}
	}
	for _, entry := range atTop {
		key := entry.evidence[0].Locator.SourceID + "\n" + parentOf(entry.path)
		for _, project := range projects[key] {
			structure.Relationship("part_of", packageID(entry.name), project.id,
				pipeline.Asserted{Evidence: []core.Evidence{entry.evidence[0], project.evidence}, Status: core.Inference, Confidence: confidenceSameProject})
		}
	}
}

type declaredDependency struct {
	name     string
	evidence core.Evidence
}

type declaredPackage struct {
	ProjectPackage
	dependencies []declaredDependency
}

func (l *structureLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	records := input.Records
	evidenceByID := make(map[string]*core.Evidence, len(records.Evidence))
	for i := range records.Evidence {
		evidenceByID[records.Evidence[i].ID] = &records.Evidence[i]
	}
	itemByPath := make(map[string]core.SourceItem, len(input.Items))
	for _, item := range input.Items {
		itemByPath[item.Locator.Path] = item
	}
	// Path to the evidence of its file entity, for every file that was indexed.
	files := map[string]core.Evidence{}
	for _, entity := range records.Entities {
		if entity.Type != "code:file" || len(entity.EvidenceIDs) == 0 {
			continue
		}
		if evidence, found := evidenceByID[entity.EvidenceIDs[0]]; found {
			files[evidence.Locator.Path] = *evidence
		}
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	// Code-unit order, so that results do not depend on the machine's locale.
	sort.Slice(paths, func(i, j int) bool { return jstext.Less(paths[i], paths[j]) })
	if len(paths) == 0 {
		return core.ExtractionResult{}, nil
	}
	anyItem, found := itemByPath[paths[0]]
	if !found {
		return core.ExtractionResult{}, nil
	}

	var builders []*pipeline.RecordBuilder
	builderFor := func(extractorID string, item core.SourceItem, content string) *pipeline.RecordBuilder {
		builder := pipeline.NewRecordBuilder(extractorID, item, content)
		builders = append(builders, builder)
		return builder
	}
	// Records that cite evidence which already exists need no document of their own.
	structure := builderFor(linkerID, anyItem, "")

	manifestReader := func(path string) ManifestReader {
		for _, candidate := range l.manifestReaders {
			if candidate.AppliesTo(path) {
				return candidate
			}
		}
		return nil
	}
	importExtractor := func(path string) ImportExtractor {
		extractor, _ := guarded(func() ImportExtractor {
			for _, candidate := range l.importExtractors {
				if candidate.AppliesTo(path) {
					return candidate
				}
			}
			return nil
		})
		return extractor
	}
	describerOf := func(path string) DirectoryDescriber {
		described, _ := guarded(func() DirectoryDescriber {
			for _, candidate := range l.describers {
				if candidate.AppliesTo(path) {
					return candidate
				}
			}
			return nil
		})
		return described
	}
	fileDescriberOf := func(path string) FileDescriber {
		described, _ := guarded(func() FileDescriber {
			for _, candidate := range l.fileDescribers {
				if candidate.AppliesTo(path) {
					return candidate
				}
			}
			return nil
		})
		return described
	}
	// What a file holds is worked out once, for its manifest and its imports together, and kept
	// by the run, so that a file that did not change is not read again.
	type answer struct {
		kept keptFile
		ok   bool
	}
	asked := map[string]answer{}
	factsOf := func(item core.SourceItem) (keptFile, bool) {
		path := item.Locator.Path
		if known, done := asked[path]; done {
			return known.kept, known.ok
		}
		var found answer
		var describe func(core.UntrustedText) (string, int, int, bool)
		from := ""
		if describer := describerOf(path); describer != nil {
			describe, from = describer.Describe, describer.From()
		}
		if value, readable := input.Facts(item.Locator, scanFile(manifestReader(path), importExtractor(path), describe, from, fileDescriberOf(path))); readable {
			found.kept, found.ok = keptFrom(value)
		}
		asked[path] = found
		return found.kept, found.ok
	}

	// --------------------------------------------------------------------------------------
	// Directories
	// --------------------------------------------------------------------------------------
	// Directory to the evidence of the first file under it. Paths are visited in order.
	directories := map[string]core.Evidence{}
	var directoryOrder []string
	for _, path := range paths {
		evidence := files[path]
		for directory := parentOf(path); ; directory = parentOf(directory) {
			if _, known := directories[directory]; !known {
				directories[directory] = evidence
				directoryOrder = append(directoryOrder, directory)
			}
			if directory == root {
				break
			}
		}
		structure.Relationship("part_of", fileID(path), directoryID(parentOf(path)), pipeline.Asserted{Evidence: []core.Evidence{evidence}})
	}
	// What a directory is for, as a file of it says (ADR 0065): of the files that say something,
	// the one its describer ranks first, then the first in the order of their paths. The root
	// is the project's, which the documents describe.
	type said struct {
		role keptRole
		item core.SourceItem
		rank int
	}
	roles := map[string]said{}
	for _, path := range paths {
		item, listed := itemByPath[path]
		describer := describerOf(path)
		directory := parentOf(path)
		if !listed || describer == nil || directory == root {
			continue
		}
		kept, ok := factsOf(item)
		if !ok || kept.role == nil {
			continue
		}
		rank, _ := guarded(func() int { return describer.Rank(path) })
		if known, found := roles[directory]; !found || rank < known.rank {
			roles[directory] = said{role: *kept.role, item: item, rank: rank}
		}
	}
	for _, directory := range directoryOrder {
		evidence := directories[directory]
		description := "Root directory of the source."
		if directory != root {
			description = pipeline.SafeText("Directory "+directory+".", 500)
		}
		asserted := pipeline.Asserted{Evidence: []core.Evidence{evidence}}
		if found, described := roles[directory]; described {
			said := builderFor(linkerID, found.item, "").EvidenceAt(&core.Lines{Start: found.role.start, End: found.role.end}, found.role.hash, "")
			sentence := "Its " + found.role.from + " says: " + found.role.text
			description = pipeline.SafeText(strings.TrimSuffix(description, ".")+". "+sentence, 500)
			structure.Claim("claim:"+directoryID(directory)+"/role", []string{directoryID(directory)}, pipeline.SafeText(sentence, 500),
				pipeline.Asserted{Evidence: []core.Evidence{said}})
			asserted.Evidence = append(asserted.Evidence, said)
		}
		structure.Entity(directoryID(directory), "code:directory", pipeline.SafeText(directory, 200), description, "", asserted)
		if directory != root {
			structure.Relationship("part_of", directoryID(directory), directoryID(parentOf(directory)), pipeline.Asserted{Evidence: []core.Evidence{evidence}})
		}
	}

	// What a file is for (ADR 0081): what its first comment says, or else what its directory
	// is for and the names it declares.
	for _, path := range paths {
		item, listed := itemByPath[path]
		if !listed || fileDescriberOf(path) == nil {
			continue
		}
		kept, ok := factsOf(item)
		if !ok {
			continue
		}
		subject := []string{fileID(path)}
		if kept.about != nil {
			said := builderFor(linkerID, item, "").EvidenceAt(&core.Lines{Start: kept.about.start, End: kept.about.end}, kept.about.hash, "")
			structure.Claim("claim:"+fileID(path)+"/role", subject, pipeline.SafeText("Its "+kept.about.from+" says: "+kept.about.text, 500),
				pipeline.Asserted{Evidence: []core.Evidence{said}})
			continue
		}
		if found, described := roles[parentOf(path)]; described {
			said := builderFor(linkerID, found.item, "").EvidenceAt(&core.Lines{Start: found.role.start, End: found.role.end}, found.role.hash, "")
			structure.Claim("claim:"+fileID(path)+"/role", subject,
				pipeline.SafeText("It is in "+parentOf(path)+", whose "+found.role.from+" says: "+found.role.text, 500),
				pipeline.Asserted{Evidence: []core.Evidence{said}})
		}
		if len(kept.declared) > 0 {
			names := make([]string, len(kept.declared))
			var cited []core.Evidence
			declaring := builderFor(linkerID, item, "")
			for i, name := range kept.declared {
				names[i] = name.text
				if i < citedNames {
					cited = append(cited, declaring.EvidenceAt(&core.Lines{Start: name.line, End: name.line}, name.hash, ""))
				}
			}
			structure.Claim("claim:"+fileID(path)+"/declares", subject,
				pipeline.SafeText("It declares: "+strings.Join(names, ", ")+" ("+strconv.Itoa(kept.declaredCount)+" in all).", 500),
				pipeline.Asserted{Evidence: cited})
		}
	}

	// --------------------------------------------------------------------------------------
	// Packages
	// --------------------------------------------------------------------------------------
	var packages []declaredPackage
	var atRoot, atTop []rootPackage
	for _, path := range paths {
		item, listed := itemByPath[path]
		whole := files[path]
		if manifestReader(path) == nil || !listed {
			continue
		}
		kept, ok := factsOf(item)
		if !ok || kept.manifest == nil {
			continue
		}
		info := kept.manifest

		manifest := builderFor(linkerID, item, "")
		citeLine := func(cited keptLine) core.Evidence {
			if cited.line == 0 {
				return whole
			}
			return manifest.EvidenceAt(&core.Lines{Start: cited.line, End: cited.line}, cited.hash, "")
		}
		declared := citeLine(info.name)
		name := info.name.text
		directory := parentOf(path)
		description := pipeline.SafeText("Package declared by "+path+".", 500)
		evidence := []core.Evidence{declared}
		if info.description != nil {
			description = pipeline.SafeText(info.description.text, 500, description)
			evidence = cite(evidence, citeLine(*info.description))
		}
		manifest.Entity(packageID(name), "code:package", pipeline.SafeText(name, 200), description, "",
			pipeline.Asserted{Evidence: evidence})
		if directory == root {
			atRoot = append(atRoot, rootPackage{name: name, path: path, description: info.description, evidence: evidence})
		} else if !strings.Contains(directory, "/") {
			atTop = append(atTop, rootPackage{name: name, path: path, description: info.description, evidence: evidence})
		}
		// The tree under the manifest is the package.
		manifest.Relationship("part_of", directoryID(directory), packageID(name), pipeline.Asserted{Evidence: []core.Evidence{declared}})
		dependencies := make([]declaredDependency, 0, len(info.dependencies))
		for _, dependency := range info.dependencies {
			dependencies = append(dependencies, declaredDependency{dependency.text, citeLine(dependency)})
		}
		if directory == root {
			directory = ""
		}
		packages = append(packages, declaredPackage{
			ProjectPackage: ProjectPackage{Name: name, Directory: directory, Entry: info.entry, Reader: manifestReader(path).ReaderID()},
			dependencies:   dependencies,
		})
	}

	l.linkProject(structure, records, atRoot)
	l.linkRepositories(structure, records, atTop)

	// A dependency is recorded only when the project holds the package it names. What comes
	// from outside is not part of this graph.
	byName := map[string]int{}
	byNormalizedName := map[string]int{}
	for position, entry := range packages {
		byName[entry.Name] = position
		byNormalizedName[normalized(entry.Name)] = position
	}
	for position, dependent := range packages {
		cited := map[string][]core.Evidence{}
		var citedOrder []string
		for _, dependency := range dependent.dependencies {
			target, found := byName[dependency.name]
			if !found {
				target, found = byNormalizedName[normalized(dependency.name)]
			}
			if !found || target == position {
				continue
			}
			name := packages[target].Name
			if _, known := cited[name]; !known {
				citedOrder = append(citedOrder, name)
			}
			cited[name] = cite(cited[name], dependency.evidence)
		}
		for _, target := range citedOrder {
			structure.Relationship("depends_on", packageID(dependent.Name), packageID(target), pipeline.Asserted{Evidence: capped(cited[target])})
		}
	}

	// --------------------------------------------------------------------------------------
	// Imports
	// --------------------------------------------------------------------------------------
	project := ProjectView{
		HasFile: func(path string) bool { _, ok := files[path]; return ok },
	}
	for _, entry := range packages {
		project.Packages = append(project.Packages, entry.ProjectPackage)
	}
	notAnalysedClaim := func(path, reason string) {
		structure.Claim("claim:"+fileID(path)+notAnalysed, []string{fileID(path)},
			pipeline.SafeText("The imports of "+path+" were not analysed: "+reason+".", 1000),
			pipeline.Asserted{Status: core.Unknown})
	}

	for _, path := range paths {
		item, listed := itemByPath[path]
		extractor := importExtractor(path)
		if extractor == nil || !listed {
			notAnalysedClaim(path, "no import extractor covers it")
			continue
		}
		kept, readable := factsOf(item)
		if !readable || !kept.analysed {
			notAnalysedClaim(path, "its import extractor could not read it")
			continue
		}

		imports := builderFor(extractor.ExtractorID(), item, "")
		targets := map[string][]core.Evidence{}
		var targetOrder []string
		var unresolved []ImportStatement
		for _, found := range kept.statements {
			statement := ImportStatement{Specifier: found.text, Line: found.line}
			resolution, ok := guarded(func() ImportResolution { return extractor.Resolve(statement, path, project) })
			if !ok {
				resolution = ImportResolution{Kind: Unresolved}
			}
			if resolution.Kind == ResolvedExternal {
				continue
			}
			var target string
			switch resolution.Kind {
			case ResolvedFile:
				if !project.HasFile(resolution.Path) {
					unresolved = append(unresolved, statement)
					continue
				}
				if resolution.Path == path {
					continue
				}
				target = fileID(resolution.Path)
			case ResolvedDirectory:
				directory := resolution.Path
				if directory == "" {
					directory = root
				}
				// A directory is in the project when a file under it was indexed.
				if _, known := directories[directory]; !known {
					unresolved = append(unresolved, statement)
					continue
				}
				target = directoryID(directory)
			default:
				unresolved = append(unresolved, statement)
				continue
			}
			if _, known := targets[target]; !known {
				targetOrder = append(targetOrder, target)
			}
			evidence := imports.EvidenceAt(&core.Lines{Start: statement.Line, End: statement.Line}, found.hash, "")
			targets[target] = cite(targets[target], evidence)
		}
		for _, target := range targetOrder {
			imports.Relationship("code:imports", fileID(path), target, pipeline.Asserted{Evidence: capped(targets[target])})
		}
		if len(unresolved) > 0 {
			listed := make([]string, 0, maxListedUnresolved)
			for _, statement := range unresolved[:min(len(unresolved), maxListedUnresolved)] {
				listed = append(listed, pipeline.SafeText(statement.Specifier, 80)+" (line "+strconv.Itoa(statement.Line)+")")
			}
			more := ""
			if len(unresolved) > maxListedUnresolved {
				more = " and " + strconv.Itoa(len(unresolved)-maxListedUnresolved) + " more"
			}
			count := "1 import"
			if len(unresolved) != 1 {
				count = strconv.Itoa(len(unresolved)) + " imports"
			}
			imports.Claim("claim:"+fileID(path)+"/unresolved-imports", []string{fileID(path)},
				pipeline.SafeText(count+" of "+path+" could not be resolved to a file of the project: "+strings.Join(listed, ", ")+more+".", 1000),
				pipeline.Asserted{Status: core.Unknown})
		}
	}

	var merged core.ExtractionResult
	for _, builder := range builders {
		result := builder.Result()
		merged.Evidence = append(merged.Evidence, result.Evidence...)
		merged.Entities = append(merged.Entities, result.Entities...)
		merged.Relationships = append(merged.Relationships, result.Relationships...)
		merged.Claims = append(merged.Claims, result.Claims...)
	}
	return merged, nil
}

// The end of the ID of an unknown this domain writes about a file whose imports it did not read.
const notAnalysed = "/imports-not-analysed"

// AboutCoverage says whether a claim is an unknown this domain writes about what it did not
// read, rather than about the project: no document could fill it (ADR 0077).
func AboutCoverage(claim *core.Claim) bool { return strings.HasSuffix(claim.ID, notAnalysed) }
