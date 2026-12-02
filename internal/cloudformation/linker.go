package cloudformation

import (
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// What a pass over the whole project needs of one document. It holds identifiers, line numbers,
// hashes and the names of exports, which a record quotes, and no other text of the document.
type facts struct {
	// The document is a template.
	template bool
	// The document could not be read, so what it declares is not known.
	refused bool
	// The document is no template and is written as a parameter file is.
	parameterFile bool
	// The parameters the template declares, and whether the value of each is never shown.
	parameters []declaredParameter
	// The resources the template declares.
	declares []string
	// The stacks in the template whose template is a file of the source, and the values they
	// are given that are more than a pointer elsewhere.
	nested []nestedStack
	given  []givenValue
	// Where an output of such a stack is read, what the template exports and what it imports.
	reads   []outputRead
	exports []export
	imports []importRead
	// Where a rule of the vocabulary applies, what each value names, and which value given to
	// a stack sets which parameter of its template: what it takes to follow a value from the
	// property of a rule to a resource.
	sites []ruleSite
	names []namedTarget
	sets  [][2]string
}

type declaredParameter struct {
	name   string
	noEcho bool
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

// nestedStack is a resource that is a stack of its own, made from a template of the source.
type nestedStack struct {
	resource, name, template string
	cited                    cited
}

// givenValue is a value a stack in the template is given for a parameter of its template,
// where the value is more than a pointer elsewhere. Whether it may be repeated is said where
// the parameter is declared, which is another document.
type givenValue struct {
	// The resource that is the stack, its logical ID, and the parameter.
	resource, name, parameter string
	cited                     cited
}

// outputRead is a place where an output of a stack in the template is read, in the value of
// the configuration entity `from`.
type outputRead struct {
	from, stack, output string
	cited               cited
}

// export is an output that is exported, with the name it is exported under as a pattern.
type export struct {
	output, pattern string
	cited           cited
}

// importRead is a place where an export is imported, in the value of the configuration entity
// `from`, which is part of owner. The pattern is empty when the name cannot be told from the
// template.
type importRead struct {
	from, owner, pattern string
	cited                cited
}

// ruleSite is a property to which a rule of the vocabulary applies.
type ruleSite struct {
	owner, relationship string
	fromOwner           bool
	targetType, config  string
	cited               cited
}

// namedTarget is a resource that the value of a configuration entity names.
type namedTarget struct {
	config, target, targetType string
	cited                      cited
}

// ---------------------------------------------------------------------------------------------
// The names of exports
// ---------------------------------------------------------------------------------------------

func collapse(pattern string) string {
	for strings.Contains(pattern, "**") {
		pattern = strings.ReplaceAll(pattern, "**", "*")
	}
	return pattern
}

// exportName returns the name of an export as a pattern: the text of the name, with `*` where
// a part of it is worked out when the stack is made. The second result is false when nothing
// of the name can be told.
func exportName(node Node) (string, bool) {
	pattern := ""
	name, argument, called := intrinsic(node)
	switch {
	case !called && node.Kind == Scalar && !node.Alias && !strings.Contains(node.Value, "*"):
		pattern = node.Value
	case called && name == "Sub":
		text := argument
		if argument.Kind == Sequence && len(argument.Items) > 0 {
			text = argument.Items[0]
		}
		if plain(text) != "" && !strings.Contains(text.Value, "*") {
			pattern = substituted.ReplaceAllString(text.Value, "*")
		}
	case called && name == "Join" && argument.Kind == Sequence && len(argument.Items) == 2 && argument.Items[1].Kind == Sequence:
		delimiter := argument.Items[0]
		if delimiter.Kind != Scalar || delimiter.Tag != "" || strings.Contains(delimiter.Value, "*") {
			break
		}
		parts := make([]string, len(argument.Items[1].Items))
		for i, item := range argument.Items[1].Items {
			parts[i] = "*"
			if item.Kind == Scalar && item.Tag == "" && !item.Alias && !strings.Contains(item.Value, "*") {
				parts[i] = item.Value
			}
		}
		pattern = strings.Join(parts, delimiter.Value)
	}
	pattern = collapse(pattern)
	if strings.Trim(pattern, "*") == "" || len(pattern) > maxValueLength {
		return "", false
	}
	return pattern, true
}

// A name with a part that is worked out is matched only when this much of it is written out.
const minWrittenOfName = 3

// fits reports whether a text is what a pattern with `*` stands for.
func fits(pattern, text string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == text
	}
	if !strings.HasPrefix(text, parts[0]) {
		return false
	}
	text = text[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		at := strings.Index(text, part)
		if at < 0 {
			return false
		}
		text = text[at+len(part):]
	}
	return strings.HasSuffix(text, parts[len(parts)-1])
}

// sameExport says whether a name that is imported and a name that is exported may be one. The
// first result is true when both are written out, so that they are one exactly when they are
// equal. Otherwise they may be one when they are the same but for the parts that are worked
// out, or when the one that is written out fits the other.
func sameExport(imported, exported string) (exact, matches bool) {
	worked := func(pattern string) bool { return strings.Contains(pattern, "*") }
	if !worked(imported) && !worked(exported) {
		return true, imported == exported
	}
	written := func(pattern string) int { return len(strings.ReplaceAll(pattern, "*", "")) }
	if written(imported) < minWrittenOfName || written(exported) < minWrittenOfName {
		return false, false
	}
	switch {
	case imported == exported:
		return false, true
	case !worked(imported):
		return false, fits(exported, imported)
	case !worked(exported):
		return false, fits(imported, exported)
	}
	return false, false
}

// ---------------------------------------------------------------------------------------------
// What is kept
// ---------------------------------------------------------------------------------------------

func (c cited) json() any { return []any{float64(c.start), float64(c.end), c.hash} }

func row(texts []string, more ...any) any {
	out := make([]any, 0, len(texts)+len(more))
	for _, text := range texts {
		out = append(out, text)
	}
	return append(out, more...)
}

func rows[T any](list []T, write func(T) any) []any {
	out := make([]any, len(list))
	for i, entry := range list {
		out[i] = write(entry)
	}
	return out
}

func (f facts) json() any {
	return jsonx.Object{
		{Key: "template", Value: f.template},
		{Key: "refused", Value: f.refused},
		{Key: "parameterFile", Value: f.parameterFile},
		{Key: "parameters", Value: rows(f.parameters, func(e declaredParameter) any { return row([]string{e.name}, e.noEcho) })},
		{Key: "declares", Value: rows(f.declares, func(id string) any { return id })},
		{Key: "nested", Value: rows(f.nested, func(e nestedStack) any { return row([]string{e.resource, e.name, e.template}, e.cited.json()) })},
		{Key: "given", Value: rows(f.given, func(e givenValue) any { return row([]string{e.resource, e.name, e.parameter}, e.cited.json()) })},
		{Key: "reads", Value: rows(f.reads, func(e outputRead) any { return row([]string{e.from, e.stack, e.output}, e.cited.json()) })},
		{Key: "exports", Value: rows(f.exports, func(e export) any { return row([]string{e.output, e.pattern}, e.cited.json()) })},
		{Key: "imports", Value: rows(f.imports, func(e importRead) any { return row([]string{e.from, e.owner, e.pattern}, e.cited.json()) })},
		{Key: "sites", Value: rows(f.sites, func(e ruleSite) any {
			return row([]string{e.owner, e.relationship, e.targetType, e.config}, e.fromOwner, e.cited.json())
		})},
		{Key: "names", Value: rows(f.names, func(e namedTarget) any { return row([]string{e.config, e.target, e.targetType}, e.cited.json()) })},
		{Key: "sets", Value: rows(f.sets, func(e [2]string) any { return row(e[:]) })},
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
	ok = true
	flag := func(key string) bool {
		found, _ := object.Get(key)
		value, isFlag := found.(bool)
		ok = ok && isFlag
		return value
	}
	// The entries under a key: each a list that starts with `texts` texts and holds `more`
	// things after them. Every member this reader writes must be there, as what it writes.
	list := func(key string, texts, more int, read func(texts []string, more []any) bool) {
		found, _ := object.Get(key)
		entries, isList := found.([]any)
		ok = ok && isList
		for _, entry := range entries {
			fields, isRow := entry.([]any)
			if !isRow || len(fields) != texts+more {
				ok = false
				return
			}
			written := make([]string, texts)
			for i := range written {
				text, isText := fields[i].(string)
				ok = ok && isText
				written[i] = text
			}
			ok = ok && read(written, fields[texts:])
		}
	}
	out.template, out.refused, out.parameterFile = flag("template"), flag("refused"), flag("parameterFile")
	list("parameters", 1, 1, func(texts []string, more []any) bool {
		noEcho, isFlag := more[0].(bool)
		out.parameters = append(out.parameters, declaredParameter{name: texts[0], noEcho: noEcho})
		return isFlag
	})
	if found, _ := object.Get("declares"); true {
		ids, isList := found.([]any)
		ok = ok && isList
		for _, id := range ids {
			text, isText := id.(string)
			ok = ok && isText
			out.declares = append(out.declares, text)
		}
	}
	list("nested", 3, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.nested = append(out.nested, nestedStack{resource: texts[0], name: texts[1], template: texts[2], cited: lines})
		return valid
	})
	list("given", 3, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.given = append(out.given, givenValue{resource: texts[0], name: texts[1], parameter: texts[2], cited: lines})
		return valid
	})
	list("reads", 3, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.reads = append(out.reads, outputRead{from: texts[0], stack: texts[1], output: texts[2], cited: lines})
		return valid
	})
	list("exports", 2, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.exports = append(out.exports, export{output: texts[0], pattern: texts[1], cited: lines})
		return valid
	})
	list("imports", 3, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.imports = append(out.imports, importRead{from: texts[0], owner: texts[1], pattern: texts[2], cited: lines})
		return valid
	})
	list("sites", 4, 2, func(texts []string, more []any) bool {
		fromOwner, isFlag := more[0].(bool)
		lines, valid := citedFrom(more[1])
		out.sites = append(out.sites, ruleSite{owner: texts[0], relationship: texts[1], targetType: texts[2], config: texts[3], fromOwner: fromOwner, cited: lines})
		return isFlag && valid
	})
	list("names", 3, 1, func(texts []string, more []any) bool {
		lines, valid := citedFrom(more[0])
		out.names = append(out.names, namedTarget{config: texts[0], target: texts[1], targetType: texts[2], cited: lines})
		return valid
	})
	list("sets", 2, 0, func(texts []string, _ []any) bool {
		out.sets = append(out.sets, [2]string{texts[0], texts[1]})
		return true
	})
	if !ok {
		return facts{}, false
	}
	return out, true
}

