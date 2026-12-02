package pipeline

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

var plainFiles = []string{
	"a.notes", "entity component:a Alpha\nentity component:b Beta\nedge component:a component:b",
	"docs/b.notes", "claim component:a Alpha is first.",
	"README.md", "# Not for this extractor",
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func serialized(t *testing.T, index *core.Index) string {
	t.Helper()
	text, err := core.SerializeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func limits(pairs ...any) jsonx.Object {
	out := jsonx.Object{}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, jsonx.Member{Key: pairs[i].(string), Value: float64(pairs[i+1].(int))})
	}
	return out
}

func TestRunIndexPipeline(t *testing.T) {
	t.Run("discovers, extracts, validates and merges into an index that builds", func(t *testing.T) {
		source := memorySource(plainFiles...)
		result := run(t, Input{Sources: sources(source)})
		same(t, "records", idsOf(result.index), recordIDs{
			evidence:      []string{"ev:a.notes#L1", "ev:a.notes#L2", "ev:a.notes#L3", "ev:docs/b.notes#L1"},
			entities:      []string{"component:a", "component:b"},
			relationships: []string{"rel:11/component:a/depends_on/component:b"},
			claims:        []string{"claim:component:a/1"},
		})
		same(t, "sources", result.index.Sources, []core.Source{source.source().Record})
		mustBuild(t, result.index)
		counted0 := result.report.Sources[0]
		if len(result.report.Sources) != 1 || counted0.SourceID != testSourceID || counted0.Discovered != 3 || counted0.Extracted != 2 {
			t.Errorf("source report: %+v", counted0)
		}
		same(t, "skipped", counted(&counted0.Skipped), []string{"no_extractor 1"})
		records := result.report.Records
		if records.Sources != 1 || records.Evidence != 4 || records.Entities != 2 || records.Relationships != 1 || records.Claims != 1 {
			t.Errorf("record counts: %+v", records)
		}
		if len(result.report.Diagnostics) != 0 || len(result.report.LimitsHit) != 0 {
			t.Errorf("diagnostics %v, limits %v", result.report.Diagnostics, result.report.LimitsHit)
		}
		// A document no extractor applies to is not read.
		same(t, "read", source.read(), []string{"a.notes", "docs/b.notes"})
	})

	t.Run("gives the same bytes for the same input, whatever order discovery uses", func(t *testing.T) {
		first := run(t, Input{Sources: sources(memorySource(plainFiles...))})
		reordered := memorySource(plainFiles[4], plainFiles[5], plainFiles[2], plainFiles[3], plainFiles[0], plainFiles[1])
		second := run(t, Input{Sources: sources(reordered), Limits: limits("concurrency", 1)})
		if serialized(t, second.index) != serialized(t, first.index) {
			t.Error("the bytes depend on the order of discovery")
		}
	})

	t.Run("produces evidence whose hashes verify against the source", func(t *testing.T) {
		source := memorySource(plainFiles...)
		index := run(t, Input{Sources: sources(source)}).index
		var ids []string
		for _, record := range index.Evidence {
			ids = append(ids, record.ID)
		}
		outcomes, failure := core.FetchEvidence(context.Background(), mustBuild(t, index), ids, map[string]core.SourceAdapter{testSourceID: source}, core.FetchOptions{})
		if failure != nil || len(outcomes) != 4 {
			t.Fatal(failure, outcomes)
		}
		for _, outcome := range outcomes {
			if outcome.Outcome != core.OutcomeFetched {
				t.Errorf("%s: %s", outcome.EvidenceID, outcome.Outcome)
			}
		}
	})

	t.Run("counts what it skipped and why, and indexes the rest", func(t *testing.T) {
		source := memorySource(
			"ok.notes", "entity component:ok Fine",
			"big.notes", "entity component:big Big",
			"lying.notes", "entity component:lying "+strings.Repeat("x", 300),
			"binary.notes", "entity component:bin \x00\x01",
			"gone.notes", "entity component:gone Gone",
			"denied.notes", "entity component:denied Denied",
			"broken.notes", "entity component:broken Broken",
			"slow.notes", "entity component:slow Slow",
		)
		source.reportedSizes = map[string]int64{"big.notes": 10_000, "lying.notes": 10}
		source.failures = map[string]any{
			"gone.notes":   core.SourceFetchResult{Reason: core.ReasonNotFound},
			"denied.notes": core.SourceFetchResult{Reason: core.ReasonPermissionDenied},
			"broken.notes": "throw",
			"slow.notes":   "hang",
		}
		result := run(t, Input{Sources: sources(source), Limits: limits("maxBytesPerDocument", 200, "timeoutMs", 20)})
		same(t, "entities", idsOf(result.index).entities, []string{"component:ok"})
		skipped := &result.report.Sources[0].Skipped
		for reason, want := range map[string]int{"too_large": 2, "binary": 1, "not_found": 1, "permission_denied": 1, "adapter_error": 1, "timeout": 1} {
			if skipped.Of(reason) != want {
				t.Errorf("%s: %d, want %d", reason, skipped.Of(reason), want)
			}
		}
		if len(skipped.Keys()) != 6 {
			t.Errorf("skipped: %v", counted(skipped))
		}
		// An oversized document is refused on its reported size, before any read.
		if strings.Contains(strings.Join(source.read(), " "), "big.notes") {
			t.Error("the oversized document was read")
		}
		if strings.Contains(jsonx.Stringify(result.report, 0), "/secret/path") {
			t.Error("the report repeats the text of an error")
		}
	})

	t.Run("refuses a source that reaches the network unless the caller authorizes it", func(t *testing.T) {
		network := func() *memory {
			source := memorySource("a.notes", "entity component:a Alpha")
			source.network = true
			return source
		}
		refused := run(t, Input{Sources: sources(network())})
		same(t, "entities", idsOf(refused.index).entities, []string{})
		same(t, "skipped", counted(&refused.report.Sources[0].Skipped), []string{"network_not_authorized 1"})
		if refused.report.Sources[0].Discovered != 0 {
			t.Error("the source was listed")
		}
		allowed := run(t, Input{Sources: sources(network()), AllowNetwork: true})
		same(t, "allowed", idsOf(allowed.index).entities, []string{"component:a"})
	})

	// A source that cannot be listed to the end ends the run. There is no index of the rest: it
	// would be one that lost what it held of that source.
	stopped := func(t *testing.T, name string, input Input, reason string) {
		t.Helper()
		input.Domains, input.Now = []core.DomainAdapter{notesDomain}, testNow
		index, report, failure, err := Run(input)
		if err != nil || failure == nil || failure.Code != FailureSourceUnavailable || index != nil {
			t.Fatalf("%s: %v %v, an index: %v", name, failure, err, index != nil)
		}
		if report == nil || report.Sources[0].Failed != reason {
			t.Fatalf("%s: the report does not say which source, or why: %+v", name, report)
		}
		same(t, name+": skipped", counted(&report.Sources[0].Skipped), []string{reason + " 1"})
		if strings.Contains(jsonx.Stringify(report, 0)+failure.Message, "/secret/path") {
			t.Errorf("%s: the report or the failure repeats the text of an error", name)
		}
	}
	t.Run("ends when a source cannot be listed, without repeating the error", func(t *testing.T) {
		source := memorySource()
		source.discoverError = true
		stopped(t, "an error without a reason", Input{Sources: sources(source)}, "adapter_error")
	})

	t.Run("ends when a source cannot be listed to the end, and says why when the adapter names the reason", func(t *testing.T) {
		for _, reason := range []string{core.ReasonRateLimited, core.ReasonTimeout, core.ReasonPermissionDenied, core.ReasonNotFound} {
			source := memorySource(plainFiles...)
			source.discoverFails = fmt.Errorf("page 3 of /secret/path: %w", &core.SourceError{Reason: reason})
			stopped(t, reason, Input{Sources: sources(source)}, reason)
			// Nothing of what it did list was asked for.
			same(t, reason+": read", source.read(), []string{})
		}
	})

	t.Run("stops listing at maxItems and says so", func(t *testing.T) {
		var files []string
		for n := 0; n < 5; n++ {
			files = append(files, fmt.Sprintf("f%d.notes", n), fmt.Sprintf("entity component:%d N", n))
		}
		result := run(t, Input{Sources: sources(memorySource(files...)), Limits: limits("maxItems", 3)})
		if len(result.index.Entities) != 3 {
			t.Errorf("%d entities", len(result.index.Entities))
		}
		same(t, "limits", result.report.LimitsHit, []string{"maxItems"})
	})

	t.Run("rejects a request it cannot honour", func(t *testing.T) {
		source := memorySource(plainFiles...)
		other := source.source()
		other.Record.Adapter = "other"
		domains := []core.DomainAdapter{notesDomain}
		for name, input := range map[string]Input{
			"a limit of zero":            {Sources: sources(source), Domains: domains, Now: testNow, Limits: limits("maxItems", 0)},
			"a source listed twice":      {Sources: sources(source, source), Domains: domains, Now: testNow},
			"another adapter than named": {Sources: []IndexSource{other}, Domains: domains, Now: testNow},
			"a domain registered twice":  {Sources: sources(source), Domains: []core.DomainAdapter{notesDomain, notesDomain}, Now: testNow},
			"a time that is not one":     {Sources: sources(source), Domains: domains, Now: "yesterday"},
			"no source":                  {Domains: domains, Now: testNow},
		} {
			if _, _, failure, err := Run(input); err != nil || failure == nil || failure.Code != "invalid_request" {
				t.Errorf("%s: %v %v", name, failure, err)
			}
		}
	})
}

