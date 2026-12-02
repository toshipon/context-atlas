package cli

import (
	"path/filepath"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/schema"
	"github.com/toshipon/context-atlas/internal/serve"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// projects: the projects a person registered by name (ADR 0083)
// ---------------------------------------------------------------------------------------------

// registered is a project as the file of projects names it: its ID (name), its directory, and
// the name it is shown by, or "" when that is its ID (ADR 0083, decision 11).
type registered struct {
	name, directory, title string
	// Whether its questions may reach a model off this machine when every project is served,
	// as --allow-network allows them (the interviews of 2026-12-03). Off unless the person who
	// registered it said so: the file is theirs, never a project's.
	allowNetwork bool
}

const projectsFile = "projects.json"

// A name a project is registered under: a short word that stands in a path, the name of an MCP
// server and a command line as it is. The name it is shown by is any text (ADR 0083, decision 11).
var (
	projectNameSchema  = schema.String().Min(1).Max(64).Pattern(`^[a-z0-9][a-z0-9_-]*$`, "must be lower-case letters, digits, - and _, starting with a letter or a digit")
	projectTitleSchema = schema.String().Min(1).Max(100).Refine(func(text string) bool { return !jstext.IsBlank(text) }, "must not be blank")
)

var projectsSchema = schema.Object(
	schema.Field{Key: "version", Schema: schema.Literal(1)},
	schema.Field{Key: "projects", Schema: schema.Array(schema.Object(
		schema.Field{Key: "name", Schema: projectNameSchema},
		schema.Field{Key: "title", Schema: schema.Optional(projectTitleSchema)},
		schema.Field{Key: "directory", Schema: schema.String().Min(1).Max(4096).Refine(filepath.IsAbs, "must be an absolute path")},
		schema.Field{Key: "allowNetwork", Schema: schema.Default(schema.Bool(), false)},
	)).Max(200)},
)

// projectsHome is the directory of the file of projects: $XDG_CONFIG_HOME/context-atlas, or
// ~/.config/context-atlas.
func projectsHome(io IO) (string, *core.Failure) {
	directory, _, failure := personalHome(io)
	return directory, failure
}

// personalHome is the directory of what atlas keeps for the person who runs it, apart from every
// project, and that directory as output says it, with no absolute path.
func personalHome(io IO) (string, string, *core.Failure) {
	getenv := io.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if config := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(config) {
		return filepath.Join(config, "context-atlas"), "$XDG_CONFIG_HOME/context-atlas", nil
	}
	if home := getenv("HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, ".config", "context-atlas"), "~/.config/context-atlas", nil
	}
	return "", "", fail("no_home", "Where your projects and your answers are kept is not known: neither XDG_CONFIG_HOME nor HOME is an absolute path")
}

// loadProjects is the projects registered, in the order they were added.
func loadProjects(io IO) ([]registered, string, *core.Failure) {
	directory, failure := projectsHome(io)
	if failure != nil {
		return nil, "", failure
	}
	text, found, err := storage.LoadProjects(directory)
	if err != nil {
		return nil, "", fail("invalid_projects", projectsFile+" could not be read: "+err.Error())
	}
	if !found {
		return nil, directory, nil
	}
	value, err := jsonx.Parse(text)
	if err != nil {
		return nil, "", fail("invalid_projects", projectsFile+" is not valid JSON")
	}
	valid, issues := schema.Parse(projectsSchema, value)
	if len(issues) > 0 {
		return nil, "", fail("invalid_projects", projectsFile+": "+schema.Prettify(issues))
	}
	listed, _ := valid.(jsonx.Object).Get("projects")
	var out []registered
	for _, entry := range listed.([]any) {
		object := entry.(jsonx.Object)
		name, _ := object.Get("name")
		path, _ := object.Get("directory")
		title, _ := object.Get("title")
		shown, _ := title.(string)
		network, _ := object.Get("allowNetwork")
		out = append(out, registered{name.(string), filepath.Clean(path.(string)), shown, network == true})
	}
	return out, directory, nil
}

func saveProjects(directory string, projects []registered) *core.Failure {
	listed := make([]any, len(projects))
	for i, project := range projects {
		entry := jsonx.Object{{Key: "name", Value: project.name}}
		if project.title != "" {
			entry = append(entry, jsonx.Member{Key: "title", Value: project.title})
		}
		entry = append(entry, jsonx.Member{Key: "directory", Value: project.directory})
		if project.allowNetwork {
			entry = append(entry, jsonx.Member{Key: "allowNetwork", Value: true})
		}
		listed[i] = entry
	}
	text := jsonx.Stringify(jsonx.Object{{Key: "version", Value: 1}, {Key: "projects", Value: listed}}, 2) + "\n"
	if err := storage.SaveProjects(directory, text); err != nil {
		return fail("write_failed", "Could not write "+projectsFile)
	}
	return nil
}

func namesOfProjects(projects []registered) string {
	names := make([]string, len(projects))
	for i, project := range projects {
		names[i] = project.name
	}
	if len(names) == 0 {
		return `none: add one with "atlas projects add <name>"`
	}
	return strings.Join(names, ", ")
}

// projectNamed is the directory registered under a name.
func projectNamed(io IO, name string) (string, *core.Failure) {
	projects, _, failure := loadProjects(io)
	if failure != nil {
		return "", failure
	}
	for _, project := range projects {
		if project.name == name {
			return project.directory, nil
		}
	}
	return "", fail("unknown_project", `No project is registered as "`+name+`". Registered: `+namesOfProjects(projects)+".")
}

var projectsCommand = command{
	name:       "projects",
	summary:    "Register projects by name, list how each stands, and forget one",
	usage:      "atlas projects add <id> [--name <name shown>] [--allow-network] | list | remove <id>",
	options:    map[string]option{"name": {takesValue: true}, "allow-network": {}},
	standalone: true,
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) == 0 {
			return nil, fail(usage, "projects needs add, list or remove")
		}
		projects, home, failure := loadProjects(in.io)
		if failure != nil {
			return nil, failure
		}
		switch in.positionals[0] {
		case "add":
			if len(in.positionals) != 2 {
				return nil, fail(usage, "projects add needs one name")
			}
			return addProject(in, projects, home, in.positionals[1])
		case "remove":
			if len(in.positionals) != 2 {
				return nil, fail(usage, "projects remove needs one name")
			}
			for i, project := range projects {
				if project.name == in.positionals[1] {
					if failure := saveProjects(home, append(projects[:i:i], projects[i+1:]...)); failure != nil {
						return nil, failure
					}
					return &output{
						data: jsonx.Object{{Key: "removed", Value: project.name}},
						text: []string{"Forgot " + project.name + ". The project and its index are as they were."},
					}, nil
				}
			}
			return nil, fail("unknown_project", `No project is registered as "`+in.positionals[1]+`". Registered: `+namesOfProjects(projects)+".")
		case "list":
			if len(in.positionals) != 1 {
				return nil, fail(usage, "projects list takes no argument")
			}
			return listProjects(in, projects), nil
		}
		return nil, fail(usage, "projects needs add, list or remove")
	},
}

