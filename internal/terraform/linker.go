package terraform

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// What a pass over the whole project needs of one document: which modules it calls, what it
// declares, and where it reads an output of a module. It holds identifiers, line numbers and
// hashes, and no text of the document.
type facts struct {
	calls    []call
	declares []string
	reads    []outputRead
	// The variables the document declares, and whether each is sensitive.
	variables []declaredVariable
	// The document could not be read, so what it declares is not known.
	refused bool
	// Where a rule of the vocabulary applies, what each value names, and which argument of a
	// call sets which variable of a module: what it takes to follow a value from the attribute
	// of a rule, through variables, arguments, local values and outputs, to a resource.
	sites []ruleSite
	names []namedTarget
	sets  [][2]string
}

// ruleSite is an attribute to which a rule of the vocabulary applies: the resource that has
// it, the rule, and the configuration entity of the attribute.
type ruleSite struct {
	owner, relationship string
	fromOwner           bool
	targetType, config  string
	cited               cited
}

// namedTarget is a resource or a data source that the value of a configuration entity names.
type namedTarget struct {
	config, target, targetType string
	cited                      cited
}

type declaredVariable struct {
	name      string
	sensitive bool
}

// cited is a range of lines with the hash of its text, so that it can be cited again without
// the text.
type cited struct {
	start, end int
	hash       string
}

func citedOf(evidence core.Evidence) cited {
	if evidence.Locator.Lines == nil {
		return cited{hash: evidence.ContentHash}
	}
	return cited{start: evidence.Locator.Lines.Start, end: evidence.Locator.Lines.End, hash: evidence.ContentHash}
}

// call is a module call whose module is a directory of the source.
type call struct {
	name, directory string
	cited           cited
}

// outputRead is a place where an output of a module is read: `module.name.output`, in the value of
// the configuration entity `from`.
type outputRead struct {
	from, module, output string
	cited                cited
}

func (c cited) json() any {
	return []any{float64(c.start), float64(c.end), c.hash}
}

func (f facts) json() any {
	calls := make([]any, len(f.calls))
	for i, entry := range f.calls {
		calls[i] = []any{entry.name, entry.directory, entry.cited.json()}
	}
	declares := make([]any, len(f.declares))
	for i, id := range f.declares {
		declares[i] = id
	}
	reads := make([]any, len(f.reads))
	for i, entry := range f.reads {
		reads[i] = []any{entry.from, entry.module, entry.output, entry.cited.json()}
	}
	variables := make([]any, len(f.variables))
	for i, entry := range f.variables {
		variables[i] = []any{entry.name, entry.sensitive}
	}
	sites := make([]any, len(f.sites))
	for i, entry := range f.sites {
		sites[i] = []any{entry.owner, entry.relationship, entry.targetType, entry.config, entry.fromOwner, entry.cited.json()}
	}
	names := make([]any, len(f.names))
	for i, entry := range f.names {
		names[i] = []any{entry.config, entry.target, entry.targetType, entry.cited.json()}
	}
	sets := make([]any, len(f.sets))
	for i, entry := range f.sets {
		sets[i] = []any{entry[0], entry[1]}
	}
	return jsonx.Object{
		{Key: "calls", Value: calls}, {Key: "declares", Value: declares}, {Key: "reads", Value: reads}, {Key: "variables", Value: variables},
		{Key: "refused", Value: f.refused}, {Key: "sites", Value: sites}, {Key: "names", Value: names}, {Key: "sets", Value: sets},
	}
}

func citedFrom(value any) (cited, bool) {
	list, ok := value.([]any)
	if !ok || len(list) != 3 {
		return cited{}, false
	}
	start, isStart := list[0].(float64)
	end, isEnd := list[1].(float64)
	hash, isHash := list[2].(string)
	return cited{start: int(start), end: int(end), hash: hash}, isStart && isEnd && isHash && start >= 1 && end >= start
}

