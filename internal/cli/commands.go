package cli

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
)

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func number(n int) string { return strconv.Itoa(n) }

// ---------------------------------------------------------------------------------------------
// init
// ---------------------------------------------------------------------------------------------

// featuresHint says how to turn features on and what they give (ADR 0062).
const featuresHint = `To list the features the documents name, or else the commands the README shows, set "features": true on a source in ` + configFile + `, run "atlas index", then "atlas features".`

var initCommand = command{
	name:       "init",
	standalone: true,
	summary:    "Create .atlas/config.json for this project",
	usage:      "atlas init [--adapter filesystem|git] [--ignore-fixtures]",
	options:    map[string]option{"adapter": {takesValue: true}, "ignore-fixtures": {}},
	run: func(in input) (*output, *core.Failure) {
		adapter, requested := in.arguments.value("adapter")
		if requested && adapter != adapterFiles && adapter != adapterGit {
			return nil, fail(usage, "--adapter must be one of: "+adapterFiles+", "+adapterGit)
		}
		if !requested {
			// In a repository, Git knows which files are the project's and which revision they
			// are at.
			adapter = adapterFiles
			if exists(filepath.Join(in.directory, ".git")) {
				adapter = adapterGit
			}
		}

		directory := filepath.Join(in.directory, atlasDirectory)
		file := filepath.Join(directory, configFileName)
		// The cause of a failure may name a local path, so it is not repeated.
		failed := fail("init_failed", "Could not create "+configFile)
		// Lstat: a link is not followed, so the index cannot be made to land somewhere else.
		if existing, err := os.Lstat(directory); err == nil && !existing.IsDir() {
			return nil, fail("init_failed", atlasDirectory+" exists and is not a directory of its own")
		}
		if exists(file) {
			return nil, fail("already_initialized", configFile+" already exists. It was left as it is.")
		}
		// Owner only: the directory will hold an index that summarizes the sources.
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return nil, failed
		}
		// Fixtures and test data are found and named; they are left out only when asked
		// (ADR 0021): a name is a guess, and a guess must not drop what is the project's.
		fixtures := findFixtures(in.directory)
		ignored := []string{}
		if in.arguments.flags["ignore-fixtures"] {
			for _, directory := range fixtures {
				ignored = append(ignored, "/"+directory)
			}
		}
		source := jsonx.Object{
			{Key: "id", Value: defaultSourceID},
			{Key: "adapter", Value: adapter},
			{Key: "root", Value: "."},
			{Key: "description", Value: "Project files"},
			// What each environment sets is read, and said as far as it may be (ADR 0095).
			{Key: "tfvars", Value: true},
			// The parts of each document, what it says step by step and the terms it defines
			// (ADR 0095).
			{Key: "sections", Value: true},
			// The features the documents name, or the commands the README shows (ADR 0095,
			// decision 6). A configuration that does not say so stays without them.
			{Key: "features", Value: true},
		}
		if len(ignored) > 0 {
			source = append(source, jsonx.Member{Key: "ignore", Value: listOf(ignored)})
		}
		written := jsonx.Stringify(jsonx.Object{
			{Key: "version", Value: 1},
			{Key: "sources", Value: []any{source}},
		}, 2) + "\n"
		if err := writeNew(file, written, 0o600); err != nil {
			return nil, failed
		}
		// The directory ignores itself, so the project's own ignore file is not touched.
		created := []string{configFile}
		if ignore := filepath.Join(directory, ".gitignore"); !exists(ignore) {
			if err := writeNew(ignore, "*\n", 0o666); err != nil {
				return nil, failed
			}
			created = append(created, atlasDirectory+"/.gitignore")
		}
		text := []string{}
		for _, name := range created {
			text = append(text, "Created "+name)
		}
		text = append(text, "Source: this directory, read with the "+adapter+" adapter.")
		switch {
		case len(ignored) > 0:
			text = append(text, "Left out, as fixtures or test data: "+namedFixtures(fixtures)+`. They are in "ignore" in `+configFile+"; remove a line there to index it.")
		case len(fixtures) > 0:
			look := number(len(fixtures)) + " directories look"
			if len(fixtures) == 1 {
				look = "1 directory looks"
			}
			text = append(text, look+" like fixtures or test data: "+namedFixtures(fixtures)+".",
				`They are indexed. To leave them out, run atlas init --ignore-fixtures, or add them to "ignore" in `+configFile+".")
		case in.arguments.flags["ignore-fixtures"]:
			text = append(text, "No directory looks like fixtures or test data; nothing is left out.")
		}
		// Features are on in what init writes (ADR 0095, decision 6): where to see them is said.
		text = append(text, `Next: run "atlas index", then "atlas status" and "atlas features".`)
		return &output{data: jsonx.Object{
			{Key: "created", Value: created},
			{Key: "adapter", Value: adapter},
			{Key: "fixtures", Value: listOf(fixtures)},
			{Key: "ignored", Value: listOf(ignored)},
		}, text: text}, nil
	},
}

