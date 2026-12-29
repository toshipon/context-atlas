package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/cloudformation"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaincode/languages"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/domainlibrary"
	"github.com/toshipon/context-atlas/internal/domaintracker"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
	"github.com/toshipon/context-atlas/internal/sourceconfluence"
	"github.com/toshipon/context-atlas/internal/sourcefs"
	"github.com/toshipon/context-atlas/internal/sourcegdrive"
	"github.com/toshipon/context-atlas/internal/sourcegit"
	"github.com/toshipon/context-atlas/internal/sourcegithub"
	"github.com/toshipon/context-atlas/internal/sourcejira"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/terraform"
	"github.com/toshipon/context-atlas/internal/wiki"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// testReaders read the names of the tests of the languages the code is read in (ADR 0194).
var testReaders = []domaindocs.TestReader{
	testReader(languages.GoTests{}), testReader(languages.EcmascriptTests{}), testReader(languages.PythonTests{}),
}

func testReader(of interface {
	AppliesTo(path string) bool
	Tests(content core.UntrustedText) []domaincode.Declared
}) domaindocs.TestReader {
	return domaindocs.TestReader{AppliesTo: of.AppliesTo, Tests: func(content core.UntrustedText) []domaindocs.TestName {
		declared := of.Tests(content)
		out := make([]domaindocs.TestName, len(declared))
		for i, one := range declared {
			out[i] = domaindocs.TestName{Name: one.Name, Line: one.Line}
		}
		return out
	}}
}

// fileDescribers read what a file says of itself and what it declares.
var fileDescribers = []domaincode.FileDescriber{languages.GoFile{}, languages.EcmascriptFile{}}

// ---------------------------------------------------------------------------------------------
// Domains
// ---------------------------------------------------------------------------------------------

// DomainUnit is a domain as the CLI wires it: its adapter, and the passes it needs over the
// whole project.
type DomainUnit struct {
	Domain  core.DomainAdapter
	Linkers []pipeline.Linker
	// Entity types the reference linker must not take for the author of a document's text.
	TypesWithoutText []string
	// Entity types the reference linker must not take for what a document names.
	TypesNotNamed []string
	// What the domain adds to the reading of Terraform, for a domain of a provider. Terraform
	// is read once, with what every such domain of the project adds: two readings would each
	// make the same records, and where they differ in a type, neither would be kept.
	Terraform *terraform.Vocabulary
	// What the domain adds to the reading of CloudFormation templates.
	CloudFormation *cloudformation.Vocabulary
}

// provider is a domain that is a vocabulary for Terraform and nothing else.
func provider(definition *core.DomainDefinition, vocabulary terraform.Vocabulary) DomainUnit {
	return DomainUnit{Domain: core.DomainAdapter{Definition: definition}, Terraform: &vocabulary}
}

// CatalogEntry is one domain a configuration can enable by its ID.
type CatalogEntry struct {
	ID  string
	New func() DomainUnit
	// When set, a configuration that names no domains uses this one only if one of its sources
	// is read with one of these adapters: a domain for what only those sources hold.
	ForAdapters []string
}

// Catalog lists the domains a configuration may name, in the order they are used when it names
// none.
type Catalog []CatalogEntry

func (c Catalog) find(id string) (CatalogEntry, bool) {
	for _, entry := range c {
		if entry.ID == id {
			return entry, true
		}
	}
	return CatalogEntry{}, false
}

// defaults lists the domains used by a configuration that names none.
func (c Catalog) defaults(sources []sourceConfig) []string {
	out := []string{}
	for _, entry := range c {
		used := len(entry.ForAdapters) == 0
		for _, source := range sources {
			for _, adapter := range entry.ForAdapters {
				used = used || source.adapter == adapter
			}
		}
		if used {
			out = append(out, entry.ID)
		}
	}
	return out
}

func (c Catalog) ids() []string {
	out := make([]string, len(c))
	for i, entry := range c {
		out[i] = entry.ID
	}
	return out
}

// BuiltInDomains are the domains of this build.
var BuiltInDomains = Catalog{
	{ID: "docs", New: func() DomainUnit {
		// The projects of a workspace are read before the code structure, which relates the
		// packages of each repository to its project.
		// A constraint the settings linker reads from a requirement is named by the requirement's
		// lines and is not their author (ADR 0057).
		return DomainUnit{Domain: domaindocs.Domain(), Linkers: []pipeline.Linker{domaindocs.NewWorkspaceLinker()}, TypesWithoutText: []string{"constraint"}}
	}},
	{ID: "aws", New: func() DomainUnit {
		unit, templates := provider(domainaws.Definition(), domainaws.Vocabulary()), domainaws.Templates()
		unit.CloudFormation = &templates
		return unit
	}},
	{ID: "azure", New: func() DomainUnit { return provider(domainazure.Definition(), domainazure.Vocabulary()) }},
	{ID: "code", New: func() DomainUnit {
		// Which manifest formats and languages are understood is decided here, not in the
		// domain.
		domain, linker := domaincode.New(domaincode.Options{
			ManifestReaders:  []domaincode.ManifestReader{languages.NpmManifest{}, languages.PythonManifest{}, languages.GoModule{}},
			ImportExtractors: []domaincode.ImportExtractor{languages.EcmascriptImports{}, languages.PythonImports{}, languages.GoImports{}},
			Describers:       []domaincode.DirectoryDescriber{languages.Readme{}, languages.GoPackageComment{}},
			FileDescribers:   fileDescribers,
			ConstantReaders:  []domaincode.ConstantReader{languages.GoConstants{}},
		})
		return DomainUnit{Domain: domain, Linkers: []pipeline.Linker{linker}, TypesWithoutText: domaincode.TypesWithoutText}
	}},
	{ID: "tracker", ForAdapters: []string{adapterGitHub, adapterJira}, New: func() DomainUnit {
		domain, linker := domaintracker.New()
		return DomainUnit{Domain: domain, Linkers: []pipeline.Linker{linker}}
	}},
	{ID: "library", ForAdapters: []string{adapterConfluence, adapterGDrive}, New: func() DomainUnit {
		domain, linker := domainlibrary.New()
		return DomainUnit{Domain: domain, Linkers: []pipeline.Linker{linker}}
	}},
}