// factsFrom reads what facts.json wrote. What was kept is input like any other: anything of
// another shape is not used.
func factsFrom(value any) (out facts, ok bool) {
	object, isObject := value.(jsonx.Object)
	if !isObject {
		return facts{}, false
	}
	// Every member this reader writes must be there, as what it writes. What was kept without
	// one says nothing: taken for whole, it would say that a document declares no variable.
	whole := true
	list := func(key string) []any {
		found, _ := object.Get(key)
		entries, isList := found.([]any)
		whole = whole && isList
		return entries
	}
	// An entry is a list that starts with some texts and holds `more` things after them.
	entryOf := func(entry any, count, more int) ([]string, []any, bool) {
		fields, isList := entry.([]any)
		if !isList || len(fields) != count+more {
			return nil, nil, false
		}
		out := make([]string, count)
		for i := range out {
			text, isText := fields[i].(string)
			if !isText {
				return nil, nil, false
			}
			out[i] = text
		}
		return out, fields, true
	}
	for _, entry := range list("calls") {
		fields, raw, valid := entryOf(entry, 2, 1)
		if !valid {
			return facts{}, false
		}
		lines, valid := citedFrom(raw[2])
		if !valid {
			return facts{}, false
		}
		out.calls = append(out.calls, call{name: fields[0], directory: fields[1], cited: lines})
	}
	for _, entry := range list("declares") {
		id, isText := entry.(string)
		if !isText {
			return facts{}, false
		}
		out.declares = append(out.declares, id)
	}
	for _, entry := range list("reads") {
		fields, raw, valid := entryOf(entry, 3, 1)
		if !valid {
			return facts{}, false
		}
		lines, valid := citedFrom(raw[3])
		if !valid {
			return facts{}, false
		}
		out.reads = append(out.reads, outputRead{from: fields[0], module: fields[1], output: fields[2], cited: lines})
	}
	for _, entry := range list("variables") {
		fields, isList := entry.([]any)
		if !isList || len(fields) != 2 {
			return facts{}, false
		}
		name, isText := fields[0].(string)
		sensitive, isFlag := fields[1].(bool)
		if !isText || !isFlag {
			return facts{}, false
		}
		out.variables = append(out.variables, declaredVariable{name: name, sensitive: sensitive})
	}
	for _, entry := range list("sites") {
		fields, raw, valid := entryOf(entry, 4, 2)
		if !valid {
			return facts{}, false
		}
		fromOwner, isFlag := raw[4].(bool)
		lines, isCited := citedFrom(raw[5])
		if !isFlag || !isCited {
			return facts{}, false
		}
		out.sites = append(out.sites, ruleSite{owner: fields[0], relationship: fields[1], targetType: fields[2], config: fields[3], fromOwner: fromOwner, cited: lines})
	}
	for _, entry := range list("names") {
		fields, raw, valid := entryOf(entry, 3, 1)
		if !valid {
			return facts{}, false
		}
		lines, valid := citedFrom(raw[3])
		if !valid {
			return facts{}, false
		}
		out.names = append(out.names, namedTarget{config: fields[0], target: fields[1], targetType: fields[2], cited: lines})
	}
	for _, entry := range list("sets") {
		pair, isList := entry.([]any)
		if !isList || len(pair) != 2 {
			return facts{}, false
		}
		variable, isVariable := pair[0].(string)
		by, isBy := pair[1].(string)
		if !isVariable || !isBy {
			return facts{}, false
		}
		out.sets = append(out.sets, [2]string{variable, by})
	}
	refused, _ := object.Get("refused")
	flag, isFlag := refused.(bool)
	out.refused = flag
	return out, whole && isFlag
}

const linkerID = "terraform-project"

// Why what a variable file sets, or what a call of a module gives a variable of the module, is
// not stated.
const (
	setSensitive       = "a value that is withheld because a variable of that name is declared sensitive."
	setUntold          = "a value that is not repeated here: a Terraform file of this source could not be read, so whether it is sensitive cannot be told."
	setUndeclared      = "a value that is not repeated here: no variable of that name is declared in this source, so whether it is sensitive cannot be told."
	argumentSensitive  = "a value that is withheld because the module declares that variable sensitive."
	argumentUndeclared = "a value that is not repeated here: the module declares no variable of that name, so whether it is sensitive cannot be told."
)

type linker struct{ vocabulary Vocabulary }

