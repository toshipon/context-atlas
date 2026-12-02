// Command readpath says, for the tests of the explorer, what the read path of the command line
// answers: the explorer data document of an index, and grounded contexts and searches over it.
//
// The explorer works a context and a search out by itself, in a browser, from the data document
// alone. Its tests (tests/integration) hold it to the answers given here. Nothing but tests
// runs this program; it is not part of the atlas binary.
//
// It reads one JSON request on standard input and writes one JSON answer on standard output.
//
//	{
//	  "fixture": "examples/synthetic-aws-project",   an index kept as ground truth, or
//	  "project": {"README.md": "# Text\n"},          files to index with every built-in domain
//	  "generatedAt": "2026-11-27T00:00:00Z",
//	  "contexts": [{"question": "...", "seedIds": ["..."], "limits": {"maxDepth": 1}}],
//	  "searches": [{"query": "...", "limit": 5, "types": ["..."]}],
//	  "learning": {
//	    "key": "64 hex digits",                        the questions are written with it
//	    "progress": {"format": 1, "questions": []},     a learner's progress to start from
//	    "steps": [
//	      {"answer": {"questionId": "...", "option": "a", "confidence": "high", "at": "...", "elapsedMs": 900}},
//	      {"next": {"now": "...", "levels": ["impact"], "entityId": "...", "area": "infra", "set": "intro", "limit": 10}},
//	      {"review": {"now": "...", "maxGaps": 20}},
//	      {"stale": {}}
//	    ]
//	  }
//	}
//
// The answer holds "document", "defaultLimits", and "contexts" and "searches" in the order they
// were asked. With "learning", the document holds the questions, and the answer holds what
// each step came to and the progress after the last.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaincode/languages"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/terraform"
)

type loaded struct {
	index   *core.Index
	domains []*core.DomainDefinition
}

func failed(failure *core.Failure) error { return errors.New(failure.Code + ": " + failure.Message) }

// fixtureIn loads a fixture the way a real run would: validate the domain, load the index.
func fixtureIn(directory string) (*loaded, error) {
	text, err := os.ReadFile(filepath.Join(directory, "domain.json"))
	if err != nil {
		return nil, err
	}
	value, err := jsonx.Parse(jstext.DecodeUTF8(text))
	if err != nil {
		return nil, err
	}
	domain, failure := core.ParseDomainDefinition(value)
	if failure != nil {
		return nil, failed(failure)
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, "ground-truth"))
	if err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failed(failure)
	}
	return &loaded{index: index, domains: []*core.DomainDefinition{domain}}, nil
}

// indexOf indexes files with the three built-in domains, wired as the command line wires them.
func indexOf(files map[string]string, now string) (*loaded, error) {
	code, codeLinker := domaincode.New(domaincode.Options{
		ManifestReaders:  []domaincode.ManifestReader{languages.NpmManifest{}, languages.PythonManifest{}},
		ImportExtractors: []domaincode.ImportExtractor{languages.EcmascriptImports{}, languages.PythonImports{}},
	})
	domains := []core.DomainAdapter{domaindocs.Domain(), domainaws.Domain(), code}
	source := &memsource.Adapter{SourceID: "src:repo", Files: files}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: source.Record(), Adapter: source}},
		Domains: domains,
		Linkers: []pipeline.Linker{terraform.NewLinker(domainaws.Vocabulary()), codeLinker, pipeline.NewReferenceLinker(pipeline.ReferenceLinkerOptions{TypesWithoutText: domaincode.TypesWithoutText})},
		Now:     now,
	})
	if err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failed(failure)
	}
	if len(report.Diagnostics) != 0 {
		return nil, fmt.Errorf("indexing reported %d diagnostics; the first: %s", len(report.Diagnostics), report.Diagnostics[0].Code)
	}
	definitions := make([]*core.DomainDefinition, len(domains))
	for i, domain := range domains {
		definitions[i] = domain.Definition
	}
	return &loaded{index: index, domains: definitions}, nil
}

func text(object jsonx.Object, key string) string {
	value, _ := object.Get(key)
	found, _ := value.(string)
	return found
}

