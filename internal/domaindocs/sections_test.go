package domaindocs

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const specification = `# 注文システム 仕様書

この文書は注文システムの仕様を定める。

## 1. 概要

利用者は Web から注文する。

### 1.1 利用者

` + "```" + `
# not a heading: inside a fence
` + "```" + `

店舗の担当者と購入者。

## 2. Architecture

The API writes orders to a queue.

## 2. Architecture

A second heading with the same text.
`

func TestSectionsOfADocument(t *testing.T) {
	extractor := SectionExtractor{Sources: map[string]bool{"src:repo": true}}
	if !extractor.AppliesTo(item("docs/spec.md")) || extractor.AppliesTo(item("main.tf")) {
		t.Fatal("a section extractor reads Markdown documents of the sources it is given and nothing else")
	}
	other := item("docs/spec.md")
	other.Locator.SourceID = "src:other"
	if extractor.AppliesTo(other) {
		t.Error("a source that did not ask for sections has none")
	}
	library := item("pages/123")
	library.MediaType = workitem.DocumentMediaType
	if !extractor.AppliesTo(library) {
		t.Error("a document a library source hands over has sections too")
	}

	result := extract(t, extractor, "docs/spec.md", specification)
	type want struct{ name, description, lines, parent string }
	wanted := map[string]want{
		"section:src:repo/docs/spec.md:1":     {"注文システム 仕様書", "注文システム 仕様書", "1-23", ""},
		"section:src:repo/docs/spec.md:1.1":   {"1. 概要", "注文システム 仕様書 › 1. 概要", "5-15", "section:src:repo/docs/spec.md:1"},
		"section:src:repo/docs/spec.md:1.1.1": {"1.1 利用者", "注文システム 仕様書 › 1. 概要 › 1.1 利用者", "9-15", "section:src:repo/docs/spec.md:1.1"},
		"section:src:repo/docs/spec.md:1.2":   {"2. Architecture", "注文システム 仕様書 › 2. Architecture", "17-19", "section:src:repo/docs/spec.md:1"},
		"section:src:repo/docs/spec.md:1.3":   {"2. Architecture", "注文システム 仕様書 › 2. Architecture", "21-23", "section:src:repo/docs/spec.md:1"},
	}
	if len(result.Entities) != len(wanted) {
		t.Fatalf("%d sections: %+v", len(result.Entities), result.Entities)
	}
	parents := map[string]string{}
	for _, edge := range result.Relationships {
		if edge.Type != "part_of" {
			t.Errorf("an edge that is not part_of: %+v", edge)
		}
		parents[edge.From] = edge.To
	}
	for _, entity := range result.Entities {
		expected, found := wanted[entity.ID]
		if !found {
			t.Errorf("unexpected section %s", entity.ID)
			continue
		}
		if entity.Type != SectionType || entity.Name != expected.name || entity.Description != expected.description ||
			linesOf(result, entity.EvidenceIDs) != expected.lines || parents[entity.ID] != expected.parent || entity.Status != core.ConfirmedFact {
			t.Errorf("%s: %q %q lines %s parent %q [%s]", entity.ID, entity.Name, entity.Description, linesOf(result, entity.EvidenceIDs), parents[entity.ID], entity.Status)
		}
	}
	// The text of a section is not in the index: only its heading and where it is.
	for _, entity := range result.Entities {
		if strings.Contains(entity.Name+entity.Description, "利用者は Web") {
			t.Errorf("%s holds text of the document", entity.ID)
		}
	}
	if len(result.Claims) != 0 {
		t.Errorf("a section makes no claim: %+v", result.Claims)
	}
}

func TestADocumentWithoutHeadingsHasNoSections(t *testing.T) {
	result := extract(t, SectionExtractor{Sources: map[string]bool{"src:repo": true}}, "notes.md", "Just a line.\nAnother.\n")
	if len(result.Entities)+len(result.Relationships)+len(result.Evidence) != 0 {
		t.Errorf("%+v", result)
	}
}

func TestTheSectionsDomain(t *testing.T) {
	domain := SectionsDomain(map[string]bool{"src:repo": true})
	if domain.Definition.ID != "sections" || len(domain.Definition.EntityTypes) != 1 || domain.Definition.EntityTypes[0].Name != SectionType {
		t.Errorf("%+v", domain.Definition)
	}
	if _, failure := core.NewTypeRegistry([]*core.DomainDefinition{domain.Definition}); failure != nil {
		t.Error(failure)
	}
}
