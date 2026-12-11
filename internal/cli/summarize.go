package cli

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/agentcmd"
	"github.com/toshipon/context-atlas/internal/agenthttp"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// ---------------------------------------------------------------------------------------------
// summarize (ADR 0027)
// ---------------------------------------------------------------------------------------------

// The providers a command line can name.
const (
	providerCommand   = "command"
	providerAnthropic = "anthropic"
	providerFake      = "fake"
	// The Chat Completions API (ADR 0071).
	providerOpenAI = "openai"
	providerAzure  = "azure-openai"
)

// The providers the environment may name.
var modelProviders = []string{providerCommand, providerAnthropic, providerOpenAI, providerAzure, providerFake}

// DefaultAgentArgs is the program asked when nothing names one (ADR 0052): Claude Code, apart
// from the environment of whoever runs it. Run as it is, `claude -p` is an agent with their
// tools, MCP servers, plugins, settings and CLAUDE.md: 136,730 tokens before a prompt of one
// line, and an answer that was what a CLAUDE.md asked for instead of the JSON. Asked so, it
// reads the prompt and a system prompt of a line. It streams its events, so that a sentence
// can be shown as soon as it is checked, and thinks little before it writes (`--effort low`:
// the first sentence in 4.6 s instead of 7.9 s, docs/measurements/ask-speed.md). The model is
// the one ATLAS_MODEL names, or the default of the account.
func DefaultAgentArgs(model string) []string {
	argv := []string{
		"claude", "-p", "--tools", "", "--strict-mcp-config", "--disable-slash-commands", "--setting-sources", "",
		"--no-session-persistence", "--system-prompt", "Answer the request in the message. You have no tools.",
		"--effort", "low", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
	}
	if model = strings.TrimSpace(model); model != "" {
		argv = append(argv, "--model", model)
	}
	return argv
}

// What a run may send when no limit is given. The budget fits a project of 40 components (ADR
// 0028): the explanations of the project, the architecture, the environments and the pointers
// come first, at most 24 excerpts of 40 lines each, and a component's prompt is held to
// maxComponentTokens.
const (
	defaultSummarizeTokens      = 400_000
	defaultSummarizeFiles       = 400
	defaultSummarizeRequests    = 100
	defaultSummarizeConcurrency = 2
	maxSummarizeConcurrency     = 8
	// Seconds a provider is waited for: a page of the wiki is a long answer (ADR 0040).
	defaultSummarizeTimeout = 120
	// Estimated tokens of the prompt of one component, at most: what is wanted least is left
	// out of it first.
	maxComponentTokens = 6_000
)

var summarizeCommand = command{
	name:    "summarize",
	summary: "Ask a model for explanations of the project, every sentence cited and checked; the files to send are listed first",
	usage:   "atlas summarize --provider command|anthropic|openai|azure-openai|fake [--command <program>] [--allow-network] [--dry-run [--report <file>]] [--kind <kind>] [--stale] [--timeout <seconds>]",
	options: map[string]option{
		"provider": {takesValue: true}, "command": {takesValue: true}, "allow-network": {}, "dry-run": {}, "stale": {},
		"kind": {takesValue: true, multiple: true}, "max-tokens": {takesValue: true}, "max-files": {takesValue: true},
		"max-requests": {takesValue: true}, "concurrency": {takesValue: true}, "timeout": {takesValue: true}, "report": {takesValue: true},
	},
	run: runSummarize,
}

// The environment of whoever runs the command may name the model (ADR 0048), as it names the
// address and the credential of a service: never the configuration of the project, which a
// repository can carry, so that cloning one cannot choose a program this machine runs.
const (
	envModelProvider = "ATLAS_MODEL_PROVIDER"
	envModelCommand  = "ATLAS_MODEL_COMMAND"
	// "1" is the word of whoever runs the command that the program of ATLAS_MODEL_COMMAND sends
	// what it is given to nothing outside this machine, such as a model run by Ollama.
	envModelLocal = "ATLAS_MODEL_LOCAL"
)