// ---------------------------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------------------------

const (
	// The directory that holds the configuration and the index. Local to a machine; never
	// committed.
	atlasDirectory  = ".atlas"
	configFileName  = "config.json"
	maxConfigBytes  = 1024 * 1024
	indexFile       = atlasDirectory + "/" + storage.IndexFileName
	configFile      = atlasDirectory + "/" + configFileName
	usage           = "usage"
	exitOK          = 0
	exitFailed      = 1
	exitUsage       = 2
	adapterFiles    = "filesystem"
	adapterGit      = "git"
	defaultSourceID = "src:project"
)

var sourceConfigSchema = schema.Object(
	schema.Field{Key: "id", Schema: core.IDSchema},
	// `git` reads a working tree like `filesystem`, and adds revisions and commit messages.
	// `github`, `jira`, `confluence` and `gdrive` read over the network, and only when a
	// command is given `--allow-network`.
	schema.Field{Key: "adapter", Schema: schema.Enum(adapterFiles, adapterGit, adapterGitHub, adapterJira, adapterConfluence, adapterGDrive)},
	// Where the source is, relative to the project directory or absolute. This is the one place
	// a local path is written down; it is never copied into the index.
	schema.Field{Key: "root", Schema: schema.Default(schema.String().Min(1), ".")},
	schema.Field{Key: "description", Schema: schema.String().Min(1).Max(500)},
	// Patterns to skip, in addition to the adapter's defaults.
	schema.Field{Key: "ignore", Schema: schema.Default(schema.Array(schema.String()), []any{})},
	// For `filesystem` and `git`: whether the variable files of Terraform (`*.tfvars`,
	// `*.tfvars.json`) are listed and read. They are where the values of each environment are,
	// so a source reads them unless its configuration says false here (ADR 0095); they are also
	// where a credential is most likely to be written down, so what they set is stated only when
	// a variable of that name is declared and not sensitive, never when its name suggests a
	// secret, and the lines of what is withheld are never quoted (ADR 0015).
	schema.Field{Key: "tfvars", Schema: schema.Default(schema.Bool(), true)},
	// Whether the parameter files of CloudFormation in this source are read: the files that
	// give a stack its values, as a list of `ParameterKey`, as `Parameters`, or as
	// `parameter_overrides` in `samconfig.toml`. Like the variable files of Terraform they are
	// where the values of each environment are and where a credential is most likely to be
	// written down, so they are read only when the configuration of the source says so here
	// (ADR 0017). What they set is then stated only when a parameter of that name is declared
	// and no declaration says `NoEcho`, and never when its name suggests a secret.
	schema.Field{Key: "cloudformationParameters", Schema: schema.Default(schema.Bool(), false)},
	// For `git`: how many recent commit messages to list. The adapter's default when absent.
	schema.Field{Key: "commits", Schema: schema.Optional(schema.Int().Min(0).Max(5000))},
	// Whether text from this source may appear in output an agent reads. Output holds locators
	// either way; this allows the text behind them to be quoted on request (ADR 0007, X2).
	schema.Field{Key: "agentAccess", Schema: schema.Default(schema.Bool(), false)},
	// Whether the documents of this source may be sent to a model that proposes claims about
	// them (ADR 0011). What a model proposes is recorded as an inference, never as confirmed.
	schema.Field{Key: "agentExtraction", Schema: schema.Default(schema.Bool(), false)},
	// Whether the headings of the documents of this source are recorded as sections, so that a
	// specification can be navigated and cited by its parts (ADR 0027), and what its documents
	// say step by step and the terms they define are read (ADR 0037). Only the headings and
	// where they are; the text is fetched on demand as for all evidence. On unless the source
	// says false (ADR 0095).
	schema.Field{Key: "sections", Schema: schema.Default(schema.Bool(), true)},
	// Whether the features the names and the headings of its documents give are recorded, with
	// their documents, sub-features, entry points and the components they name (ADR 0029). It
	// records the sections too. featureRules adds rows to the table they are read by.
	schema.Field{Key: "features", Schema: schema.Default(schema.Bool(), false)},
	schema.Field{Key: "featureRules", Schema: schema.Optional(featureRulesSchema)},
	// For `github`: the repository, as `owner/name`. For `jira`: the key of the project. What
	// is read, never where: the address of an API and the credential for it are not part of a
	// configuration (remote.go).
	schema.Field{Key: "repository", Schema: schema.Optional(schema.String().Max(200))},
	schema.Field{Key: "project", Schema: schema.Optional(schema.String().Max(50))},
	// For `confluence`: the key of the space. For `gdrive`: the ID of the folder, or of a shared
	// drive. What is read, as for `repository`.
	schema.Field{Key: "space", Schema: schema.Optional(schema.String().Max(255))},
	schema.Field{Key: "folder", Schema: schema.Optional(schema.String().Max(128))},
	// The families of environments of this source, for a project the explorer's rule does not
	// read right (ADR 0025): the name of each family, and the directories of its environments,
	// relative to the root of the source. The explorer sets exactly these side by side, and
	// works out no environment of this source. `{}` says the source has none.
	schema.Field{Key: "environments", Schema: schema.Optional(schema.Any())},
	// What the documents of the source are, when they are of one kind: `minutes`, the record of
	// a meeting each (ADR 0078). Absent for a source of any documents.
	schema.Field{Key: "kind", Schema: schema.Optional(schema.Enum(kindMinutes))},
).Check(func(source jsonx.Object, report schema.Report) {
	if environments, present := source.Get("environments"); present {
		checkEnvironments(environments, report)
	}
	text := func(key string) string {
		value, _ := source.Get(key)
		found, _ := value.(string)
		return found
	}
	switch text("adapter") {
	case adapterGitHub:
		if sourcegithub.CheckRepository(text("repository")) != nil {
			report([]any{"repository"}, "the github adapter needs a repository, as owner/name")
		}
	case adapterJira:
		if sourcejira.CheckProject(text("project")) != nil {
			report([]any{"project"}, "the jira adapter needs the key of a project, as in ORD")
		}
	case adapterConfluence:
		if sourceconfluence.CheckSpace(text("space")) != nil {
			report([]any{"space"}, "the confluence adapter needs the key of a space that is not a person's, as in ENG")
		}
	case adapterGDrive:
		if sourcegdrive.CheckFolder(text("folder")) != nil {
			report([]any{"folder"}, "the gdrive adapter needs the ID of a folder or of a shared drive, as the end of its address shows it")
		}
	}
})

