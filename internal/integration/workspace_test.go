package integration

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// indexWorkspace runs the documentation domain with its linker, then the code structure
// linker, over files held in memory, and optionally again with what the first run remembered.
func indexWorkspace(t *testing.T, memory *pipeline.Memory, files map[string]string) *core.Index {
	t.Helper()
	code, structure := domaincode.New(domaincode.Options{ManifestReaders: []domaincode.ManifestReader{toyManifest{}}})
	adapter := &memsource.Adapter{SourceID: "src:workspace", Files: files}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: adapter.Record(), Adapter: adapter}},
		Domains: []core.DomainAdapter{domaindocs.Domain(), code},
		Linkers: []pipeline.Linker{domaindocs.NewWorkspaceLinker(), structure},
		Now:     now,
		Memory:  memory,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	if len(report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %+v", report.Diagnostics)
	}
	return index
}

func recordsOfType(index *core.Index, entityType string) []string {
	out := []string{}
	for _, entity := range index.Entities {
		if entity.Type == entityType {
			out = append(out, entity.ID+" "+entity.Status+" ["+cited(index, entity.EvidenceIDs)+"] "+entity.Name+": "+entity.Description)
		}
	}
	sort.Strings(out)
	return out
}

const workspaceInfraReadme = "# Tsumiki Infrastructure\n\n## 概要\n\nTsumiki の Azure 基盤です。\n\n## 機能\n\n- ネットワーク: 仮想ネットワークを作る。\n\n### 設計原則\n\n- 環境依存の値を持たない。\n"

// A workspace holds repositories side by side and has no README of its own. Each directory at
// its top whose README has a title is a project, as an inference: where the README is says so,
// not what it says (ADR 0026). What the README says about the project is read as at the root.
func TestTheProjectsOfAWorkspace(t *testing.T) {
	files := map[string]string{
		"tsumiki-infra/README.md":            workspaceInfraReadme,
		"tsumiki-infra/modules/network/a.tf": "",
		"tsumiki-docs/README.md":             "# tsumiki-docs\n\n設計書と運用手順を置くリポジトリです。\n\n## ドキュメント執筆ルール\n\n- 日本語で書く。\n",
		"tsumiki-docs/guide/README.md":       "# Not a project: it is not at the top\n",
		"notes/README.md":                    "No title: names no project.\n",
		"tools/manifest.pkg":                 "name tools\n",
		"tools/README.md":                    "# Tools\n\nScripts of the workspace.\n",
		"loose.md":                           "# A document at the top that is not a README\n",
	}
	index := indexWorkspace(t, nil, files)
	same(t, "a project per repository", recordsOfType(index, "project"), []string{
		"project:tools inference [tools/README.md:1] Tools: Scripts of the workspace.",
		"project:tsumiki-docs inference [tsumiki-docs/README.md:1] tsumiki-docs: 設計書と運用手順を置くリポジトリです。",
		"project:tsumiki-infrastructure inference [tsumiki-infra/README.md:1,tsumiki-infra/README.md:5] Tsumiki Infrastructure: Tsumiki の Azure 基盤です。",
	})
	same(t, "what each can do, as its README says", recordsOfType(index, "capability"), []string{
		"capability:tsumiki-infrastructure/" + keyOfName("ネットワーク") + " confirmed_fact [tsumiki-infra/README.md:9] ネットワーク: ネットワーク: 仮想ネットワークを作る。",
	})
	same(t, "the rules each follows, as inferred decisions", recordsOfType(index, "decision"), []string{
		"decision:tsumiki-docs/" + keyOfName("日本語で書く。") + " inference [tsumiki-docs/README.md:7] 日本語で書く。: 日本語で書く。",
		"decision:tsumiki-infrastructure/" + keyOfName("環境依存の値を持たない。") + " inference [tsumiki-infra/README.md:13] 環境依存の値を持たない。: 環境依存の値を持たない。",
	})
	// A package whose manifest is at the top of a repository is part of the project there.
	if got := strings.Join(edgesWith(index, "part_of"), "\n"); !strings.Contains(got, "package:tools -> project:tools [tools/manifest.pkg:1,tools/README.md:1]") {
		t.Errorf("the package of a repository is part of its project:\n%s", got)
	}
	for _, entity := range index.Entities {
		if entity.Type == "project" && (entity.Confidence <= 0 || entity.Confidence >= 1) {
			t.Errorf("a project of a workspace is an inference: %+v", entity)
		}
	}

	// What a later run remembers gives the same index, without reading a README again.
	memory := pipeline.NewMemory()
	first := indexWorkspace(t, memory, files)
	again := indexWorkspace(t, memory, files)
	sameStructure(t, "an update writes what a full rebuild writes", again, first)
}

// A README at the root names the project, and the directories under it are parts of it, not
// projects of their own.
func TestAReadmeAtTheRootIsNotAWorkspace(t *testing.T) {
	index := indexWorkspace(t, nil, map[string]string{
		"README.md":      "# Kura\n\nKura keeps stock.\n",
		"docs/README.md": "# Docs\n\nThe documentation.\n",
	})
	same(t, "one project", recordsOfType(index, "project"), []string{
		"project:kura confirmed_fact [README.md:1] Kura: Kura keeps stock.",
	})
}

func keyOfName(name string) string { return pipeline.RecordKey(name) }
