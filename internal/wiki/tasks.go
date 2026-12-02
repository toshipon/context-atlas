package wiki

import (
	"sort"
	"strconv"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// What `atlas summarize` asks of a page of the wiki (ADR 0039): the excerpts its page rests on,
// those the explanations of the same subject would be given first, and facts that say what the
// page is about. A page whose text is a list the records give (the flows, the features, the
// terms) is not asked for.

// Pieces of evidence a page is given, at most.
const maxTaskEvidence = 24

// What each page is about, as a model is told it: cover facts.topics that are covered; for
// rationale marked missing, say the reason is not recorded.
var focusOf = map[string]string{
	KindOverview:     "cover facts.topics in order for a newcomer: purpose (what the service is and for whom), users (who uses it and through what), features (its main capabilities), architecture (how the parts of this wiki go on from here), rationale (why, only when excerpts say it), implementation (where the code and settings live). Connect requirements, decisions and settings that facts.traces name; distinguish current behaviour from historical decisions and from facts.disputes",
	KindArchitecture: "cover facts.topics: architecture (how the system is built, one section for each layer of facts.layers in its order, headed by the layer: what comes into the layer and from where, what its parts do with it, and where it goes next — facts.layers says which parts send to which; then what supports the rest), responsibilities, dependencies, rationale, implementation. Name a part as the excerpts name it; never list every part in one sentence. Use facts.traces and facts.disputes to connect requirements, decisions and settings without inventing links",
	KindData:         "cover facts.topics: purpose (the main data the system keeps), implementation (where it keeps it), dependencies (systems outside it that it exchanges data with), rationale when covered",
	KindOperations:   "cover facts.topics: operations (environments and how they differ; monitoring, incidents, backups, deployments), dependencies, rationale, implementation",
	LayersSubject:    "cover facts.topics for how the system is built, layer by layer: for each layer of facts.layers, in its order, one section headed by what the layer is in the language asked (利用者, 入口, ゲートウェイ, アプリ, メッセージング, データ, 外部システム; users, edge...; of a drawing of the code: コマンドと入口, 処理, 中核, 保存と外部との接続, 共通の部品; commands, processing, core, storage and adapters, shared), saying what comes into the layer and from where, what its parts do with it, and where it goes next. Write it in your own words in the language asked: the words of the arrows in facts.layers are names of the drawing, not sentences; never string them together or copy them as a list. Name a part by what it is (the database, the service of card payments) with its name as the excerpts write it, and a part that stands for several (kind) by what they are",
	KindFlow:         "cover facts.topics: purpose (who starts this flow), operations (which part handles each step, what is stored or sent), implementation, rationale when the excerpts say why",
	DecisionsSubject: "cover facts.topics for the main design decisions: for each decision of facts.decisions, in its order, one section headed by its title as facts.decisions writes it, saying what was decided and, when the excerpts say it, why; when rationale is missing, say the reason is not recorded. Say what the decision is, never what the record is; write no Markdown. Distinguish accepted decisions (current) from proposals and from facts.disputes",
	KindFeature:      "cover facts.topics: purpose (what users can do with this feature and from where — a screen, an API, a menu), users, implementation (how it works), dependencies (what it relates to), rationale when covered",
}

// Tasks are the pages of a plan to ask for, each with its evidence: the explanations given of
// the same subject first (the project for the overview, the architecture, the environments,
// the feature), then what the page rests on. Only what sources holds that opted in is named to
// a model: a page of a flow or a feature of another source is not asked for, and the names the
// facts list are of records all of whose evidence is of such a source.
func Tasks(plan Plan, base []agent.ExplanationTask, graph *core.Graph, sources map[string]bool) []agent.ExplanationTask {
	mayBeSent := func(ids ...string) bool {
		some := false
		for _, id := range ids {
			entity := graph.Entity(id)
			if entity == nil {
				continue
			}
			for _, evidenceID := range entity.EvidenceIDs {
				resolved := graph.Evidence(evidenceID)
				if resolved == nil || !sources[resolved.Record.Locator.SourceID] {
					return false
				}
				some = true
			}
		}
		return some
	}
	byKind := map[string][]agent.Wanted{}
	byFeature := map[string][]agent.Wanted{}
	for _, task := range base {
		switch task.Kind {
		case agent.ExplainFeature:
			byFeature[task.Subject] = task.Evidence
		default:
			byKind[task.Kind] = append(byKind[task.Kind], task.Evidence...)
		}
	}
	labelOf := func(evidenceID string) string {
		if resolved := graph.Evidence(evidenceID); resolved != nil {
			return resolved.Record.Summary
		}
		return ""
	}
	var pages, flows, features []any
	for _, page := range plan.Pages {
		switch {
		case page.Kind == KindFlow && mayBeSent(page.Subject):
			flows = append(flows, page.Title)
		case page.Kind == KindFeature && mayBeSent(page.Subject):
			features = append(features, page.Title)
		case page.Kind != KindFlow && page.Kind != KindFeature:
			pages = append(pages, page.Kind)
		}
	}
	var parts []any
	whole := plan.Shown()
	for _, box := range whole.Boxes {
		if mayBeSent(box.Records...) {
			parts = append(parts, box.Label)
		}
	}
	var out []agent.ExplanationTask
	for _, page := range plan.Pages {
		if page.Subject != "" && !mayBeSent(page.Subject) {
			continue
		}
		var wanted []agent.Wanted
		add := func(list []agent.Wanted) {
			for _, item := range list {
				if len(wanted) >= maxTaskEvidence {
					return
				}
				known := false
				for _, other := range wanted {
					known = known || other.EvidenceID == item.EvidenceID
				}
				if !known {
					wanted = append(wanted, item)
				}
			}
		}
		own := make([]agent.Wanted, len(page.Evidence))
		for i, evidenceID := range page.Evidence {
			own[i] = agent.Wanted{EvidenceID: evidenceID, Label: labelOf(evidenceID)}
		}
		kind := agent.ExplainWikiPage
		topicKind := page.Kind
		switch page.Kind {
		case KindOverview:
			add(byKind[agent.ExplainProject])
			for _, linked := range connectedEvidence(graph, mayBeSent, sources, labelOf) {
				add([]agent.Wanted{{EvidenceID: linked.id, Label: linked.label}})
			}
			add(own)
		case KindArchitecture:
			add(own[:min(len(own), 4)])
			add(byKind[agent.ExplainArchitecture])
			for _, linked := range connectedEvidence(graph, mayBeSent, sources, labelOf) {
				add([]agent.Wanted{{EvidenceID: linked.id, Label: linked.label}})
			}
			add(own)
		case KindOperations:
			add(byKind[agent.ExplainEnvironments])
			add(own)
		case KindData:
			add(own)
		case KindFlow:
			kind = agent.ExplainWikiSection
			add(own)
			if feature := plan.Page(KindFeature + ":" + featureOf(plan, page.Subject)); feature != nil {
				add(byFeature[feature.Title][:min(len(byFeature[feature.Title]), 2)])
			}
		case KindFeature:
			kind = agent.ExplainWikiSection
			add(byFeature[page.Title])
			for _, related := range page.Related {
				if flow := plan.Page(related); flow != nil && flow.Kind == KindFlow {
					add(byID(flow.Evidence))
				}
			}
			add(own)
		default:
			continue
		}
		if len(wanted) == 0 {
			continue
		}
		title := page.Title
		if title == "" {
			title = page.Kind
		}
		ids := make([]string, len(wanted))
		for i, item := range wanted {
			ids[i] = item.EvidenceID
		}
		coverage := coverageFromEvidence(graph, ids)
		// Overview always has architecture as a pointer to the rest of the wiki when pages exist.
		if page.Kind == KindOverview && len(pages) > 0 {
			coverage[TopicArchitecture] = true
		}
		if page.Kind == KindOverview || page.Kind == KindFeature {
			if len(features) > 0 {
				coverage[TopicFeatures] = true
				coverage[TopicUsers] = true
			}
		}
		markRationale(coverage, graph, mayBeSent)
		facts := jsonx.Object{
			{Key: "page", Value: page.Kind},
			{Key: "focus", Value: focusOf[page.Kind]},
			{Key: "topics", Value: topicsList(topicKind, coverage)},
			{Key: "pages", Value: pages},
			{Key: "flows", Value: orNone(flows)},
			{Key: "features", Value: orNone(features)},
			{Key: "parts", Value: orNone(parts)},
		}
		if traces := traceFacts(graph, mayBeSent); len(traces) > 0 {
			facts = append(facts, jsonx.Member{Key: "traces", Value: traces})
		}
		if disputes := disputeFacts(graph, mayBeSent); len(disputes) > 0 {
			facts = append(facts, jsonx.Member{Key: "disputes", Value: disputes})
		}
		if page.Kind == KindArchitecture {
			facts = append(facts, jsonx.Member{Key: "layers", Value: layersFacts(whole, mayBeSent)})
		}
		out = append(out, agent.ExplanationTask{Kind: kind, Subject: page.ID, Title: title, Facts: facts, Evidence: wanted})
		// How the system is built, layer by layer, written by a model from the drawing and the
		// documents of the architecture (ADR 0042): what the overview and the page of the
		// architecture say of each layer.
		if page.Kind == KindArchitecture && len(plan.Architecture.Boxes) > 0 {
			layerCoverage := coverageFromEvidence(graph, ids)
			layerCoverage[TopicArchitecture] = true
			layerCoverage[TopicResponsibilities] = len(parts) > 0
			layerCoverage[TopicDependencies] = true
			layers := jsonx.Object{}
			for _, member := range facts {
				switch member.Key {
				case "focus":
					layers = append(layers, jsonx.Member{Key: "focus", Value: focusOf[LayersSubject]})
				case "topics":
					layers = append(layers, jsonx.Member{Key: "topics", Value: topicsList(LayersSubject, layerCoverage)})
				default:
					layers = append(layers, member)
				}
			}
			out = append(out, agent.ExplanationTask{Kind: agent.ExplainWikiSection, Subject: LayersSubject, Title: LayersSubject, Facts: layers, Evidence: wanted})
		}
		// The main decisions, each in a sentence or two (ADR 0055): what the page of the
		// architecture shows of them, in the language of the page.
		if page.Kind == KindArchitecture {
			if task, found := decisionsTask(graph, mayBeSent, pages, sources); found {
				out = append(out, task)
			}
		}
	}
	return out
}

// DecisionsSubject is the subject of what a model writes of the main decisions (ADR 0055).
const DecisionsSubject = "decisions"

// MaxDecisions is how many decisions a model is asked to say, at most: the most referred to.
const MaxDecisions = 6

// decisionsTask asks for the main decisions: those other records refer to the most, decided
// before proposed, each with the lines that say what was decided and in what context.
func decisionsTask(graph *core.Graph, mayBeSent func(...string) bool, pages []any, sources map[string]bool) (agent.ExplanationTask, bool) {
	type candidate struct {
		entity     *core.Entity
		references int
		evidence   []string
	}
	var all []candidate
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		if !mayBeSent(entity.ID) {
			continue
		}
		found := candidate{entity: entity}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.To == entity.ID && edge.Type == "references" {
				found.references++
			}
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if (claim.ID == "claim:"+entity.ID+"/decision" || claim.ID == "claim:"+entity.ID+"/context") && len(claim.EvidenceIDs) > 0 {
				found.evidence = append(found.evidence, claim.EvidenceIDs[0])
			}
		}
		if len(found.evidence) > 0 {
			all = append(all, found)
		}
	}
	rank := func(status string) int {
		if status == core.ConfirmedDecision {
			return 0
		}
		return 1
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].references != all[j].references {
			return all[i].references > all[j].references
		}
		if rank(all[i].entity.Status) != rank(all[j].entity.Status) {
			return rank(all[i].entity.Status) < rank(all[j].entity.Status)
		}
		return jstext.Less(all[i].entity.ID, all[j].entity.ID)
	})
	if len(all) > MaxDecisions {
		all = all[:MaxDecisions]
	}
	if len(all) == 0 {
		return agent.ExplanationTask{}, false
	}
	var names []any
	var wanted []agent.Wanted
	for _, one := range all {
		names = append(names, one.entity.Name)
		for _, id := range one.evidence {
			wanted = append(wanted, agent.Wanted{EvidenceID: id, Label: one.entity.Name})
		}
	}
	ids := make([]string, len(wanted))
	for i, item := range wanted {
		ids[i] = item.EvidenceID
	}
	coverage := coverageFromEvidence(graph, ids)
	markRationale(coverage, graph, mayBeSent)
	facts := jsonx.Object{
		{Key: "page", Value: KindArchitecture},
		{Key: "focus", Value: focusOf[DecisionsSubject]},
		{Key: "topics", Value: topicsList(DecisionsSubject, coverage)},
		{Key: "pages", Value: pages},
		{Key: "decisions", Value: names},
	}
	if traces := traceFacts(graph, mayBeSent); len(traces) > 0 {
		facts = append(facts, jsonx.Member{Key: "traces", Value: traces})
	}
	if disputes := disputeFacts(graph, mayBeSent); len(disputes) > 0 {
		facts = append(facts, jsonx.Member{Key: "disputes", Value: disputes})
	}
	for _, linked := range connectedEvidence(graph, mayBeSent, sources, func(id string) string {
		if resolved := graph.Evidence(id); resolved != nil {
			return resolved.Record.Summary
		}
		return ""
	}) {
		known := false
		for _, item := range wanted {
			known = known || item.EvidenceID == linked.id
		}
		if !known {
			wanted = append(wanted, agent.Wanted{EvidenceID: linked.id, Label: linked.label})
		}
	}
	return agent.ExplanationTask{Kind: agent.ExplainWikiSection, Subject: DecisionsSubject, Title: DecisionsSubject, Facts: facts, Evidence: wanted}, true
}