// ---------------------------------------------------------------------------------------------
// The pass
// ---------------------------------------------------------------------------------------------

// Options says what the linker may read besides templates.
type Options struct {
	// The sources whose parameter files are read: the files that give a stack its values.
	ParameterSources map[string]bool
}

const linkerID = "cloudformation-project"

type linker struct {
	vocabulary Vocabulary
	options    Options
}

// NewLinker returns the pass that does what no single template can: follow a stack in a stack
// into its template, join what one template imports to what another exports, and say what a
// parameter file sets (parameters.go).
//
//   - A stack in a stack depends on the template it is made from and on every resource that
//     declares. Configuration that reads an output of the stack references that output.
//   - A value the stack is given, when it is more than a pointer elsewhere, is stated only
//     when its template declares the parameter and does not say it is never shown.
//   - Configuration that imports an export references the output that exports under that
//     name, and its template depends on the template of that output. Where a name is written
//     out on both sides that is read; where a part of it is worked out when the stack is made,
//     it is an inference. A name no output or several outputs may bear is recorded as unknown.
//
// And one thing that is worked out and not read:
//
//   - Where a rule of the vocabulary applies to a property that names a parameter or imports
//     an export, what the rule means is in another template. The value is followed through
//     parameters, what a stack is given, outputs and exports to the resources it comes to, and
//     each gives the edge of the rule as an inference, citing the line of the property and the
//     line that names the resource. A template is declared once and may be made into several
//     stacks, so such an edge says what is so in some stack, not in every one.
func NewLinker(vocabulary Vocabulary, options Options) pipeline.Linker {
	return linker{vocabulary, options}
}

