package cli

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// ---------------------------------------------------------------------------------------------
// The wiki (ADR 0039)
// ---------------------------------------------------------------------------------------------

// rolesOfResources is what part a resource plays, by a prefix of its type, in every vocabulary.
func rolesOfResources() map[string]string {
	roles := map[string]string{}
	for _, table := range []map[string]string{domainaws.Roles(), domainazure.Roles()} {
		for prefix, role := range table {
			roles[prefix] = role
		}
	}
	return roles
}

// storedVerdicts is what a model judged each candidate of the map to be (ADR 0032), as the file
// of explanations keeps it, by the name of the candidate.
func storedVerdicts(p *project) map[string]string {
	verdicts := map[string]string{}
	if text, found := storage.LoadExplanations(p.atlasDirectory); found {
		for _, explanation := range agent.ParseExplanations(text) {
			if explanation.Kind == agent.ExplainFeature && explanation.Verdict != "" && verdicts[explanation.Subject] == "" {
				verdicts[explanation.Subject] = explanation.Verdict
			}
		}
	}
	return verdicts
}

// wikiOf is the plan of the wiki of an opened index, as the configuration asks for it: the
// features it lists are those the map shows (ADR 0040).
func wikiOf(p *project, opened *openedIndex) wiki.Plan {
	return wikiWith(p, opened, storedVerdicts(p))
}

// wikiWith is the plan of the wiki with what a model judged the candidates of the map to be.
func wikiWith(p *project, opened *openedIndex, verdicts map[string]string) wiki.Plan {
	options := ComponentOptions()
	rules := featureRulesOf(p.config.sources)
	categories := domainfeatures.Categories(opened.graph, opened.index, func(sourceID string) domainfeatures.Rules {
		if known, found := rules[sourceID]; found {
			return known
		}
		return domainfeatures.DefaultRules()
	})
	return wiki.Build(opened.index, opened.graph, components.Of(opened.index, opened.graph, options), wiki.Options{
		Pages: p.config.wiki.pages, MaxFlows: p.config.wiki.maxFlows, MaxFeatures: p.config.wiki.maxFeatures,
		Roles: rolesOfResources(), ResourceTypeOf: options.ResourceTypeOf, Features: featureMapOf(opened),
		Categories: categories, Verdicts: verdicts,
	})
}

// writeWikiMarkdown writes the wiki as Markdown into a directory of its own (ADR 0039): a file
// for each page, the diagrams as Mermaid, each sentence a model wrote with a footnote of the
// lines it cites, and no link to this machine.
func writeWikiMarkdown(in input, directory, shown string, confirmedOnly bool) (*output, *core.Failure) {
	opened, failure := openFor(in.project, confirmedOnly)
	if failure != nil {
		return nil, failure
	}
	if len(pipeline.ScanForSecrets(opened.index)) > 0 {
		return nil, fail("secret_detected", `The index holds a detected secret. Run "atlas index" again.`)
	}
	language := languageNamed(in.io.Locale, "en")
	if lang, given := in.arguments.value("lang"); given {
		language = languageNamed(lang, "en")
	}
	written := wiki.Written{Explanations: map[string]*agent.Explanation{}, Stale: map[string]string{}, Changed: map[string][]string{}}
	// Generated text is not a confirmed record: a wiki of confirmed records has none (ADR 0085).
	if text, found := storage.LoadExplanations(in.project.atlasDirectory); found && !confirmedOnly {
		for _, explanation := range shownExplanations(text, opened.graph) {
			if !agent.IsWiki(explanation.Kind) || (explanation.Language != language && written.Explanations[explanation.Subject] != nil) {
				continue
			}
			written.Explanations[explanation.Subject] = agent.ForReaders(explanation)
			written.Stale[explanation.Subject] = agent.Staleness(explanation, opened.graph)
			written.Changed[explanation.Subject] = nil
			for _, at := range agent.ChangedSources(explanation, opened.graph) {
				written.Changed[explanation.Subject] = append(written.Changed[explanation.Subject], at.Path)
			}
		}
	}
	// Written only into a directory of its own, each file replaced whole and never through a link.
	if info, err := os.Lstat(directory); err == nil && !info.IsDir() {
		return nil, fail("write_failed", "Could not write "+shown+": it is not a directory")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fail("write_failed", "Could not write "+shown)
	}
	plan := wikiOf(in.project, opened)
	plan.Environments.ConfirmedOnly = confirmedOnly
	plan.Environments.StaleReasons = map[string]string{}
	for _, change := range staleReasonsOf(in.project) {
		plan.Environments.StaleReasons[change.ClaimID] = change.From + " → " + change.To
	}
	for _, file := range unreadValueFiles(in.project.directory, in.project.config.sources, in.io) {
		plan.Environments.Unread = append(plan.Environments.Unread, wiki.EnvironmentOf{SourceID: file.sourceID, Path: file.path})
	}
	files := wiki.Markdown(plan, opened.graph, written, language)
	for _, file := range files {
		if err := writeWhole(filepath.Join(directory, file.Name), file.Text); err != nil {
			return nil, fail("write_failed", "Could not write "+shown+"/"+file.Name)
		}
	}
	// Pages of the plan with prose: an explanation of a page the plan no longer has is not written.
	generated := 0
	for _, page := range plan.Pages {
		if explanation := written.Explanations[page.ID]; explanation != nil && len(explanation.Sentences) > 0 {
			generated++
		}
	}
	return &output{
		data: jsonx.Object{{Key: "ok", Value: true}, {Key: "directory", Value: shown}, {Key: "pages", Value: len(files) - 1}, {Key: "generated", Value: generated}, {Key: "language", Value: language}, {Key: "confirmedOnly", Value: confirmedOnly}},
		text: confirmedLine(confirmedOnly, []string{"Wrote " + shown + "/README.md and " + strconv.Itoa(len(files)-1) + " pages, " + strconv.Itoa(generated) + " of them with generated text", wiki.Notice}),
	}, nil
}