// NewLinker returns the pass that does what no single document can: follow module calls from
// one directory into another, and say what a variable file sets.
//
//   - A module call depends on everything its module declares: resources, data sources and
//     the calls it makes in turn.
//   - Configuration that reads `module.name.output` references that output of the module.
//   - What a variable file sets is stated, entry by entry, when a variable of that name is
//     declared in the source and no declaration of that name is sensitive; a variable depends
//     on what the variable file of its directory sets.
//
// A call into a directory that holds no Terraform file of the source gets an `unknown` claim. A
// read of an output the module does not declare is an edge to nothing, which the run drops and
// reports.
//
// And one thing that is worked out and not read:
//
//   - Where a rule of the vocabulary applies to an attribute that names a variable, what the
//     rule means is in the calls. The value is followed through variables, arguments, local
//     values and outputs to the resources it comes to, and each gives the edge of the rule as
//     an inference, citing the line in the module and the line that names the resource. A
//     module is declared once and called several times, so such an edge says what is so in
//     some call, not in every one.
func NewLinker(vocabulary Vocabulary) pipeline.Linker { return linker{vocabulary} }

func (linker) LinkerID() string { return linkerID }

const (
	// How sure an edge is that was worked out by following a value: each step is read from
	// the source, and the module is one declaration for several calls.
	followedConfidence = 0.8
	// A value is followed this many steps, over this many entities, to this many resources.
	maxSteps    = 8
	maxVisited  = 200
	maxFollowed = 20
)

func directoryOf(path string) string { return path[:strings.LastIndexByte(path, '/')+1] }

// How sure an edge is that was read from the name of a variable: nothing in the source says it.
const namedConfidence = 0.5

// The words of the name of a variable that say what kind of value it holds, not what it is for.
var identifierWords = map[string]bool{"id": true, "ids": true, "arn": true, "arns": true, "name": true, "names": true, "sg": true, "sgs": true}

// namedResource is the one resource the documents of a directory declare whose name is what the
// name of a variable says it is for, once the words of the type the rule names and of an
// identifier are taken out: `api_security_group_id` is for `api`. Empty when the ID is not of a
// variable, when no word is left, and when no resource or more than one bears that name.
func namedResource(variable string, site ruleSite, declares []string) string {
	at := strings.LastIndex(variable, "/var.")
	if !strings.HasPrefix(variable, "config:") || at < 0 {
		return ""
	}
	typeWords := map[string]bool{}
	for _, word := range strings.Split(site.targetType, "_") {
		typeWords[word] = true
	}
	var left []string
	for _, word := range strings.Split(strings.ToLower(variable[at+len("/var."):]), "_") {
		if word != "" && !typeWords[word] && !identifierWords[word] {
			left = append(left, word)
		}
	}
	if len(left) == 0 {
		return ""
	}
	name := strings.Join(left, "_")
	found := ""
	for _, declared := range declares {
		if !strings.HasPrefix(declared, "resource:") || declared == site.owner || declared[strings.LastIndexByte(declared, '.')+1:] != name {
			continue
		}
		if found != "" && found != declared {
			return ""
		}
		found = declared
	}
	return found
}