func custom(build func(records *RecordBuilder, content string) core.ExtractionResult) core.DomainAdapter {
	return domainWith(extractor{id: "custom", applies: suffix(".x"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
		return build(NewRecordBuilder("custom", item, content), content), nil
	}})
}

func TestValidationOfWhatExtractorsReturn(t *testing.T) {
	entity := func(records *RecordBuilder, id string, evidence ...core.Evidence) {
		records.Entity(id, "component", id, "Test entity.", "", Asserted{Evidence: evidence})
	}
	runWith := func(t *testing.T, domain core.DomainAdapter, files ...string) ran {
		if files == nil {
			files = []string{"a.x", "one\ntwo"}
		}
		return run(t, Input{Sources: sources(memorySource(files...)), Domains: []core.DomainAdapter{domain}})
	}

	t.Run("drops a record that breaks the schema and keeps the rest", func(t *testing.T) {
		result := runWith(t, custom(func(records *RecordBuilder, _ string) core.ExtractionResult {
			evidence := records.Evidence(&core.Lines{Start: 1, End: 1}, "")
			entity(records, "component:good", evidence)
			records.Entity("component:bad", "component", "hidden\U0000202etext", "Test entity.", "", Asserted{Evidence: []core.Evidence{evidence}})
			entity(records, "component:unconfirmed")
			return records.Result()
		}))
		same(t, "entities", idsOf(result.index).entities, []string{"component:good"})
		same(t, "diagnostics", codes(result.report), []string{"invalid_record component:bad", "invalid_record component:unconfirmed"})
	})

	t.Run("drops a record whose type no registered domain defines", func(t *testing.T) {
		result := runWith(t, custom(func(records *RecordBuilder, _ string) core.ExtractionResult {
			records.Entity("thing:a", "elsewhere:thing", "thing:a", "Test entity.", "", Asserted{Evidence: []core.Evidence{records.Evidence(nil, "")}})
			return records.Result()
		}))
		same(t, "entities", len(result.index.Entities), 0)
		same(t, "diagnostics", codes(result.report), []string{"unknown_type thing:a"})
	})

	t.Run("drops evidence that does not hash to the text it points at, and what cites it", func(t *testing.T) {
		result := runWith(t, custom(func(records *RecordBuilder, _ string) core.ExtractionResult {
			real := records.Evidence(&core.Lines{Start: 1, End: 1}, "")
			forged := records.Evidence(&core.Lines{Start: 2, End: 2}, "")
			forged.ContentHash = real.ContentHash
			entity(records, "component:real", real)
			out := records.Result()
			genuine := out.Entities[0]
			fake := genuine
			fake.ID, fake.EvidenceIDs = "component:forged", []string{forged.ID}
			out.Evidence = []core.Evidence{real, forged}
			out.Entities = []core.Entity{genuine, fake}
			return out
		}))
		ids := idsOf(result.index)
		same(t, "evidence", ids.evidence, []string{"ev:a.x#L1"})
		same(t, "entities", ids.entities, []string{"component:real"})
		same(t, "diagnostics", codes(result.report), []string{"evidence_mismatch ev:a.x#L2", "dangling_reference component:forged"})
	})

	t.Run("drops evidence that points at a document the extractor was not given", func(t *testing.T) {
		result := runWith(t, custom(func(records *RecordBuilder, content string) core.ExtractionResult {
			elsewhere := records.Evidence(nil, "")
			elsewhere.ID = "ev:other"
			elsewhere.Locator = core.Locator{SourceID: testSourceID, Path: "other.x"}
			elsewhere.ContentHash = core.ContentHashOf(content)
			return core.ExtractionResult{Evidence: []core.Evidence{elsewhere}}
		}))
		same(t, "evidence", len(result.index.Evidence), 0)
		same(t, "counts", counted(&result.report.DiagnosticCounts), []string{"evidence_mismatch 1"})
	})

	t.Run("merges identical records and drops records that disagree about one ID", func(t *testing.T) {
		domain := custom(func(records *RecordBuilder, content string) core.ExtractionResult {
			evidence := records.Evidence(nil, "")
			// Every file declares `shared` identically, and `clash` with its own text.
			records.Entity("component:shared", "component", "component:shared", "Test entity.", "", Asserted{Status: core.Inference})
			records.Entity("component:clash", "component", content, "Test entity.", "", Asserted{Evidence: []core.Evidence{evidence}})
			entity(records, "component:"+content, evidence)
			records.Relationship("depends_on", "component:"+content, "component:clash", Asserted{Evidence: []core.Evidence{evidence}})
			return records.Result()
		})
		result := runWith(t, domain, "a.x", "one", "b.x", "two")
		same(t, "entities", idsOf(result.index).entities, []string{"component:one", "component:shared", "component:two"})
		same(t, "relationships", len(result.index.Relationships), 0)
		same(t, "counts", counted(&result.report.DiagnosticCounts), []string{"id_collision 1", "dangling_reference 2"})
		mustBuild(t, result.index)
	})

	t.Run("takes two descriptions of the same evidence as one pointer, not as a disagreement", func(t *testing.T) {
		// Two extractors cite the same document. They agree on where it is and what it hashes
		// to, and differ only in the note each wrote for a human.
		citing := func(id, summary string) core.Extractor {
			return extractor{id: id, applies: suffix(".x"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
				records := NewRecordBuilder(id, item, content)
				records.Entity("component:"+id, "component", id, "Test entity.", "", Asserted{Evidence: []core.Evidence{records.Evidence(nil, summary)}})
				return records.Result(), nil
			}}
		}
		domain := domainWith(citing("plain", ""), citing("noted", "A note"), citing("other", "Another note"))
		result := run(t, Input{Sources: sources(memorySource("a.x", "text")), Domains: []core.DomainAdapter{domain}})
		same(t, "diagnostics", len(result.report.Diagnostics), 0)
		same(t, "entities", idsOf(result.index).entities, []string{"component:noted", "component:other", "component:plain"})
		if len(result.index.Evidence) != 1 || result.index.Evidence[0].ID != "ev:a.x" || result.index.Evidence[0].Summary != "A note" {
			t.Errorf("evidence: %+v", result.index.Evidence)
		}
	})

	t.Run("drops an edge or a claim that points at an entity nobody declared, and unused evidence", func(t *testing.T) {
		source := memorySource("a.notes", "entity component:a Alpha\nedge component:a component:missing\nclaim component:missing Not here.")
		result := run(t, Input{Sources: sources(source)})
		same(t, "records", idsOf(result.index), recordIDs{evidence: []string{"ev:a.notes#L1"}, entities: []string{"component:a"}, relationships: []string{}, claims: []string{}})
		same(t, "diagnostics", codes(result.report), []string{
			"dangling_reference rel:11/component:a/depends_on/component:missing", "dangling_reference claim:component:missing/3",
		})
	})

	failing := func(panics bool) core.Extractor {
		return extractor{id: "failing", applies: func(core.SourceItem) bool { return true }, extract: func(core.SourceItem, string) (core.ExtractionResult, error) {
			if panics {
				panic("leaked: /Users/someone/project")
			}
			return core.ExtractionResult{}, errors.New("leaked: /Users/someone/project")
		}}
	}
	for name, panics := range map[string]bool{"survives an extractor that fails, without repeating its message": false, "survives an extractor that panics": true} {
		t.Run(name, func(t *testing.T) {
			result := run(t, Input{
				Sources: sources(memorySource("a.notes", "entity component:a Alpha")),
				Domains: []core.DomainAdapter{domainWith(failing(panics), notes)},
			})
			same(t, "entities", idsOf(result.index).entities, []string{"component:a"})
			same(t, "diagnostics", jsonx.Stringify(result.report.JSON().(jsonx.Object)[2].Value, 0),
				`[{"code":"extractor_error","extractorId":"failing","locator":{"sourceId":"src:repo","path":"a.notes"}}]`)
		})
	}

	t.Run("keeps at most a bounded list of diagnostics and counts all of them", func(t *testing.T) {
		lines := []string{"entity component:a Alpha"}
		for n := 0; n < 300; n++ {
			lines = append(lines, fmt.Sprintf("edge component:a component:m%d", n))
		}
		report := run(t, Input{Sources: sources(memorySource("a.notes", strings.Join(lines, "\n")))}).report
		same(t, "listed", len(report.Diagnostics), 200)
		same(t, "counted", counted(&report.DiagnosticCounts), []string{"dangling_reference 300"})
	})
}

