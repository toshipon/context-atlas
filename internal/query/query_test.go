package query

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const timestamp = "2026-01-01T00:00:00Z"

func assertion(status string, evidenceIDs ...string) core.Assertion {
	if evidenceIDs == nil {
		evidenceIDs = []string{}
	}
	return core.Assertion{Status: status, EvidenceIDs: evidenceIDs, Confidence: 0.5, AssertedBy: core.Asserter{Kind: "human", ID: "tester"}, CreatedAt: timestamp, UpdatedAt: timestamp}
}

func entity(id, entityType, name, description string) core.Entity {
	return core.Entity{ID: id, Type: entityType, Name: name, Description: description, Assertion: assertion(core.Inference)}
}

func edge(from, to string) core.Relationship {
	return core.Relationship{ID: "rel:" + from + "--" + to, Type: "depends_on", From: from, To: to, Assertion: assertion(core.Inference)}
}

func claim(id, status, statement string, subjects ...string) core.Claim {
	return core.Claim{ID: id, SubjectIDs: subjects, Statement: statement, Assertion: assertion(status)}
}

func evidence(id, sourceID, availability string) core.Evidence {
	return core.Evidence{ID: id, Locator: core.Locator{SourceID: sourceID, Path: "docs/notes.md", Lines: &core.Lines{Start: 2, End: 3}}, Revision: "r1",
		ContentHash: "sha256:" + strings.Repeat("0", 64), CapturedAt: timestamp, Summary: "A note", Availability: availability}
}

func graphOf(t *testing.T, index *core.Index) *core.Graph {
	t.Helper()
	registry, _ := core.NewTypeRegistry(nil)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return graph
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func searchFixture() *core.Index {
	withPath := func(e core.Entity, path string) core.Entity { e.ConfigPath = path; return e }
	return &core.Index{
		Entities: []core.Entity{
			withPath(entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "Days that automated backups are kept."), "backup_retention_period"),
			withPath(entity("config:db/deletion_protection", "configuration", "deletion_protection", "Whether the database is protected against deletion."), "deletion_protection"),
			entity("requirement:REQ-001", "requirement", "REQ-001 Backup retention", "Automated database backups must be retained for at least 14 days."),
			entity("decision:adr-0003", "decision", "ADR 0003: Database backup retention", "Set the backup retention period to 14 days."),
			entity("resource:db", "resource", "aws_db_instance.orders", "PostgreSQL database instance for orders."),
			entity("component:api", "component", "orders-api", "Handles HTTP requests."),
			entity("component:worker", "component", "worker", "Processes the queue of orders."),
		},
		Claims: []core.Claim{
			claim("claim:rationale", core.Inference, "Fourteen days was chosen because the auditors asked for a fortnight.", "decision:adr-0003"),
			claim("claim:unknown", core.Unknown, "Why deletion protection is off is not recorded.", "config:db/deletion_protection"),
		},
	}
}

func search(t *testing.T, index *core.Index, query string, limit int, types ...string) *SearchResult {
	t.Helper()
	request := SearchRequest{Query: query, Types: types}
	if limit > 0 {
		value := float64(limit)
		request.Limit = &value
	}
	result, failure := SearchIndex(index, request)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return result
}

func hitIDs(result *SearchResult) []string {
	out := []string{}
	for _, hit := range result.Hits {
		out = append(out, hit.Entity.ID)
	}
	return out
}

