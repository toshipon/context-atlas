package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

const sectionsDocument = "# 仕様\n\n## REQ-001 Backup retention\n\nKeep backups for 14 days.\n\n## 構成\n\nThe app reads `REQ-001`.\n"

// sectionsProject is a source of documents with what its configuration says of sections, next to
// one that says it records none.
func sectionsProject(t *testing.T, flag string) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[
  {"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs"`+flag+`},
  {"id":"src:other","adapter":"filesystem","root":"other","description":"Other","sections":false}]}`,
		"docs/spec.md", sectionsDocument,
		"other/notes.md", "# Notes\n\nNothing.\n",
	)
}

func entitiesOfType(p *testProject, entityType string) []jsonx.Object {
	index, _ := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	var out []jsonx.Object
	for _, entity := range at(index, "entities").([]any) {
		if at(entity, "type") == entityType {
			out = append(out, entity.(jsonx.Object))
		}
	}
	return out
}

func TestASourceThatAsksForSectionsHasThem(t *testing.T) {
	p := sectionsProject(t, `,"sections":true`)
	if code, _, _ := p.with(nil, "index"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	sections := entitiesOfType(p, "sections:section")
	var names []string
	for _, section := range sections {
		if !strings.HasPrefix(at(section, "id").(string), "section:src:docs/") {
			t.Errorf("a section of a source that did not ask: %v", at(section, "id"))
		}
		names = append(names, at(section, "name").(string))
	}
	if strings.Join(names, "|") != "仕様|REQ-001 Backup retention|構成" {
		t.Errorf("sections %v", names)
	}
	// A section does not take the name of the requirement it heads: the requirement is still
	// what the text refers to.
	index, _ := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	found := false
	for _, edge := range at(index, "relationships").([]any) {
		if at(edge, "type") == "references" && at(edge, "to") == "requirement:REQ-001" {
			found = true
		}
		if at(edge, "type") == "references" && strings.HasPrefix(at(edge, "from").(string), "section:") {
			t.Errorf("a section is the start of a reference: %v", edge)
		}
	}
	if !found {
		t.Error("the mention of REQ-001 no longer names the requirement")
	}
}

// Sections are recorded unless a source says not to (ADR 0095): what a document says step by
// step, the terms it defines, and the features read from its headings rest on them.
func TestASourceWithoutTheKeyHasSections(t *testing.T) {
	p := sectionsProject(t, "")
	if code, _, _ := p.with(nil, "index"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if sections := entitiesOfType(p, "sections:section"); len(sections) != 3 {
		t.Errorf("%d sections", len(sections))
	}
}

func TestASourceThatSaysNotHasNoSections(t *testing.T) {
	p := sectionsProject(t, `,"sections":false`)
	if code, _, _ := p.with(nil, "index"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if sections := entitiesOfType(p, "sections:section"); len(sections) != 0 {
		t.Errorf("%d sections", len(sections))
	}
}