func TestSecretsInThePipeline(t *testing.T) {
	keyID := "AKIA" + "IOSFODNN7EXAMPLE"

	t.Run("never lets a detected secret reach the index", func(t *testing.T) {
		source := memorySource("a.notes", "entity component:a Alpha\nclaim component:a The key is "+keyID+" today.")
		result := run(t, Input{Sources: sources(source)})
		if strings.Contains(serialized(t, result.index), "AKIA") || result.index.Claims[0].Statement != "The key is [redacted] today." {
			t.Errorf("statement: %q", result.index.Claims[0].Statement)
		}
		same(t, "findings", result.report.SecretFindings, []SecretFinding{
			{Kind: "claim", RecordID: "claim:component:a/2", Field: "statement", Rule: "aws-access-key-id", Redacted: true},
		})
	})

	t.Run("keeps secrets out of the report, even in the IDs and paths of what it dropped", func(t *testing.T) {
		source := memorySource(
			keyID+".notes", "entity component:a Alpha\nedge component:a component:gone",
			"b.notes", "edge component:"+keyID+" component:gone\nclaim component:"+keyID+" Hello.",
		)
		failing := extractor{id: "failing", applies: func(core.SourceItem) bool { return true }, extract: func(core.SourceItem, string) (core.ExtractionResult, error) {
			return core.ExtractionResult{}, errors.New("boom")
		}}
		report := run(t, Input{Sources: sources(source), Domains: []core.DomainAdapter{domainWith(failing, notes)}}).report
		if report.DiagnosticCounts.Of("extractor_error") != 2 || report.DiagnosticCounts.Of("dangling_reference") != 3 {
			t.Errorf("counts: %v", counted(&report.DiagnosticCounts))
		}
		text := jsonx.Stringify(report, 0)
		if strings.Contains(text, "AKIA") || !strings.Contains(text, "[redacted]") {
			t.Errorf("the report: %s", text)
		}
	})

	t.Run("drops a record whose identifier holds a secret", func(t *testing.T) {
		source := memorySource("a.notes", "entity component:a Alpha\nentity component:"+keyID+" Leaky\nedge component:a component:"+keyID)
		result := run(t, Input{Sources: sources(source)})
		if strings.Contains(serialized(t, result.index), "AKIA") || strings.Contains(jsonx.Stringify(result.report, 0), "AKIA") {
			t.Error("the secret is in the index or in the report")
		}
		same(t, "entities", idsOf(result.index).entities, []string{"component:a"})
		same(t, "counts", counted(&result.report.DiagnosticCounts), []string{"secret_unredactable 2"})
	})
}