func addProject(in input, projects []registered, home, name string) (*output, *core.Failure) {
	title, titled := in.arguments.value("name")
	if _, issues := schema.Parse(projectNameSchema, name); len(issues) > 0 {
		// A name in capitals is offered its ID in lower case; any other is told to give an ID
		// beside the name it is shown by (ADR 0083, decision 11).
		if lower := jstext.ToLower(name); len(schemaIssues(projectNameSchema, lower)) == 0 {
			return nil, fail(usage, `The ID of a project is lower-case: register it as "`+lower+`", and show "`+name+`" as its name: atlas projects add `+lower+` --name "`+name+`"`)
		}
		return nil, fail(usage, `The ID of a project is 1-64 lower-case letters, digits, - and _, starting with a letter or a digit. To show "`+name+`" as its name, give an ID beside it: atlas projects add <id> --name "`+name+`"`)
	}
	if titled && len(schemaIssues(projectTitleSchema, title)) > 0 {
		return nil, fail(usage, "The name a project is shown by is 1-100 characters, not blank")
	}
	if title == name {
		title = ""
	}
	if _, failure := loadConfig(in.directory); failure != nil {
		return nil, failure
	}
	for _, project := range projects {
		if project.name == name {
			return nil, fail("project_exists", `A project is registered as "`+name+`" already, in `+project.directory)
		}
		if project.directory == in.directory {
			return nil, fail("project_exists", "This directory is registered as "+project.name+" already")
		}
	}
	added := registered{name, in.directory, title, in.arguments.flags["allow-network"]}
	if failure := saveProjects(home, append(projects, added)); failure != nil {
		return nil, failure
	}
	data := jsonx.Object{{Key: "added", Value: name}}
	if title != "" {
		data = append(data, jsonx.Member{Key: "title", Value: title})
	}
	return &output{
		data: append(data, jsonx.Member{Key: "directory", Value: in.directory}),
		text: []string{"Registered " + listedName(added) + ": " + in.directory, `Name it with --project ` + name + ` in any command, or serve every project with "atlas serve --projects".`},
	}, nil
}

// describedName is the name the documents of a project give it: the name of its record of type
// project, or "" when it has none or its index cannot be read.
func describedName(directory string, io IO) string {
	p, failure := openProject(directory, io)
	if failure != nil {
		return ""
	}
	opened, failure := openIndex(p)
	if failure != nil {
		return ""
	}
	if found := opened.graph.EntitiesOfCoreType("project"); len(found) > 0 {
		return found[0].Name
	}
	return ""
}