// listOf is a list of strings as JSON holds it.
func listOf(list []string) []any {
	out := make([]any, len(list))
	for i, item := range list {
		out[i] = item
	}
	return out
}

// writeNew writes a file that must not be there yet, and not through a link.
func writeNew(file, text string, mode os.FileMode) error {
	handle, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = handle.WriteString(text)
	if closeErr := handle.Close(); err == nil {
		err = closeErr
	}
	return err
}

// ---------------------------------------------------------------------------------------------
// index
// ---------------------------------------------------------------------------------------------

func summarizeReport(report *pipeline.Report) []string {
	discovered, extracted := 0, 0
	var skipped pipeline.Counts
	var reasons []string
	counts := map[string]int{}
	for _, source := range report.Sources {
		discovered += source.Discovered
		extracted += source.Extracted
		for _, reason := range source.Skipped.Keys() {
			if _, seen := counts[reason]; !seen {
				reasons = append(reasons, reason)
			}
			counts[reason] += source.Skipped.Of(reason)
		}
	}
	_ = skipped
	lines := []string{"Indexed " + number(extracted) + " of " + number(discovered) + " documents"}
	if len(reasons) > 0 {
		parts := make([]string, len(reasons))
		for i, reason := range reasons {
			parts[i] = reason + " " + number(counts[reason])
		}
		lines = append(lines, "Skipped: "+strings.Join(parts, ", "))
	}
	records := report.Records
	lines = append(lines, number(records.Entities)+" entities, "+number(records.Relationships)+" relationships, "+number(records.Claims)+" claims, "+number(records.Evidence)+" evidence")
	if keys := report.DiagnosticCounts.Keys(); len(keys) > 0 {
		parts := make([]string, len(keys))
		for i, code := range keys {
			parts[i] = code + " " + number(report.DiagnosticCounts.Of(code))
		}
		lines = append(lines, "Left out: "+strings.Join(parts, ", "))
	}
	if len(report.SecretFindings) > 0 {
		lines = append(lines, secretFindingLines(report.SecretFindings)...)
	}
	if len(report.LimitsHit) > 0 {
		lines = append(lines, "Cut short by: "+strings.Join(report.LimitsHit, ", ")+". The index is partial.")
	}
	return append(lines, "Wrote "+indexFile)
}

// secretFindingLines say how many secrets a run redacted, by which rules, and where the first
// were, never what they were (ADR 0099, decision 8).
func secretFindingLines(findings []pipeline.SecretFinding) []string {
	var rules, places []string
	counts := map[string]int{}
	for _, finding := range findings {
		if counts[finding.Rule] == 0 {
			rules = append(rules, finding.Rule)
		}
		counts[finding.Rule]++
		places = append(places, finding.Kind+" "+finding.RecordID+" ("+finding.Field+")")
	}
	for i, rule := range rules {
		rules[i] = rule + " " + number(counts[rule])
	}
	return []string{"Secrets redacted: " + number(len(findings)) + ", by rule: " + strings.Join(rules, ", "), "Where they were: " + namedPlaces(places)}
}