func TestSearchIndex(t *testing.T) {
	index := searchFixture()
	first := func(query string) string { return hitIDs(search(t, index, query, 0))[0] }

	for query, want := range map[string]string{
		// An entity named exactly by the query, whatever its case.
		"REQUIREMENT:req-001": "requirement:REQ-001",
		"Worker":              "component:worker",
		// Words inside identifiers.
		"deletion protection": "config:db/deletion_protection",
		"db instance":         "resource:db",
		// Through what is claimed about it.
		"auditors": "decision:adr-0003",
		// A plural, or a longer form of a word.
		"backup": "config:db/backup_retention_period",
	} {
		if got := first(query); got != want {
			t.Errorf("%q finds %s first, want %s", query, got, want)
		}
	}

	// A match in the name ranks above a match in the description.
	if ids := hitIDs(search(t, index, "orders", 0)); ids[0] != "component:api" && ids[0] != "resource:db" || ids[len(ids)-1] != "component:worker" {
		t.Errorf("name above description: %v", ids)
	}
	// The entity that matches every word is preferred.
	if got := first("database deletion"); got != "config:db/deletion_protection" {
		t.Errorf("every word: %s", got)
	}

	found := search(t, index, "auditors fortnight", 0)
	same(t, "the claim through which it was found", found.Hits[0].ClaimIDs, []string{"claim:rationale"})
	same(t, "which fields matched", found.Hits[0].Matched, []string{"claim"})
	same(t, "fields of a name match", search(t, index, "retention", 0).Hits[0].Matched, []string{"id", "name", "configPath"})

	questions := search(t, index, "what is the backup retention of the database", 0)
	same(t, "words that carry no meaning are ignored", questions.Terms, []string{"backup", "retention", "database"})
	same(t, "the terms it searched for", search(t, index, "Backup_Retention backup", 0).Terms, []string{"backup", "retention"})

	// A rare word weighs more than a common one.
	rare, common := search(t, index, "postgresql", 0).Hits[0].Score, search(t, index, "orders", 0).Hits[0].Score
	if rare <= 0 || common <= 0 {
		t.Errorf("scores: %v %v", rare, common)
	}
	weighted := search(t, index, "orders queue", 0)
	if weighted.Hits[0].Entity.ID != "component:worker" {
		t.Errorf("the rare word decides: %v", hitIDs(weighted))
	}

	nothing := search(t, index, "kubernetes", 0)
	if len(nothing.Hits) != 0 || nothing.Total != 0 {
		t.Errorf("nothing matches: %+v", nothing)
	}

	limited := search(t, index, "backup", 2)
	if len(limited.Hits) != 2 || limited.Total < 3 {
		t.Errorf("limited: %d hits of %d", len(limited.Hits), limited.Total)
	}
	ties := &core.Index{Entities: []core.Entity{entity("x:b", "component", "same", "Same."), entity("x:a", "component", "same", "Same."), entity("x:c", "component", "same", "Same.")}}
	same(t, "ties are ordered by ID", hitIDs(search(t, ties, "same", 0)), []string{"x:a", "x:b", "x:c"})

	same(t, "restricted to entity types", hitIDs(search(t, index, "backup retention", 0, "requirement", "decision")), []string{"decision:adr-0003", "requirement:REQ-001"})

	many := 101.0
	zero := 0.0
	for name, request := range map[string]SearchRequest{
		"an empty query":      {Query: "   "},
		"a query too long":    {Query: strings.Repeat("x", 201)},
		"a limit of zero":     {Query: "x", Limit: &zero},
		"a limit too large":   {Query: "x", Limit: &many},
		"a type that is none": {Query: "x", Types: []string{"Not A Type"}},
	} {
		if _, failure := SearchIndex(index, request); failure == nil || failure.Code != "invalid_request" {
			t.Errorf("%s is accepted", name)
		}
	}
}

func contextFixture() *core.Index {
	index := searchFixture()
	index.Sources = []core.Source{
		{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"},
		{ID: "src:wiki", Adapter: "memory", Description: "Wiki", Availability: "inaccessible"},
	}
	index.Evidence = []core.Evidence{evidence("ev:adr", "src:repo", "available"), evidence("ev:wiki", "src:wiki", "available")}
	index.Entities[3].Assertion = assertion(core.ConfirmedDecision, "ev:adr")
	index.Entities[2].Assertion = assertion(core.ConfirmedFact, "ev:wiki")
	index.Relationships = []core.Relationship{
		edge("decision:adr-0003", "requirement:REQ-001"),
		edge("config:db/backup_retention_period", "decision:adr-0003"),
		edge("resource:db", "config:db/backup_retention_period"),
		edge("component:api", "resource:db"),
	}
	return index
}

func TestGroundContext(t *testing.T) {
	index := contextFixture()
	graph := graphOf(t, index)

	found, failure := GroundContext(index, graph, ContextRequest{Question: "  why fourteen days for the auditors?  "})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	if found.Question != "why fourteen days for the auditors?" || found.Seeds[0].ID != "decision:adr-0003" || found.Seeds[0].Origin != "search" || found.Seeds[0].Score == nil {
		t.Errorf("seeds found by searching for the question: %+v", found.Seeds)
	}
	if len(found.Entities) < 3 || found.Entities[0].ID != "decision:adr-0003" {
		t.Errorf("the walk out from them: %d entities", len(found.Entities))
	}
	same(t, "the rules for answering", found.AnsweringRules, AnsweringRules)
	if len(AnsweringRules) != 7 {
		t.Errorf("%d rules", len(AnsweringRules))
	}

	given, failure := GroundContext(index, graph, ContextRequest{Question: "anything at all", SeedIDs: []string{"component:api"}, Limits: jsonx.Object{{Key: "maxDepth", Value: 1.0}}})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "the seeds it is given, without searching", given.Seeds, []Seed{{ID: "component:api", Origin: "given"}})
	if given.Limits.MaxDepth != 1 || len(given.Entities) != 2 || len(given.Truncation.LimitsHit) != 1 || given.Truncation.Frontier[0] != "config:db/backup_retention_period" {
		t.Errorf("the truncation of the retrieval, unchanged: %+v %+v", given.Limits, given.Truncation)
	}

	// The gaps of the retrieval, and evidence as locators and availability, never as text.
	whole, _ := GroundContext(index, graph, ContextRequest{Question: "x", SeedIDs: []string{"requirement:REQ-001"}})
	same(t, "gaps", whole.Gaps, []core.Gap{{Kind: "insufficient_evidence", RecordID: "requirement:REQ-001"}, {Kind: "inaccessible_evidence", RecordID: "ev:wiki"}})
	text := jsonx.Stringify(whole, 0)
	if strings.Contains(text, "contentHash") || strings.Contains(text, "sha256:") {
		t.Error("the output holds a hash")
	}
	for _, reference := range whole.Evidence {
		if reference.ID == "ev:wiki" && (reference.Availability != "inaccessible" || reference.Locator.Path != "docs/notes.md" || reference.Summary != "A note") {
			t.Errorf("a reference: %+v", reference)
		}
	}
	keys := []string{}
	for _, member := range whole.JSON().(jsonx.Object) {
		keys = append(keys, member.Key)
	}
	same(t, "the keys of the output, in order", strings.Join(keys, " "), "question seeds limits direction entities relationships claims evidence gaps truncation usage answeringRules")

	if _, failure := GroundContext(index, graph, ContextRequest{Question: "kubernetes ingress"}); failure == nil || failure.Code != "no_match" {
		t.Errorf("nothing matches: %v", failure)
	}
	eleven := 11.0
	for name, request := range map[string]ContextRequest{
		"an empty question":          {Question: " "},
		"a question too long":        {Question: strings.Repeat("x", 501)},
		"too many seeds from search": {Question: "x", MaxSeeds: &eleven},
		"a limit beyond the maximum": {Question: "x", Limits: jsonx.Object{{Key: "maxDepth", Value: 9.0}}},
		"a seed that is not an ID":   {Question: "x", SeedIDs: []string{"bad id"}},
	} {
		if _, failure := GroundContext(index, graph, request); failure == nil || failure.Code != "invalid_request" {
			t.Errorf("%s: %v", name, failure)
		}
	}
	if _, failure := GroundContext(index, graph, ContextRequest{Question: "x", SeedIDs: []string{"no:such"}}); failure == nil || failure.Code != "unknown_seed" {
		t.Errorf("a seed that is not in the index: %v", failure)
	}
}