func (linker) LinkerID() string { return linkerID }

const (
	// How sure an edge is that was worked out by following a value: each step is read from
	// the source, and a template is one declaration for several stacks.
	followedConfidence = 0.8
	// How sure it is that an import means an export when a part of either name is worked out
	// when the stack is made.
	patternConfidence = 0.6
	// A value is followed this many steps, over this many entities, to this many resources.
	maxSteps    = 8
	maxVisited  = 200
	maxFollowed = 20
)

// edge is an edge the linker adds. confidence is zero for one that is read, and otherwise how
// sure one is that was worked out.
type edge struct {
	kind, from, to string
	confidence     float64
	evidence       []core.Evidence
}

type edges struct {
	found map[string]*edge
	order []string
}

// join adds an edge, or the lines it rests on to one that is known. An edge that is read once
// is read, however often it is also worked out.
func (e *edges) join(kind, from, to string, confidence float64, evidence ...core.Evidence) {
	if e.found == nil {
		e.found = map[string]*edge{}
	}
	key := kind + "\n" + from + "\n" + to
	known, seen := e.found[key]
	if !seen {
		known = &edge{kind: kind, from: from, to: to, confidence: confidence}
		e.found[key] = known
		e.order = append(e.order, key)
	} else if confidence == 0 || (known.confidence != 0 && confidence > known.confidence) {
		known.confidence = confidence
	}
	for _, record := range evidence {
		known.evidence = cite(known.evidence, record)
	}
}

