package cli

import (
	"errors"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// serve (ADR 0048)
// ---------------------------------------------------------------------------------------------

const (
	defaultServePort = 7878
	// Conversations a server keeps, at most: the one asked longest ago goes first. They are in its
	// memory only. And the answers of each it keeps for the page to show again, at most.
	maxConversations = 32
	maxThreadAnswers = 50
)

var serveCommand = command{
	name:    "serve",
	summary: "Serve the explorer on this machine (127.0.0.1) with a panel to ask questions",
	usage:   "atlas serve [--projects] [--port <n>] [--provider command|anthropic|openai|azure-openai|fake] [--command <program>] [--allow-network] [--timeout <seconds>] [--watch <duration>] [--refresh <duration>]",
	options: map[string]option{
		"port": {takesValue: true}, "provider": {takesValue: true}, "command": {takesValue: true}, "allow-network": {}, "timeout": {takesValue: true},
		"watch": {takesValue: true}, "refresh": {takesValue: true}, "projects": {},
	},
	// With --projects it serves the registered projects, wherever it is run (ADR 0083); without,
	// it opens the project it names first, as every command does.
	standalone: true,
	run:        runServe,
}

// thread is a conversation of a server (ADR 0052): the turns its next question is asked with,
// and its answers as they were sent, for the page to list.
type thread struct {
	id      string
	turns   []agent.Turn
	answers []any
}

// threads are the conversations of a server, in its memory and nowhere else, the one asked last
// at the end.
type threads struct {
	mu   sync.Mutex
	list []*thread
}

func (c *threads) find(id string) int {
	for i, known := range c.list {
		if known.id == id {
			return i
		}
	}
	return -1
}

// of is the turns of a conversation so far; a conversation it does not know is new.
func (c *threads) of(id string) []agent.Turn {
	c.mu.Lock()
	defer c.mu.Unlock()
	if at := c.find(id); at >= 0 {
		return c.list[at].turns
	}
	return nil
}

// add keeps an answer of a conversation, and its turn when there is one, and forgets the
// conversation asked longest ago when there are too many.
func (c *threads) add(id string, answer jsonx.Object, turn *agent.Turn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := &thread{id: id}
	if at := c.find(id); at >= 0 {
		kept = c.list[at]
		c.list = append(c.list[:at], c.list[at+1:]...)
	}
	c.list = append(c.list, kept)
	if len(c.list) > maxConversations {
		c.list = c.list[1:]
	}
	kept.answers = append(kept.answers, answer)
	kept.answers = kept.answers[max(0, len(kept.answers)-maxThreadAnswers):]
	if turn != nil {
		kept.turns = append(kept.turns, *turn)
		kept.turns = kept.turns[max(0, len(kept.turns)-agent.MaxAnswerTurns):]
	}
}

// forget drops a conversation.
func (c *threads) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if at := c.find(id); at >= 0 {
		c.list = append(c.list[:at], c.list[at+1:]...)
	}
}

// JSON is the threads as the page is sent them, the one asked last first.
func (c *threads) JSON() jsonx.Object {
	c.mu.Lock()
	defer c.mu.Unlock()
	listed := make([]any, 0, len(c.list))
	for i := len(c.list) - 1; i >= 0; i-- {
		listed = append(listed, jsonx.Object{{Key: "conversation", Value: c.list[i].id}, {Key: "answers", Value: slices.Clone(c.list[i].answers)}})
	}
	return jsonx.Object{{Key: "threads", Value: listed}}
}