func TestInspectEntity(t *testing.T) {
	index := contextFixture()
	index.Claims = append(index.Claims, core.Claim{ID: "claim:lost", SubjectIDs: []string{"decision:adr-0003"}, Statement: "From the wiki.", Assertion: assertion(core.ConfirmedFact, "ev:wiki")})
	graph := graphOf(t, index)

	inspection, failure := InspectEntity(graph, "decision:adr-0003", 0)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	if inspection.Entity.ID != "decision:adr-0003" || inspection.Provenance.Status != core.ConfirmedDecision || inspection.Provenance.EvidenceState != "sufficient" ||
		len(inspection.Provenance.Evidence) != 1 || inspection.Provenance.Evidence[0].ID != "ev:adr" {
		t.Errorf("provenance: %+v", inspection.Provenance)
	}
	same(t, "outgoing", inspection.Outgoing, []Connection{{ID: "rel:decision:adr-0003--requirement:REQ-001", Type: "depends_on", Status: core.Inference, EntityID: "requirement:REQ-001", EntityType: "requirement", EntityName: "REQ-001 Backup retention"}})
	if len(inspection.Incoming) != 1 || inspection.Incoming[0].EntityID != "config:db/backup_retention_period" || inspection.Truncated {
		t.Errorf("incoming: %+v", inspection.Incoming)
	}
	// Whether each claim can still be checked.
	states := map[string]string{}
	for _, claim := range inspection.Claims {
		states[claim.Claim.ID] = claim.EvidenceState
	}
	same(t, "claims", states, map[string]string{"claim:lost": "insufficient", "claim:rationale": "sufficient"})

	// A confirmed record whose evidence is out of reach.
	lost, _ := InspectEntity(graph, "requirement:REQ-001", 0)
	if lost.Provenance.Status != core.ConfirmedFact || lost.Provenance.EvidenceState != "insufficient" || lost.Provenance.Evidence[0].Availability != "inaccessible" {
		t.Errorf("out of reach: %+v", lost.Provenance)
	}

	hub := &core.Index{Entities: []core.Entity{entity("hub", "component", "hub", "Hub.")}}
	for n := 0; n < 5; n++ {
		id := "spoke:" + string(rune('a'+n))
		hub.Entities = append(hub.Entities, entity(id, "component", id, "Spoke."))
		hub.Relationships = append(hub.Relationships, edge(id, "hub"))
	}
	bounded, _ := InspectEntity(graphOf(t, hub), "hub", 3)
	if len(bounded.Incoming) != 3 || !bounded.Truncated {
		t.Errorf("bounded: %d listed, truncated %v", len(bounded.Incoming), bounded.Truncated)
	}
	if _, failure := InspectEntity(graph, "no:such", 0); failure == nil || failure.Code != "unknown_entity" || failure.Message != `No entity "no:such" in the index` {
		t.Errorf("no such entity: %v", failure)
	}
}

// app -> lib -> base, docs -> lib (inferred), tool on its own; other resources beside base.
func impactFixture() *core.Index {
	inferred := edge("docs", "lib")
	inferred.Type = "references"
	confirmed := edge("lib", "base")
	return &core.Index{
		Entities: []core.Entity{
			entity("base", "resource", "base", "Base."), entity("lib", "resource", "lib", "Lib."), entity("app", "resource", "app", "App."),
			entity("docs", "resource", "docs", "Docs."), entity("tool", "resource", "tool", "Tool."), entity("note", "decision", "note", "Note."),
		},
		Relationships: []core.Relationship{edge("app", "lib"), confirmed, inferred, edge("base", "note")},
		Claims:        []core.Claim{claim("claim:tool-gap", core.Unknown, "The imports of tool were not analysed.", "tool")},
	}
}