type document struct {
	item  core.SourceItem
	facts facts
}

func (d *document) citing(lines cited, summary string) core.Evidence {
	return pipeline.NewRecordBuilder(linkerID, d.item, "").EvidenceAt(&core.Lines{Start: lines.start, End: lines.end}, lines.hash, pipeline.SafeText(summary, 300))
}

func (l linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	// The templates of each source by their path, and all of them in the order listed.
	templates := map[string]*document{}
	var documents []*document
	// Sources with a document that may be a template and could not be read. Such a document
	// may be the one that says a parameter is never shown.
	untold := map[string]bool{}
	// The parameter files of the sources that were told to read them.
	var parameterFiles []core.SourceItem
	for _, item := range input.Items {
		if isSamConfiguration(item) && l.options.ParameterSources[item.Locator.SourceID] {
			parameterFiles = append(parameterFiles, item)
		}
		if !mayBeTemplate(item) {
			continue
		}
		item := item
		kept, readable := input.Facts(item.Locator, func(text core.UntrustedText) any {
			r, ok := readTemplate(l.vocabulary, linkerID, item, string(text))
			if !ok {
				return facts{refused: true}.json()
			}
			return r.facts.json()
		})
		found, ok := factsFrom(kept)
		if !readable || !ok || found.refused {
			untold[item.Locator.SourceID] = true
			continue
		}
		if !found.template {
			if found.parameterFile && l.options.ParameterSources[item.Locator.SourceID] {
				parameterFiles = append(parameterFiles, item)
			}
			continue
		}
		entry := &document{item: item, facts: found}
		documents = append(documents, entry)
		templates[item.Locator.SourceID+"\n"+item.Locator.Path] = entry
	}

	var result core.ExtractionResult
	var joined edges
	unknown := func(records *pipeline.RecordBuilder, id string, subjects []string, statement string) {
		records.Claim(id, subjects, pipeline.SafeText(statement, 1000), pipeline.Asserted{Status: core.Unknown})
	}

	// Stacks in stacks.
	for _, entry := range documents {
		records := pipeline.NewRecordBuilder(linkerID, entry.item, "")
		source := entry.item.Locator.SourceID
		madeFrom := map[string]*document{}
		for _, stack := range entry.facts.nested {
			template := templates[source+"\n"+stack.template]
			if template == nil {
				unknown(records, "claim:"+stack.resource+"/not-found", []string{stack.resource},
					stack.name+" is made from "+stack.template+", which is no template that was read in this source. What it declares is not recorded.")
				continue
			}
			madeFrom[stack.resource] = template
			evidence := entry.citing(stack.cited, stack.name)
			joined.join("depends_on", stack.resource, stackID(template.item.Locator.Path), 0, evidence)
			for _, declared := range template.facts.declares {
				joined.join("depends_on", stack.resource, declared, 0, evidence)
			}
		}
		for _, read := range entry.facts.reads {
			if template := madeFrom[read.stack]; template != nil {
				joined.join("references", read.from, idOf(template.item.Locator.Path, "config", "Outputs."+read.output), 0,
					entry.citing(read.cited, "Outputs."+read.output))
			}
		}
		l.given(input, entry, madeFrom, untold[source], records)
		made := records.Result()
		result.Evidence = append(result.Evidence, made.Evidence...)
		result.Claims = append(result.Claims, made.Claims...)
	}

	// Exports and imports. The name of an export is one for an account and a region, so an
	// import is looked for among the templates of every source.
	type exported struct {
		export
		by *document
	}
	var exports []exported
	for _, entry := range documents {
		for _, found := range entry.facts.exports {
			exports = append(exports, exported{found, entry})
		}
	}
	for _, entry := range documents {
		records := pipeline.NewRecordBuilder(linkerID, entry.item, "")
		position := map[string]int{}
		for _, found := range entry.facts.imports {
			position[found.from]++
			id := "claim:" + found.from + "/import"
			if position[found.from] > 1 {
				id += "@" + strconv.Itoa(position[found.from])
			}
			subjects := []string{found.from}
			if found.owner != found.from {
				subjects = append(subjects, found.owner)
			}
			if found.pattern == "" {
				unknown(records, id, subjects, "What is imported here is not worked out: the name of the export is put together when the stack is made.")
				continue
			}
			var candidates []exported
			exact := false
			for _, candidate := range exports {
				if isExact, matches := sameExport(found.pattern, candidate.pattern); matches {
					candidates, exact = append(candidates, candidate), isExact
				}
			}
			switch len(candidates) {
			case 0:
				unknown(records, id, subjects, "An export named "+found.pattern+" is imported here, and no template that was read exports under that name. It may be exported by a stack whose template is not in a source.")
			case 1:
				confidence := patternConfidence
				if exact {
					confidence = 0
				}
				by := candidates[0]
				evidence := []core.Evidence{entry.citing(found.cited, "import of "+found.pattern)}
				if !exact {
					evidence = append(evidence, by.by.citing(by.cited, "export as "+by.pattern))
				}
				joined.join("references", found.from, by.output, confidence, evidence...)
				if from, to := stackID(entry.item.Locator.Path), stackID(by.by.item.Locator.Path); from != to {
					joined.join("depends_on", from, to, confidence, evidence[0])
				}
			default:
				unknown(records, id, subjects, "An export named "+found.pattern+" is imported here, and "+strconv.Itoa(len(candidates))+" outputs that were read may be exported under that name; which one is meant is not recorded.")
			}
		}
		result.Claims = append(result.Claims, records.Result().Claims...)
	}

	l.parameters(input, documents, templates, parameterFiles, untold, &joined, &result)
	l.follow(input, documents, &joined)

	sort.SliceStable(joined.order, func(i, j int) bool { return jstext.Less(joined.order[i], joined.order[j]) })
	assertion := pipeline.NewRecordBuilder(linkerID, core.SourceItem{}, "")
	for _, key := range joined.order {
		found := joined.found[key]
		asserted := pipeline.Asserted{Evidence: capped(found.evidence)}
		if found.confidence != 0 {
			asserted.Status, asserted.Confidence = core.Inference, found.confidence
		}
		result.Evidence = append(result.Evidence, asserted.Evidence...)
		assertion.Relationship(found.kind, found.from, found.to, asserted)
	}
	result.Relationships = append(result.Relationships, assertion.Result().Relationships...)
	return result, nil
}