// cardsOfProject opens a project on its own and counts its cards.
func cardsOfProject(directory string, io IO) (query.Cards, *core.Failure) {
	p, failure := openProject(directory, io)
	if failure != nil {
		return query.Cards{}, failure
	}
	opened, failure := openIndex(p)
	if failure != nil {
		return query.Cards{}, failure
	}
	return query.CardsOf(opened.index, opened.graph, auditRules, lastRunOf(p)), nil
}

func listProjects(in input, projects []registered) *output {
	listed := []any{}
	text := []string{}
	for _, project := range projects {
		entry := jsonx.Object{{Key: "name", Value: project.name}}
		if project.title != "" {
			entry = append(entry, jsonx.Member{Key: "title", Value: project.title})
		}
		entry = append(entry, jsonx.Member{Key: "directory", Value: project.directory})
		text = append(text, listedName(project)+"  "+project.directory)
		cards, failure := cardsOfProject(project.directory, in.io)
		if failure != nil {
			listed = append(listed, append(entry, jsonx.Member{Key: "error", Value: errorObject(failure)}))
			why := failure.Message
			if failure.Code == "no_index" {
				why = `not indexed: run "atlas index --project ` + project.name + `"`
			}
			text = append(text, "  "+why)
			continue
		}
		listed = append(listed, append(entry, jsonx.Member{Key: "cards", Value: cards.JSON()}))
		when := "  indexed at a time not known"
		if cards.IndexedAt != "" {
			// The first index by kind, a later one by what it changed (the interviews of 2026-11-30).
			when = "  indexed " + cards.IndexedAt + " (" + cards.Mode + "): " + number(cards.Added) + " added, " + number(cards.Changed-cards.Added) + " changed, " + number(cards.Removed) + " removed"
			if cards.First {
				when = "  indexed " + cards.IndexedAt + ", the first index: " + number(cards.Entities) + " entities, " + number(cards.Relationships) + " relationships, " + number(cards.Claims) + " claims"
			}
		}
		text = append(text, when,
			"  "+number(cards.Decisions)+" decisions, "+number(cards.Conflicts)+" disagreements, "+number(cards.Proposals)+" proposals, "+
				number(cards.Fillable)+" of "+number(cards.Unknowns)+" unknowns fillable")
	}
	if len(listed) > 0 {
		text = append(text, countedOnce)
	}
	if len(projects) == 0 {
		text = []string{`No project is registered. Add one with "atlas projects add <name>" in its directory.`}
	}
	return &output{data: jsonx.Object{{Key: "projects", Value: listed}}, text: text}
}

// listedName is a project as a list says it: its ID, after the name it is shown by when that is
// another.
func listedName(project registered) string {
	if project.title == "" {
		return project.name
	}
	return project.title + " (" + project.name + ")"
}

// schemaIssues is what a value lacks to pass a schema.
func schemaIssues(shape schema.Schema, value string) []schema.Issue {
	_, issues := schema.Parse(shape, value)
	return issues
}

// projectsShown is what a page served among several projects says of them (ADR 0083): which one
// it is, and the names of all.
type projectsShown struct {
	current string
	names   []string
	// The names the projects are shown by, "" for one shown by its ID.
	titles []string
	// The names the documents of each project give it, "" where none is recorded: what one
	// registered without a name is shown by (the interviews of 2026-12-03).
	described []string
	// Why the questions of this project are off, or "" when it is asked (ADR 0083, amended).
	questionsOff string
}

// JSON is the member "projects" of the data document of such a page: the path its requests go
// under, the projects to switch to, and the cards of this one, for the page to tell what changed
// since this browser last showed it.
func (p *projectsShown) JSON(cards query.Cards) jsonx.Object {
	listed := make([]any, len(p.names))
	for i, name := range p.names {
		// Relative to the page, which is at the path of its project: a link names no host.
		entry := jsonx.Object{{Key: "name", Value: name}, {Key: "href", Value: "../" + name + "/"}}
		if i < len(p.titles) && p.titles[i] != "" {
			entry = append(entry, jsonx.Member{Key: "title", Value: p.titles[i]})
		}
		if i < len(p.described) && p.described[i] != "" {
			entry = append(entry, jsonx.Member{Key: "described", Value: p.described[i]})
		}
		listed[i] = entry
	}
	out := jsonx.Object{
		{Key: "current", Value: p.current},
		{Key: "base", Value: strings.TrimSuffix(serve.ProjectPath(p.current), "/")},
		{Key: "list", Value: listed},
		{Key: "cards", Value: cards.JSON()},
	}
	if p.questionsOff != "" {
		out = append(out, jsonx.Member{Key: "questionsOff", Value: p.questionsOff})
	}
	return out
}