func TestImpactOf(t *testing.T) {
	index := impactFixture()
	graph := graphOf(t, index)
	impact, failure := ImpactOf(index, graph, ImpactRequest{EntityID: "base"})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	var listed []string
	for _, dependent := range impact.Dependents {
		var via []string
		for _, edge := range dependent.Via {
			via = append(via, edge.Type+">"+edge.To+"["+edge.Status+"]")
		}
		listed = append(listed, strings.Join(append([]string{dependent.ID, string(rune('0' + dependent.Distance))}, via...), " "))
	}
	// Nearest first, with the edges through which each reaches the target. What the entity
	// itself depends on (note) is not listed.
	same(t, "dependents", listed, []string{"lib 1 depends_on>base[inference]", "app 2 depends_on>lib[inference]", "docs 2 references>lib[inference]"})
	if impact.TargetID != "base" || impact.TargetName != "base" || impact.TargetType != "resource" {
		t.Errorf("target: %+v", impact)
	}
	// An entity of the same kind whose analysis has a recorded gap may depend on it too.
	if impact.NotAnalysedTotal != 1 || impact.NotAnalysedListed[0].ClaimID != "claim:tool-gap" || impact.Complete {
		t.Errorf("not analysed: %+v, complete %v", impact.NotAnalysedListed, impact.Complete)
	}

	// Complete only when nothing was cut, nothing is in doubt and everyone was looked at.
	clean := impactFixture()
	clean.Claims = nil
	complete, _ := ImpactOf(clean, graphOf(t, clean), ImpactRequest{EntityID: "base"})
	if !complete.Complete || len(complete.Gaps) != 0 || len(complete.LimitsHit) != 0 {
		t.Errorf("complete: %+v", complete)
	}
	doubted := impactFixture()
	doubted.Claims = []core.Claim{claim("claim:doubt", core.Unknown, "Unknown.", "lib")}
	withGap, _ := ImpactOf(doubted, graphOf(t, doubted), ImpactRequest{EntityID: "base"})
	same(t, "the gaps among what it found", withGap.Gaps, []core.Gap{{Kind: "unknown", RecordID: "claim:doubt"}})
	if withGap.Complete || withGap.NotAnalysedTotal != 0 {
		t.Errorf("in doubt: %+v", withGap)
	}

	cut, _ := ImpactOf(clean, graphOf(t, clean), ImpactRequest{EntityID: "base", Limits: jsonx.Object{{Key: "maxDepth", Value: 1.0}}})
	if cut.Complete || len(cut.LimitsHit) != 1 || cut.LimitsHit[0] != "maxDepth" || len(cut.Frontier) != 2 || len(cut.Dependents) != 1 {
		t.Errorf("where it stopped: %+v", cut)
	}

	// As deep as the hard limit allows by default: a chain of nine is walked to eight.
	chain := &core.Index{Entities: []core.Entity{entity("n0", "component", "n0", "N.")}}
	for n := 1; n <= 9; n++ {
		id, before := "n"+string(rune('0'+n)), "n"+string(rune('0'+n-1))
		chain.Entities = append(chain.Entities, entity(id, "component", id, "N."))
		chain.Relationships = append(chain.Relationships, edge(id, before))
	}
	deep, _ := ImpactOf(chain, graphOf(t, chain), ImpactRequest{EntityID: "n0"})
	if len(deep.Dependents) != 8 || deep.Dependents[7].Distance != 8 || len(deep.Frontier) != 1 {
		t.Errorf("default depth: %d dependents, frontier %v", len(deep.Dependents), deep.Frontier)
	}

	many := impactFixture()
	many.Claims = nil
	for n := 0; n < 5; n++ {
		id := "peer" + string(rune('a'+n))
		many.Entities = append(many.Entities, entity(id, "resource", id, "Peer."))
		many.Claims = append(many.Claims, claim("claim:"+id, core.Unknown, "Not analysed.", id))
	}
	two := 2.0
	bounded, _ := ImpactOf(many, graphOf(t, many), ImpactRequest{EntityID: "base", MaxListed: &two})
	if bounded.NotAnalysedTotal != 5 || len(bounded.NotAnalysedListed) != 2 || bounded.NotAnalysedListed[0].ClaimID != "claim:peera" {
		t.Errorf("bounded list of unanalysed entities: %+v", bounded)
	}

	zero := 0.0
	for name, request := range map[string]ImpactRequest{
		"an ID that is not one":      {EntityID: "bad id"},
		"a depth beyond the maximum": {EntityID: "base", Limits: jsonx.Object{{Key: "maxDepth", Value: 9.0}}},
		"a limit it does not have":   {EntityID: "base", Limits: jsonx.Object{{Key: "maxEvidence", Value: 1.0}}},
		"nothing to list":            {EntityID: "base", MaxListed: &zero},
	} {
		if _, failure := ImpactOf(index, graph, request); failure == nil || failure.Code != "invalid_request" {
			t.Errorf("%s: %v", name, failure)
		}
	}
	if _, failure := ImpactOf(index, graph, ImpactRequest{EntityID: "no:such"}); failure == nil || failure.Code != "unknown_entity" {
		t.Errorf("no such entity: %v", failure)
	}
}

