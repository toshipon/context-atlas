package integration

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaincode/languages"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/paritytest"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/terraform"
)

// projectOf reads a generated project: a line `@@ path` starts a file; the lines after it are
// its content.
func projectOf(input string) map[string]string {
	files := map[string]string{}
	path := "README.md"
	for _, line := range strings.Split(input, "\n") {
		if rest, ok := strings.CutPrefix(line, "@@ "); ok {
			path = rest
			continue
		}
		files[path] += line + "\n"
	}
	return files
}

// builtIn wires the three domains as the command line does.
func builtIn(messages func(core.SourceItem) (string, bool)) ([]core.DomainAdapter, []pipeline.Linker) {
	code, codeLinker := domaincode.New(domaincode.Options{
		ManifestReaders:  []domaincode.ManifestReader{languages.NpmManifest{}, languages.PythonManifest{}},
		ImportExtractors: []domaincode.ImportExtractor{languages.EcmascriptImports{}, languages.PythonImports{}},
	})
	reference := pipeline.NewReferenceLinker(pipeline.ReferenceLinkerOptions{TypesWithoutText: domaincode.TypesWithoutText, Messages: messages})
	return []core.DomainAdapter{domaindocs.Domain(), domainaws.Domain(), code}, []pipeline.Linker{terraform.NewLinker(domainaws.Vocabulary()), codeLinker, reference}
}

func indexProject(input string) any {
	adapter := &memsource.Adapter{SourceID: "src:project", Files: projectOf(input)}
	domains, linkers := builtIn(nil)
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{
			Record:  core.Source{ID: "src:project", Adapter: "memory", Description: "Project files", Availability: "available"},
			Adapter: adapter,
		}},
		Domains: domains,
		Linkers: linkers,
		Now:     "2026-11-27T00:00:00.000Z",
	})
	if err != nil {
		return err.Error()
	}
	if failure != nil {
		return jsonx.Object{{Key: "ok", Value: false}, {Key: "error", Value: jsonx.Object{{Key: "code", Value: failure.Code}, {Key: "message", Value: failure.Message}}}}
	}
	text, err := core.SerializeIndex(index)
	if err != nil {
		return err.Error()
	}
	return jsonx.Object{{Key: "index", Value: text}, {Key: "report", Value: report}}
}

// 250 generated projects, each a few files of Markdown, Terraform, manifests and code with
// lines in the wrong places, indexed with every domain: the index and the report are the
// reference implementation's, to the byte.
func TestGeneratedProjectsIndexAsTheReferenceDid(t *testing.T) {
	paritytest.Check(t, "domains.json", "projects", indexProject)
}
