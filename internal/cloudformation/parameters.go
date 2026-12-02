package cloudformation

import (
	"slices"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// A parameter file gives a stack its values: one file an environment, as a rule. It is where
// what differs between environments is, and also where a credential is most likely to be
// written down. So it is read only for a source that was told to, and only by the pass over the
// project: whether a value may be stated depends on how the parameter is declared, which a
// template says. Its text is read again in every run and nothing of it is kept, so what a run
// remembers holds no value the index withholds.
//
// Three ways of writing one are read:
//
//   - a list of `ParameterKey` and `ParameterValue`, as the command line of the service takes it;
//   - `Parameters` with a value under each name, as a pipeline takes it;
//   - `parameter_overrides` under `<environment>.<command>.parameters` in `samconfig.toml`.

// assignment is one parameter a file sets.
type assignment struct {
	// What stands between the file and the name: `prod.deploy` in a file of several
	// environments, and nothing elsewhere.
	group string
	key   string
	lines *core.Lines
	value Node
	// Whether there is a value, and whether the file says to keep the one the stack has.
	valued, previous bool
}

// assignmentsOf returns what a document sets, when it is written in one of the first two ways.
func assignmentsOf(root Node) ([]assignment, bool) {
	var out []assignment
	switch root.Kind {
	case Sequence:
		for _, item := range root.Items {
			key, named := item.Get("ParameterKey")
			if item.Kind != Mapping || !named || plain(key) == "" {
				return nil, false
			}
			value, valued := item.Get("ParameterValue")
			previous, _ := item.Get("UsePreviousValue")
			out = append(out, assignment{
				key: key.Value, lines: &core.Lines{Start: item.Line, End: max(item.EndLine, item.Line)},
				value: value, valued: valued, previous: strings.EqualFold(plain(previous), "true"),
			})
		}
	case Mapping:
		parameters, found := root.Get("Parameters")
		_, isTemplate := root.Get("Resources")
		if !found || isTemplate || parameters.Kind != Mapping || parameters.Tag != "" {
			return nil, false
		}
		for _, entry := range parameters.Entries {
			out = append(out, assignment{key: entry.Key, lines: partOf(entry).lines(), value: entry.Value, valued: true})
		}
	}
	return out, len(out) > 0
}

// overridesOf splits what `parameter_overrides` holds: `Name=value` separated by spaces, a
// value in one pair of quotes where it holds a space, or `ParameterKey=Name,ParameterValue=value`.
//
// The second result is false when the text cannot be split in one way only: with a backslash,
// with white space that is no space, with a quote that is not closed, with a quote inside a name or a value, or with text behind
// a closing quote. The tool that reads such a text may split it otherwise, and a part of one
// value would then be taken here for another name and its value.
func overridesOf(text string) ([][2]string, bool) {
	// Names and values are parted by spaces. Whether any other white space parts them is for
	// the tool to say, so a text that holds some is not split here.
	if strings.ContainsAny(text, "\\\t\n\r") {
		return nil, false
	}
	blank := func(c byte) bool { return c == ' ' }
	quote := func(c byte) bool { return c == '"' || c == '\'' }
	var out [][2]string
	for at := 0; at < len(text); {
		if blank(text[at]) {
			at++
			continue
		}
		start := at
		for at < len(text) && !blank(text[at]) && text[at] != '=' {
			if quote(text[at]) {
				return nil, false
			}
			at++
		}
		if at >= len(text) || text[at] != '=' {
			// A word that sets nothing.
			continue
		}
		key := text[start:at]
		at++
		value := ""
		if at < len(text) && quote(text[at]) {
			end := at + 1
			for end < len(text) && !quote(text[end]) {
				end++
			}
			if end >= len(text) || text[end] != text[at] || (end+1 < len(text) && !blank(text[end+1])) {
				return nil, false
			}
			value, at = text[at+1:end], end+1
		} else {
			start = at
			for at < len(text) && !blank(text[at]) {
				if quote(text[at]) {
					return nil, false
				}
				at++
			}
			value = text[start:at]
		}
		if key == "ParameterKey" {
			name, given, found := strings.Cut(value, ",ParameterValue=")
			if !found {
				return nil, false
			}
			key, value = name, given
		}
		if key != "" {
			out = append(out, [2]string{key, value})
		}
	}
	return out, true
}

// resolve returns the path a file names from a directory, when it stays inside the source.
// The directory ends with its slash, or is empty at the root.
func resolve(directory, written string) (string, bool) {
	if written == "" || scheme.MatchString(written) || strings.HasPrefix(written, "/") || strings.ContainsAny(written, "\\?#") {
		return "", false
	}
	var segments []string
	for _, segment := range strings.Split(directory+written, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(segments) == 0 {
				return "", false
			}
			segments = segments[:len(segments)-1]
		default:
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/"), len(segments) > 0
}

func directoryOf(path string) string { return path[:strings.LastIndexByte(path, '/')+1] }

const samConfiguration = "samconfig.toml"

func isSamConfiguration(item core.SourceItem) bool {
	return item.MediaType == "" && strings.HasSuffix("/"+item.Locator.Path, "/"+samConfiguration)
}

// The names under which the tool looks for a template beside its configuration.
var templateBesides = []string{"template.yaml", "template.yml", "template.json"}

const (
	fileNoEcho     = "a value that is withheld because a parameter of that name is declared NoEcho."
	fileUntold     = "a value that is not repeated here: a document of this source that may be a template could not be read, so whether it is never shown cannot be told."
	fileNoTemplate = "a value that is not repeated here: which template the file is for is not recorded, so whether it is never shown cannot be told."
	fileUndeclared = "a value that is not repeated here: the template the file is for declares no parameter of that name, so whether it is never shown cannot be told."
)

// parameters reads the parameter files of the sources that were told to: what each sets, and
// which template it sets it for.
func (l linker) parameters(input pipeline.LinkInput, documents []*document, templates map[string]*document, files []core.SourceItem, untold map[string]bool, joined *edges, result *core.ExtractionResult) {
	// By source: the names declared, and whether any declaration of a name says NoEcho. A
	// template that a stack of the source is made from gets its values from that stack.
	declared := map[string]map[string]bool{}
	made := map[*document]bool{}
	for _, entry := range documents {
		source := entry.item.Locator.SourceID
		if declared[source] == nil {
			declared[source] = map[string]bool{}
		}
		for _, parameter := range entry.facts.parameters {
			declared[source][parameter.name] = declared[source][parameter.name] || parameter.noEcho
		}
		for _, stack := range entry.facts.nested {
			if template := templates[source+"\n"+stack.template]; template != nil {
				made[template] = true
			}
		}
	}
	declares := func(template *document, key string) bool {
		for _, parameter := range template.facts.parameters {
			if parameter.name == key {
				return true
			}
		}
		return false
	}
	for _, item := range files {
		text, readable := input.Read(item.Locator)
		if !readable {
			continue
		}
		source, file := item.Locator.SourceID, item.Locator.Path
		records := pipeline.NewRecordBuilder(linkerID, item, string(text))
		// state records one assignment, and returns its entity and the lines it is on. The
		// second time a name is set in one place says nothing.
		seen := map[string]bool{}
		//
		// A value is stated only when the template the file is for is known and declares the
		// parameter, and no template of the source says of a parameter of that name that it is
		// never shown.
		state := func(set assignment, template *document) (string, core.Evidence, bool) {
			where, prefix := pipeline.SafeText(file, 300), ""
			if set.group != "" {
				where, prefix = where+" ("+set.group+")", set.group+"/"
			}
			id := "config:" + pipeline.RecordKey(file+"/"+prefix+set.key)
			if seen[id] {
				return "", core.Evidence{}, false
			}
			seen[id] = true
			evidence := records.Evidence(set.lines, pipeline.SafeText(set.key+" in "+where, 300))
			records.Entity(id, "configuration", pipeline.SafeText(set.key, 200),
				pipeline.SafeText(set.key+" as set in "+where+".", 500), pipeline.SafeText(set.key, 500), stated(evidence))
			why := ""
			switch {
			case declared[source][set.key]:
				why = fileNoEcho
			case untold[source]:
				why = fileUntold
			case template == nil:
				why = fileNoTemplate
			case !declares(template, set.key):
				why = fileUndeclared
			}
			var statement string
			switch {
			case set.previous:
				statement = set.key + " keeps the value the stack already has, as " + where + " says."
			case !set.valued:
				statement = set.key + " is named in " + where + " without a value."
			case why != "":
				statement = set.key + " is set in " + where + " to " + why
			default:
				if value, withheld := statedValue(set.value, set.key); withheld {
					statement = set.key + " is set in " + where + " to " + value
				} else {
					statement = set.key + " is " + value + " in " + where + "."
				}
			}
			records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))
			return id, evidence, true
		}
		unknown := func(id, statement string) {
			records.Claim("claim:"+id+"/template", []string{id}, pipeline.SafeText(statement, 1000), pipeline.Asserted{Status: core.Unknown})
		}

		if isSamConfiguration(item) {
			for _, table := range parseTOML(string(text)) {
				group, isParameters := strings.CutSuffix(table.name, ".parameters")
				if !isParameters || strings.Count(group, ".") != 1 {
					continue
				}
				// The template the table names, or the one beside the file.
				var template *document
				named, confidence := "", 0.0
				for _, entry := range table.entries {
					if (entry.key == "template_file" || entry.key == "template") && len(entry.texts) == 1 && named == "" {
						named = entry.texts[0]
					}
				}
				if named != "" {
					if path, inside := resolve(directoryOf(file), named); inside {
						template = templates[source+"\n"+path]
					}
				} else {
					confidence = followedConfidence
					for _, name := range templateBesides {
						if template == nil {
							template = templates[source+"\n"+directoryOf(file)+name]
						}
					}
				}
				for _, entry := range table.entries {
					if entry.key != "parameter_overrides" {
						continue
					}
					// Every text of the value is split before anything is said of one of them.
					split := make([][][2]string, len(entry.texts))
					certain := len(entry.texts) > 0
					for position, written := range entry.texts {
						overrides, one := overridesOf(written)
						split[position], certain = overrides, certain && one
					}
					if !certain {
						if len(entry.lines) == 0 {
							continue
						}
						id := "config:" + pipeline.RecordKey(file+"/"+group+"/parameter_overrides")
						if seen[id] {
							continue
						}
						seen[id] = true
						said := "parameter_overrides of " + group + " in " + pipeline.SafeText(file, 300)
						evidence := records.Evidence(&core.Lines{Start: entry.lines[0], End: entry.lines[0]}, pipeline.SafeText(said, 300))
						records.Entity(id, "configuration", "parameter_overrides", pipeline.SafeText(said+".", 500), "parameter_overrides", stated(evidence))
						records.Claim("claim:"+id+"/value", []string{id},
							pipeline.SafeText(said+" is not read: it cannot be split into names and values in one way only.", 1000), stated(evidence))
						continue
					}
					for position := range entry.texts {
						for _, override := range split[position] {
							line := entry.lines[position]
							id, evidence, first := state(assignment{
								group: group, key: override[0], lines: &core.Lines{Start: line, End: line},
								value: Node{Value: override[1], Line: line, EndLine: line}, valued: true,
							}, template)
							switch {
							case !first:
							case template == nil:
								unknown(id, "Which template "+pipeline.SafeText(file, 300)+" ("+group+") gives its values to is not recorded: the one it names, or the one the tool looks for beside it, is no template that was read in this source.")
							case declares(template, override[0]):
								joined.join("depends_on", idOf(template.item.Locator.Path, "config", "Parameters."+override[0]), id, confidence, evidence)
							}
						}
					}
				}
			}
		} else if root, ok := ParseYAML(string(text)); ok {
			sets, _ := assignmentsOf(root)
			// The templates that declare every parameter the file sets and are deployed on
			// their own. Which stack a file is for is not in the file; with one such template
			// it is worked out, and otherwise it is not known.
			var candidates []*document
			for _, entry := range documents {
				fits := entry.item.Locator.SourceID == source && !made[entry]
				for _, set := range sets {
					fits = fits && declares(entry, set.key)
				}
				if fits {
					candidates = append(candidates, entry)
				}
			}
			var template *document
			if len(candidates) == 1 {
				template = candidates[0]
			}
			for _, set := range sets {
				id, evidence, first := state(set, template)
				switch {
				case !first:
				case template != nil:
					joined.join("depends_on", idOf(template.item.Locator.Path, "config", "Parameters."+set.key), id, followedConfidence, evidence)
				default:
					unknown(id, "Which template "+pipeline.SafeText(file, 300)+" gives its values to is not recorded: "+strconv.Itoa(len(candidates))+" templates of this source that are deployed on their own declare every parameter it sets.")
				}
			}
		}
		made := records.Result()
		result.Evidence = append(result.Evidence, made.Evidence...)
		result.Entities = append(result.Entities, made.Entities...)
		result.Claims = append(result.Claims, made.Claims...)
	}
}