func texts(object jsonx.Object, key string) []string {
	value, _ := object.Get(key)
	list, isList := value.([]any)
	if !isList {
		return nil
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i], _ = item.(string)
	}
	return out
}

func number(object jsonx.Object, key string) *float64 {
	value, _ := object.Get(key)
	if found, isNumber := value.(float64); isNumber {
		return &found
	}
	return nil
}

func objects(object jsonx.Object, key string) []jsonx.Object {
	value, _ := object.Get(key)
	list, _ := value.([]any)
	out := []jsonx.Object{}
	for _, item := range list {
		found, _ := item.(jsonx.Object)
		out = append(out, found)
	}
	return out
}

func refused(failure *core.Failure) jsonx.Object {
	return jsonx.Object{{Key: "ok", Value: false}, {Key: "error", Value: jsonx.Object{
		{Key: "code", Value: failure.Code}, {Key: "message", Value: failure.Message},
	}}}
}

func answer(input string) (jsonx.Object, error) {
	parsed, err := jsonx.Parse(input)
	if err != nil {
		return nil, err
	}
	request, isObject := parsed.(jsonx.Object)
	if !isObject {
		return nil, errors.New("the request is not an object")
	}
	generatedAt := text(request, "generatedAt")

	var found *loaded
	if project, given := request.Get("project"); given {
		files := map[string]string{}
		members, _ := project.(jsonx.Object)
		for _, member := range members {
			files[member.Key], _ = member.Value.(string)
		}
		found, err = indexOf(files, generatedAt)
	} else {
		found, err = fixtureIn(text(request, "fixture"))
	}
	if err != nil {
		return nil, err
	}
	registry, failure := core.NewTypeRegistry(found.domains)
	if failure != nil {
		return nil, failed(failure)
	}
	graph, issues := core.BuildGraph(found.index, registry)
	if issues != nil {
		return nil, fmt.Errorf("the index does not build: %d issues; the first: %s", len(issues), issues[0].Code)
	}

	contexts := []any{}
	for _, asked := range objects(request, "contexts") {
		limits, _ := asked.Get("limits")
		given, _ := limits.(jsonx.Object)
		context, failure := query.GroundContext(found.index, graph, query.ContextRequest{
			Question: text(asked, "question"),
			SeedIDs:  texts(asked, "seedIds"),
			MaxSeeds: number(asked, "maxSeeds"),
			Limits:   given,
		})
		if failure != nil {
			contexts = append(contexts, refused(failure))
			continue
		}
		contexts = append(contexts, jsonx.Object{{Key: "ok", Value: true}, {Key: "context", Value: context.JSON()}})
	}

	searches := []any{}
	for _, asked := range objects(request, "searches") {
		result, failure := query.SearchIndex(found.index, query.SearchRequest{
			Query: text(asked, "query"),
			Limit: number(asked, "limit"),
			Types: texts(asked, "types"),
			// The explorer ranks for a reader (ADR 0152).
			ForReader: true,
		})
		if failure != nil {
			searches = append(searches, refused(failure))
			continue
		}
		hits := make([]any, len(result.Hits))
		for i, hit := range result.Hits {
			hits[i] = jsonx.Object{
				{Key: "entity", Value: hit.Entity.JSON()},
				{Key: "score", Value: hit.Score},
				{Key: "matched", Value: hit.Matched},
				{Key: "claimIds", Value: hit.ClaimIDs},
				{Key: "partClaimIds", Value: hit.PartClaimIDs},
				{Key: "why", Value: query.WhyJSON(hit.Why)},
			}
		}
		searches = append(searches, jsonx.Object{
			{Key: "ok", Value: true},
			{Key: "query", Value: result.Query},
			{Key: "terms", Value: result.Terms},
			{Key: "hits", Value: hits},
			{Key: "total", Value: result.Total},
		})
	}

	options := query.ExplorerDocumentOptions{GeneratedAt: generatedAt, Domains: found.domains}
	var learned jsonx.Object
	if asked, given := request.Get("learning"); given {
		object, _ := asked.(jsonx.Object)
		bank := learning.Generate(found.index, graph, text(object, "key"))
		options.Learning = bank.JSON()
		if learned, err = learn(bank, object); err != nil {
			return nil, err
		}
	}

	defaults, _ := schema.Parse(core.RetrievalLimitsSchema, jsonx.Object{})
	answered := jsonx.Object{
		{Key: "document", Value: query.ExplorerDocument(found.index, graph, options)},
		{Key: "defaultLimits", Value: defaults},
		{Key: "contexts", Value: contexts},
		{Key: "searches", Value: searches},
	}
	if learned != nil {
		answered = append(answered, jsonx.Member{Key: "learning", Value: learned})
	}
	return answered, nil
}