func (l linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	type document struct {
		item  core.SourceItem
		facts facts
	}
	// The documents of each directory of each source, in the order they are listed.
	directories := map[string][]*document{}
	var documents []*document
	var variableFiles []core.SourceItem
	// Sources with a Terraform document whose declarations are not known: one that could not
	// be read, or one in the JSON syntax, which nothing here reads. Such a document may be the
	// one that declares a variable sensitive.
	untold := map[string]bool{}
	// Directories that hold a Terraform file, read or not, by source.
	configured := map[string]bool{}
	for _, item := range input.Items {
		if isVariableFile(item.Locator.Path) {
			variableFiles = append(variableFiles, item)
		}
		if strings.HasSuffix(item.Locator.Path, ".tf.json") {
			untold[item.Locator.SourceID] = true
		}
		if !isConfiguration(item.Locator.Path) {
			continue
		}
		configured[item.Locator.SourceID+"\n"+directoryOf(item.Locator.Path)] = true
		item := item
		kept, readable := input.Facts(item.Locator, func(text core.UntrustedText) any {
			r, ok := read(l.vocabulary, linkerID, item, string(text), nil)
			if !ok {
				return facts{refused: true}.json()
			}
			return r.facts.json()
		})
		if !readable {
			untold[item.Locator.SourceID] = true
			continue
		}
		found, ok := factsFrom(kept)
		if !ok || found.refused {
			untold[item.Locator.SourceID] = true
			continue
		}
		entry := &document{item: item, facts: found}
		documents = append(documents, entry)
		key := item.Locator.SourceID + "\n" + directoryOf(item.Locator.Path)
		directories[key] = append(directories[key], entry)
	}

	var result core.ExtractionResult
	type edge struct {
		kind, from, to string
		evidence       []core.Evidence
	}
	edges := map[string]*edge{}
	var order []string
	join := func(kind, from, to string, evidence core.Evidence) {
		key := kind + "\n" + from + "\n" + to
		known, found := edges[key]
		if !found {
			known = &edge{kind: kind, from: from, to: to}
			edges[key] = known
			order = append(order, key)
		}
		known.evidence = cite(known.evidence, evidence)
	}
	for _, entry := range documents {
		records := pipeline.NewRecordBuilder(linkerID, entry.item, "")
		citing := func(lines cited, summary string) core.Evidence {
			return records.EvidenceAt(&core.Lines{Start: lines.start, End: lines.end}, lines.hash, summary)
		}
		source, directory := entry.item.Locator.SourceID, directoryOf(entry.item.Locator.Path)
		// Where each module called in this directory is read from. A name is that of the first
		// call that bears it, in the order of the documents.
		called := map[string]string{}
		for _, sibling := range directories[source+"\n"+directory] {
			for _, made := range sibling.facts.calls {
				if _, known := called[made.name]; !known {
					called[made.name] = made.directory
				}
			}
		}
		for _, made := range entry.facts.calls {
			id := idIn(directory, "module", "module."+made.name)
			module := directories[source+"\n"+made.directory]
			if len(module) == 0 {
				records.Claim("claim:"+id+"/not-found", []string{id},
					pipeline.SafeText("module."+made.name+" is read from a directory that holds no Terraform file in this source. What it declares is not recorded.", 1000),
					pipeline.Asserted{Status: core.Unknown})
				continue
			}
			evidence := citing(made.cited, pipeline.SafeText("module."+made.name, 300))
			for _, declaring := range module {
				for _, declared := range declaring.facts.declares {
					join("depends_on", id, declared, evidence)
				}
			}
		}
		for _, found := range entry.facts.reads {
			module, local := called[found.module]
			if !local {
				continue
			}
			join("references", found.from, idIn(module, "config", "output."+found.output),
				citing(found.cited, pipeline.SafeText("module."+found.module+"."+found.output, 300)))
		}
		made := records.Result()
		result.Evidence = append(result.Evidence, made.Evidence...)
		result.Claims = append(result.Claims, made.Claims...)
	}

	// What a rule of the vocabulary means where the attribute names a variable: the value is
	// followed to the resources it comes to.
	type naming struct {
		namedTarget
		item core.SourceItem
	}
	follows := map[string][]string{}
	follow := func(from, to string) { follows[from] = append(follows[from], to) }
	stated := map[string]bool{}
	for _, relationship := range input.Records.Relationships {
		stated[relationship.Type+"\n"+relationship.From+"\n"+relationship.To] = true
		if relationship.Type == "references" {
			follow(relationship.From, relationship.To)
		}
	}
	for _, key := range order {
		if found := edges[key]; found.kind == "references" {
			follow(found.from, found.to)
		}
	}
	namedBy := map[string][]naming{}
	for _, entry := range documents {
		for _, set := range entry.facts.sets {
			follow(set[0], set[1])
		}
		for _, named := range entry.facts.names {
			namedBy[named.config] = append(namedBy[named.config], naming{namedTarget: named, item: entry.item})
		}
	}
	type followed struct {
		kind, from, to string
		evidence       []core.Evidence
		confidence     float64
	}
	inferred := map[string]*followed{}
	var inferredOrder []string
	for _, entry := range documents {
		for _, site := range entry.facts.sites {
			// Breadth-first from what the attribute references. What the attribute names itself
			// is read where the attribute is read.
			visited := map[string]bool{site.config: true}
			frontier := follows[site.config]
			found := 0
			reached := false
			for step := 0; step < maxSteps && len(frontier) > 0 && len(visited) < maxVisited && found < maxFollowed; step++ {
				var next []string
				for _, id := range frontier {
					if visited[id] || len(visited) >= maxVisited {
						continue
					}
					visited[id] = true
					for _, named := range namedBy[id] {
						if (site.targetType != "" && site.targetType != named.targetType) || named.target == site.owner || found >= maxFollowed {
							continue
						}
						reached = true
						from, to := named.target, site.owner
						if site.fromOwner {
							from, to = site.owner, named.target
						}
						key := site.relationship + "\n" + from + "\n" + to
						if stated[key] {
							continue
						}
						known, seen := inferred[key]
						if !seen {
							known = &followed{kind: site.relationship, from: from, to: to}
							inferred[key] = known
							inferredOrder = append(inferredOrder, key)
							found++
						}
						at := pipeline.NewRecordBuilder(linkerID, entry.item, "").EvidenceAt(
							&core.Lines{Start: site.cited.start, End: site.cited.end}, site.cited.hash, pipeline.SafeText(site.relationship, 300))
						names := pipeline.NewRecordBuilder(linkerID, named.item, "").EvidenceAt(
							&core.Lines{Start: named.cited.start, End: named.cited.end}, named.cited.hash, pipeline.SafeText(site.relationship, 300))
						known.evidence = cite(cite(known.evidence, at), names)
					}
					next = append(next, follows[id]...)
				}
				frontier = next
			}
			if reached {
				continue
			}
			// Nothing hands the variable a resource: the name of the variable may say which one
			// of its directory it is for (ADR 0091).
			source, directory := entry.item.Locator.SourceID, directoryOf(entry.item.Locator.Path)
			var declares []string
			for _, declaring := range directories[source+"\n"+directory] {
				declares = append(declares, declaring.facts.declares...)
			}
			for _, variable := range follows[site.config] {
				target := namedResource(variable, site, declares)
				if target == "" {
					continue
				}
				from, to := target, site.owner
				if site.fromOwner {
					from, to = site.owner, target
				}
				key := site.relationship + "\n" + from + "\n" + to
				if stated[key] || inferred[key] != nil {
					continue
				}
				inferred[key] = &followed{kind: site.relationship, from: from, to: to, confidence: namedConfidence}
				inferredOrder = append(inferredOrder, key)
				at := pipeline.NewRecordBuilder(linkerID, entry.item, "").EvidenceAt(
					&core.Lines{Start: site.cited.start, End: site.cited.end}, site.cited.hash, pipeline.SafeText(site.relationship, 300))
				inferred[key].evidence = cite(inferred[key].evidence, at)
			}
		}
	}
	sort.SliceStable(inferredOrder, func(i, j int) bool { return jstext.Less(inferredOrder[i], inferredOrder[j]) })
	worked := pipeline.NewRecordBuilder(linkerID, core.SourceItem{}, "")
	for _, key := range inferredOrder {
		found := inferred[key]
		evidence := capped(found.evidence)
		result.Evidence = append(result.Evidence, evidence...)
		confidence := followedConfidence
		if found.confidence != 0 {
			confidence = found.confidence
		}
		worked.Relationship(found.kind, found.from, found.to, pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: confidence})
	}
	result.Relationships = append(result.Relationships, worked.Result().Relationships...)

	// Variable files. Whether a variable is sensitive is said where it is declared, which is
	// another document, so what a variable file sets is stated here and not when it is read on
	// its own. Its text is read again in every run and nothing of it is kept: what was kept
	// would hold the values that are withheld.
	if len(variableFiles) > 0 {
		// By source: the names declared, and whether any declaration of a name is sensitive.
		sensitive := map[string]map[string]bool{}
		for _, entry := range documents {
			source := entry.item.Locator.SourceID
			if sensitive[source] == nil {
				sensitive[source] = map[string]bool{}
			}
			for _, variable := range entry.facts.variables {
				sensitive[source][variable.name] = sensitive[source][variable.name] || variable.sensitive
			}
		}
		existing := make(map[string]bool, len(input.Records.Entities))
		for _, entity := range input.Records.Entities {
			existing[entity.ID] = true
		}
		// The directory whose variables a file sets: its own, or the one above when its own holds
		// no Terraform file of the source (`infra/env/prod.tfvars` sets `infra`; ADR 0060).
		setsIn := func(item core.SourceItem) string {
			own := directoryOf(item.Locator.Path)
			if own == "" || configured[item.Locator.SourceID+"\n"+own] {
				return own
			}
			return directoryOf(strings.TrimSuffix(own, "/"))
		}
		for _, item := range variableFiles {
			text, readable := input.Read(item.Locator)
			if !readable {
				continue
			}
			nodes, ok := parseVariableFile(item.Locator.Path, string(text))
			if !ok {
				continue
			}
			r := &reading{records: pipeline.NewRecordBuilder(linkerID, item, string(text)), path: item.Locator.Path, directory: directoryOf(item.Locator.Path)}
			for _, assignment := range nodes {
				if assignment.IsBlock {
					continue
				}
				declarations := sensitive[item.Locator.SourceID]
				anySensitive, declared := declarations[assignment.Name]
				why := ""
				switch {
				case anySensitive:
					why = setSensitive
				case untold[item.Locator.SourceID]:
					why = setUntold
				case !declared:
					why = setUndeclared
				}
				// An assignment left as a comment is repeated only if it could be stated as one.
				mayState := func(name string) bool {
					anySensitive, declared := declarations[name]
					return declared && !anySensitive && !untold[item.Locator.SourceID] && !secretName.MatchString(name)
				}
				r.assigned(assignment, assignment.Name, why, mayState)
				if variable := idIn(setsIn(item), "config", "var."+assignment.Name); existing[variable] {
					set := r.records.Evidence(linesOf(assignment), pipeline.SafeText(assignment.Name+" in "+r.path, 300))
					join("depends_on", variable, assignmentID(r.path, assignment.Name), set)
				}
			}
			made := r.records.Result()
			result.Evidence = append(result.Evidence, made.Evidence...)
			result.Claims = append(result.Claims, made.Claims...)
		}
	}

	// What a call gives a variable of a module of this source. Whether it may be stated is said
	// where the module declares the variable, which is another document, so it is stated here
	// and not when the call is read on its own. The text of the call is read again in every run
	// and nothing of it is kept: what was kept would hold the values that are withheld (ADR 0099).
	for _, entry := range documents {
		if len(entry.facts.sets) == 0 {
			continue
		}
		text, readable := input.Read(entry.item.Locator)
		if !readable {
			continue
		}
		source := entry.item.Locator.SourceID
		r, ok := read(l.vocabulary, linkerID, entry.item, string(text), func(directory, variable string) string {
			sensitive, declared := false, false
			for _, module := range directories[source+"\n"+directory] {
				for _, declaration := range module.facts.variables {
					if declaration.name == variable {
						sensitive, declared = sensitive || declaration.sensitive, true
					}
				}
			}
			switch {
			case sensitive:
				return argumentSensitive
			case untold[source]:
				return setUntold
			case !declared:
				return argumentUndeclared
			}
			return ""
		})
		if !ok {
			continue
		}
		made := r.records.Result()
		cited := map[string]bool{}
		for _, claim := range made.Claims {
			if r.arguments[claim.ID] {
				result.Claims = append(result.Claims, claim)
				for _, id := range claim.EvidenceIDs {
					cited[id] = true
				}
			}
		}
		for _, evidence := range made.Evidence {
			if cited[evidence.ID] {
				result.Evidence = append(result.Evidence, evidence)
			}
		}
	}

	sort.SliceStable(order, func(i, j int) bool { return jstext.Less(order[i], order[j]) })
	assertion := pipeline.NewRecordBuilder(linkerID, core.SourceItem{}, "")
	for _, key := range order {
		found := edges[key]
		assertion.Relationship(found.kind, found.from, found.to, pipeline.Asserted{Evidence: capped(found.evidence)})
	}
	result.Relationships = append(result.Relationships, assertion.Result().Relationships...)
	return result, nil
}