// Limits of the families of environments a source names.
const (
	maxFamilies             = 50
	maxEnvironmentsInFamily = 100
	maxFamilyName           = 100
	maxEnvironmentPath      = 500
)

// environmentFamily is a family of environments a configuration names.
type environmentFamily struct {
	name  string
	roots []string
}

// checkEnvironments reports what is wrong with the families of environments of a source: each
// a name and at least two directories, each directory a plain path inside the source, written
// once.
func checkEnvironments(value any, report schema.Report) {
	families, ok := value.(jsonx.Object)
	if !ok {
		report([]any{"environments"}, "environments must be an object: the name of each family, and the directories of its environments")
		return
	}
	if len(families) > maxFamilies {
		report([]any{"environments"}, "at most "+number(maxFamilies)+" families of environments")
	}
	named := map[string]bool{}
	for _, family := range families {
		at := []any{"environments", family.Key}
		if family.Key == "" || jstext.Len16(family.Key) > maxFamilyName {
			report(at, "the name of a family must have 1 to "+number(maxFamilyName)+" characters")
		}
		roots, ok := family.Value.([]any)
		if !ok || len(roots) < 2 || len(roots) > maxEnvironmentsInFamily {
			report(at, "a family is a list of 2 to "+number(maxEnvironmentsInFamily)+" directories")
			continue
		}
		for i, root := range roots {
			path, ok := root.(string)
			switch {
			case !ok || !isPlainPath(path):
				report(append(at, i), "a directory of an environment is a path relative to the root of the source, as dev or envs/dev, with no . or .. and no slash at either end")
			case named[path]:
				report(append(at, i), path+" is named more than once")
			default:
				named[path] = true
			}
		}
	}
}

