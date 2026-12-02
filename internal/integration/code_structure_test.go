package integration

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaincode/languages"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// M14: the code structure domain on the fixture with files in three languages. The ground
// truth holds the index an ideal extractor would produce with import extractors for two of the
// languages. Each test derives what it expects from that, for the configuration it runs.
const (
	codeFixture = "synthetic-code-project"
	codeSource  = "src:inventory-repo"
)

var manifests = []domaincode.ManifestReader{languages.NpmManifest{}, languages.PythonManifest{}}

func indexCode(t *testing.T, extractors ...domaincode.ImportExtractor) extraction {
	t.Helper()
	domain, linker := domaincode.New(domaincode.Options{ManifestReaders: manifests, ImportExtractors: extractors})
	return indexFixture(t, codeFixture, codeSource, []core.DomainAdapter{domain}, linker)
}

func sortedKeys(keys []string) []string {
	out := append([]string{}, keys...)
	sort.Strings(out)
	return out
}

// structureOf returns directories, files and packages, and the containment and dependency
// edges between them.
func structureOf(index *core.Index) ([]string, []string) {
	ids := map[string]bool{}
	entities := entityKeys(index.Entities, func(entity *core.Entity) bool {
		mine := strings.HasPrefix(entity.Type, "code:")
		if mine {
			ids[entity.ID] = true
		}
		return mine
	})
	edges := edgeKeys(index.Relationships, func(edge *core.Relationship) bool {
		return (edge.Type == "part_of" || edge.Type == "depends_on") && ids[edge.From] && ids[edge.To]
	})
	return sortedKeys(entities), sortedKeys(edges)
}

func filesOf(index *core.Index) []string {
	out := []string{}
	for _, entity := range index.Entities {
		if entity.Type == "code:file" {
			out = append(out, entity.ID)
		}
	}
	return sortedKeys(out)
}

func notAnalysed(index *core.Index) []string {
	out := []string{}
	for _, claim := range index.Claims {
		if claim.Status == core.Unknown && strings.HasSuffix(claim.ID, "/imports-not-analysed") {
			out = append(out, claim.SubjectIDs...)
		}
	}
	return sortedKeys(out)
}

func importsOf(index *core.Index) []string {
	return sortedKeys(edgeKeys(index.Relationships, func(edge *core.Relationship) bool { return edge.Type == "code:imports" }))
}

func unresolvedClaims(index *core.Index) []string {
	out := []string{}
	for _, claim := range index.Claims {
		if claim.Status == core.Unknown && strings.HasSuffix(claim.ID, "/unresolved-imports") {
			out = append(out, claim.ID)
		}
	}
	return out
}

func sameStructure(t *testing.T, name string, got, want *core.Index) {
	t.Helper()
	gotEntities, gotEdges := structureOf(got)
	wantEntities, wantEdges := structureOf(want)
	same(t, name+": entities", gotEntities, wantEntities)
	same(t, name+": edges", gotEdges, wantEdges)
}

func TestCodeStructureLanguageIndependentLayer(t *testing.T) { // M14 a
	fixture := loadFixture(t, codeFixture, codeSource)
	extraction := indexCode(t)

	if !reflect.DeepEqual(domaincode.Definition(), fixture.domain) {
		t.Error("the vocabulary is not exactly what the fixture declares")
	}
	sameStructure(t, "the structure of the ground truth, exactly", extraction.index, fixture.index)
	entities, edges := structureOf(fixture.index)
	if len(entities) != 35 || len(edges) != 35 {
		t.Errorf("the ground truth has %d structural entities and %d edges, want 35 and 35", len(entities), len(edges))
	}
	if !strings.Contains(strings.Join(edges, "\n"), "package:@inventory/web -depends_on-> package:@inventory/shared") {
		t.Error("a declared dependency is missing")
	}
	same(t, "every file is reported as not analysed", notAnalysed(extraction.index), filesOf(fixture.index))
	if len(filesOf(fixture.index)) != 18 || len(importsOf(extraction.index)) != 0 {
		t.Errorf("%d files, %d import edges", len(filesOf(fixture.index)), len(importsOf(extraction.index)))
	}
	source := extraction.report.Sources[0]
	if len(extraction.report.Diagnostics) != 0 || source.Discovered != 18 || source.Extracted != 18 || len(source.Skipped.Keys()) != 0 {
		t.Errorf("something was dropped: %+v", source)
	}
}