func runServe(in input) (*output, *core.Failure) {
	var registeredProjects []registered
	if in.arguments.flags["projects"] {
		_, byDirectory := in.arguments.value("dir")
		_, byName := in.arguments.value("project")
		if byDirectory || byName {
			return nil, fail(usage, "--projects serves every registered project: give no --dir or --project")
		}
		listed, _, failure := loadProjects(in.io)
		if failure != nil {
			return nil, failure
		}
		if len(listed) == 0 {
			return nil, fail("unknown_project", `No project is registered. Add one with "atlas projects add <name>" in its directory.`)
		}
		registeredProjects = listed
	} else {
		opened, failure := openProject(in.directory, in.io)
		if failure != nil {
			return nil, failure
		}
		in.project = opened
	}
	port := defaultServePort
	if given, named := in.arguments.value("port"); named {
		number, err := strconv.Atoi(given)
		if err != nil || number < 0 || number > 65535 {
			return nil, fail(usage, "--port must be a whole number from 0 to 65535")
		}
		port = number
	}
	// How often the local sources are looked at, and the remote ones asked again (ADR 0073).
	every, failure := durationOption(in, "watch", defaultWatch, leastWatch, true)
	if failure != nil {
		return nil, failure
	}
	refresh, failure := durationOption(in, "refresh", 0, leastRefresh, false)
	if failure != nil {
		return nil, failure
	}
	if refresh > 0 && !in.arguments.flags["allow-network"] {
		return nil, fail(usage, "--refresh asks the remote sources again over the network: it needs --allow-network")
	}
	newKey := in.io.NewKey
	if newKey == nil {
		newKey = randomKey
	}
	key, err := newKey()
	if err != nil {
		return nil, fail("serve_failed", "Could not make the key of the server")
	}
	options := serve.Options{Port: port, Key: key, Stop: in.io.Stop}
	// The language the pages open in, when the server was started with one (the eighth interviews).
	language := ""
	if _, given := in.arguments.value("lang"); given {
		language = languageOfRun(in)
	}
	var started []*servedSite
	// What each site started ends before the command returns: what a watcher writes is in the
	// project by then.
	defer func() {
		for _, site := range started {
			site.end()
		}
	}()
	if registeredProjects == nil {
		site, failure := startSite(in, explorerTarget{shown: "the explorer", chatKey: key, language: language}, newKey, every, refresh)
		if failure != nil {
			return nil, failure
		}
		started = append(started, site)
		options.Site = site.site
	} else {
		names := make([]string, len(registeredProjects))
		titles := make([]string, len(registeredProjects))
		described := make([]string, len(registeredProjects))
		for i, project := range registeredProjects {
			names[i], titles[i] = project.name, project.title
			if project.title == "" {
				described[i] = describedName(project.directory, in.io)
			}
		}
		for _, project := range registeredProjects {
			// Each project is opened, read, watched and answered on its own.
			run := in
			run.directory = project.directory
			if project.allowNetwork {
				// Its line in the file of projects allows what --allow-network allows.
				run.arguments = run.arguments.with("allow-network")
			}
			opened, failure := openProject(project.directory, in.io)
			if failure == nil {
				run.project = opened
				var site *servedSite
				if site, failure = startSite(run, explorerTarget{shown: "the explorer", chatKey: key, language: language, projects: &projectsShown{current: project.name, names: names, titles: titles, described: described}}, newKey, every, refresh); failure == nil {
					started = append(started, site)
					options.Projects = append(options.Projects, serve.Project{Name: project.name, Site: site.site})
					continue
				}
			}
			return nil, fail(failure.Code, project.name+": "+failure.Message)
		}
	}
	answered := "Questions are off in every project: its line says why.\n"
	for _, site := range started {
		if site.provider != "" {
			answered = "Questions are answered by " + site.provider + "; conversations are kept in memory only.\n"
			break
		}
	}
	options.Ready = func(address string) {
		served := "Serving the explorer at http://" + address + "/\n"
		for i, project := range options.Projects {
			off := ""
			switch {
			case started[i].provider != "":
			case started[i].off == noSourceOptedIn:
				off = " (questions off: no source may be sent to a model)"
			default:
				off = " (questions off: its model is off this machine; serve again with --allow-network, or set \"allowNetwork\": true in its line of " + projectsFile + ")"
			}
			served += "  " + project.Name + ": http://" + address + serve.ProjectPath(project.Name) + off + "\n"
		}
		in.io.Stdout(served + answered +
			watchingLine(every, refresh) +
			"It listens on this machine only. Stop it with Ctrl+C.\n")
	}
	if err = serve.Run(options); err != nil {
		if free, found := serve.FreePortAfter(port); found && port != 0 && errors.Is(err, syscall.EADDRINUSE) {
			return nil, fail("serve_failed", "Could not listen on "+serve.Host+":"+strconv.Itoa(port)+": it is in use; port "+strconv.Itoa(free)+" is free: atlas serve --port "+strconv.Itoa(free))
		}
		return nil, fail("serve_failed", "Could not listen on "+serve.Host+":"+strconv.Itoa(port)+": choose another port with --port")
	}
	return nil, nil
}

