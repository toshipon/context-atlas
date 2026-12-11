package cli

import (
	"context"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/agentcmd"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// embed, and search --semantic (ADR 0188)
// ---------------------------------------------------------------------------------------------

// The program that computes vectors, and the owner's word that it sends nothing off this
// machine, from the environment of whoever runs the command (never from .atlas/config.json).
const (
	envEmbedCommand = "ATLAS_EMBED_COMMAND"
	envEmbedLocal   = "ATLAS_EMBED_LOCAL"
)

// The types whose records are embedded unless --type names others: what a reader asks about in
// words rather than by a name.
var embeddedTypes = []string{"decision", "requirement", "constraint", "risk", "issue", "capability"}

const noEmbedder = "Name the program that computes vectors on this machine: --command <program>, or " + envEmbedCommand + " in the environment. It reads {\"task\":\"embed\",\"texts\":[...]} and prints {\"vectors\":[[...],...]}. Keyword search needs none."

// embedderFor is the program that computes vectors, refused when it may send what it is given
// off this machine and the network was not allowed. A provider the IO was handed is used
// instead, for tests.
func embedderFor(in input) (agent.Provider, *core.Failure) {
	if in.io.Provider != nil {
		return in.io.Provider, nil
	}
	if offline(in.io) {
		return nil, fail("offline", offlineMessage)
	}
	getenv := in.io.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	program, given := in.arguments.value("command")
	if !given {
		program = getenv(envEmbedCommand)
	}
	if strings.TrimSpace(program) == "" {
		return nil, fail(usage, noEmbedder)
	}
	build := agentcmd.New
	if getenv(envEmbedLocal) == "1" {
		build = agentcmd.Local
	}
	provider, err := build(program)
	if err != nil {
		return nil, fail(usage, "--command must name a program")
	}
	if provider.Capabilities().Network && !in.arguments.flags["allow-network"] {
		return nil, fail("network_not_allowed", "The program "+provider.ProviderID()+" may send what it is given off this machine. Run again with --allow-network, or set "+envEmbedLocal+"=1 for a program that computes the vectors on this machine.")
	}
	return provider, nil
}

// notToBeSent says which claims about a record are left out of what is embedded of it: a claim
// whose lines are withheld (ADR 0099), a claim with no evidence, and a claim with evidence of a
// source that did not opt in, even about a record of one that did (ADR 0188).
func notToBeSent(graph *core.Graph, mayBeSent map[string]bool) func(claimID string) bool {
	withheld := withholdsIn(graph)
	claims := map[string]*core.Claim{}
	for _, entity := range graph.Entities() {
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			claims[claim.ID] = claim
		}
	}
	return func(id string) bool {
		claim := claims[id]
		if claim == nil || len(claim.EvidenceIDs) == 0 || withheld(claim) {
			return true
		}
		for _, evidenceID := range claim.EvidenceIDs {
			if cited := graph.Evidence(evidenceID); cited == nil || !mayBeSent[cited.Record.Locator.SourceID] {
				return true
			}
		}
		return false
	}
}

// embeddings is the file of vectors: the provider that computed them and, for each record, the
// hash of the text embedded and its vector.
type embeddings struct {
	provider string
	items    map[string]embedded
}

type embedded struct {
	hash   string
	vector []float64
}

func loadEmbeddings(directory string) (embeddings, bool) {
	out := embeddings{items: map[string]embedded{}}
	text, found := storage.LoadEmbeddings(directory)
	if !found {
		return out, false
	}
	value, err := jsonx.Parse(text)
	object, isObject := value.(jsonx.Object)
	if err != nil || !isObject {
		return out, false
	}
	get := func(value any, key string) any {
		object, _ := value.(jsonx.Object)
		found, _ := object.Get(key)
		return found
	}
	if provider, ok := get(object, "provider").(string); ok {
		out.provider = provider
	}
	items, _ := get(object, "items").([]any)
	for _, item := range items {
		id, _ := get(item, "id").(string)
		hash, _ := get(item, "hash").(string)
		numbers, _ := get(item, "vector").([]any)
		vector := make([]float64, 0, len(numbers))
		for _, number := range numbers {
			if value, ok := number.(float64); ok {
				vector = append(vector, value)
			}
		}
		if id != "" && len(vector) == len(numbers) && len(vector) > 0 {
			out.items[id] = embedded{hash: hash, vector: vector}
		}
	}
	return out, true
}