func TestCodeStructureOneImportExtractor(t *testing.T) { // M14 b
	fixture := loadFixture(t, codeFixture, codeSource)
	for _, language := range []struct {
		name           string
		extractor      domaincode.ImportExtractor
		files, imports int
	}{
		{"ECMAScript", languages.EcmascriptImports{}, 5, 4},
		{"Python", languages.PythonImports{}, 4, 3},
	} {
		t.Run(language.name, func(t *testing.T) {
			extraction := indexCode(t, language.extractor)
			covered := func(id string) bool { return language.extractor.AppliesTo(strings.TrimPrefix(id, "file:")) }

			truth := edgeKeys(fixture.index.Relationships, func(edge *core.Relationship) bool {
				return edge.Type == "code:imports" && covered(edge.From)
			})
			same(t, "exactly that language's import edges", importsOf(extraction.index), sortedKeys(truth))
			if len(truth) != language.imports {
				t.Errorf("%d import edges in the ground truth, want %d", len(truth), language.imports)
			}
			others := []string{}
			for _, id := range filesOf(fixture.index) {
				if !covered(id) {
					others = append(others, id)
				}
			}
			same(t, "the gap is cleared for its files only", notAnalysed(extraction.index), others)
			if len(others) != 18-language.files {
				t.Errorf("%d files are not covered, want %d", len(others), 18-language.files)
			}
			// Every import of a covered file resolved, or was to something outside the project.
			if unresolved := unresolvedClaims(extraction.index); len(unresolved) != 0 {
				t.Errorf("unresolved: %v", unresolved)
			}
			sameStructure(t, "nothing changes in the structure", extraction.index, fixture.index)
		})
	}
}

// blind covers the same files as the real extractor and finds nothing in them.
type blind struct{ domaincode.ImportExtractor }

func (b blind) ExtractorID() string { return b.ImportExtractor.ExtractorID() + "-replacement" }
func (blind) FindImports(core.UntrustedText) []domaincode.ImportStatement {
	return []domaincode.ImportStatement{}
}

func TestCodeStructureRegisteringReplacingAndRemovingExtractors(t *testing.T) { // M14 c
	fixture := loadFixture(t, codeFixture, codeSource)
	ecmascript, python := languages.EcmascriptImports{}, languages.PythonImports{}
	notEcmascript := []string{}
	for _, key := range importsOf(fixture.index) {
		if from, _, _ := strings.Cut(key, " -"); !ecmascript.AppliesTo(strings.TrimPrefix(from, "file:")) {
			notEcmascript = append(notEcmascript, key)
		}
	}

	both := indexCode(t, ecmascript, python).index
	same(t, "two extractors give the import edges of the ground truth", importsOf(both), importsOf(fixture.index))
	same(t, "and its gaps", notAnalysed(both), notAnalysed(fixture.index))
	if len(importsOf(fixture.index)) != 7 || len(notAnalysed(fixture.index)) != 9 {
		t.Errorf("the ground truth has %d import edges and %d files not analysed", len(importsOf(fixture.index)), len(notAnalysed(fixture.index)))
	}
	same(t, "either order of registration", importsOf(indexCode(t, python, ecmascript).index), importsOf(fixture.index))

	replaced := indexCode(t, blind{ecmascript}, python).index
	same(t, "replacing one extractor changes only what it produced", importsOf(replaced), notEcmascript)
	// The replacement still covers the files, so they are analysed: it just found nothing.
	same(t, "its files are still analysed", notAnalysed(replaced), notAnalysed(fixture.index))
	sameStructure(t, "replaced", replaced, fixture.index)

	removed := indexCode(t, python).index
	same(t, "removing an extractor removes its edges", importsOf(removed), notEcmascript)
	if len(notAnalysed(removed)) != 9+5 {
		t.Errorf("%d files not analysed after removing an extractor, want 14", len(notAnalysed(removed)))
	}
	sameStructure(t, "removed", removed, fixture.index)
}