const (
	givenNoEcho     = "a value that is withheld because the template of the stack declares that parameter NoEcho."
	givenUndeclared = "a value that is not repeated here: the template of the stack declares no parameter of that name, so whether it may be shown cannot be told."
	givenUntold     = "a value that is not repeated here: a document of this source that may be a template could not be read, so whether it may be shown cannot be told."
	givenElsewhere  = "a value that is not repeated here: whether it may be shown is said by the template of the stack, which is another document."
)

// given states the values a stack in a template is given, where they are more than a pointer
// elsewhere. Whether such a value may be repeated is said where the parameter is declared, in
// the template of the stack, so the extractor does not state it. The text of the template that
// gives it is read again in every run and nothing of it is kept: what was kept would hold the
// values that are withheld.
func (l linker) given(input pipeline.LinkInput, entry *document, madeFrom map[string]*document, untold bool, records *pipeline.RecordBuilder) {
	var root Node
	read := false
	for _, value := range entry.facts.given {
		template := madeFrom[value.resource]
		if template == nil {
			// The template of the stack was not read: what the extractor said stands.
			continue
		}
		config := idOf(entry.item.Locator.Path, "config", value.name+"/Properties.Parameters."+value.parameter)
		said := "Parameters." + value.parameter + " of " + value.name
		declared, noEcho := false, false
		for _, parameter := range template.facts.parameters {
			if parameter.name == value.parameter {
				declared, noEcho = true, noEcho || parameter.noEcho
			}
		}
		statement := ""
		switch {
		case noEcho:
			statement = said + " is set to " + givenNoEcho
		case untold:
			statement = said + " is set to " + givenUntold
		case !declared:
			statement = said + " is set to " + givenUndeclared
		default:
			if !read {
				read = true
				if text, readable := input.Read(entry.item.Locator); readable {
					root, _ = ParseYAML(string(text))
				}
			}
			resources, _ := root.Get("Resources")
			resource, _ := resources.Get(value.name)
			properties, _ := resource.Get("Properties")
			parameters, _ := properties.Get("Parameters")
			node, found := parameters.Get(value.parameter)
			if !found {
				// The document is not what it was when it was listed: nothing is said of it.
				continue
			}
			stated, withheld := statedValue(node, "Parameters."+value.parameter)
			statement = isValue(said, stated, withheld)
		}
		evidence := records.EvidenceAt(&core.Lines{Start: value.cited.start, End: value.cited.end}, value.cited.hash, pipeline.SafeText(said, 300))
		records.Claim("claim:"+config+"/given", []string{config}, pipeline.SafeText(statement, 1000), pipeline.Asserted{Evidence: []core.Evidence{evidence}})
	}
}