// Withholds says whether a claim stands in place of what the lines it cites hold: a value that
// is not stated because it may be a secret (a parameter declared NoEcho, a name that suggests a
// secret, a value a parameter file or a stack sets where whether it is NoEcho is not known), or
// a comment that is not repeated. The text behind its evidence is then not to be quoted either,
// or quoting would say what the claim withholds (ADR 0099). about is every claim about the
// subjects of the claim: what a stack is given is withheld by the template until the linker says
// whether it may be shown, and where the linker stated it, the lines say no more than it does.
func Withholds(claim core.Claim, about []*core.Claim) bool {
	if strings.HasSuffix(claim.Statement, givenElsewhere) {
		given := strings.TrimSuffix(claim.ID, "/value") + "/given"
		return !slices.ContainsFunc(about, func(other *core.Claim) bool { return other.ID == given && !Withholds(*other, nil) })
	}
	for _, text := range withholding {
		if strings.HasSuffix(claim.Statement, text) {
			return true
		}
	}
	return false
}

// What ends the statement of a claim that withholds.
var withholding = []string{
	commentNotRepeated, noEchoDefaultText, withheldForName,
	fileNoEcho, fileUntold, fileNoTemplate, fileUndeclared,
	givenNoEcho, givenUndeclared, givenUntold,
}