func TestCodeFixtureWithDocumentsAndReferences(t *testing.T) {
	fixture := loadFixture(t, codeFixture, codeSource)
	// What only a person or an agent wrote into the ground truth: a suspicion and a disagreement.
	handWritten := map[string]bool{
		"risk risk:duplicate-sku-check":                                           true,
		"risk:duplicate-sku-check -affects-> file:services/worker/worker/util.py": true,
		"claim:node-version-conflict":                                             true,
	}
	code, linker := domaincode.New(domaincode.Options{
		ManifestReaders:  manifests,
		ImportExtractors: []domaincode.ImportExtractor{languages.EcmascriptImports{}, languages.PythonImports{}},
	})
	domains := []core.DomainAdapter{code, domaindocs.Domain()}
	extraction := indexFixture(t, codeFixture, codeSource, domains, linker,
		pipeline.NewReferenceLinker(pipeline.ReferenceLinkerOptions{TypesWithoutText: domaincode.TypesWithoutText}))
	index := extraction.index

	withoutHandWritten := func(keys []string) []string {
		out := []string{}
		for _, key := range keys {
			if !handWritten[key] {
				out = append(out, key)
			}
		}
		return sortedKeys(out)
	}
	claimKeys := func(claims []core.Claim) []string {
		out := []string{}
		for _, claim := range claims {
			if !handWritten[claim.ID] {
				out = append(out, claim.ID+" ["+claim.Status+"] "+strings.Join(claim.SubjectIDs, ","))
			}
		}
		return sortedKeys(out)
	}
	// What the README names and the package at the root is part of, read since ADR 0021. The
	// ground truth was written before and is not changed for it: the explorer's tests use this
	// fixture as the one that records no project.
	readSince := map[string]bool{
		"project project:inventory-synthetic":                      true,
		"package:inventory -part_of-> project:inventory-synthetic": true,
	}
	withoutReadSince := func(keys []string) []string {
		out := []string{}
		for _, key := range keys {
			if !readSince[key] {
				out = append(out, key)
			}
		}
		if len(out) != len(keys)-1 {
			t.Errorf("not exactly one record of ADR 0021 among %d", len(keys))
		}
		return sortedKeys(out)
	}
	same(t, "entities, record for record", withoutReadSince(entityKeys(index.Entities, nil)), withoutHandWritten(entityKeys(fixture.index.Entities, nil)))
	same(t, "relationships, record for record", withoutReadSince(edgeKeys(index.Relationships, nil)), withoutHandWritten(edgeKeys(fixture.index.Relationships, nil)))
	same(t, "claims, record for record", claimKeys(index.Claims), claimKeys(fixture.index.Claims))
	if len(extraction.report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", extraction.report.Diagnostics)
	}

	// Standing and cited lines, for every record.
	locatorsOf := func(index *core.Index, evidenceIDs []string) string {
		out := []string{}
		for _, id := range evidenceIDs {
			for _, record := range index.Evidence {
				if record.ID != id {
					continue
				}
				locator := record.Locator.Path
				if lines := record.Locator.Lines; lines != nil {
					locator += ":" + number(lines.Start) + "-" + number(lines.End)
				}
				out = append(out, locator)
			}
		}
		return strings.Join(sortedKeys(out), ", ")
	}
	type standing struct{ status, locators string }
	truth := map[string]standing{}
	each := func(index *core.Index, visit func(id string, assertion *core.Assertion)) {
		for i := range index.Entities {
			visit(index.Entities[i].ID, &index.Entities[i].Assertion)
		}
		for i := range index.Relationships {
			visit(index.Relationships[i].ID, &index.Relationships[i].Assertion)
		}
		for i := range index.Claims {
			visit(index.Claims[i].ID, &index.Claims[i].Assertion)
		}
	}
	each(fixture.index, func(id string, assertion *core.Assertion) {
		truth[id] = standing{assertion.Status, locatorsOf(fixture.index, assertion.EvidenceIDs)}
	})
	// The records of ADR 0021, as they must stand.
	truth["project:inventory-synthetic"] = standing{core.ConfirmedFact, "README.md:1-3"}
	truth["rel:17/package:inventory/part_of/project:inventory-synthetic"] = standing{core.Inference, "README.md:1-3, package.json:2-2"}
	each(index, func(id string, assertion *core.Assertion) {
		want, known := truth[id]
		if !known || want.status != assertion.Status {
			t.Errorf("%s: %s (truth: %q)", id, assertion.Status, want.status)
		}
		if got := locatorsOf(index, assertion.EvidenceIDs); known && got != want.locators {
			t.Errorf("%s cites %s, the ground truth %s", id, got, want.locators)
		}
	})

	// M2, on this index.
	confirmed, unsupported := confirmedAndUnsupported(index, verified(t, index, domains, codeSource, fixture.sourceAdapter))
	// 88 since ADR 0021: the project the README names.
	if confirmed != 88 || unsupported != 0 {
		t.Errorf("M2: %d confirmed records, %d with evidence that does not verify; want 88 and 0", confirmed, unsupported)
	}
}