// "1" in the environment of whoever runs the command forbids every connection to a service and
// every prompt to a model, whatever the command line says (ADR 0071). It is read only where
// something could leave this machine: a run given --allow-network, a provider, and doctor.
const envOffline = "ATLAS_OFFLINE"

const offlineMessage = "Offline (" + envOffline + "=1): nothing is sent to a service or to a model. Unset " + envOffline + " to allow it."

func offline(io IO) bool { return io.Getenv != nil && io.Getenv(envOffline) == "1" }

// providerFor builds the provider a command line names, else the one the environment names,
// else the provider `otherwise` (empty: none, and the command must name one). A provider the IO
// was handed is used instead, for tests.
func providerFor(in input, otherwise string) (agent.Provider, *core.Failure) {
	if offline(in.io) {
		// Not even a program the environment says is on this machine: that is a word atlas
		// cannot check. The fake asks nothing.
		if name, _ := in.arguments.value("provider"); name == providerFake && in.io.Provider == nil {
			return agent.NewFakeExplainer(), nil
		}
		// A dry run sends nothing: offline, it still says what would go where, and the provider it
		// names can ask nothing (ADR 0109, decision 7).
		if in.arguments.flags["dry-run"] && !in.arguments.flags["allow-network"] {
			provider, failure := namedProvider(in, otherwise)
			if failure != nil {
				return nil, failure
			}
			return plannedProvider{id: provider.ProviderID(), destination: destinationOf(provider), kind: "offline"}, nil
		}
		return nil, fail("offline", offlineMessage)
	}
	return namedProvider(in, otherwise)
}

// namedProvider is the provider of providerFor, offline or not.
func namedProvider(in input, otherwise string) (agent.Provider, *core.Failure) {
	if in.io.Provider != nil {
		return in.io.Provider, nil
	}
	getenv := in.io.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	name, named := in.arguments.value("provider")
	program, given := in.arguments.value("command")
	local := false
	if fromEnvironment := getenv(envModelProvider); fromEnvironment != "" && !named {
		name, named = fromEnvironment, true
		// The word that a program is local is for the program the environment names.
		if command := getenv(envModelCommand); !given && command != "" {
			program, given = command, true
			local = getenv(envModelLocal) == "1"
		}
	}
	if !named {
		name = otherwise
	}
	switch name {
	case providerFake:
		return agent.NewFakeExplainer(), nil
	case providerCommand:
		if !given {
			provider, _ := agentcmd.Args(DefaultAgentArgs(getenv(agenthttp.ModelVariable)))
			return provider, nil
		}
		build := agentcmd.New
		if local {
			build = agentcmd.Local
		}
		provider, err := build(program)
		if err != nil {
			return nil, fail(usage, "--command must name a program")
		}
		return provider, nil
	case providerAnthropic, providerOpenAI, providerAzure:
		var provider agent.Provider
		var err error
		switch name {
		case providerAnthropic:
			provider, err = agenthttp.New(getenv)
		case providerOpenAI:
			provider, err = agenthttp.NewOpenAI(getenv)
		default:
			provider, err = agenthttp.NewAzureOpenAI(getenv)
		}
		if err != nil && in.arguments.flags["dry-run"] {
			// A dry run sends nothing and needs no key: it says where a prompt would go (ADR 0085).
			id, destination := agenthttp.Planned(name, getenv)
			return plannedProvider{id: id, destination: destination, kind: name}, nil
		}
		if err != nil {
			return nil, fail("provider_not_ready", "The "+name+" provider cannot be used: "+err.Error()+".")
		}
		return provider, nil
	case "":
		return nil, fail(usage, "Name a provider: --provider command (a program such as \"claude -p\"), anthropic (ANTHROPIC_API_KEY), openai (OPENAI_API_KEY), azure-openai (AZURE_OPENAI_API_KEY) or fake")
	}
	return nil, fail(usage, "Unknown provider "+name+": use command, anthropic, openai, azure-openai or fake")
}