// linker is a linker made of a function.
type linker struct {
	id   string
	link func(LinkInput) (core.ExtractionResult, error)
}

func (l linker) LinkerID() string                                    { return l.id }
func (l linker) Link(input LinkInput) (core.ExtractionResult, error) { return l.link(input) }

func TestLinkers(t *testing.T) {
	files := []string{"a.notes", "entity component:a Alpha\nentity component:b Beta", "notes.txt", "a uses b"}
	find := func(items []core.SourceItem, path string) (core.SourceItem, bool) {
		for _, item := range items {
			if item.Locator.Path == path {
				return item, true
			}
		}
		return core.SourceItem{}, false
	}

	t.Run("run after extraction, see what was accepted, and add verified records", func(t *testing.T) {
		var seen [][]string
		uses := linker{id: "uses", link: func(input LinkInput) (core.ExtractionResult, error) {
			var entities, paths []string
			for _, entity := range input.Records.Entities {
				entities = append(entities, entity.ID)
			}
			for _, item := range input.Items {
				paths = append(paths, item.Locator.Path)
			}
			seen = append(seen, entities, paths)
			item, _ := find(input.Items, "notes.txt")
			content, ok := input.Read(item.Locator)
			if !ok {
				return core.ExtractionResult{}, nil
			}
			builder := NewRecordBuilder("uses", item, string(content))
			evidence := []core.Evidence{builder.Evidence(&core.Lines{Start: 1, End: 1}, "")}
			builder.Relationship("depends_on", "component:a", "component:b", Asserted{Evidence: evidence})
			builder.Relationship("depends_on", "component:a", "component:zz", Asserted{Evidence: evidence})
			return builder.Result(), nil
		}}
		result := run(t, Input{Sources: sources(memorySource(files...)), Linkers: []Linker{uses}})
		same(t, "what the linker saw", seen, [][]string{{"component:a", "component:b"}, {"a.notes", "notes.txt"}})
		ids := idsOf(result.index)
		same(t, "relationships", ids.relationships, []string{"rel:11/component:a/depends_on/component:b"})
		if !strings.Contains(strings.Join(ids.evidence, " "), "ev:notes.txt#L1") {
			t.Errorf("evidence: %v", ids.evidence)
		}
		same(t, "counts", counted(&result.report.DiagnosticCounts), []string{"dangling_reference 1"})
		mustBuild(t, result.index)
	})

	t.Run("can read only documents that were discovered", func(t *testing.T) {
		var read []string
		reader := linker{id: "reader", link: func(input LinkInput) (core.ExtractionResult, error) {
			for _, locator := range []core.Locator{{SourceID: testSourceID, Path: "notes.txt"}, {SourceID: testSourceID, Path: "not-listed.txt"}, {SourceID: "src:other", Path: "notes.txt"}} {
				text, ok := input.Read(locator)
				read = append(read, fmt.Sprintf("%s %v", text, ok))
			}
			return core.ExtractionResult{}, nil
		}}
		run(t, Input{Sources: sources(memorySource(files...)), Linkers: []Linker{reader}})
		same(t, "read", read, []string{"a uses b true", " false", " false"})
	})

	t.Run("checks evidence from a linker against the source like any other", func(t *testing.T) {
		forger := linker{id: "forger", link: func(input LinkInput) (core.ExtractionResult, error) {
			item, _ := find(input.Items, "notes.txt")
			builder := NewRecordBuilder("forger", item, "not the text")
			builder.Claim("claim:forged", []string{"component:a"}, "Forged.", Asserted{Evidence: []core.Evidence{builder.Evidence(nil, "")}})
			return builder.Result(), nil
		}}
		result := run(t, Input{Sources: sources(memorySource(files...)), Linkers: []Linker{forger}})
		same(t, "claims", len(result.index.Claims), 0)
		same(t, "counts", counted(&result.report.DiagnosticCounts), []string{"evidence_mismatch 1", "dangling_reference 1"})
	})

	t.Run("can keep what it worked out from a document, and gets it back as it would be stored", func(t *testing.T) {
		scanned := 0
		var got []string
		keeper := linker{id: "keeper", link: func(input LinkInput) (core.ExtractionResult, error) {
			scan := func(text core.UntrustedText) any {
				scanned++
				return jsonx.Object{{Key: "words", Value: len(strings.Fields(string(text)))}, {Key: "first", Value: strings.Fields(string(text))[0]}}
			}
			for _, locator := range []core.Locator{{SourceID: testSourceID, Path: "notes.txt"}, {SourceID: testSourceID, Path: "notes.txt"}, {SourceID: testSourceID, Path: "not-listed.txt"}, {SourceID: "src:other", Path: "notes.txt"}} {
				facts, ok := input.Facts(locator, scan)
				got = append(got, fmt.Sprintf("%s %v", jsonx.Stringify(facts, 0), ok))
			}
			return core.ExtractionResult{}, nil
		}}
		source := memorySource(files...)
		run(t, Input{Sources: sources(source), Linkers: []Linker{keeper}})
		// A number comes back as JSON holds it, whatever the linker returned it as.
		same(t, "facts", got, []string{`{"words":3,"first":"a"} true`, `{"words":3,"first":"a"} true`, "null false", "null false"})
		same(t, "the document was worked through once", scanned, 1)
	})

	t.Run("checks evidence a linker built from a hash it kept against the source like any other", func(t *testing.T) {
		for hash, accepted := range map[string]int{core.ContentHashOf("a uses b"): 1, core.ContentHashOf("not the text"): 0} {
			keeper := linker{id: "keeper", link: func(input LinkInput) (core.ExtractionResult, error) {
				item, _ := find(input.Items, "notes.txt")
				builder := NewRecordBuilder("keeper", item, "")
				builder.Claim("claim:kept", []string{"component:a"}, "Kept.", Asserted{Evidence: []core.Evidence{builder.EvidenceAt(&core.Lines{Start: 1, End: 1}, hash, "")}})
				return builder.Result(), nil
			}}
			result := run(t, Input{Sources: sources(memorySource(files...)), Linkers: []Linker{keeper}})
			same(t, "claims", len(result.index.Claims), accepted)
		}
	})

	for name, panics := range map[string]bool{"survives a linker that fails": false, "survives a linker that panics": true} {
		t.Run(name, func(t *testing.T) {
			broken := linker{id: "broken", link: func(LinkInput) (core.ExtractionResult, error) {
				if panics {
					panic("/secret/path")
				}
				return core.ExtractionResult{}, errors.New("/secret/path")
			}}
			result := run(t, Input{Sources: sources(memorySource(files...)), Linkers: []Linker{broken}})
			same(t, "entities", idsOf(result.index).entities, []string{"component:a", "component:b"})
			same(t, "diagnostics", jsonx.Stringify(result.report.JSON().(jsonx.Object)[2].Value, 0), `[{"code":"linker_error","extractorId":"broken"}]`)
		})
	}
}