// LayersSubject is the subject of what a model writes of each layer of the drawing (ADR 0042).
const LayersSubject = "layers"

func byID(ids []string) []agent.Wanted {
	out := make([]agent.Wanted, len(ids))
	for i, id := range ids {
		out[i] = agent.Wanted{EvidenceID: id}
	}
	return out
}

func orNone(list []any) []any {
	if list == nil {
		return []any{}
	}
	return list
}

// featureOf is the feature of the flow of a record, or empty.
func featureOf(plan Plan, flowID string) string {
	for _, flow := range plan.Flows {
		if flow.Flow == flowID {
			return flow.Feature
		}
	}
	return ""
}

// layersFacts are the layers of the drawing as a model is told them: each with its parts and the
// parts of other layers it receives from and sends to, by the arrows of the drawing.
func layersFacts(architecture Architecture, mayBeSent func(...string) bool) []any {
	label := map[string]string{}
	layerOf := map[string]string{}
	for _, box := range architecture.Boxes {
		if mayBeSent(box.Records...) {
			label[box.ID] = box.Label
			switch {
			case box.Kind != "":
				// A part that stands for several of one kind, by the kind and how many.
				label[box.ID] = box.Kind + " (" + strconv.Itoa(box.Members) + ")"
			case box.Members > 0 && box.Detail != "":
				// A part named by the group it stands for, with what it stands for (ADR 0044).
				label[box.ID] = box.Label + " (" + box.Detail + ")"
			}
		}
		layerOf[box.ID] = box.Layer
	}
	out := []any{}
	for _, layer := range architecture.Layers {
		var parts, from, to []any
		seen := map[string]bool{}
		for _, box := range architecture.Boxes {
			if box.Layer == layer.ID && label[box.ID] != "" {
				parts = append(parts, label[box.ID])
			}
		}
		var arrows []Arrow
		for _, arrow := range architecture.Arrows {
			arrows = append(arrows, arrow)
			if arrow.Both {
				arrows = append(arrows, Arrow{From: arrow.To, To: arrow.From})
			}
		}
		for _, arrow := range arrows {
			if label[arrow.From] == "" || label[arrow.To] == "" {
				continue
			}
			if layerOf[arrow.To] == layer.ID && layerOf[arrow.From] != layer.ID && !seen["from"+arrow.From] {
				seen["from"+arrow.From] = true
				from = append(from, label[arrow.From])
			}
			if layerOf[arrow.From] == layer.ID && layerOf[arrow.To] != layer.ID && !seen["to"+arrow.To] {
				seen["to"+arrow.To] = true
				to = append(to, label[arrow.To])
			}
		}
		if len(parts) == 0 {
			continue
		}
		name := layer.Title
		if name == "" {
			name = layer.Named
		}
		if name == "" {
			name = layer.Role
		}
		out = append(out, jsonx.Object{{Key: "layer", Value: name}, {Key: "role", Value: layer.Role}, {Key: "parts", Value: parts},
			{Key: "receivesFrom", Value: orNone(from)}, {Key: "sendsTo", Value: orNone(to)}})
	}
	return out
}