// follow works out what a rule of the vocabulary means where the property names a parameter
// or imports an export: the value is followed to the resources it comes to.
func (l linker) follow(input pipeline.LinkInput, documents []*document, joined *edges) {
	type step struct {
		to         string
		confidence float64
	}
	follows := map[string][]step{}
	stated := map[string]bool{}
	for _, relationship := range input.Records.Relationships {
		stated[relationship.Type+"\n"+relationship.From+"\n"+relationship.To] = true
		if relationship.Type == "references" {
			follows[relationship.From] = append(follows[relationship.From], step{relationship.To, 1})
		}
	}
	for _, key := range joined.order {
		if found := joined.found[key]; found.kind == "references" {
			confidence := found.confidence
			if confidence == 0 {
				confidence = 1
			}
			follows[found.from] = append(follows[found.from], step{found.to, confidence})
		}
	}
	type naming struct {
		namedTarget
		by *document
	}
	namedBy := map[string][]naming{}
	for _, entry := range documents {
		for _, set := range entry.facts.sets {
			follows[set[0]] = append(follows[set[0]], step{set[1], 1})
		}
		for _, named := range entry.facts.names {
			namedBy[named.config] = append(namedBy[named.config], naming{named, entry})
		}
	}
	for _, entry := range documents {
		for _, site := range entry.facts.sites {
			// Breadth-first from what the property references. What the property names itself
			// is read where the property is read.
			visited := map[string]bool{site.config: true}
			frontier := follows[site.config]
			found := 0
			for depth := 0; depth < maxSteps && len(frontier) > 0 && len(visited) < maxVisited && found < maxFollowed; depth++ {
				var next []step
				for _, at := range frontier {
					if visited[at.to] || len(visited) >= maxVisited {
						continue
					}
					visited[at.to] = true
					for _, named := range namedBy[at.to] {
						if (site.targetType != "" && site.targetType != named.targetType) || named.target == site.owner || found >= maxFollowed {
							continue
						}
						from, to := named.target, site.owner
						if site.fromOwner {
							from, to = site.owner, named.target
						}
						if stated[site.relationship+"\n"+from+"\n"+to] {
							continue
						}
						found++
						joined.join(site.relationship, from, to, min(followedConfidence, at.confidence),
							entry.citing(site.cited, site.relationship), named.by.citing(named.cited, site.relationship))
					}
					for _, further := range follows[at.to] {
						next = append(next, step{further.to, min(at.confidence, further.confidence)})
					}
				}
				frontier = next
			}
		}
	}
}