func (e embeddings) text() string {
	ids := make([]string, 0, len(e.items))
	for id := range e.items {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	items := make([]any, len(ids))
	dimensions := 0
	for i, id := range ids {
		item := e.items[id]
		dimensions = len(item.vector)
		vector := make([]any, len(item.vector))
		for n, value := range item.vector {
			vector[n] = value
		}
		items[i] = jsonx.Object{{Key: "id", Value: id}, {Key: "hash", Value: item.hash}, {Key: "vector", Value: vector}}
	}
	return jsonx.Stringify(jsonx.Object{
		{Key: "format", Value: 1},
		{Key: "provider", Value: e.provider},
		{Key: "dimensions", Value: dimensions},
		{Key: "items", Value: items},
	}, 0) + "\n"
}

var embedCommand = command{
	name:    "embed",
	summary: "Compute the vectors of records with a program of this machine, for search --semantic",
	usage:   "atlas embed [--command <program>] [--allow-network] [--type <type>]...",
	options: map[string]option{"command": {takesValue: true}, "allow-network": {}, "type": {takesValue: true, multiple: true}},
	run: func(in input) (*output, *core.Failure) {
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		if len(in.project.agentExtraction) == 0 {
			return nil, fail(noSourceOptedIn, `No source may be sent to a model. Set "agentExtraction": true on the sources whose text may be sent, in `+configFile+`.`)
		}
		provider, failure := embedderFor(in)
		if failure != nil {
			return nil, failure
		}
		types := in.arguments.lists["type"]
		if types == nil {
			types = embeddedTypes
		}
		// Only the records of sources whose text may be sent to a model (agentExtraction).
		mayBeSent := map[string]bool{}
		for _, source := range in.project.agentExtraction {
			mayBeSent[source] = true
		}
		sendable := func(entity *core.Entity) bool {
			if len(entity.EvidenceIDs) == 0 {
				return false
			}
			for _, id := range entity.EvidenceIDs {
				if cited := opened.graph.Evidence(id); cited == nil || !mayBeSent[cited.Record.Locator.SourceID] {
					return false
				}
			}
			return true
		}
		leftOut := notToBeSent(opened.graph, mayBeSent)
		before, _ := loadEmbeddings(in.project.atlasDirectory)
		after := embeddings{provider: provider.ProviderID(), items: map[string]embedded{}}
		var ids, texts []string
		notSent := 0
		for _, entity := range opened.graph.Entities() {
			if !slices.Contains(types, entity.Type) && !slices.Contains(types, opened.graph.CoreTypeOf(entity.Type)) {
				continue
			}
			if !sendable(entity) {
				notSent++
				continue
			}
			text := agent.EmbeddingText(entity, opened.graph.ClaimsAbout(entity.ID), leftOut)
			hash := core.ContentHashOf(text)
			if kept, found := before.items[entity.ID]; found && kept.hash == hash && before.provider == after.provider {
				after.items[entity.ID] = kept
				continue
			}
			ids, texts = append(ids, entity.ID), append(texts, text)
			after.items[entity.ID] = embedded{hash: hash}
		}
		vectors, err := agent.Embed(context.Background(), provider, texts)
		if err != nil {
			return nil, fail("embedder_failed", "The program that computes vectors failed: "+err.Error()+". Nothing was written.")
		}
		for i, id := range ids {
			item := after.items[id]
			item.vector = vectors[i]
			after.items[id] = item
		}
		if err := storage.SaveEmbeddings(in.project.atlasDirectory, after.text()); err != nil {
			return nil, fail("write_failed", "The file of vectors could not be written.")
		}
		data := jsonx.Object{
			{Key: "file", Value: ".atlas/" + storage.EmbeddingsFileName},
			{Key: "provider", Value: after.provider},
			{Key: "embedded", Value: len(after.items)},
			{Key: "computed", Value: len(ids)},
			{Key: "notSent", Value: notSent},
		}
		lines := []string{
			"Wrote .atlas/" + storage.EmbeddingsFileName + ": " + number(len(after.items)) + " records, " + number(len(ids)) + " computed by " + after.provider,
		}
		if notSent > 0 {
			lines = append(lines, "Not sent, their source did not opt in: "+number(notSent)+" records")
		}
		return &output{data: data, text: lines}, nil
	},
}

// semanticSearch is search --semantic: the keyword hits fused with the records nearest the
// question, whose vector the same program computes.
func semanticSearch(in input, opened *openedIndex, keyword *query.SearchResult, limit *float64) (*output, *core.Failure) {
	stored, found := loadEmbeddings(in.project.atlasDirectory)
	if !found || len(stored.items) == 0 {
		return nil, fail("no_embeddings", "No vectors are stored. Run atlas embed --command <program> first; search without --semantic needs none.")
	}
	provider, failure := embedderFor(in)
	if failure != nil {
		return nil, failure
	}
	if provider.ProviderID() != stored.provider {
		return nil, fail("other_embedder", "The vectors were computed by "+stored.provider+", not by "+provider.ProviderID()+". Run atlas embed again with this program, or search with the one that computed them.")
	}
	question, err := agent.Embed(context.Background(), provider, []string{keyword.Query})
	if err != nil {
		return nil, fail("embedder_failed", "The program that computes vectors failed: "+err.Error()+".")
	}
	vectors := make(map[string][]float64, len(stored.items))
	for id, item := range stored.items {
		vectors[id] = item.vector
	}
	wanted := 10
	if limit != nil {
		wanted = int(*limit)
	}
	result := query.Hybrid(opened.index, keyword, vectors, question[0], query.HybridRequest{Limit: wanted, Types: in.arguments.lists["type"], Tags: in.arguments.lists["tag"]})
	text := []string{}
	for _, hit := range result.Hits {
		how := []string{}
		if hit.KeywordRank > 0 {
			how = append(how, "words")
		}
		if hit.SemanticRank > 0 {
			how = append(how, "meaning")
		}
		text = append(text, hit.Entity.ID+"  "+hit.Entity.Type+"  "+hit.Entity.Name+"  ["+hit.Entity.Status+"]  ("+strings.Join(how, " and ")+")")
	}
	if len(result.Hits) == 0 {
		text = []string{"No entity matches."}
	} else {
		text = append(text, number(len(result.Hits))+" entities, by their words and their meaning ("+number(result.Embedded)+" records have vectors)")
	}
	return &output{data: result.JSON().(jsonx.Object), text: text}, nil
}