// learn takes a learner through some steps: answers given, and what is then asked next, where
// the learner stands and what no longer stands.
func learn(bank *learning.Bank, asked jsonx.Object) (jsonx.Object, error) {
	progress := &learning.Progress{}
	if given, present := asked.Get("progress"); present {
		parsed, failure := learning.ParseProgress(given)
		if failure != nil {
			return nil, failed(failure)
		}
		progress = parsed
	}
	whole := func(object jsonx.Object, key string) int {
		if value := number(object, key); value != nil {
			return int(*value)
		}
		return 0
	}
	steps := []any{}
	for _, step := range objects(asked, "steps") {
		if len(step) != 1 {
			return nil, errors.New("a step of learning is one thing to do")
		}
		given, _ := step[0].Value.(jsonx.Object)
		switch step[0].Key {
		case "answer":
			question := bank.Question(text(given, "questionId"))
			if question == nil {
				steps = append(steps, refused(&core.Failure{Code: "unknown_question", Message: "No such question"}))
				continue
			}
			answer := learning.Answer{Option: text(given, "option"), Confidence: text(given, "confidence"), At: text(given, "at")}
			if elapsed := number(given, "elapsedMs"); elapsed != nil {
				value := int(*elapsed)
				answer.ElapsedMs = &value
			}
			next, outcome, failure := learning.Record(progress, question, answer)
			if failure != nil {
				steps = append(steps, refused(failure))
				continue
			}
			progress = next
			steps = append(steps, jsonx.Object{
				{Key: "ok", Value: true},
				{Key: "correct", Value: outcome.Correct},
				{Key: "box", Value: outcome.Box},
				{Key: "dueAt", Value: outcome.DueAt},
				{Key: "state", Value: learning.StateOf(bank, progress, question.ID)},
			})
		case "next":
			next := learning.NextQuestions(bank, progress, learning.NextRequest{
				Now: text(given, "now"), Levels: texts(given, "levels"), EntityID: text(given, "entityId"), Area: text(given, "area"), Set: text(given, "set"), Limit: whole(given, "limit"),
			})
			picks := make([]any, len(next.Picks))
			for i, pick := range next.Picks {
				picks[i] = jsonx.Object{{Key: "id", Value: pick.Question.ID}, {Key: "reason", Value: pick.Reason}}
			}
			steps = append(steps, jsonx.Object{{Key: "picks", Value: picks}, {Key: "counts", Value: next.Counts.JSON()}})
		case "review":
			steps = append(steps, learning.ReviewOf(bank, progress, learning.ReviewRequest{Now: text(given, "now"), MaxGaps: whole(given, "maxGaps")}).JSON())
		case "stale":
			steps = append(steps, learning.Stale(bank, progress).JSON())
		default:
			return nil, errors.New("unknown step of learning: " + step[0].Key)
		}
	}
	return jsonx.Object{{Key: "steps", Value: steps}, {Key: "progress", Value: progress.JSON()}}, nil
}

func main() {
	input, err := io.ReadAll(os.Stdin)
	if err == nil {
		var answered jsonx.Object
		if answered, err = answer(jstext.DecodeUTF8(input)); err == nil {
			_, err = os.Stdout.WriteString(jsonx.Stringify(answered, 0) + "\n")
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "readpath:", err)
		os.Exit(1)
	}
}