// isPlainPath reports whether a path names a directory below the root of a source in the one
// way the explorer writes it: segments joined by slashes, none of them empty, `.` or `..`.
func isPlainPath(path string) bool {
	if path == "" || jstext.Len16(path) > maxEnvironmentPath || strings.ContainsAny(path, "\\\x00") {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

var configSchema = schema.Object(
	schema.Field{Key: "version", Schema: schema.Literal(1)},
	schema.Field{Key: "sources", Schema: schema.Array(sourceConfigSchema).Min(1).Max(50)},
	// Domain IDs to index with. All built-in domains when absent.
	schema.Field{Key: "domains", Schema: schema.Optional(schema.Array(schema.String().Min(1).Max(50)).Max(50))},
	// The pages of the wiki, in their order, and how many flows and features have a page of
	// their own (ADR 0039). Every page and the defaults when absent.
	schema.Field{Key: "wiki", Schema: schema.Optional(schema.Object(
		schema.Field{Key: "pages", Schema: schema.Optional(schema.Array(schema.Enum(wiki.Kinds...)).Min(1).Max(len(wiki.Kinds)))},
		schema.Field{Key: "maxFlows", Schema: schema.Optional(schema.Int().Min(0).Max(50))},
		schema.Field{Key: "maxFeatures", Schema: schema.Optional(schema.Int().Min(0).Max(100))},
	))},
	// How `atlas sync` keeps the remote sources (ADR 0078): every how many days a source is
	// listed whole, and after how many days since it was last read it is out of date.
	schema.Field{Key: "sync", Schema: schema.Optional(schema.Object(
		schema.Field{Key: "reconcileDays", Schema: schema.Optional(schema.Int().Min(1).Max(365))},
		schema.Field{Key: "staleDays", Schema: schema.Optional(schema.Int().Min(1).Max(365))},
	))},
)

// The kinds of documents a source may say it holds.
const kindMinutes = "minutes"

type sourceConfig struct {
	id, adapter, root, description string
	// For a remote source: what it reads.
	repository, project, space, folder string
	ignore                             []string
	commits                            *int
	agentAccess                        bool
	agentExtraction                    bool
	// Whether the headings of its documents are recorded as sections.
	sections bool
	// Whether the features its documents name are recorded (ADR 0029), and the rows the
	// configuration adds to the table they are read by. Features are read from sections, so a
	// source with features has its sections recorded too.
	features     bool
	featureRules domainfeatures.Rules
	// Whether the variable files of Terraform are read.
	variableFiles bool
	// Whether the parameter files of CloudFormation are read.
	parameterFiles bool
	// The families of environments the configuration names, in its order. Nil when it names
	// none, and empty when it says there are none.
	environments []environmentFamily
	// What its documents are: kindMinutes, or empty.
	kind string
}

type config struct {
	sources []sourceConfig
	// Nil when the configuration names none.
	domains []string
	// What the configuration says of the wiki.
	wiki wikiConfig
	// What it says of `atlas sync`, with the defaults filled in.
	sync syncConfig
}

// syncConfig is what a configuration says of `atlas sync` (ADR 0078).
type syncConfig struct{ reconcileDays, staleDays int }

const defaultSyncDays = 7

// wikiConfig is what a configuration says of the wiki (ADR 0039).
type wikiConfig struct {
	pages                 []string
	maxFlows, maxFeatures int
}

func fail(code, message string) *core.Failure { return &core.Failure{Code: code, Message: message} }

// loadConfig reads and validates `.atlas/config.json`. A configuration is input: it is checked
// like any. The failure codes are no_config and invalid_config.
func loadConfig(projectDirectory string) (*config, *core.Failure) {
	file := filepath.Join(projectDirectory, atlasDirectory, configFileName)
	info, err := os.Lstat(file)
	if err != nil {
		return nil, fail("no_config", "No "+configFile+` in the project directory. Run "atlas init".`)
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return nil, fail("invalid_config", configFileName+" must be a regular file of at most 1 MiB")
	}
	data, err := os.ReadFile(file)
	var value any
	if err == nil {
		value, err = jsonx.Parse(jstext.BufferToString(data))
	}
	if err != nil {
		return nil, fail("invalid_config", configFileName+" is not valid JSON")
	}
	valid, issues := schema.Parse(configSchema, value)
	if len(issues) > 0 {
		return nil, fail("invalid_config", schema.Prettify(issues))
	}
	object := valid.(jsonx.Object)
	text := func(o jsonx.Object, key string) string {
		v, _ := o.Get(key)
		s, _ := v.(string)
		return s
	}
	out := &config{}
	sources, _ := object.Get("sources")
	for _, entry := range sources.([]any) {
		source := entry.(jsonx.Object)
		parsed := sourceConfig{
			id: text(source, "id"), adapter: text(source, "adapter"), root: text(source, "root"), description: text(source, "description"),
			repository: text(source, "repository"), project: text(source, "project"), space: text(source, "space"), folder: text(source, "folder"),
			kind: text(source, "kind"),
		}
		ignore, _ := source.Get("ignore")
		for _, pattern := range ignore.([]any) {
			parsed.ignore = append(parsed.ignore, pattern.(string))
		}
		if commits, present := source.Get("commits"); present {
			count := int(commits.(float64))
			parsed.commits = &count
		}
		access, _ := source.Get("agentAccess")
		parsed.agentAccess, _ = access.(bool)
		extraction, _ := source.Get("agentExtraction")
		parsed.agentExtraction, _ = extraction.(bool)
		sections, _ := source.Get("sections")
		parsed.sections, _ = sections.(bool)
		features, _ := source.Get("features")
		parsed.features, _ = features.(bool)
		parsed.sections = parsed.sections || parsed.features
		if rules, present := source.Get("featureRules"); present {
			parsed.featureRules = featureRulesFrom(rules.(jsonx.Object))
		}
		variableFiles, _ := source.Get("tfvars")
		parsed.variableFiles, _ = variableFiles.(bool)
		parameterFiles, _ := source.Get("cloudformationParameters")
		parsed.parameterFiles, _ = parameterFiles.(bool)
		if environments, present := source.Get("environments"); present {
			parsed.environments = []environmentFamily{}
			for _, family := range environments.(jsonx.Object) {
				roots := []string{}
				for _, root := range family.Value.([]any) {
					roots = append(roots, root.(string))
				}
				parsed.environments = append(parsed.environments, environmentFamily{name: family.Key, roots: roots})
			}
		}
		out.sources = append(out.sources, parsed)
	}
	if settings, present := object.Get("wiki"); present {
		settings := settings.(jsonx.Object)
		if pages, given := settings.Get("pages"); given {
			seen := map[string]bool{}
			for _, page := range pages.([]any) {
				if seen[page.(string)] {
					return nil, fail("invalid_config", "wiki.pages names "+page.(string)+" twice")
				}
				seen[page.(string)] = true
				out.wiki.pages = append(out.wiki.pages, page.(string))
			}
		}
		if most, given := settings.Get("maxFlows"); given {
			out.wiki.maxFlows = int(most.(float64))
		}
		if most, given := settings.Get("maxFeatures"); given {
			out.wiki.maxFeatures = int(most.(float64))
		}
	}
	out.sync = syncConfig{reconcileDays: defaultSyncDays, staleDays: defaultSyncDays}
	if settings, present := object.Get("sync"); present {
		settings := settings.(jsonx.Object)
		if days, given := settings.Get("reconcileDays"); given {
			out.sync.reconcileDays = int(days.(float64))
		}
		if days, given := settings.Get("staleDays"); given {
			out.sync.staleDays = int(days.(float64))
		}
	}
	if domains, present := object.Get("domains"); present {
		out.domains = []string{}
		for _, id := range domains.([]any) {
			out.domains = append(out.domains, id.(string))
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------------------------
// A project: its configuration, wired
// ---------------------------------------------------------------------------------------------

type project struct {
	directory      string
	atlasDirectory string
	config         *config
	sources        []pipeline.IndexSource
	adapters       map[string]core.SourceAdapter
	// The sources that are read over the network.
	remotes []*remoteSource
	// What the last run kept of each document, set by a command that makes an update or looks
	// for what changed. A remote source uses it to ask for less.
	remembered []pipeline.Item
	// Sources whose text may be quoted in output an agent reads.
	agentAccess map[string]bool
	// Sources whose documents may be sent to a model, in the order of the configuration.
	agentExtraction []string
	domains         []core.DomainAdapter
	linkers         []pipeline.Linker
	// What the last run of the pipeline in this command said of each source, for a command that
	// says which failed (ADR 0078).
	lastReport *pipeline.Report
	// Says a line of warning to whoever runs the command, on the standard error; nil says nothing.
	warn func(line string)
	// Whether the index was said to be written by other rules for secrets in this command.
	warnedRules bool
}

// isLocal says whether a source is read from this machine, not over the network.
func (p *project) isLocal(source string) bool {
	for _, remote := range p.remotes {
		if remote.config.id == source {
			return false
		}
	}
	return true
}

// anyFeatures says whether a source asks for features (ADR 0029).
func (p *project) anyFeatures() bool {
	for _, source := range p.config.sources {
		if source.features {
			return true
		}
	}
	return false
}

// resolve is the reference's path.resolve for two segments: the second from the first, unless
// it is absolute.
func resolve(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

// realPath says where a path is once every link on the way is followed. What does not exist
// yet is kept as it is written, beneath the real place of the part that exists. The second
// result is false when something on the way exists and cannot be resolved, such as a link to
// nothing: where such a path will lead cannot be said.
func realPath(path string) (string, bool) {
	path = filepath.Clean(path)
	rest := ""
	for {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return filepath.Join(resolved, rest), true
		}
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return "", false
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", false
		}
		path, rest = parent, filepath.Join(filepath.Base(path), rest)
	}
}

// beneath reports whether a path is a directory or beneath it, links followed. A path whose
// place cannot be said is not beneath anything.
func beneath(directory, path string) bool {
	realDirectory, known := realPath(directory)
	if !known {
		return false
	}
	real, known := realPath(path)
	if !known {
		return false
	}
	relative, err := filepath.Rel(realDirectory, real)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

// sourcesOutside names the sources whose root is not the project directory or a directory in
// it. The path tested is the one the adapter is given, with every link followed.
func sourcesOutside(projectDirectory string, sources []sourceConfig) []string {
	var outside []string
	for _, source := range sources {
		// A source that is read over the network has no place on this machine.
		if isRemote(source.adapter) {
			continue
		}
		if !beneath(projectDirectory, resolve(projectDirectory, source.root)) {
			outside = append(outside, source.id)
		}
	}
	return outside
}

const sourceOutsideProject = "source_outside_project"

// whyOutsideIsRefused is the rule, in the words every message about it uses.
const whyOutsideIsRefused = "The root of a source must be the project directory or a directory in it, with links followed."

func adapterFor(source sourceConfig, projectDirectory string, io IO) (core.SourceAdapter, error) {
	if isRemote(source.adapter) {
		return &remoteSource{config: source, io: io}, nil
	}
	root := resolve(projectDirectory, source.root)
	if source.adapter == adapterFiles {
		return sourcefs.New(sourcefs.Options{SourceID: source.id, Root: root, Ignore: source.ignore, VariableFiles: source.variableFiles, Now: io.Clock})
	}
	return sourcegit.New(sourcegit.Options{SourceID: source.id, Root: root, Ignore: source.ignore, VariableFiles: source.variableFiles, Commits: source.commits, Now: io.Clock})
}

// valueFile is a file of values of Terraform a source holds and does not read (ADR 0084).
type valueFile struct{ sourceID, path string }

// unreadValueFiles lists the files of values of Terraform (`*.tfvars`, `*.tfvars.json`) in the
// local sources told not to read them (ADR 0084, ADR 0095): the names the source's own adapter lists when
// it is told to, and nothing of what they hold. A source whose root is not in the project is
// not looked at, as every command refuses it; one that cannot be listed lists none here, and
// doctor and index say why elsewhere.
func unreadValueFiles(projectDirectory string, sources []sourceConfig, io IO) []valueFile {
	var out []valueFile
	outside := sourcesOutside(projectDirectory, sources)
	for _, source := range sources {
		if isRemote(source.adapter) || source.variableFiles || slices.Contains(outside, source.id) {
			continue
		}
		told := source
		told.variableFiles = true
		adapter, err := adapterFor(told, projectDirectory, io)
		if err != nil {
			continue
		}
		_ = adapter.Discover(context.Background(), func(item core.SourceItem) bool {
			if item.Unlisted == "" && terraform.IsVariableFile(item.Locator.Path) {
				out = append(out, valueFile{sourceID: source.id, path: item.Locator.Path})
			}
			return true
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].sourceID != out[j].sourceID {
			return jstext.Less(out[i].sourceID, out[j].sourceID)
		}
		return jstext.Less(out[i].path, out[j].path)
	})
	return out
}

// valueFilesLine says how many files of values are not read, and how to read them.
func valueFilesLine(files []valueFile) string {
	return countOf(len(files), "file of values is", "files of values are") + ` not read (the source says "tfvars": false; remove it, or set it to true, to read them). A value compared as "not set" may be set in them.`
}

// valueFilesJSON is the files of values that are not read, as the JSON of a command holds them.
func valueFilesJSON(files []valueFile) []any {
	out := make([]any, len(files))
	for i, file := range files {
		out[i] = jsonx.Object{{Key: "sourceId", Value: file.sourceID}, {Key: "path", Value: file.path}}
	}
	return out
}

// openProject reads the configuration and wires sources and domains. It reads no source yet.
func openProject(directory string, io IO) (*project, *core.Failure) {
	catalog := io.Catalog
	loaded, failure := loadConfig(directory)
	if failure != nil {
		return nil, failure
	}
	// The configuration is a file in the project, and a project can come from someone else.
	// It must not be able to point atlas at the rest of the machine, so no source is opened,
	// and nothing is read, when one of them is elsewhere.
	if outside := sourcesOutside(directory, loaded.sources); len(outside) > 0 {
		return nil, fail(sourceOutsideProject, "The root of "+strings.Join(outside, ", ")+" is not the project directory or a directory in it. "+whyOutsideIsRefused)
	}
	domainIDs := loaded.domains
	if domainIDs == nil {
		domainIDs = catalog.defaults(loaded.sources)
	}
	var unknown []string
	for _, id := range domainIDs {
		if _, known := catalog.find(id); !known {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		known := strings.Join(catalog.ids(), ", ")
		if known == "" {
			known = "none"
		}
		return nil, fail("unknown_domain", "Unknown domains: "+strings.Join(unknown, ", ")+". Available: "+known+".")
	}
	var units []DomainUnit
	seen := map[string]bool{}
	for _, id := range domainIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		entry, _ := catalog.find(id)
		units = append(units, entry.New())
	}
	// Sections are a domain of their own, used for the sources that do not say they want none.
	sectionSources := map[string]bool{}
	for _, source := range loaded.sources {
		if source.sections {
			sectionSources[source.id] = true
		}
	}
	if len(sectionSources) > 0 {
		units = append(units, DomainUnit{Domain: domaindocs.SectionsDomain(sectionSources), TypesWithoutText: []string{domaindocs.SectionType}, TypesNotNamed: []string{domaindocs.SectionType}})
		// What those documents say step by step, the terms they define and the decisions their
		// sections state (ADR 0037), from the same sources.
		units = append(units, DomainUnit{Domain: domaindocs.GuideDomain(sectionSources)})
	}
	// Minutes, only of the sources that say they hold them (ADR 0078).
	minutesSources := map[string]bool{}
	for _, source := range loaded.sources {
		if source.kind == kindMinutes {
			minutesSources[source.id] = true
		}
	}
	if len(minutesSources) > 0 {
		units = append(units, DomainUnit{Domain: domaindocs.MinutesDomain(minutesSources)})
	}
	// Features, like sections, only for the sources that ask for them; read from the sections
	// and the calls of modules every domain before them made.
	featureRules := featureRulesOf(loaded.sources)
	if len(featureRules) > 0 {
		units = append(units, DomainUnit{Domain: domainfeatures.Domain(), Linkers: []pipeline.Linker{domainfeatures.Linker(featureRules)},
			TypesWithoutText: domainfeatures.Types, TypesNotNamed: domainfeatures.Types})
	}

	out := &project{
		directory:      directory,
		atlasDirectory: filepath.Join(directory, atlasDirectory),
		config:         loaded,
		adapters:       map[string]core.SourceAdapter{},
		agentAccess:    map[string]bool{},
		warn:           io.Stderr,
	}
	for _, source := range loaded.sources {
		adapter, err := adapterFor(source, directory, io)
		if remote, ok := adapter.(*remoteSource); ok {
			remote.remembered = func() []pipeline.Item { return out.remembered }
			out.remotes = append(out.remotes, remote)
		}
		if err != nil {
			return nil, fail("invalid_config", "A source in the configuration has options its adapter refuses")
		}
		out.sources = append(out.sources, pipeline.IndexSource{
			Record:  core.Source{ID: source.id, Adapter: adapter.AdapterID(), Description: source.description, Availability: "available"},
			Adapter: adapter,
		})
		out.adapters[source.id] = adapter
		if source.agentAccess {
			out.agentAccess[source.id] = true
		}
		if source.agentExtraction {
			out.agentExtraction = append(out.agentExtraction, source.id)
		}
	}
	var typesWithoutText, typesNotNamed []string
	var vocabularies []terraform.Vocabulary
	for _, unit := range units {
		if unit.Terraform != nil {
			vocabularies = append(vocabularies, *unit.Terraform)
		}
	}
	read := false
	for _, unit := range units {
		// The one reading of Terraform stands where the first domain of a provider stands.
		if unit.Terraform != nil && !read {
			read = true
			unit.Domain.Extractors = append(unit.Domain.Extractors, terraform.NewExtractor(terraform.Merge(vocabularies...)))
			unit.Linkers = append(unit.Linkers, terraform.NewLinker(terraform.Merge(vocabularies...)))
		}
		if unit.CloudFormation != nil {
			options := cloudformation.Options{ParameterSources: map[string]bool{}}
			for _, source := range loaded.sources {
				if source.parameterFiles {
					options.ParameterSources[source.id] = true
				}
			}
			unit.Domain.Extractors = append(unit.Domain.Extractors, cloudformation.NewExtractor(*unit.CloudFormation))
			unit.Linkers = append(unit.Linkers, cloudformation.NewLinker(*unit.CloudFormation, options))
		}
		out.domains = append(out.domains, unit.Domain)
		out.linkers = append(out.linkers, unit.Linkers...)
		typesWithoutText = append(typesWithoutText, unit.TypesWithoutText...)
		typesNotNamed = append(typesNotNamed, unit.TypesNotNamed...)
	}
	// What decision records, requirements, issues and the documents that say how things are say
	// of the settings, once every domain wrote its records (ADR 0057).
	definitions := make([]*core.DomainDefinition, len(out.domains))
	for i, domain := range out.domains {
		definitions[i] = domain.Definition
	}
	out.linkers = append(out.linkers, domaindocs.NewSettingsLinker(definitions))
	// The reference linker runs last, so that it sees every entity the domains produced.
	out.linkers = append(out.linkers, pipeline.NewReferenceLinker(pipeline.ReferenceLinkerOptions{
		TypesWithoutText: typesWithoutText,
		TypesNotNamed:    typesNotNamed,
		// A commit message of the repository, or a comment or a commit a tracker holds.
		Messages: func(item core.SourceItem) (string, bool) {
			if label, ok := sourcegit.CommitLabel(item); ok {
				return label, true
			}
			return workitem.MessageLabel(item)
		},
	}))
	// What the front matter of decision records says of each other, after the reference linker,
	// whose references it does not make twice (ADR 0186).
	out.linkers = append(out.linkers, domaindocs.NewDecisionRelationsLinker())
	// The rules of decision records, held to the values the index states and to each other,
	// once the edges between records are made (ADR 0191).
	out.linkers = append(out.linkers, domaindocs.NewRulesLinker())
	// The tests decision records name, looked up in the files that declare them (ADR 0194).
	out.linkers = append(out.linkers, domaindocs.NewHeldByLinker(testReaders))
	return out, nil
}

type openedIndex struct {
	index *core.Index
	graph *core.Graph
	// The words of the texts behind the evidence, or nil (ADR 0102).
	words query.Words
}

func (p *project) registry() (*core.TypeRegistry, *core.Failure) {
	definitions := make([]*core.DomainDefinition, len(p.domains))
	for i, domain := range p.domains {
		definitions[i] = domain.Definition
	}
	return core.NewTypeRegistry(definitions)
}

// openIndex loads the index and builds its graph with the project's domains, and refuses an index
// that holds a detected secret, which an earlier version or a hand may have written: every command
// that reads an index reads it here, so each refuses it alike (ADR 0099, decision 8). The failure
// codes are no_index, invalid_index and secret_detected.
func openIndex(p *project) (*openedIndex, *core.Failure) {
	opened, failure := loadIndex(p)
	if failure != nil {
		return nil, failure
	}
	if found := pipeline.ScanForSecrets(opened.index); len(found) > 0 {
		return nil, secretDetected(found)
	}
	// An index written by other rules for secrets is read, and said so, once (ADR 0099, decision 9).
	if rulesChanged(p) && !p.warnedRules && p.warn != nil {
		p.warnedRules = true
		p.warn(otherRulesWarning)
	}
	return opened, nil
}

// secretDetected is how a command refuses an index that holds a detected secret: where, as doctor
// says it, never the text (ADR 0099, decision 9).
func secretDetected(found []pipeline.SecretFinding) *core.Failure {
	place := found[0].Kind + " " + found[0].RecordID + " (" + found[0].Field + ")"
	if len(found) > 1 {
		place += " and " + number(len(found)-1) + " more"
	}
	return fail("secret_detected", `The index holds a detected secret, at `+place+`. Run "atlas index" again.`)
}

// What a command that reads an index written by other rules for secrets says, in one line.
const otherRulesWarning = `warning: The index was written by other rules for secrets. Run "atlas index --full" to write it by these.` + "\n"

// rulesChanged says whether the index was written by other rules for secrets than these, as the
// header of what the run remembers says. False when nothing says.
func rulesChanged(p *project) bool {
	line, found := storage.LoadStateHeader(p.atlasDirectory)
	if !found {
		return false
	}
	header, _, ok := readState(line)
	return ok && header.secretRules != pipeline.SecretRulesVersion
}

// rulesRefusal is how a command that would send a text to a model refuses an index written by
// other rules for secrets: what they left in it was judged by rules no longer held (ADR 0099,
// decision 9).
func rulesRefusal(p *project) *core.Failure {
	if !rulesChanged(p) {
		return nil
	}
	return fail(secretRulesChanged, `The index was written by other rules for secrets: nothing is sent to a model until "atlas index --full" writes it by these.`)
}

// The code of rulesRefusal.
const secretRulesChanged = "secret_rules_changed"

// loadIndex is openIndex without the scan: for doctor, which says where the secrets are.
func loadIndex(p *project) (*openedIndex, *core.Failure) {
	index, failure, err := storage.LoadIndex(p.atlasDirectory)
	if err != nil {
		// The cause may name a local path, so it is not repeated.
		return nil, fail("invalid_index", indexFile+" could not be read")
	}
	if failure != nil {
		if failure.Code == "not_found" {
			return nil, fail("no_index", "No "+indexFile+`. Run "atlas index".`)
		}
		return nil, fail("invalid_index", failure.Message)
	}
	registry, failure := p.registry()
	if failure != nil {
		return nil, fail("invalid_index", failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		messages := make([]string, 0, 20)
		for _, issue := range issues[:min(len(issues), 20)] {
			messages = append(messages, issue.Message)
		}
		return nil, fail("invalid_index", "The index does not build:\n"+strings.Join(messages, "\n"))
	}
	return &openedIndex{index: index, graph: graph, words: wordsOf(p)}, nil
}

// featureWords is a list of words of the table of features.
var featureWords = schema.Optional(schema.Array(core.Text(60)).Max(50))

// featureRulesSchema is what a configuration may add to the table features are read by (ADR
// 0029): rows, never a replacement of the table.
var featureRulesSchema = schema.Object(
	schema.Field{Key: "requirementCategoryEnds", Schema: featureWords},
	schema.Field{Key: "designCategoryEnds", Schema: featureWords},
	schema.Field{Key: "nameEnds", Schema: featureWords},
	schema.Field{Key: "requirementFolders", Schema: featureWords},
	schema.Field{Key: "designFolders", Schema: featureWords},
	schema.Field{Key: "crossCutting", Schema: featureWords},
	schema.Field{Key: "foundations", Schema: featureWords},
	schema.Field{Key: "subFeatureLists", Schema: featureWords},
	schema.Field{Key: "screenLists", Schema: featureWords},
	schema.Field{Key: "menuLists", Schema: featureWords},
	schema.Field{Key: "apiLists", Schema: featureWords},
	schema.Field{Key: "commandLists", Schema: featureWords},
	schema.Field{Key: "openQuestions", Schema: featureWords},
	schema.Field{Key: "userFacingCategories", Schema: featureWords},
	// What a document is, by a word of its name, before the table (ADR 0031).
	schema.Field{Key: "userFacingNames", Schema: featureWords},
	schema.Field{Key: "operatorNames", Schema: featureWords},
	schema.Field{Key: "technicalNames", Schema: featureWords},
	schema.Field{Key: "procedureNames", Schema: featureWords},
	schema.Field{Key: "ruleNames", Schema: featureWords},
	schema.Field{Key: "mechanismNames", Schema: featureWords},
	schema.Field{Key: "userHeadings", Schema: featureWords},
	schema.Field{Key: "technicalCategories", Schema: featureWords},
)

// featureRulesOf is the table features are read by, for each source that asks for them.
func featureRulesOf(sources []sourceConfig) map[string]domainfeatures.Rules {
	out := map[string]domainfeatures.Rules{}
	for _, source := range sources {
		if source.features {
			out[source.id] = domainfeatures.DefaultRules().With(source.featureRules)
		}
	}
	return out
}

// featureRulesFrom reads the rows a configuration adds, already checked by featureRulesSchema.
func featureRulesFrom(object jsonx.Object) domainfeatures.Rules {
	words := func(key string) []string {
		value, _ := object.Get(key)
		list, _ := value.([]any)
		out := make([]string, len(list))
		for i, word := range list {
			out[i] = word.(string)
		}
		return out
	}
	return domainfeatures.Rules{
		CategoryEnds: map[string][]string{domainfeatures.RoleRequirements: words("requirementCategoryEnds"), domainfeatures.RoleDesign: words("designCategoryEnds")},
		NameEnds:     words("nameEnds"),
		Folders:      map[string][]string{domainfeatures.RoleRequirements: words("requirementFolders"), domainfeatures.RoleDesign: words("designFolders")},
		CrossCutting: words("crossCutting"), Foundations: words("foundations"), SubFeatureLists: words("subFeatureLists"),
		EntryLists: map[string][]string{
			domainfeatures.EntryScreen: words("screenLists"), domainfeatures.EntryMenu: words("menuLists"),
			domainfeatures.EntryAPI: words("apiLists"), domainfeatures.EntryCommand: words("commandLists"),
		},
		OpenQuestions: words("openQuestions"),
		UserFacing:    words("userFacingCategories"), Technical: words("technicalCategories"),
		// What a configuration says a document is, it is, whatever its headings say.
		Kinds: []domainfeatures.KindRow{
			{Kind: domainfeatures.KindFeature, Words: words("userFacingNames"), EvenWhenReached: true},
			{Kind: domainfeatures.KindOperator, Words: words("operatorNames"), EvenWhenReached: true},
			{Kind: domainfeatures.KindTechnical, Words: words("technicalNames"), EvenWhenReached: true},
			{Kind: domainfeatures.KindProcedure, Words: words("procedureNames"), EvenWhenReached: true},
			{Kind: domainfeatures.KindRule, Words: words("ruleNames"), EvenWhenReached: true},
			{Kind: domainfeatures.KindMechanism, Words: words("mechanismNames"), EvenWhenReached: true},
		},
		UserHeadings: words("userHeadings"),
	}
}