func TestWordsOfATextWithoutSpaces(t *testing.T) {
	for text, want := range map[string][]string{
		// Text written without spaces between its words is searched by pairs of characters.
		"ログの保持日数":         {"ログ", "グの", "の保", "保持", "持日", "日数"},
		"監査":              {"監査"},
		"鍵":               {"鍵"},
		"コンテナアプリのCPU":     {"コン", "ンテ", "テナ", "ナア", "アプ", "プリ", "リの", "cpu", "コンテナ"},
		"本番 retention":    {"本番", "retention"},
		"WI #4203: 夜間バッチ": {"wi", "4203", "夜間", "間バ", "バッ", "ッチ"},
		// Half-width kana and full-width letters are the same words as their usual forms.
		"ｶﾀｶﾅ と 々":     {"カタ", "タカ", "カナ", "と", "々"},
		"ＲＤＳのﾊﾞｯｸｱｯﾌﾟ": {"rds", "のバ", "バッ", "ック", "クア", "アッ", "ップ", "バックアップ"},
		// A phrase of the vocabulary is one more word (ADR 0074).
		"azurerm_key_vault.main": {"azurerm", "key", "vault", "main", "keyvault"},
		"Ｓｉｎｇｌｅ　ｍｏｄｅ":            {"single", "mode"},
		"ＲＥＱ－００１":                {"req", "001", "req-001"},
		// A name joined by hyphens is one word as well as its parts.
		"tsumiki-shared-kv":       {"tsumiki", "shared", "kv", "tsumiki-shared-kv"},
		"rg-app-prod and x-1 -y-": {"rg", "app", "prod", "and", "x", "1", "y", "rg-app-prod", "x-1"},
		"backup_retention_period": {"backup", "retention", "period"},
		"한국어 텍스트":                 {"한국어", "텍스트"},
		"":                        nil,
	} {
		got := tokenize(text)
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		same(t, text, got, want)
	}
}

func TestSearchOverTextWithoutSpaces(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:a/var.log_retention_days", "configuration", "var.log_retention_days", "ログの保持日数"),
			entity("config:a/var.address_space", "configuration", "var.address_space", "仮想ネットワークのアドレス空間"),
			entity("config:a/revision_mode", "configuration", "revision_mode", "revision_mode of an app."),
			entity("config:prod/name", "configuration", "name", "The vault of prod."),
			entity("config:dev/name", "configuration", "name", "The vault of dev."),
		},
		Claims: []core.Claim{
			claim("claim:why", core.Inference, "A comment on revision_mode says: WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。", "config:a/revision_mode"),
			claim("claim:prod", core.ConfirmedFact, `name is "tsumiki-shared-kv" in prod.tfvars.`, "config:prod/name"),
			claim("claim:dev", core.ConfirmedFact, `name is "tsumiki-dev-kv" in dev.tfvars.`, "config:dev/name"),
		},
	}
	for query, want := range map[string]string{
		"保持日数":              "config:a/var.log_retention_days",
		"ログを保持する日数":         "config:a/var.log_retention_days",
		"二重起動":              "config:a/revision_mode",
		"#4203":             "config:a/revision_mode",
		"アドレス空間":            "config:a/var.address_space",
		"tsumiki-shared-kv": "config:prod/name",
		"tsumiki-dev-kv":    "config:dev/name",
	} {
		result := search(t, index, query, 0)
		if len(result.Hits) == 0 || result.Hits[0].Entity.ID != want {
			t.Errorf("%q finds %v first, want %s", query, hitIDs(result), want)
		}
	}
	same(t, "the terms of a hyphenated name", search(t, index, "tsumiki-shared-kv", 0).Terms, []string{"tsumiki", "shared", "kv", "tsumiki-shared-kv"})
	if result := search(t, index, "起動二重", 0); len(result.Hits) != 0 && result.Hits[0].Score >= search(t, index, "二重起動", 0).Hits[0].Score {
		t.Error("characters in another order answer as well as the word")
	}
}