func positiveOption(in input, name string, otherwise, most int) (int, *core.Failure) {
	value, given := in.arguments.value(name)
	if !given {
		return otherwise, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 || number > most {
		return 0, fail(usage, "--"+name+" must be a whole number from 1 to "+strconv.Itoa(most))
	}
	return number, nil
}

// planned is one explanation of a run and what became of it.
type planned struct {
	task     agent.ExplanationTask
	excerpts []agent.Excerpt
	key      string
	tokens   int
	// ask, cached or left_out.
	state, reason string
	result        *agent.Explanation
	outcome       agent.Outcome
}

func runSummarize(in input) (*output, *core.Failure) {
	provider, failure := providerFor(in, "")
	if failure != nil {
		return nil, failure
	}
	maxTokens, failure := positiveOption(in, "max-tokens", defaultSummarizeTokens, 10_000_000)
	if failure != nil {
		return nil, failure
	}
	maxFiles, failure := positiveOption(in, "max-files", defaultSummarizeFiles, 100_000)
	if failure != nil {
		return nil, failure
	}
	maxRequests, failure := positiveOption(in, "max-requests", defaultSummarizeRequests, 10_000)
	if failure != nil {
		return nil, failure
	}
	concurrency, failure := positiveOption(in, "concurrency", defaultSummarizeConcurrency, maxSummarizeConcurrency)
	if failure != nil {
		return nil, failure
	}
	// How long a provider is waited for, each time it is asked (ADR 0040).
	timeout, failure := positiveOption(in, "timeout", defaultSummarizeTimeout, 3600)
	if failure != nil {
		return nil, failure
	}
	kinds := in.arguments.lists["kind"]
	for _, kind := range kinds {
		if kindIndex(kind) < 0 {
			return nil, fail(usage, "Unknown kind "+kind+": use "+strings.Join(agent.ExplanationKinds, ", "))
		}
	}
	dryRun := in.arguments.flags["dry-run"]
	report, failure := reportOption(in, dryRun)
	if failure != nil {
		return nil, failure
	}
	allowNetwork := in.arguments.flags["allow-network"]
	// Nothing is read for a provider that will not be asked.
	if why := agent.Refusal(provider, allowNetwork); why != "" && !dryRun {
		return nil, fail(why, "The provider "+provider.ProviderID()+" sends what it is given off this machine. Look at the plan with --dry-run, then run again with --allow-network.")
	}
	language := "en"
	if lang, given := in.arguments.value("lang"); given {
		language = languageNamed(lang, "en")
	} else {
		language = languageNamed(in.io.Locale, "en")
	}

	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	if failure := rulesRefusal(in.project); failure != nil {
		return nil, failure
	}
	index, graph := opened.index, opened.graph
	allowed := map[string]bool{}
	for _, id := range in.project.agentExtraction {
		allowed[id] = true
	}
	if len(allowed) == 0 {
		return nil, fail("no_source_opted_in", `No source may be sent to a model. Set "agentExtraction": true on the sources whose text may be sent, in `+configFile+`.`)
	}
	architecture := components.Of(index, graph, ComponentOptions())
	planOf := func(kinds []string) []agent.ExplanationTask {
		return agent.PlanExplanations(index, graph, architecture, agent.PlanOptions{SectionType: domaindocs.SectionType, Kinds: kinds,
			Features: agent.FeatureTypes{Feature: domainfeatures.FeatureType, Operator: domainfeatures.OperatorType, SpecifiedIn: domainfeatures.SpecifiedIn, DesignedIn: domainfeatures.DesignedIn,
				Undecided: func(id string) bool { return domainfeatures.Judged(graph, id) },
				Aside:     domainfeatures.Aside(graph, index)},
			Sources: allowed})
	}
	tasks := planOf(kinds)
	// The pages of the wiki, from its plan, before the components (ADR 0039): each is given
	// first what the explanation of its subject is given.
	if len(kinds) == 0 || slices.Contains(kinds, agent.ExplainWikiPage) || slices.Contains(kinds, agent.ExplainWikiSection) {
		base := tasks
		if len(kinds) > 0 {
			base = planOf([]string{agent.ExplainProject, agent.ExplainArchitecture, agent.ExplainEnvironments, agent.ExplainFeature})
		}
		var pages []agent.ExplanationTask
		for _, task := range wiki.Tasks(wikiOf(in.project, opened), base, graph, allowed) {
			if len(kinds) == 0 || slices.Contains(kinds, task.Kind) {
				pages = append(pages, task)
			}
		}
		at := slices.IndexFunc(tasks, func(task agent.ExplanationTask) bool { return task.Kind == agent.ExplainComponent })
		if at < 0 {
			at = len(tasks)
		}
		tasks = slices.Concat(tasks[:at:at], pages, tasks[at:])
	}

	// Only what a source that opted in holds is sent; the rest is counted.
	notOptedIn := map[string]int{}
	// The lines that are not sent, and why; never their text (ADR 0109, decision 6).
	var leftOut []leftOutLines
	wanted := map[string]bool{}
	texts := map[string]string{}
	withholds := withheldText(graph)
	prepare := func(tasks []agent.ExplanationTask) {
		var order []string
		for i := range tasks {
			kept := tasks[i].Evidence[:0:0]
			for _, piece := range tasks[i].Evidence {
				resolved := graph.Evidence(piece.EvidenceID)
				if resolved == nil || !allowed[resolved.Record.Locator.SourceID] {
					if resolved != nil {
						notOptedIn[resolved.Record.Locator.SourceID]++
						leftOut = append(leftOut, leftOutOf(resolved.Record.Locator, leftOutNotOptedIn))
					}
					continue
				}
				if withholds(piece.EvidenceID) {
					leftOut = append(leftOut, leftOutOf(resolved.Record.Locator, leftOutWithheld))
					continue
				}
				kept = append(kept, piece)
				if !wanted[piece.EvidenceID] {
					wanted[piece.EvidenceID] = true
					order = append(order, piece.EvidenceID)
				}
			}
			tasks[i].Evidence = kept
		}
		for start := 0; start < len(order); start += quoteBatch {
			fetched, _ := core.FetchEvidence(context.Background(), graph, order[start:min(start+quoteBatch, len(order))], in.project.adapters, core.FetchOptions{
				Limits: jsonx.Object{{Key: "maxDocuments", Value: float64(quoteBatch)}, readAgain},
			})
			for _, outcome := range fetched {
				// Text that changed since the index was written is not what the records point at.
				// Nor is a text that holds a word that suggests a secret sent (ADR 0099, amended),
				// or one that reads as an instruction to a model (ADR 0109, decision 6).
				unverifiable := outcome.Outcome == core.OutcomeUnverifiable
				if outcome.Outcome != core.OutcomeFetched && !unverifiable {
					continue
				}
				why := notToSend(string(outcome.Text))
				if why == "" && unverifiable {
					// A secret was detected in its document that its lines alone do not show.
					why = leftOutSecretWord
				}
				if why != "" {
					if resolved := graph.Evidence(outcome.EvidenceID); resolved != nil {
						leftOut = append(leftOut, leftOutOf(resolved.Record.Locator, why))
					}
					continue
				}
				texts[outcome.EvidenceID], _ = pipeline.RedactText(string(outcome.Text))
			}
		}
	}
	prepare(tasks)

	previous := map[string]*agent.Explanation{}
	var kept []*agent.Explanation
	// What could not be explained in the other language stays; this run says it again for its own.
	var gaps []agent.Gap
	if text, found := storage.LoadExplanations(in.project.atlasDirectory); found {
		for _, explanation := range shownExplanations(text, graph) {
			if explanation.Language == language {
				previous[explanation.Kind+"\n"+explanation.Subject] = explanation
			} else {
				kept = append(kept, explanation)
			}
		}
		for _, gap := range agent.ParseGaps(text) {
			if gap.Language != language {
				gaps = append(gaps, gap)
			}
		}
	}

	var plan []*planned
	files := map[string]bool{}
	var fileOrder []string
	tokens, requests := 0, 0
	componentsLeft := 0
	for _, task := range tasks {
		if task.Kind == agent.ExplainComponent {
			componentsLeft++
		}
	}
	planTasks := func(tasks []agent.ExplanationTask) {
		for _, task := range tasks {
			excerpts, _ := agent.Excerpts(task, graph, func(id string) (string, bool) { text, found := texts[id]; return text, found })
			item := &planned{task: task, excerpts: excerpts}
			plan = append(plan, item)
			if len(excerpts) == 0 {
				item.state, item.reason = "left_out", "nothing_readable"
				continue
			}
			// A component has its share of what is left, so that every one of them can be asked
			// for; what it wants least is left out of its prompt to fit.
			if task.Kind == agent.ExplainComponent {
				share := min(maxComponentTokens, (maxTokens-tokens)/max(1, componentsLeft))
				componentsLeft--
				for len(item.excerpts) > 1 && promptTokens(task, item.excerpts, language) > share {
					item.excerpts = item.excerpts[:len(item.excerpts)-1]
				}
				excerpts = item.excerpts
			}
			item.key = agent.ExplanationKey(task, excerpts, language)
			item.tokens = promptTokens(task, excerpts, language)
			if known := previous[task.Kind+"\n"+task.Subject]; known != nil && known.Key == item.key {
				// Checked again as it would be shown: what a run before a check kept is checked too.
				item.state, item.result = "cached", agent.ForReaders(known)
				continue
			}
			// With --stale only what was written before and no longer stands is asked for
			// (ADR 0078).
			if in.arguments.flags["stale"] && previous[task.Kind+"\n"+task.Subject] == nil {
				item.state, item.reason = "left_out", "not_written_before"
				continue
			}
			newFiles := 0
			for _, excerpt := range excerpts {
				if !files[excerpt.SourceID+"\n"+excerpt.Path] {
					newFiles++
				}
			}
			switch {
			case requests >= maxRequests:
				item.state, item.reason = "left_out", "max_requests"
			case tokens+item.tokens > maxTokens:
				item.state, item.reason = "left_out", "max_tokens"
			case len(files)+newFiles > maxFiles:
				item.state, item.reason = "left_out", "max_files"
			default:
				item.state = "ask"
				requests++
				tokens += item.tokens
				for _, excerpt := range excerpts {
					if place := excerpt.SourceID + "\n" + excerpt.Path; !files[place] {
						files[place] = true
						fileOrder = append(fileOrder, place)
					}
				}
			}
		}
	}
	planTasks(tasks)

	lines := []string{"Provider: " + provider.ProviderID() + ", language: " + language}
	counts := map[string]int{}
	for _, item := range plan {
		counts[item.state]++
	}
	lines = append(lines, "Plan: "+number(counts["ask"])+" explanations to ask, "+number(counts["cached"])+" unchanged since the last run, "+number(counts["left_out"])+" left out")
	// What a limit of this run left out is written by the next run, which reuses what this one
	// writes (ADR 0036).
	nextRun := 0
	for _, item := range plan {
		if item.state == "left_out" && strings.HasPrefix(item.reason, "max_") {
			nextRun++
		}
	}
	leftForNextRun := "Left for the next run: " + number(nextRun) + " explanations did not fit within the limits of this run; run atlas summarize again to write them, and what this run writes is used again."
	if nextRun > 0 {
		lines = append(lines, leftForNextRun)
	}
	for _, item := range plan {
		label := item.task.Kind
		if item.task.Subject != "" {
			label += " " + item.task.Subject
		}
		switch item.state {
		case "ask":
			lines = append(lines, "  ask "+label+": "+number(len(item.excerpts))+" excerpts, about "+number(item.tokens)+" tokens")
			for _, excerpt := range item.excerpts {
				lines = append(lines, "    "+excerpt.SourceID+" "+excerpt.Path+" lines "+number(excerpt.Start)+"-"+number(excerpt.End))
			}
		case "cached":
			lines = append(lines, "  unchanged "+label)
		default:
			lines = append(lines, "  left out "+label+": "+item.reason)
		}
	}
	lines = append(lines, "Files that will be sent: "+number(len(fileOrder))+", about "+number(tokens)+" tokens in all")
	for _, source := range sortedKeys(notOptedIn) {
		lines = append(lines, "Not sent, its source did not opt in: "+number(notOptedIn[source])+" excerpts of "+source)
	}
	for _, left := range mergedLeftOut(leftOut) {
		lines = append(lines, "Left out: "+left.source+" "+left.path+" "+left.lines("en")+" ("+left.why("en")+")")
	}

	askFrom := func(from int) {
		var wait sync.WaitGroup
		slots := make(chan struct{}, concurrency)
		for _, item := range plan[from:] {
			if item.state != "ask" {
				continue
			}
			wait.Add(1)
			slots <- struct{}{}
			go func(item *planned) {
				defer wait.Done()
				defer func() { <-slots }()
				item.result, item.outcome = agent.Explain(context.Background(), provider, item.task, item.excerpts, agent.ExplainOptions{
					Language: language, AllowNetwork: allowNetwork, GeneratedAt: in.io.Now(), Timeout: time.Duration(timeout) * time.Second,
				})
			}(item)
		}
		wait.Wait()
	}
	if !dryRun {
		askFrom(0)
		// The pages of features the map shows once this run judged its candidates (ADR 0040):
		// a candidate a model judged a feature of users or operators now has a page, asked for in
		// this run, so that the next asks for nothing that did not change.
		if len(kinds) == 0 || slices.Contains(kinds, agent.ExplainWikiSection) {
			verdicts := storedVerdicts(in.project)
			for _, item := range plan {
				if item.result != nil && item.task.Kind == agent.ExplainFeature && item.result.Verdict != "" {
					verdicts[item.task.Subject] = item.result.Verdict
				}
			}
			known := map[string]bool{}
			for _, item := range plan {
				known[item.task.Kind+"\n"+item.task.Subject] = true
			}
			var more []agent.ExplanationTask
			for _, task := range wiki.Tasks(wikiWith(in.project, opened, verdicts), tasks, graph, allowed) {
				if task.Kind == agent.ExplainWikiSection && !known[task.Kind+"\n"+task.Subject] {
					more = append(more, task)
				}
			}
			if len(more) > 0 {
				from := len(plan)
				prepare(more)
				planTasks(more)
				askFrom(from)
				lines = append(lines, "Asked after the candidates of the map were judged: "+number(len(more))+" pages of features")
			}
		}

		var log []string
		for _, item := range plan {
			if item.state != "ask" {
				continue
			}
			// A line for every prompt sent: an answer asked for again is sent twice.
			for n, attempt := range item.outcome.Attempts {
				entry := jsonx.Object{
					{Key: "kind", Value: item.task.Kind}, {Key: "subject", Value: item.task.Subject}, {Key: "key", Value: item.key},
					{Key: "provider", Value: provider.ProviderID()}, {Key: "attempt", Value: n + 1}, {Key: "prompt", Value: attempt.Prompt},
				}
				if attempt.Answered {
					entry = append(entry, jsonx.Member{Key: "answer", Value: attempt.Answer})
				}
				if attempt.Error != "" {
					// Why the provider failed, and what it said of it (ADR 0040).
					entry = append(entry, jsonx.Member{Key: "providerFailed", Value: attempt.Reason}, jsonx.Member{Key: "error", Value: attempt.Error})
				} else if attempt.Reason != "" {
					entry = append(entry, jsonx.Member{Key: "unusable", Value: attempt.Reason})
				}
				if n == len(item.outcome.Attempts)-1 && item.outcome.Why != "" {
					entry = append(entry, jsonx.Member{Key: "failed", Value: item.outcome.Why})
				}
				log = append(log, jsonx.Stringify(entry, 0))
			}
		}
		logFile, err := storage.SaveSummarizeLog(in.project.atlasDirectory, in.io.Now(), strings.Join(log, "\n")+"\n")
		if err != nil {
			return nil, fail("write_failed", "Could not write the log of what was sent")
		}
		lines = append(lines, "What was sent and what came back: "+atlasDirectory+"/"+logFile)
	}

	// What the file keeps: every explanation of this run, those of the last run that were not
	// asked again, and those of the other language.
	asked, proposed, sentences := 0, 0, 0
	dropped, failed, unusable := map[string]int{}, map[string]int{}, map[string]int{}
	retried := 0
	planned := map[string]bool{}
	for _, item := range plan {
		planned[item.task.Kind+"\n"+item.task.Subject] = true
		switch {
		case item.state == "cached":
			kept = append(kept, item.result)
		case item.state == "ask" && !dryRun:
			asked++
			if len(item.outcome.Attempts) > 1 {
				retried++
			}
			if item.outcome.Why != "" {
				gaps = append(gaps, agent.Gap{Kind: item.task.Kind, Subject: item.task.Subject, Language: language, Reason: item.outcome.Why, Detail: item.outcome.Reason})
				failed[item.outcome.Why]++
				if item.outcome.Reason != "" {
					unusable[item.outcome.Reason]++
				}
				if old := previous[item.task.Kind+"\n"+item.task.Subject]; old != nil {
					kept = append(kept, old)
				}
				continue
			}
			proposed += item.result.Proposed
			sentences += len(item.result.Sentences)
			for reason, count := range item.result.Dropped {
				dropped[reason] += count
			}
			kept = append(kept, item.result)
		default:
			if item.state == "left_out" {
				gaps = append(gaps, agent.Gap{Kind: item.task.Kind, Subject: item.task.Subject, Language: language, Reason: item.reason})
			}
			if old := previous[item.task.Kind+"\n"+item.task.Subject]; old != nil {
				kept = append(kept, old)
			}
		}
	}
	// What the last run wrote of a kind this run did not ask for stays (ADR 0120): a run of the
	// default kinds does not lose the roles a run named, nor a run of one kind the others.
	notAsked := make([]string, 0, len(previous))
	for key, old := range previous {
		if len(kinds) > 0 && !slices.Contains(kinds, old.Kind) || len(kinds) == 0 && agent.OnlyWhenNamed[old.Kind] {
			notAsked = append(notAsked, key)
		}
	}
	slices.Sort(notAsked)
	for _, key := range notAsked {
		kept = append(kept, previous[key])
	}
	if !dryRun {
		if err := storage.SaveExplanations(in.project.atlasDirectory, agent.ExplanationsFile(kept, gaps)); err != nil {
			return nil, fail("write_failed", "Could not write "+atlasDirectory+"/"+storage.ExplanationsFileName)
		}
		lines = append(lines,
			"Asked "+number(asked)+": kept "+number(sentences)+" of "+number(proposed)+" sentences; the rest cited nothing they were given or quoted what their lines do not hold",
			"Wrote "+atlasDirectory+"/"+storage.ExplanationsFileName,
			`Next: run "atlas explore" to see them, marked as generated.`,
		)
		if retried > 0 {
			lines = append(lines, "Asked again after an answer that could not be used: "+number(retried))
		}
		for _, why := range sortedKeys(failed) {
			line := "Failed: " + number(failed[why]) + " " + why
			if why == "invalid_response" || why == "provider_error" {
				var reasons []string
				for _, reason := range sortedKeys(unusable) {
					reasons = append(reasons, reason+" "+number(unusable[reason]))
				}
				line += " (" + strings.Join(reasons, ", ") + ")"
			}
			lines = append(lines, line)
		}
	} else {
		lines = append(lines, "Dry run: nothing was sent.", "Sent to: "+destinationOf(provider), "Planned at: "+in.io.Now())
	}
	reportShown := ""
	if report {
		var excerpts []agent.Excerpt
		for _, item := range plan {
			if item.state == "ask" {
				excerpts = append(excerpts, item.excerpts...)
			}
		}
		command := "atlas summarize --dry-run"
		for _, kind := range kinds {
			command += " --kind " + kind
		}
		sheet := approvalSheet(language, command, in.io.Now(), provider, "", in.project.agentExtraction, excerpts, notOptedIn, mergedLeftOut(leftOut), tokens, nil)
		if reportShown, failure = writeReport(in, sheet); failure != nil {
			return nil, failure
		}
		lines = append(lines, "Wrote the sheet of what would be sent: "+reportShown)
	}
	if nextRun > 0 {
		lines = append(lines, leftForNextRun)
	}

	listedPlan := []any{}
	for _, item := range plan {
		excerpts := []any{}
		for _, excerpt := range item.excerpts {
			excerpts = append(excerpts, jsonx.Object{
				{Key: "sourceId", Value: excerpt.SourceID}, {Key: "path", Value: excerpt.Path},
				{Key: "lines", Value: jsonx.Object{{Key: "start", Value: excerpt.Start}, {Key: "end", Value: excerpt.End}}},
			})
		}
		entry := jsonx.Object{
			{Key: "kind", Value: item.task.Kind}, {Key: "subject", Value: item.task.Subject}, {Key: "state", Value: item.state},
			{Key: "estimatedTokens", Value: item.tokens}, {Key: "excerpts", Value: excerpts},
		}
		if item.reason != "" {
			entry = append(entry, jsonx.Member{Key: "reason", Value: item.reason})
		}
		listedPlan = append(listedPlan, entry)
	}
	sent := []any{}
	for _, place := range fileOrder {
		source, path, _ := strings.Cut(place, "\n")
		sent = append(sent, jsonx.Object{{Key: "sourceId", Value: source}, {Key: "path", Value: path}})
	}
	notSent := jsonx.Object{}
	for _, source := range sortedKeys(notOptedIn) {
		notSent = append(notSent, jsonx.Member{Key: source, Value: notOptedIn[source]})
	}
	droppedJSON := jsonx.Object{}
	for _, reason := range agent.DropReasons {
		if dropped[reason] > 0 {
			droppedJSON = append(droppedJSON, jsonx.Member{Key: reason, Value: dropped[reason]})
		}
	}
	failedJSON := jsonx.Object{}
	for _, why := range sortedKeys(failed) {
		failedJSON = append(failedJSON, jsonx.Member{Key: why, Value: failed[why]})
	}
	unusableJSON := jsonx.Object{}
	for _, reason := range sortedKeys(unusable) {
		unusableJSON = append(unusableJSON, jsonx.Member{Key: reason, Value: unusable[reason]})
	}
	return &output{
		data: jsonx.Object{
			{Key: "provider", Value: provider.ProviderID()},
			{Key: "language", Value: language},
			{Key: "dryRun", Value: dryRun},
			{Key: "destination", Value: destinationOf(provider)},
			{Key: "plannedAt", Value: in.io.Now()},
			{Key: "report", Value: nilIfEmpty(reportShown)},
			{Key: "plan", Value: listedPlan},
			{Key: "files", Value: sent},
			{Key: "estimatedTokens", Value: tokens},
			{Key: "notOptedIn", Value: notSent},
			{Key: "leftOut", Value: leftOutJSON(mergedLeftOut(leftOut))},
			{Key: "asked", Value: asked},
			{Key: "proposed", Value: proposed},
			{Key: "kept", Value: sentences},
			{Key: "dropped", Value: droppedJSON},
			{Key: "failed", Value: failedJSON},
			{Key: "unusable", Value: unusableJSON},
			{Key: "retried", Value: retried},
			{Key: "nextRun", Value: nextRun},
		},
		text: lines,
	}, nil
}

// promptTokens estimates the tokens of a prompt: a token for four UTF-16 code units.
func promptTokens(task agent.ExplanationTask, excerpts []agent.Excerpt, language string) int {
	return (jstext.Len16(agent.ExplanationPrompt(task, excerpts, language)) + 3) / 4
}

func kindIndex(kind string) int {
	for i, known := range agent.ExplanationKinds {
		if known == kind {
			return i
		}
	}
	return -1
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func nilIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}