// servedSite is what the server serves of one project, and what it started for it.
type servedSite struct {
	site     serve.Site
	provider string
	// Why its questions are off, when provider is "".
	off string
	// Ends the watcher of the project, and waits for its run.
	end func()
}

// startSite builds the page of a project and starts what keeps it up to date and answers its
// questions.
func startSite(in input, target explorerTarget, newKey func() (string, error), every, refresh time.Duration) (*servedSite, *core.Failure) {
	asker, failure := newAsker(in)
	provider := ""
	switch {
	case failure == nil:
		if why := asker.refusal(); why != "" {
			if target.projects == nil {
				return nil, fail(why, refusedMessage(asker.provider))
			}
			// Among several projects, one whose provider may not be asked is served without
			// questions too, and its page says why and how to allow them (ADR 0083, decision 10).
			target.projects.questionsOff, asker = why, nil
			break
		}
		provider = asker.provider.ProviderID()
	case target.projects != nil && failure.Code == noSourceOptedIn:
		// Among several projects, one whose text may not go to a model is served without
		// questions, and its page says why (ADR 0083, amended).
		target.projects.questionsOff = failure.Code
	default:
		return nil, failure
	}
	stamp := storage.IndexStamp(in.project.atlasDirectory)
	built, failure := buildExplorer(in, target)
	if failure != nil {
		return nil, failure
	}
	serving := &served{}
	serving.set(built, asker)
	state := "watching"
	if every == 0 && refresh == 0 {
		state = "off"
	}
	events := serve.NewEvents(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: state}, {Key: "at", Value: in.io.Now()}})
	end := func() {}
	if state != "off" {
		stop := in.io.Stop
		if stop == nil {
			stop = make(chan struct{})
		}
		watching := &watcher{in: in, target: target, serving: serving, events: events, every: every, refresh: refresh, stamp: stamp}
		ended, finished := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(finished)
			watching.run(stop, ended)
		}()
		end = func() {
			close(ended)
			<-finished
		}
	}
	chats := &threads{}
	off := noSourceOptedIn
	if target.projects != nil && target.projects.questionsOff != "" {
		off = target.projects.questionsOff
	}
	var err error
	site := serve.Site{
		Events: events,
		Page:   func() string { page, _, _ := serving.now(); return page },
		Data:   func() string { _, data, _ := serving.now(); return data },
		Ask: func(conversation, question string, emit func(jsonx.Object)) jsonx.Object {
			_, _, asker := serving.now()
			if asker == nil {
				return jsonx.Object{{Key: "type", Value: "answer"}, {Key: "error", Value: off}}
			}
			if conversation == "" {
				if conversation, err = newKey(); err != nil {
					return jsonx.Object{{Key: "error", Value: "serve_failed"}}
				}
				conversation = conversation[:32]
			}
			// The page knows at once which thread the answer is for, and gets each sentence as
			// soon as it was checked (ADR 0052).
			emit(jsonx.Object{{Key: "type", Value: "start"}, {Key: "conversation", Value: conversation}})
			answer := asker.askTelling(question, chats.of(conversation), func(sentence jsonx.Object) {
				emit(jsonx.Object{{Key: "type", Value: "sentence"}, {Key: "conversation", Value: conversation}, {Key: "sentence", Value: sentence}})
			}, func(step string) {
				// What the server is doing, for the page to say while the reader waits (ADR 0076).
				emit(jsonx.Object{{Key: "type", Value: "progress"}, {Key: "conversation", Value: conversation}, {Key: "step", Value: step}})
			})
			sent := append(jsonx.Object{{Key: "type", Value: "answer"}, {Key: "conversation", Value: conversation}}, answer.JSON()...)
			var turn *agent.Turn
			if answer.failed == "" {
				kept := answer.reply.Turn()
				turn = &kept
			}
			chats.add(conversation, sent, turn)
			return sent
		},
		Threads: chats.JSON,
		Forget:  chats.forget,
	}
	return &servedSite{site: site, provider: provider, off: off, end: end}, nil
}

// watchingLine says what the server does to stay up to date (ADR 0073).
func watchingLine(every, refresh time.Duration) string {
	line := "It does not look at the sources: the page stays as it was built.\n"
	if every > 0 {
		line = "It looks at the local sources every " + every.String() + " and indexes again when a document changed.\n"
	}
	if refresh > 0 {
		return line + "It asks the remote sources again every " + refresh.String() + ".\n"
	}
	return line + "Remote sources stay as they were last fetched.\n"
}