// ADR 0023. A concept is often answered by a switch whose name says the opposite of the
// question, by what the parts of a thing say, or by a word in the other language of a project.
func TestSearchFindsAConceptWhereItIsSet(t *testing.T) {
	partOf := func(part, whole string) core.Relationship {
		return core.Relationship{ID: "rel:" + part + "--part_of--" + whole, Type: "part_of", From: part, To: whole, Assertion: assertion(core.Inference)}
	}
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:prod/var.enable_monitoring", "configuration", "var.enable_monitoring", "Whether the monitoring stack is created."),
			entity("config:prod/var.monitoring_sku", "configuration", "var.monitoring_sku", "The SKU of the monitoring workspace."),
			entity("resource:prod/role.reader", "resource", "role.reader", "A role assignment."),
			entity("config:prod/role.reader/role_definition_name", "configuration", "role_definition_name", "role_definition_name of role.reader."),
			entity("resource:prod/vault.main", "resource", "vault.main", "A vault."),
			entity("config:a/var.log_days", "configuration", "var.log_days", "ログを有効にする日数"),
		},
		Relationships: []core.Relationship{partOf("config:prod/role.reader/role_definition_name", "resource:prod/role.reader")},
		Claims: []core.Claim{
			claim("claim:role", core.ConfirmedFact, `role_definition_name is "Vault Secrets Reader".`, "config:prod/role.reader/role_definition_name"),
		},
	}
	// The opposite of a switch's name answers a question about turning it off.
	result := search(t, index, "disable monitoring", 0)
	if hitIDs(result)[0] != "config:prod/var.enable_monitoring" {
		t.Errorf("disable monitoring finds %v first", hitIDs(result))
	}
	same(t, "why it matched", result.Hits[0].Why, []Why{
		{Term: "disable", Field: "name", Word: "enable", Match: "related"},
		{Term: "monitoring", Field: "name", Word: "monitoring", Match: "same"},
	})
	// What a part says is said of the whole, below what is said of the whole itself: the role
	// assignment is found by the role it grants, which only its part names, and says so.
	result = search(t, index, "secrets reader role", 0)
	var whole *SearchHit
	for i := range result.Hits {
		if result.Hits[i].Entity.ID == "resource:prod/role.reader" {
			whole = &result.Hits[i]
		}
	}
	if whole == nil || len(whole.Why) != 3 {
		t.Fatalf("the whole is not found by all three words: %v", hitIDs(result))
	}
	same(t, "the claims of the parts it was found through", whole.PartClaimIDs, []string{"claim:role"})
	same(t, "the fields", whole.Matched, []string{"id", "name", "description", "part"})
	same(t, "why", whole.Why[0], Why{Term: "secrets", Field: "part", Word: "secrets", Match: "same"})
	// Japanese: 無効 answers 有効.
	if ids := hitIDs(search(t, index, "ログを無効にする", 0)); ids[0] != "config:a/var.log_days" {
		t.Errorf("無効 finds %v first", ids)
	}
	// Words that answer each other answer less well than the same word.
	if search(t, index, "disable", 0).Hits[0].Score >= search(t, index, "enable", 0).Hits[0].Score {
		t.Error("a related word answers as well as the word itself")
	}
}

// A query in full-width letters or half-width kana finds what is written in the usual forms,
// and the other way round. Hiragana and katakana are not taken for each other: they are
// written as they are.
func TestSearchFoldsWidthAndNothingElse(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "RDS のバックアップ保持期間"),
			entity("config:web/access_log", "configuration", "access_log", "ｱｸｾｽﾛｸﾞの保存先"),
			entity("requirement:REQ-001", "requirement", "ＲＥＱ－００１ 稼働率", "月間稼働率は 99.9% 以上とする。"),
			entity("config:misc/notes", "configuration", "notes", "Unrelated notes."),
		},
	}
	for query, want := range map[string]string{
		"ＲＤＳ":      "config:db/backup_retention_period",
		"ﾊﾞｯｸｱｯﾌﾟ": "config:db/backup_retention_period",
		"アクセスログ":   "config:web/access_log",
		"REQ-001":  "requirement:REQ-001",
		"稼働率":      "requirement:REQ-001",
	} {
		result := search(t, index, query, 0)
		if len(result.Hits) == 0 || result.Hits[0].Entity.ID != want {
			t.Errorf("%q finds %v first, want %s", query, hitIDs(result), want)
		}
	}
	if result := search(t, index, "ばっくあっぷ", 0); len(result.Hits) != 0 {
		t.Errorf("hiragana is taken for katakana: %v", hitIDs(result))
	}
}