// agentExtractionReport says what was asked of a model in a run, or why nothing was: a run
// that asked nothing must not read as one that found nothing. extraction is nil when this
// build has no provider.
func agentExtractionReport(asking []string, extraction *agent.Linker) (jsonx.Object, string) {
	sources := strings.Join(asking, ", ")
	said := jsonx.Object{{Key: "state", Value: "no_provider"}, {Key: "sources", Value: asking}}
	if extraction == nil {
		verb := " asks"
		if len(asking) > 1 {
			verb = " ask"
		}
		return said, "Agent extraction: not run. " + sources + verb + " for it, and this build has no model provider."
	}
	summary := extraction.Summary()
	said[0].Value = summary.State
	said = append(said, jsonx.Member{Key: "provider", Value: summary.Provider})
	if summary.State != "ran" {
		return said, "Agent extraction: not run. The provider " + summary.Provider + " reaches the network; give --allow-network to allow it."
	}
	counts := func(counted map[string]int) (jsonx.Object, int) {
		keys := make([]string, 0, len(counted))
		for key := range counted {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out, total := jsonx.Object{}, 0
		for _, key := range keys {
			out = append(out, jsonx.Member{Key: key, Value: counted[key]})
			total += counted[key]
		}
		return out, total
	}
	skipped, _ := counts(summary.Skipped)
	dropped, droppedTotal := counts(summary.Dropped)
	said = append(said,
		jsonx.Member{Key: "documents", Value: summary.Documents}, jsonx.Member{Key: "claims", Value: summary.Claims},
		jsonx.Member{Key: "relationships", Value: summary.Relationships},
		jsonx.Member{Key: "skipped", Value: skipped}, jsonx.Member{Key: "dropped", Value: dropped})
	recorded := number(summary.Claims) + " claim(s)"
	if summary.Relationships > 0 {
		recorded += " and " + number(summary.Relationships) + " relationship(s)"
	}
	return said, "Agent extraction by " + summary.Provider + ": asked about " + number(summary.Documents) + " document(s) of " + sources + "; " +
		recorded + " recorded as inference, " + number(droppedTotal) + " dropped."
}

// ---------------------------------------------------------------------------------------------
// status
// ---------------------------------------------------------------------------------------------

const (
	verifyBatch = 100
	// IDs listed per category. The counts cover everything.
	maxListedIDs = 50
)

// readAgain is the limit a document is read by when it is read again for the index: the limit
// it was indexed by, so that a document the index took in is never too large to check.
var readAgain = jsonx.Member{Key: "maxBytesPerDocument", Value: float64(pipeline.MaxBytesPerDocument)}

func countBy[T any](items []T, keyOf func(*T) string) jsonx.Object {
	counts := map[string]int{}
	var keys []string
	for i := range items {
		key := keyOf(&items[i])
		if _, seen := counts[key]; !seen {
			keys = append(keys, key)
		}
		counts[key]++
	}
	sort.Slice(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
	out := jsonx.Object{}
	for _, key := range keys {
		out = append(out, jsonx.Member{Key: key, Value: counts[key]})
	}
	return out
}

func assertionsOf(index *core.Index) []*core.Assertion {
	out := make([]*core.Assertion, 0, len(index.Entities)+len(index.Relationships)+len(index.Claims))
	for i := range index.Entities {
		out = append(out, &index.Entities[i].Assertion)
	}
	for i := range index.Relationships {
		out = append(out, &index.Relationships[i].Assertion)
	}
	for i := range index.Claims {
		out = append(out, &index.Claims[i].Assertion)
	}
	return out
}

type gapCounts struct {
	kinds  []string
	counts []int
}

func summarizeIndex(index *core.Index, graph *core.Graph) (jsonx.Object, gapCounts) {
	assertions := assertionsOf(index)
	unknown, conflict, insufficient, stale, inaccessible := 0, 0, 0, 0, 0
	statuses := map[string]int{}
	var statusOrder []string
	for _, record := range assertions {
		if _, seen := statuses[record.Status]; !seen {
			statusOrder = append(statusOrder, record.Status)
		}
		statuses[record.Status]++
		switch record.Status {
		case core.Unknown:
			unknown++
		case core.Conflict:
			conflict++
		}
		if core.ProvenanceOf(graph, record).EvidenceState == "insufficient" {
			insufficient++
		}
	}
	evidenceBySource := map[string]int{}
	for i := range index.Evidence {
		record := &index.Evidence[i]
		evidenceBySource[record.Locator.SourceID]++
		availability := "inaccessible"
		if resolved := graph.Evidence(record.ID); resolved != nil {
			availability = resolved.Availability
		}
		switch availability {
		case "stale":
			stale++
		case "inaccessible":
			inaccessible++
		}
	}
	sort.Slice(statusOrder, func(i, j int) bool { return jstext.Less(statusOrder[i], statusOrder[j]) })
	statusCounts := jsonx.Object{}
	for _, status := range statusOrder {
		statusCounts = append(statusCounts, jsonx.Member{Key: status, Value: statuses[status]})
	}
	sources := make([]any, len(index.Sources))
	for i, source := range index.Sources {
		sources[i] = jsonx.Object{
			{Key: "id", Value: source.ID},
			{Key: "adapter", Value: source.Adapter},
			{Key: "availability", Value: source.Availability},
			{Key: "evidence", Value: evidenceBySource[source.ID]},
		}
	}
	// What a domain did not analyse is not an unknown a record can answer: it is counted apart
	// (ADR 0085).
	notAnalysed := 0
	for i := range index.Claims {
		if claim := &index.Claims[i]; claim.Status == core.Unknown && domaincode.AboutCoverage(claim) {
			notAnalysed++
			unknown--
		}
	}
	// A disagreement a claim says and a relationship draws is one, as the page of what is open
	// lists it (ADR 0112).
	for relationshipID := range query.SaidTwice(index) {
		for i := range index.Relationships {
			if index.Relationships[i].ID == relationshipID && index.Relationships[i].Status == core.Conflict {
				conflict--
			}
		}
	}
	gaps := gapCounts{
		kinds:  []string{"unknown", "conflict", "insufficient_evidence", "stale_evidence", "inaccessible_evidence"},
		counts: []int{unknown, conflict, insufficient, stale, inaccessible},
	}
	gapObject := jsonx.Object{}
	for i, kind := range gaps.kinds {
		gapObject = append(gapObject, jsonx.Member{Key: kind, Value: gaps.counts[i]})
	}
	out := jsonx.Object{
		{Key: "records", Value: jsonx.Object{
			{Key: "sources", Value: len(index.Sources)},
			{Key: "evidence", Value: len(index.Evidence)},
			{Key: "entities", Value: len(index.Entities)},
			{Key: "relationships", Value: len(index.Relationships)},
			{Key: "claims", Value: len(index.Claims)},
		}},
		{Key: "sources", Value: sources},
		{Key: "entityTypes", Value: countBy(index.Entities, func(e *core.Entity) string { return e.Type })},
		{Key: "relationshipTypes", Value: countBy(index.Relationships, func(r *core.Relationship) string { return r.Type })},
		{Key: "statuses", Value: statusCounts},
		{Key: "gaps", Value: gapObject},
	}
	if notAnalysed > 0 {
		out = append(out, jsonx.Member{Key: "notAnalysed", Value: notAnalysed})
	}
	return out, gaps
}

// notCheckedOf counts, by source, the evidence that is stale: what the run that wrote the index
// kept from a run before without checking it, because the source was not asked.
func notCheckedOf(index *core.Index, graph *core.Graph) ([]any, string) {
	var order []string
	counts := map[string]int{}
	for i := range index.Evidence {
		record := &index.Evidence[i]
		if resolved := graph.Evidence(record.ID); resolved == nil || resolved.Availability != "stale" {
			continue
		}
		if counts[record.Locator.SourceID] == 0 {
			order = append(order, record.Locator.SourceID)
		}
		counts[record.Locator.SourceID]++
	}
	if len(order) == 0 {
		return nil, ""
	}
	sort.Slice(order, func(i, j int) bool { return jstext.Less(order[i], order[j]) })
	out := make([]any, len(order))
	named := make([]string, len(order))
	for i, id := range order {
		out[i] = jsonx.Object{{Key: "sourceId", Value: id}, {Key: "evidence", Value: counts[id]}}
		named[i] = id + " (" + number(counts[id]) + " evidence)"
	}
	return out, "Not checked in the last run: " + strings.Join(named, ", ") + ". The network was not allowed; atlas index --allow-network checks them."
}

type verification struct {
	fetched, stale, inaccessible int
	// The evidence the index holds no hash of, because a secret was detected in its lines: it is
	// read, and never said to be verified (ADR 0189).
	unverifiable              int
	confirmed, unverified     int
	staleIDs, inaccessibleIDs []string
	// What checking each evidence found: fetched, stale, unverifiable or inaccessible.
	states map[string]string
	// With judged, the hash of the text of each evidence the index holds none of, as it reads now.
	// For what is written with a key and outside .atlas alone (ADR 0172).
	hashes map[string]string
	// With judged, the evidence of lines whose text has a line pipeline.HeldLines holds: a value
	// that is never quoted (ADR 0099, decision 9).
	held map[string]bool
}

// verify reads every evidence text again and compares it with the hash in the index (M2). With
// judged, it also says which evidence of lines holds text that is never quoted.
func verify(index *core.Index, graph *core.Graph, adapters map[string]core.SourceAdapter, allowNetwork, judged bool) (verification, *core.Failure) {
	outcomes := map[string]string{}
	result := verification{staleIDs: []string{}, inaccessibleIDs: []string{}, held: map[string]bool{}, hashes: map[string]string{}}
	evidenceIDs := make([]string, len(index.Evidence))
	for i := range index.Evidence {
		evidenceIDs[i] = index.Evidence[i].ID
	}
	var order []string
	for start := 0; start < len(evidenceIDs); start += verifyBatch {
		batch := evidenceIDs[start:min(start+verifyBatch, len(evidenceIDs))]
		fetched, failure := core.FetchEvidence(context.Background(), graph, batch, adapters, core.FetchOptions{
			Limits:       jsonx.Object{{Key: "maxDocuments", Value: float64(verifyBatch)}, readAgain},
			AllowNetwork: allowNetwork,
		})
		if failure != nil {
			return result, failure
		}
		for _, outcome := range fetched {
			state := "inaccessible"
			if outcome.Outcome == core.OutcomeFetched || outcome.Outcome == core.OutcomeStale || outcome.Outcome == core.OutcomeUnverifiable {
				state = outcome.Outcome
			}
			if judged && outcome.Outcome == core.OutcomeUnverifiable {
				result.hashes[outcome.EvidenceID] = core.ContentHashOf(string(outcome.Text))
			}
			if _, seen := outcomes[outcome.EvidenceID]; !seen {
				order = append(order, outcome.EvidenceID)
			}
			if judged && (outcome.Outcome == core.OutcomeFetched || outcome.Outcome == core.OutcomeUnverifiable) && heldText(string(outcome.Text)) {
				if resolved := graph.Evidence(outcome.EvidenceID); resolved != nil && resolved.Record.Locator.Lines != nil {
					result.held[outcome.EvidenceID] = true
				}
			}
			outcomes[outcome.EvidenceID] = state
		}
	}
	result.states = outcomes
	for _, id := range order {
		switch outcomes[id] {
		case core.OutcomeFetched:
			result.fetched++
		case core.OutcomeStale:
			result.stale++
			if len(result.staleIDs) < maxListedIDs {
				result.staleIDs = append(result.staleIDs, id)
			}
		case core.OutcomeUnverifiable:
			result.unverifiable++
		default:
			result.inaccessible++
			if len(result.inaccessibleIDs) < maxListedIDs {
				result.inaccessibleIDs = append(result.inaccessibleIDs, id)
			}
		}
	}
	for _, record := range assertionsOf(index) {
		if !strings.HasPrefix(record.Status, "confirmed_") {
			continue
		}
		result.confirmed++
		for _, id := range record.EvidenceIDs {
			if outcomes[id] != core.OutcomeFetched {
				result.unverified++
				break
			}
		}
	}
	return result, nil
}

// countedOnce says the unit of what is open, where it is counted (ADR 0112).
const countedOnce = "A disagreement or a proposal is counted once, as an item of the list of the explorer, however many records say it."

var statusCommand = command{
	name:    "status",
	summary: "Summarize the index; --changes says what changed in the sources since, --verify checks every evidence hash",
	usage:   "atlas status [--changes] [--verify] [--allow-network]",
	options: map[string]option{"verify": {}, "changes": {}, "allow-network": {}},
	run: func(in input) (*output, *core.Failure) {
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		index, graph := opened.index, opened.graph
		summary, gaps := summarizeIndex(index, graph)
		gapText := make([]string, len(gaps.kinds))
		for i, kind := range gaps.kinds {
			gapText[i] = number(gaps.counts[i]) + " " + kind
		}
		text := []string{
			"Index: " + indexFile,
			number(len(index.Entities)) + " entities, " + number(len(index.Relationships)) + " relationships, " + number(len(index.Claims)) + " claims, " + number(len(index.Evidence)) + " evidence from " + number(len(index.Sources)) + " source(s)",
			"Gaps: " + strings.Join(gapText, ", "),
			decisionsLine(query.CardsOf(index, graph, auditRules, nil)),
			countedOnce,
		}
		if notAnalysed, counted := summary.Get("notAnalysed"); counted {
			text = append(text, "Not analysed, apart from the gaps: the imports of "+number(notAnalysed.(int))+" files, which no extractor read. No record can answer them.")
		}
		data := append(jsonx.Object{{Key: "indexFile", Value: indexFile}}, summary...)
		// Said only when there is some: the reasons that may be out of date and the comments at odds
		// with their value, which #/gaps lists (the eighth interviews).
		atOdds, unread := query.CommentsOnFlags(index, graph)
		if stale, odds := len(staleReasonsOf(in.project)), len(atOdds); stale+odds > 0 || unread > 0 {
			reasons := jsonx.Object{{Key: "stale", Value: stale}, {Key: "atOdds", Value: odds}}
			line := "Reasons: " + number(stale) + " may be out of date, " + number(odds) + " comments at odds with their value, to check (the explorer lists them on #/gaps)."
			// The comments next to a flag read as neither on nor off (the ninth interviews).
			if unread > 0 {
				reasons = append(reasons, jsonx.Member{Key: "notRead", Value: unread})
				line = "Reasons: " + number(stale) + " may be out of date, " + number(odds) + " comments at odds with their value, to check, and " + number(unread) + " comments next to a flag not read as on or off (the explorer lists them on #/gaps)."
			}
			data = append(data, jsonx.Member{Key: "reasons", Value: reasons})
			text = append(text, line)
		}
		// Said only when there is some: evidence that was not checked in the run that wrote the
		// index, because its source was not asked.
		if notChecked, line := notCheckedOf(index, graph); notChecked != nil {
			data = append(data, jsonx.Member{Key: "notChecked", Value: notChecked})
			text = append(text, line)
		}
		if indexing, line := indexingOf(in.project, in.io.build()); indexing != nil {
			data = append(data, jsonx.Member{Key: "indexing", Value: indexing})
			text = append(text, line)
		}
		// When each remote source was last read to the end (ADR 0078).
		if fetched, lines := remoteFreshnessJSON(in.project, in.io.Now()); fetched != nil {
			data = append(data, jsonx.Member{Key: "fetched", Value: fetched})
			text = append(text, lines...)
		}
		if sources, tokens, known := sourcesJSON(in.project, -1); known {
			data = append(data, jsonx.Member{Key: "wholeSources", Value: sources})
			text = append(text, "Reading the indexed sources whole costs about "+number(tokens)+" tokens.")
		}
		if !in.project.anyFeatures() {
			text = append(text, "Next: "+featuresHint)
		}
		if in.arguments.flags["allow-network"] && (in.arguments.flags["changes"] || in.arguments.flags["verify"]) {
			if failure := in.project.readyForNetwork(); failure != nil {
				return nil, failure
			}
		}
		if in.arguments.flags["changes"] {
			changes, lines, failure := changesSince(in, opened, in.arguments.flags["allow-network"])
			if failure != nil {
				return nil, failure
			}
			data = append(data, jsonx.Member{Key: "changes", Value: changes})
			text = append(text, lines...)
		}
		if !in.arguments.flags["verify"] {
			return &output{data: data, text: text}, nil
		}

		checked, failure := verify(index, graph, in.project.adapters, in.arguments.flags["allow-network"], false)
		if failure != nil {
			return nil, failure
		}
		text = append(text,
			"Evidence verified: "+number(checked.fetched)+" of "+number(len(index.Evidence))+" ("+number(checked.stale)+" stale, "+number(checked.inaccessible)+" inaccessible)",
			"Confirmed records with unverified evidence: "+number(checked.unverified)+" of "+number(checked.confirmed))
		if checked.unverifiable > 0 {
			text = append(text, unverifiableLine(checked.unverifiable))
		}
		data = append(data, jsonx.Member{Key: "verification", Value: checked.JSON()})
		return &output{data: data, text: text}, nil
	},
}

// unverifiableLine says how much evidence no hash can be checked for, and why.
func unverifiableLine(count int) string {
	return countOf(count, "evidence record", "evidence records") + " cannot be verified by hash: a secret was detected in the lines, so no hash of them is kept"
}

// JSON is what a verification found, as `atlas status --verify` and a snapshot (ADR 0077) say it.
func (checked verification) JSON() jsonx.Object {
	share := 0.0
	if checked.confirmed > 0 {
		share = float64(checked.unverified) / float64(checked.confirmed)
	}
	evidence := jsonx.Object{{Key: "fetched", Value: checked.fetched}, {Key: "stale", Value: checked.stale}, {Key: "inaccessible", Value: checked.inaccessible}}
	// Said only when there is some.
	if checked.unverifiable > 0 {
		evidence = append(evidence, jsonx.Member{Key: "unverifiable", Value: checked.unverifiable})
	}
	return jsonx.Object{
		{Key: "evidence", Value: evidence},
		// Confirmed records with any cited evidence that did not verify.
		{Key: "confirmed", Value: jsonx.Object{
			{Key: "total", Value: checked.confirmed}, {Key: "unverified", Value: checked.unverified}, {Key: "share", Value: share},
		}},
		{Key: "staleEvidenceIds", Value: checked.staleIDs},
		{Key: "inaccessibleEvidenceIds", Value: checked.inaccessibleIDs},
	}
}

// ---------------------------------------------------------------------------------------------
// search and inspect
// ---------------------------------------------------------------------------------------------

var searchCommand = command{
	name:    "search",
	summary: "Find entities by name, description, configuration path or claim",
	usage:   "atlas search <query> [--limit <n>] [--type <type>]... [--tag <tag>]...",
	options: map[string]option{"limit": {takesValue: true}, "type": {takesValue: true, multiple: true}, "tag": {takesValue: true, multiple: true}},
	run: func(in input) (*output, *core.Failure) {
		limit, valid := integerOption(in.arguments, "limit")
		if len(in.positionals) == 0 {
			return nil, fail(usage, "search needs a query")
		}
		if !valid {
			return nil, fail(usage, "--limit must be a whole number")
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		result, failure := query.SearchIndex(opened.index, query.SearchRequest{
			Query: strings.Join(in.positionals, " "),
			Limit: limit,
			Types: in.arguments.lists["type"],
			Tags:  in.arguments.lists["tag"],
			Words: opened.words,
			// A reader chooses from these (ADR 0152).
			ForReader: true,
		})
		if failure != nil {
			return nil, failure
		}
		text := []string{}
		for _, hit := range result.Hits {
			text = append(text, hit.Entity.ID+"  "+hit.Entity.Type+"  "+hit.Entity.Name+"  ["+hit.Entity.Status+"]")
		}
		if len(result.Hits) == 0 {
			text = []string{"No entity matches."}
		} else {
			text = append(text, number(len(result.Hits))+" of "+number(result.Total)+" matching entities")
			if through := throughTheVocabulary(result); len(through) > 0 {
				text = append(text, "Found through the vocabulary: "+strings.Join(through, ", "))
			}
		}
		return &output{data: result.JSON().(jsonx.Object), text: text}, nil
	},
}

// throughTheVocabulary says which words of a query found a hit through the vocabulary, as
// "term → word" (ADR 0098), in the order they are first met. A word the index holds both as
// written and joined (multi-az, multiaz) is said once, as written.
func throughTheVocabulary(result *query.SearchResult) []string {
	out := []string{}
	joined := map[string]int{}
	for _, hit := range result.Hits {
		for _, why := range hit.Why {
			if why.Match != "related" {
				continue
			}
			pair := why.Term + " → " + why.Word
			key := why.Term + " " + strings.Map(func(r rune) rune {
				if r == '-' || r == '_' || r == ' ' || r == '.' {
					return -1
				}
				return r
			}, why.Word)
			if at, seen := joined[key]; !seen {
				joined[key] = len(out)
				out = append(out, pair)
			} else if len(pair) > len(out[at]) {
				out[at] = pair
			}
		}
	}
	// A phrase found only joined (securitygroup) is said as the table writes it.
	for i, pair := range out {
		term, word, _ := strings.Cut(pair, " → ")
		out[i] = term + " → " + query.VocabularyWord(term, word)
	}
	return out
}

func describeLocator(locator core.Locator) string {
	lines := ""
	if locator.Lines != nil {
		lines = ":" + number(locator.Lines.Start) + "-" + number(locator.Lines.End)
	}
	return locator.SourceID + " " + locator.Path + lines
}

// inspectedJSON is what inspect and the tool of the server return of an entity: with, for a
// configuration, the reasons by the one rule (ADR 0171).
func inspectedJSON(graph *core.Graph, result *query.Inspection) jsonx.Object {
	data := result.JSON().(jsonx.Object)
	if graph.CoreTypeOf(result.Entity.Type) != "configuration" {
		return data
	}
	return append(data, jsonx.Member{Key: "reasons", Value: core.ReasonsJSON(core.ReasonsOfSetting(graph, result.Entity.ID))})
}

var inspectCommand = command{
	name:    "inspect",
	summary: "Show one entity: its provenance, its claims and what it is connected to",
	usage:   "atlas inspect <entity-id or path>",
	options: map[string]option{},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) != 1 {
			return nil, fail(usage, "inspect needs exactly one entity ID")
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		id, failure := query.ResolveEntity(opened.index, in.positionals[0])
		if failure != nil {
			return nil, failure
		}
		result, failure := query.InspectEntity(opened.graph, id, 0)
		if failure != nil {
			return nil, failure
		}
		entity, provenance := result.Entity, result.Provenance
		// What an extractor wrote in its own voice is said in Japanese by the patterns the
		// explorer says it with (ADR 0106); what a source says is never translated.
		words := recordWordsOf(in, opened.graph)
		text := []string{
			entity.ID + "  " + entity.Type + "  " + entity.Name,
			words.entity(entity),
			"Status: " + provenance.Status + ", asserted by " + provenance.AssertedBy.Kind + " " + provenance.AssertedBy.ID + ", evidence " + provenance.EvidenceState,
			"Evidence:",
		}
		for _, evidence := range provenance.Evidence {
			line := "  " + evidence.ID + "  " + describeLocator(evidence.Locator) + "  [" + evidence.Availability + "]"
			if evidence.Unverifiable {
				line += " (cannot be verified by hash)"
			}
			text = append(text, line)
		}
		text = append(text, "Claims:")
		for _, claim := range result.Claims {
			text = append(text, "  "+claim.Claim.ID+" ["+claim.Claim.Status+"] "+words.claim(claim.Claim))
		}
		// Where a module fetched with git:: comes from, and the version it is fixed at.
		if source, remote := remoteSourceOf(opened.graph, entity.ID); remote {
			text = append(text, fetchedFrom(source))
		}
		// Whether a reason is recorded for a setting, by the rule a context and the wiki say it by
		// (ADR 0171), and where to write one when none is.
		data := inspectedJSON(opened.graph, result)
		if opened.graph.CoreTypeOf(entity.Type) == "configuration" {
			if reasons := core.ReasonsOfSetting(opened.graph, entity.ID); len(reasons) > 0 {
				text = append(text, reasonsSaid(opened.graph, languageOfRun(in) == "ja", reasons, staleReasonsOf(in.project))...)
			} else {
				text = append(text, "Reason: no (no reason is recorded)")
				text = append(text, whereToWriteAReason(opened.graph, settersOf(opened.graph, entity.ID))...)
			}
		}
		text = append(text, "Connections:")
		connections := func(list []query.Connection, arrow string) {
			for _, connection := range list {
				text = append(text, "  "+arrow+" "+connection.Type+" "+connection.EntityID+" ("+connection.EntityName+") ["+connection.Status+"]")
			}
		}
		connections(result.Outgoing, "->")
		connections(result.Incoming, "<-")
		if result.Truncated {
			text = append(text, "Lists were cut short; use --json for what is shown.")
		}
		return &output{data: data, text: text}, nil
	},
}