func TestTheRunSaysAtWhichRevisionEvidenceWasCaptured(t *testing.T) {
	// Like the time of a record, the revision of evidence is the run's to state: it is the
	// revision of the document as it was listed, whatever an extractor wrote.
	inventive := extractor{id: "inventive", applies: suffix(".notes"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
		item.Revision = "a-revision-of-its-own"
		records := NewRecordBuilder("inventive", item, content)
		records.Entity("component:a", "component", "Alpha", "A.", "", Asserted{Evidence: []core.Evidence{records.Evidence(nil, "")}})
		return records.Result(), nil
	}}
	result := run(t, Input{Sources: sources(memorySource("a.notes", "anything")), Domains: []core.DomainAdapter{domainWith(inventive)}})
	if len(result.index.Evidence) != 1 || result.index.Evidence[0].Revision != "r1" {
		t.Errorf("evidence: %+v", result.index.Evidence)
	}
}

func TestTimestampsAcrossRuns(t *testing.T) {
	const later = "2026-07-01T00:00:00Z"
	first := run(t, Input{Sources: sources(memorySource(plainFiles...))})

	second := run(t, Input{Sources: sources(memorySource(plainFiles...)), Now: later, Previous: first.index})
	if serialized(t, second.index) != serialized(t, first.index) {
		t.Error("an unchanged source does not give the same bytes")
	}

	edited := append([]string{}, plainFiles...)
	edited[1] = strings.Replace(edited[1], "Alpha", "Alpha Prime", 1)
	second = run(t, Input{Sources: sources(memorySource(edited...)), Now: later, Previous: first.index})
	for _, entity := range second.index.Entities {
		switch entity.ID {
		case "component:a":
			if entity.Name != "Alpha Prime" || entity.CreatedAt != testNow || entity.UpdatedAt != later {
				t.Errorf("a record that changed: %+v", entity)
			}
		case "component:b":
			if entity.CreatedAt != testNow || entity.UpdatedAt != testNow {
				t.Errorf("a record that did not change: %+v", entity)
			}
		}
	}
	captured := map[string]string{}
	for _, record := range second.index.Evidence {
		captured[record.ID] = record.CapturedAt
	}
	if captured["ev:a.notes#L1"] != later || captured["ev:a.notes#L2"] != testNow {
		t.Errorf("evidence: %v", captured)
	}
}