// A package of code with two files, a test of it and a file that imports it; a resource that
// implements a component another depends on; a document about the file (ADR 0063).
func codeImpactFixture() *core.Index {
	located := func(id, entityType, path string) core.Entity {
		one := entity(id, entityType, path, "A file.")
		one.EvidenceIDs = []string{"ev:" + path}
		return one
	}
	link := func(kind, from, to string) core.Relationship {
		one := edge(from, to)
		one.ID, one.Type = "rel:"+kind+":"+from+"--"+to, kind
		return one
	}
	index := &core.Index{
		Entities: []core.Entity{
			entity("dir:wiki", "code:directory", "internal/wiki", "A package."),
			located("file:wiki/architecture.go", "code:file", "internal/wiki/architecture.go"),
			located("file:wiki/flows.go", "code:file", "internal/wiki/flows.go"),
			located("file:wiki/wiki_test.go", "code:file", "internal/wiki/wiki_test.go"),
			located("file:cli/wiki.go", "code:file", "internal/cli/wiki.go"),
			located("file:cli/cli_test.go", "code:file", "internal/cli/cli_test.go"),
			located("file:integration/wiki_test.go", "code:file", "internal/integration/wiki_fixture_test.go"),
			located("file:docs/wiki.md", "code:file", "docs/wiki.md"),
			entity("resource:api", "resource", "aws_ecs_service.api", "A service."),
			located("component:api", "component", "docs/wiki.md"),
			entity("component:web", "component", "web", "The web."),
		},
		Relationships: []core.Relationship{
			link("part_of", "file:wiki/architecture.go", "dir:wiki"), link("part_of", "file:wiki/flows.go", "dir:wiki"),
			link("part_of", "file:wiki/wiki_test.go", "dir:wiki"), link("code:imports", "file:cli/wiki.go", "dir:wiki"),
			link("part_of", "file:cli/cli_test.go", "dir:cli"), link("code:imports", "file:integration/wiki_test.go", "dir:wiki"), link("references", "file:docs/wiki.md", "file:wiki/architecture.go"),
			link("references", "file:docs/wiki.md", "file:wiki/flows.go"),
			link("implements", "resource:api", "component:api"), edge("component:web", "component:api"),
		},
	}
	index.Entities = append(index.Entities, entity("dir:cli", "code:directory", "internal/cli", "A package."))
	index.Sources = []core.Source{{ID: "src:project", Adapter: "memory", Description: "Project", Availability: "available"}}
	for _, path := range []string{"internal/wiki/architecture.go", "internal/wiki/flows.go", "internal/wiki/wiki_test.go", "internal/cli/wiki.go", "internal/cli/cli_test.go", "internal/integration/wiki_fixture_test.go", "docs/wiki.md"} {
		one := evidence("ev:"+path, "src:project", "available")
		one.Locator.Path = path
		index.Evidence = append(index.Evidence, one)
	}
	return index
}

func codeGraphOf(t *testing.T, index *core.Index) *core.Graph {
	t.Helper()
	registry, failure := core.NewTypeRegistry([]*core.DomainDefinition{{ID: "code", Version: "1.0.0", Description: "Code.",
		EntityTypes:       []core.EntityTypeDefinition{{Name: "code:file", Description: "A file."}, {Name: "code:directory", Description: "A package."}},
		RelationshipTypes: []core.RelationshipTypeDefinition{{Name: "code:imports", Description: "Imports."}}}})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return graph
}

func TestImpactGoesThroughWhatAThingImplementsAndItsPackage(t *testing.T) {
	index := codeImpactFixture()
	graph := codeGraphOf(t, index)
	file, failure := ImpactOf(index, graph, ImpactRequest{EntityID: "file:wiki/architecture.go"})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "code", file.Groups[GroupCode], []string{"dir:wiki", "file:cli/wiki.go"})
	// The test of the package is listed, and a test that imports the package; the other file of
	// the package is not, nor what only it leads to, nor the tests of a package that imports it.
	same(t, "tests", file.Groups[GroupTest], []string{"file:integration/wiki_test.go", "file:wiki/wiki_test.go"})
	same(t, "documents", file.Groups[GroupDocument], []string{"file:docs/wiki.md"})
	for _, dependent := range file.Dependents {
		if dependent.ID == "file:wiki/flows.go" {
			t.Errorf("another file of the package is not affected: %+v", dependent)
		}
		if dependent.ID == "dir:wiki" && (dependent.Distance != 1 || len(dependent.Via) != 1 || dependent.Via[0].Type != "part_of") {
			t.Errorf("the package, through the edge that leaves the file: %+v", dependent)
		}
	}

	// A component is code wherever it is written down.
	resource, _ := ImpactOf(index, graph, ImpactRequest{EntityID: "resource:api"})
	same(t, "what a resource implements, and what depends on that", resource.Groups[GroupCode], []string{"component:api", "component:web"})
	if len(resource.Groups[GroupTest]) != 0 || resource.Counts()[GroupTest] != 0 {
		t.Errorf("no test: %+v", resource.Groups)
	}
}

func TestEachReasonAnImpactIsIncompleteSaysHowToResolveIt(t *testing.T) {
	doubted := impactFixture()
	doubted.Claims = append(doubted.Claims, claim("claim:doubt", core.Unknown, "Unknown.", "lib"))
	impact, _ := ImpactOf(doubted, graphOf(t, doubted), ImpactRequest{EntityID: "base", Limits: jsonx.Object{{Key: "maxDepth", Value: 1.0}}})
	var reasons []string
	for _, reason := range impact.Incomplete() {
		if reason.Resolve == "" {
			t.Errorf("%s says no way to resolve it", reason.Reason)
		}
		reasons = append(reasons, reason.Reason)
	}
	same(t, "reasons", reasons, []string{"limit", "gap", "not_analysed"})
	if got := impact.Incomplete()[0].Resolve; got != "atlas impact base --depth 8" {
		t.Errorf("a limit below its most is raised: %q", got)
	}
	clean := impactFixture()
	clean.Claims = nil
	most, _ := ImpactOf(clean, graphOf(t, clean), ImpactRequest{EntityID: "base", Limits: jsonx.Object{{Key: "maxEntities", Value: 1.0}}})
	if got := most.Incomplete()[0].Resolve; got != "atlas impact base --max-entities 500" {
		t.Errorf("as many entities as may be: %q", got)
	}
}

// A word of the other language, or the name a service goes by, finds what the index names in
// its own words (ADR 0074): バックアップ finds backup, RDS finds an aws_db_instance, and a name
// written in two words is one concept, not two words that each find something else.
func TestSearchAcrossLanguagesAndTheNamesOfServices(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "Days that automated backups are kept."),
			entity("resource:infra/aws_db_instance.orders", "aws:db_instance", "aws_db_instance.orders", "The orders instance."),
			entity("resource:infra/aws_sqs_queue.jobs", "resource", "aws_sqs_queue.jobs", "Jobs waiting."),
			entity("config:app/private_service_connection.name", "configuration", "private_service_connection.name", "The service connection."),
			entity("resource:app/azurerm_key_vault.main", "azure:key_vault", "azurerm_key_vault.main", "Secrets of the app."),
			entity("config:misc/notes", "configuration", "notes", "Unrelated notes about the service."),
		},
	}
	first := func(query string) []string {
		result := search(t, index, query, 0)
		ids := hitIDs(result)
		if len(ids) == 0 {
			t.Errorf("%q finds nothing", query)
		}
		return ids
	}
	if ids := first("バックアップ"); len(ids) > 0 && ids[0] != "config:db/backup_retention_period" {
		t.Errorf("バックアップ finds %v first", ids)
	}
	for _, query := range []string{"RDS", "データベース", "ＲＤＳ"} {
		if ids := first(query); len(ids) > 0 && ids[0] != "resource:infra/aws_db_instance.orders" {
			t.Errorf("%s finds %v first", query, ids)
		}
	}
	same(t, "why RDS", search(t, index, "RDS", 0).Hits[0].Why, []Why{{Term: "rds", Field: "name", Word: "aws:db_instance", Match: "related"}})
	if ids := first("キュー"); len(ids) > 0 && ids[0] != "resource:infra/aws_sqs_queue.jobs" {
		t.Errorf("キュー finds %v first", ids)
	}
	// Two words that name one service: found where the service is, and nowhere else.
	if ids := first("Key Vault"); len(ids) > 0 && ids[0] != "resource:app/azurerm_key_vault.main" {
		t.Errorf("Key Vault finds %v first", ids)
	}
	if result := search(t, index, "Service Bus", 0); len(result.Hits) != 0 {
		t.Errorf("Service Bus finds what only says service: %v", hitIDs(result))
	}
	// Hiragana is still not katakana.
	if result := search(t, index, "ばっくあっぷ", 0); len(result.Hits) != 0 {
		t.Errorf("hiragana finds %v", hitIDs(result))
	}
}

// A hit far below the best one of its search is left out: it matched a word, not the question
// (ADR 0074).
func TestSearchLeavesOutWhatMatchesFarBelowTheBest(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("config:db/backup_retention_period", "configuration", "backup_retention_period", "Days that automated backups are kept."),
			entity("component:api", "component", "orders-api", "Handles HTTP requests."),
		},
		Claims: []core.Claim{claim("claim:api", core.Inference, "It keeps nothing, and its retention is none of its business.", "component:api")},
	}
	result := search(t, index, "backup retention period", 0)
	same(t, "the hits", hitIDs(result), []string{"config:db/backup_retention_period"})
	same(t, "the total", result.Total, 1)
	// An exact name does not make every other hit weak.
	if ids := hitIDs(search(t, index, "orders-api", 0)); len(ids) != 1 || ids[0] != "component:api" {
		t.Errorf("orders-api finds %v", ids)
	}
}

// The words of a query: a phrase of the vocabulary is one more word, after the others, and the
// words it is written in belong to it (ADR 0074).
func TestTheWordsOfAQuery(t *testing.T) {
	for text, want := range map[string]struct {
		words  []string
		owners map[string]string
	}{
		"Service Bus":             {[]string{"service", "bus", "servicebus"}, map[string]string{"service": "servicebus", "bus": "servicebus"}},
		"service bus and service": {[]string{"service", "bus", "and", "service", "servicebus"}, map[string]string{"bus": "servicebus"}},
		"key_vault の設定":           {[]string{"key", "vault", "の設", "設定", "keyvault"}, map[string]string{"key": "keyvault", "vault": "keyvault"}},
		"自動バックアップの": {[]string{"自動", "動バ", "バッ", "ック", "クア", "アッ", "ップ", "プの", "バックアップ"},
			map[string]string{"バッ": "バックアップ", "ック": "バックアップ", "クア": "バックアップ", "アッ": "バックアップ", "ップ": "バックアップ"}},
		"サービスバス":           {[]string{"サー", "ービ", "ビス", "スバ", "バス", "サービスバス"}, map[string]string{"サー": "サービスバス", "ービ": "サービスバス", "ビス": "サービスバス", "スバ": "サービスバス", "バス": "サービスバス"}},
		"backup retention": {[]string{"backup", "retention"}, map[string]string{}},
	} {
		words, owners := queryTerms(text)
		same(t, text, words, want.words)
		same(t, text+": owners", owners, want.owners)
	}
}
