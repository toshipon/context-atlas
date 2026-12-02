package cloudformation

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// Vocabulary is what a domain adds to the reading of templates, which is otherwise generic.
type Vocabulary struct {
	// The entity type for a resource type such as `AWS::RDS::DBInstance`. A resource of a type
	// that is not listed is a `resource`.
	EntityTypes map[string]string
	// Properties whose reference means more than "depends on".
	EdgeRules []EdgeRule
	// Resources that exist to join two others.
	JoinRules []JoinRule
}

// EdgeRule says: when a resource of OwnerType names a resource in Property, the two are
// related by Relationship, in addition to the dependency.
type EdgeRule struct {
	OwnerType string
	// The path of the property inside `Properties`, without the positions of a list.
	Property string
	// The type of what is named. Empty for a rule that holds whatever is named.
	TargetType   string
	Relationship string
	// The edge goes from what is named to the owner, as a security group is attached to the
	// instance that names it. With FromOwner it goes from the owner to what is named.
	FromOwner bool
}

// JoinRule says: a resource of OwnerType exists to join what it names in FromProperty to what
// it names in ToProperty, and those two are related by Relationship. The resource itself
// stays what it is, with its two dependencies.
type JoinRule struct {
	OwnerType    string
	FromProperty string
	ToProperty   string
	Relationship string
}

func (v Vocabulary) entityTypeFor(resourceType string) string {
	if entityType, known := v.EntityTypes[resourceType]; known {
		return entityType
	}
	return "resource"
}

const extractorID = "cloudformation"

// What a template may give as the type of a resource: `AWS::RDS::DBInstance`, `Custom::Thing`.
var resourceTypeName = regexp.MustCompile(`^[A-Za-z0-9]+(?:::[A-Za-z0-9]+){1,2}$`)

// ResourceTypeOf says what the template calls the type of the resource an entity of this
// reading stands for: `AWS::RDS::DBInstance`. It is "" for any other entity, and for a resource
// whose type the template does not state. The type is where the description of the resource
// begins, which this reading always writes.
func ResourceTypeOf(entity *core.Entity) string {
	if entity.AssertedBy.ID != extractorID || !strings.HasPrefix(entity.ID, "resource:") {
		return ""
	}
	resourceType, _, stated := strings.Cut(entity.Description, " resource declared in ")
	if !stated || !resourceTypeName.MatchString(resourceType) {
		return ""
	}
	return resourceType
}

var (
	// `${Name}` and `${Name.Attribute}` in the text of a substitution. `${!Name}` is the text
	// `${Name}` and names nothing.
	substituted = regexp.MustCompile(`\$\{([^}!][^}]*)\}`)
	// A scalar that can stand in a rendered value without quotes.
	plainSafe = regexp.MustCompile(`^[\w./:@+-]+$`)
	position  = regexp.MustCompile(`^\d+$`)
	// Where a template is read from when it is not a file next to this one.
	scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

	// The rule by which a name suggests a secret: that of the reading of Terraform, by the words
	// of the pipeline, which match the words as they are written in a template too: `PrivateKey`,
	// `ApiKey`. Whether a comment reads as if it gave one is pipeline.ReadsAsSecret.
	secretName = pipeline.SecretWord
)

const (
	maxEvidencePerEdge = 5
	withheldForName    = "a value that is withheld because its name suggests a secret."
	withheldForMention = "a value that is withheld because it mentions a secret-like name."
	noEchoDefaultText  = " has a default, withheld because the parameter is declared NoEcho."
	// A value is repeated up to this many characters. A longer one is located.
	maxValueLength = 200
	// A comment is repeated up to this many characters. The lines it stands on are cited.
	maxCommentLength = 400
	// What someone wrote next to something may no longer be so.
	commentConfidence  = 0.5
	commentNotRepeated = " is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source."
	// Properties are read entry by entry this deep. Below that a value is one value.
	maxLeafDepth = 16

	stackResource       = "AWS::CloudFormation::Stack"
	applicationResource = "AWS::Serverless::Application"
)

type extractor struct{ vocabulary Vocabulary }

// NewExtractor returns an extractor for CloudFormation templates, written in YAML or in JSON,
// read deterministically. A file is a template when its top level holds `Resources` and a
// format version, a transform, or a resource with a type.
//
//   - The template becomes a component. Each parameter, mapping, condition and output becomes
//     a configuration entity that is part of it; each resource a resource that is part of it.
//   - Each value of a resource (a property, however deep, and what the resource says about its
//     deletion, its replacement, its condition and what it depends on) becomes a configuration
//     entity that is part of the resource and cites its own lines.
//   - What names a parameter, a mapping or a condition references it. What names a resource
//     depends on it: the resource the name stands in, or the output itself.
//
// Logical IDs are unique within a template, so IDs carry the path of the file. A reference to
// something the template does not declare is an edge to nothing, which the pipeline drops and
// reports; in a template with a transform it is recorded as unknown, because a transform makes
// resources the template does not name.
func NewExtractor(vocabulary Vocabulary) core.Extractor { return extractor{vocabulary} }

func (extractor) ExtractorID() string { return extractorID }

func (extractor) AppliesTo(item core.SourceItem) bool { return mayBeTemplate(item) }

// mayBeTemplate reports whether an item is a file that a template may be written in. Whether
// it is one is told by what it holds.
func mayBeTemplate(item core.SourceItem) bool {
	if item.MediaType != "" {
		return false
	}
	path := item.Locator.Path
	return strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".json") || strings.HasSuffix(path, ".template")
}

func (e extractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	r, ok := readTemplate(e.vocabulary, extractorID, item, string(untrusted))
	if !ok {
		return core.ExtractionResult{}, errors.New("the document nests too deeply to be read")
	}
	return r.records.Result(), nil
}

// isTemplate reports whether the top level of a document is that of a template.
func isTemplate(root Node) bool {
	resources, found := root.Get("Resources")
	if root.Kind != Mapping || !found || resources.Kind != Mapping {
		return false
	}
	if _, versioned := root.Get("AWSTemplateFormatVersion"); versioned {
		return true
	}
	if _, transformed := root.Get("Transform"); transformed {
		return true
	}
	for _, entry := range resources.Entries {
		if declared, typed := entry.Value.Get("Type"); typed && declared.Kind == Scalar && strings.Contains(declared.Value, "::") {
			return true
		}
	}
	return false
}

// reading is one document being read: where it is, what it declares, the records made of it so
// far, and what a pass over the whole project needs of it.
type reading struct {
	vocabulary Vocabulary
	records    *pipeline.RecordBuilder
	path       string
	// The ID of the template.
	stack string
	// The names the template declares, and the type of each resource.
	parameters, conditions, mappings map[string]bool
	resources                        map[string]string
	// The template has a transform, which may make resources it does not name.
	transformed bool
	// Names said to be undeclared, by the entity it was said about.
	undeclared map[string]bool
	facts      facts
}

func idOf(path, kind, key string) string { return kind + ":" + pipeline.RecordKey(path+"/"+key) }

func stackID(path string) string { return "stack:" + pipeline.RecordKey(path) }

func (r *reading) id(kind, key string) string { return idOf(r.path, kind, key) }

func stated(evidence core.Evidence) pipeline.Asserted {
	return pipeline.Asserted{Evidence: []core.Evidence{evidence}}
}

func cite(list []core.Evidence, evidence core.Evidence) []core.Evidence {
	for _, known := range list {
		if known.ID == evidence.ID {
			return list
		}
	}
	return append(list, evidence)
}

func capped(list []core.Evidence) []core.Evidence {
	if len(list) > maxEvidencePerEdge {
		return list[:maxEvidencePerEdge]
	}
	return list
}

// part is something a mapping or a sequence holds: where it starts, the comments that stand
// with it, and its value.
type part struct {
	line     int
	comments []Comment
	value    Node
}

func partOf(entry Entry) part { return part{entry.Line, entry.Comments, entry.Value} }

func (p part) lines() *core.Lines {
	return &core.Lines{Start: p.line, End: max(p.value.EndLine, p.line)}
}

// readTemplate works one document through. It returns false for a document the reader
// refuses. A document that is no template is read to nothing.
func readTemplate(vocabulary Vocabulary, asserter string, item core.SourceItem, content string) (*reading, bool) {
	r := &reading{
		vocabulary: vocabulary,
		records:    pipeline.NewRecordBuilder(asserter, item, content),
		path:       item.Locator.Path,
		stack:      stackID(item.Locator.Path),
		parameters: map[string]bool{}, conditions: map[string]bool{}, mappings: map[string]bool{},
		resources: map[string]string{}, undeclared: map[string]bool{},
	}
	root, ok := ParseYAML(content)
	if !ok {
		return nil, false
	}
	if !isTemplate(root) {
		_, r.facts.parameterFile = assignmentsOf(root)
		return r, true
	}
	r.facts.template = true
	section := func(name string) []Entry {
		found, _ := root.Get(name)
		if found.Kind != Mapping || found.Tag != "" {
			return nil
		}
		return found.Entries
	}
	for _, entry := range section("Parameters") {
		r.parameters[entry.Key] = true
	}
	for _, entry := range section("Conditions") {
		r.conditions[entry.Key] = true
	}
	for _, entry := range section("Mappings") {
		r.mappings[entry.Key] = true
	}
	for _, entry := range section("Resources") {
		declared, _ := entry.Value.Get("Type")
		r.resources[entry.Key] = declared.Value
	}
	_, r.transformed = root.Get("Transform")

	// The template itself, at the line that makes it one.
	var evidence core.Evidence
	for _, entry := range root.Entries {
		if entry.Key == "AWSTemplateFormatVersion" || entry.Key == "Transform" {
			evidence = r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(r.path, 300))
			break
		}
		if entry.Key == "Resources" {
			evidence = r.records.Evidence(&core.Lines{Start: entry.Line, End: entry.Line}, pipeline.SafeText(r.path, 300))
		}
	}
	description, _ := root.Get("Description")
	r.records.Entity(r.stack, "component", pipeline.SafeText(r.path, 200),
		pipeline.SafeText(plain(description), 500, "CloudFormation template "+pipeline.SafeText(r.path, 300)+"."), "", stated(evidence))
	for _, entry := range root.Entries {
		if entry.Key != "Globals" {
			r.remark(r.stack, entry.Key, entry.Key+" of "+r.path, entry.Comments, secretName.MatchString(entry.Key))
		}
		if entry.Key == "Transform" {
			if written, withheld := statedValue(entry.Value, "Transform"); !withheld {
				r.records.Claim("claim:"+r.stack+"/transform", []string{r.stack},
					pipeline.SafeText(r.path+" is transformed by "+written+": what is deployed holds more than the template declares.", 1000),
					stated(r.records.Evidence(partOf(entry).lines(), pipeline.SafeText("Transform of "+r.path, 300))))
			}
		}
		if entry.Key == "Globals" && entry.Value.Kind == Mapping {
			// What holds for every resource of a kind, in a template with the serverless
			// transform. Each value is configuration of the template.
			w := &whole{
				id: r.stack, owner: r.stack, evidence: evidence, perLeaf: true,
				key: func(path string) string { return path }, name: func(path string) string { return path }, said: func(path string) string { return path },
			}
			r.walk(w, partOf(entry), "Globals", 0)
		}
	}
	for _, entry := range section("Parameters") {
		r.parameter(entry)
	}
	for _, entry := range section("Mappings") {
		r.mapping(entry)
	}
	for _, entry := range section("Conditions") {
		r.condition(entry)
	}
	for _, entry := range section("Resources") {
		r.resource(entry)
	}
	for _, entry := range section("Outputs") {
		r.output(entry)
	}
	return r, true
}

// plain returns the text of a node that is a scalar without a tag.
func plain(node Node) string {
	if node.Kind != Scalar || node.Tag != "" || node.Alias {
		return ""
	}
	return node.Value
}

// ---------------------------------------------------------------------------------------------
// Values: how one is written down, and what it names
// ---------------------------------------------------------------------------------------------

// intrinsic says whether a node is a call of a function of the template language, in its short
// form (`!Ref X`) or its long one (`{"Ref": "X"}`, `{"Fn::GetAtt": [...]}`), and returns the
// name of the function and what it is given.
func intrinsic(node Node) (string, Node, bool) {
	if node.Tag != "" {
		argument := node
		argument.Tag = ""
		return node.Tag, argument, true
	}
	if node.Kind == Mapping && len(node.Entries) == 1 {
		if key := node.Entries[0].Key; key == "Ref" {
			return key, node.Entries[0].Value, true
		} else if strings.HasPrefix(key, "Fn::") && len(key) > 4 {
			return key[4:], node.Entries[0].Value, true
		}
	}
	return "", Node{}, false
}

// render writes a value on one line, with every function in its short form, whichever form it
// was written in. A scalar that is the whole value is written without quotes.
func render(node Node) string {
	if node.Kind == Scalar && node.Tag == "" {
		return node.Value
	}
	return rendered(node, 0)
}

func rendered(node Node, depth int) string {
	if depth > maxDepth {
		return "..."
	}
	if name, argument, called := intrinsic(node); called {
		if name == "GetAtt" && argument.Kind == Sequence && len(argument.Items) == 2 && plain(argument.Items[0]) != "" && plain(argument.Items[1]) != "" {
			return "!GetAtt " + argument.Items[0].Value + "." + argument.Items[1].Value
		}
		return "!" + name + " " + rendered(argument, depth+1)
	}
	switch node.Kind {
	case Mapping:
		parts := make([]string, len(node.Entries))
		for i, entry := range node.Entries {
			parts[i] = entry.Key + ": " + rendered(entry.Value, depth+1)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case Sequence:
		parts := make([]string, len(node.Items))
		for i, item := range node.Items {
			parts[i] = rendered(item, depth+1)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	if plainSafe.MatchString(node.Value) {
		return node.Value
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(node.Value) + `"`
}

// pointsElsewhere reports whether a value only points at something: a parameter, a resource,
// an attribute, an export, an entry of a mapping. Such a value cannot itself be a secret.
func pointsElsewhere(node Node, depth int) bool {
	name, argument, called := intrinsic(node)
	if !called || depth > maxDepth {
		return false
	}
	switch name {
	case "ImportValue":
		// What it is given is the name of an export, when it is nothing but a name.
		return nameOnly(argument, depth+1)
	case "Ref", "GetAtt", "FindInMap", "Condition":
	default:
		return false
	}
	if argument.Kind == Scalar {
		return true
	}
	for _, item := range argument.Items {
		if plain(item) == "" && !pointsElsewhere(item, depth+1) {
			return false
		}
	}
	return argument.Kind == Sequence
}

// nameOnly reports whether a value is a name and nothing else: text that is written out, a
// pointer elsewhere, or the two put together by a substitution without values of its own or
// by a join. A substitution that is given values can hold anything, so it is no name.
func nameOnly(node Node, depth int) bool {
	if depth > maxDepth || node.Block || node.Alias {
		return false
	}
	name, argument, called := intrinsic(node)
	if !called {
		return node.Kind == Scalar
	}
	switch name {
	case "Sub":
		return argument.Kind == Scalar && argument.Tag == "" && !argument.Block
	case "Join":
		if argument.Kind != Sequence || len(argument.Items) != 2 || plain(argument.Items[0]) == "" || argument.Items[1].Kind != Sequence || argument.Items[1].Tag != "" {
			return false
		}
		for _, item := range argument.Items[1].Items {
			if !nameOnly(item, depth+1) {
				return false
			}
		}
		return true
	}
	return pointsElsewhere(node, depth+1)
}

func locatedOnly(node Node, line int) string {
	return "a value that spans lines " + strconv.Itoa(line) + "-" + strconv.Itoa(max(node.EndLine, line)) + ". It is not copied here; read the source."
}

// statedValue says how a value is stated. The index holds pointers, not content, so only a
// short value is repeated. A value written as a block, or a long one (a policy, a script), is
// described by its location; a value that may be a secret is described as withheld. Either way
// the evidence still points at the lines, for a reader who is allowed to read them. The second
// result is true when the value is not repeated. name is the name the value stands under.
func statedValue(node Node, name string) (string, bool) {
	written := render(node)
	if node.Block || len([]rune(written)) > maxValueLength {
		return locatedOnly(node, node.Line), true
	}
	if !pointsElsewhere(node, 0) {
		if secretName.MatchString(name) {
			return withheldForName, true
		}
		if secretName.MatchString(written) {
			return withheldForMention, true
		}
	}
	return pipeline.SafeText(written, 300), false
}

// maySayASecret reports whether what stands under a name may be a secret: the name suggests
// one, or the value mentions one and is more than a pointer elsewhere.
func maySayASecret(name string, node Node) bool {
	if secretName.MatchString(name) {
		return true
	}
	return !pointsElsewhere(node, 0) && secretName.MatchString(render(node))
}

func isValue(name, value string, withheld bool) string {
	if withheld {
		return name + " is set to " + value
	}
	return name + " is " + value + "."
}

// named is what a value names, each thing once, in the order it appears.
type named struct {
	parameters, conditions, mappings []string
	// The logical ID of a resource, and the attribute that is read of it; empty when the
	// resource is named as a whole.
	resources [][2]string
	// Names the template declares nothing under.
	undeclared []string
	// What is imported: the value `ImportValue` is given, which says the name of an export.
	imports []Node
	seen    map[string]bool
}

func (n *named) once(kind string, parts ...string) bool {
	if n.seen == nil {
		n.seen = map[string]bool{}
	}
	key := kind + "\n" + strings.Join(parts, "\n")
	if n.seen[key] {
		return false
	}
	n.seen[key] = true
	return true
}

// name records what a name stands for, where a parameter or a resource may be named. An
// attribute is read only of a resource.
func (r *reading) name(found *named, written, attribute string, locals map[string]bool) {
	written = strings.TrimSpace(written)
	// What the service provides (`AWS::Region`, `AWS::NoValue`) and what a substitution was
	// given under a name of its own are declared by no template.
	if written == "" || strings.HasPrefix(written, "AWS::") || locals[written] {
		return
	}
	_, isResource := r.resources[written]
	switch {
	case r.parameters[written] && attribute == "":
		if found.once("parameter", written) {
			found.parameters = append(found.parameters, written)
		}
	case isResource:
		if found.once("resource", written, attribute) {
			found.resources = append(found.resources, [2]string{written, attribute})
		}
	default:
		if found.once("undeclared", written) {
			found.undeclared = append(found.undeclared, written)
		}
	}
}

// collect finds what a value names. conditional is true where a mapping with the one key
// `Condition` names a condition: among the conditions, and in what the functions over
// conditions are given.
func (r *reading) collect(node Node, found *named, conditional bool, depth int) {
	if depth > maxDepth {
		return
	}
	name, argument, called := intrinsic(node)
	if !called {
		if conditional && node.Kind == Mapping && len(node.Entries) == 1 && node.Entries[0].Key == "Condition" && plain(node.Entries[0].Value) != "" {
			name, argument, called = "Condition", node.Entries[0].Value, true
		}
	}
	if !called {
		for _, entry := range node.Entries {
			r.collect(entry.Value, found, conditional, depth+1)
		}
		for _, item := range node.Items {
			r.collect(item, found, conditional, depth+1)
		}
		return
	}
	each := func(nodes []Node, conditional bool) {
		for _, item := range nodes {
			r.collect(item, found, conditional, depth+1)
		}
	}
	switch name {
	case "Ref":
		if argument.Kind == Scalar {
			r.name(found, argument.Value, "", nil)
		}
	case "GetAtt":
		switch {
		case argument.Kind == Scalar:
			logical, attribute, _ := strings.Cut(argument.Value, ".")
			r.resourceNamed(found, logical, attribute)
		case argument.Kind == Sequence && len(argument.Items) > 0 && argument.Items[0].Kind == Scalar:
			attribute := ""
			if len(argument.Items) > 1 {
				attribute = plain(argument.Items[1])
			}
			r.resourceNamed(found, argument.Items[0].Value, attribute)
			each(argument.Items[1:], false)
		}
	case "Sub":
		text, locals := argument, map[string]bool{}
		if argument.Kind == Sequence && len(argument.Items) > 0 {
			text = argument.Items[0]
			if len(argument.Items) > 1 {
				for _, entry := range argument.Items[1].Entries {
					locals[entry.Key] = true
				}
				each(argument.Items[1:], false)
			}
		}
		if text.Kind != Scalar {
			r.collect(text, found, false, depth+1)
			return
		}
		for _, match := range substituted.FindAllStringSubmatch(text.Value, -1) {
			logical, attribute, _ := strings.Cut(strings.TrimSpace(match[1]), ".")
			r.name(found, logical, attribute, locals)
		}
	case "If":
		if argument.Kind == Sequence && len(argument.Items) > 0 {
			r.conditionNamed(found, plain(argument.Items[0]))
			each(argument.Items[1:], false)
		}
	case "Condition":
		r.conditionNamed(found, plain(argument))
	case "And", "Or", "Not", "Equals":
		each(argument.Items, true)
	case "FindInMap":
		if argument.Kind == Sequence && len(argument.Items) > 0 {
			if mapping := plain(argument.Items[0]); mapping != "" && found.once("mapping", mapping) {
				found.mappings = append(found.mappings, mapping)
			}
			each(argument.Items[1:], false)
		}
	case "ImportValue":
		found.imports = append(found.imports, argument)
		r.collect(argument, found, false, depth+1)
	default:
		r.collect(argument, found, false, depth+1)
	}
}

func (r *reading) conditionNamed(found *named, name string) {
	if name != "" && found.once("condition", name) {
		found.conditions = append(found.conditions, name)
	}
}

// resourceNamed records a resource of which an attribute is read. Only a resource has
// attributes, so a name the template does not declare is undeclared whatever else bears it.
func (r *reading) resourceNamed(found *named, logical, attribute string) {
	logical = strings.TrimSpace(logical)
	if logical == "" {
		return
	}
	if _, declared := r.resources[logical]; !declared {
		if found.once("undeclared", logical) {
			found.undeclared = append(found.undeclared, logical)
		}
		return
	}
	if found.once("resource", logical, attribute) {
		found.resources = append(found.resources, [2]string{logical, attribute})
	}
}

// dependencies are the edges that start at one declaration: the target of each, in the order
// they were found, with the lines that name it.
type dependencies struct {
	evidence map[string][]core.Evidence
	order    []string
}

func (d *dependencies) add(target string, evidence core.Evidence) {
	if d.evidence == nil {
		d.evidence = map[string][]core.Evidence{}
	}
	if _, known := d.evidence[target]; !known {
		d.order = append(d.order, target)
	}
	d.evidence[target] = cite(d.evidence[target], evidence)
}

func (r *reading) depend(from string, depends dependencies) {
	for _, target := range depends.order {
		if target != from {
			r.records.Relationship("depends_on", from, target, pipeline.Asserted{Evidence: capped(depends.evidence[target])})
		}
	}
}

// whole is a declaration that configuration is part of: a resource with its properties, a
// mapping with its entries, an output with what it exports, the template with what holds for
// all of a kind.
type whole struct {
	// The entity everything nested is part of, and its lines.
	id       string
	evidence core.Evidence
	// The entity something that is not known is said about.
	owner string
	// The key of the configuration at a path, its name, and how a statement names it.
	key, name, said func(path string) string
	// What the declaration depends on, collected while its values are read.
	depends dependencies
	// The configuration itself depends on the resources it names, where the whole is nothing
	// that could.
	perLeaf bool
	// Among conditions, where a mapping with the one key `Condition` names one.
	conditional bool
	// Called for the resources a value names, where that may mean more than a dependency.
	names func(path string, evidence core.Evidence, resources [][2]string)
	// Says that what stands at a path is a name: when it is nothing but one, it is stated as
	// written, whatever the whole is called.
	isName func(path string) bool
	// Says that whether a value at a path may be repeated is said in another document, so that
	// it is not repeated here.
	elsewhere func(path string, at part, evidence core.Evidence) bool
}

// refer records what one value names. A parameter, a mapping or a condition is referenced by
// `from`, the configuration entity the value belongs to. A resource is something the
// declaration around it depends on, so those are collected, to be recorded once for the
// declaration.
func (r *reading) refer(w *whole, from, path string, node Node, evidence core.Evidence) {
	var found named
	r.collect(node, &found, w.conditional, 0)
	for _, parameter := range found.parameters {
		r.records.Relationship("references", from, r.id("config", "Parameters."+parameter), stated(evidence))
	}
	for _, mapping := range found.mappings {
		r.records.Relationship("references", from, r.id("config", "Mappings."+mapping), stated(evidence))
	}
	var gates []string
	for _, condition := range found.conditions {
		if target := r.id("config", "Conditions."+condition); target != from {
			r.records.Relationship("references", from, target, stated(evidence))
			gates = append(gates, target)
		}
	}
	if len(gates) > 0 && !w.conditional {
		// What a value comes to depends on the condition, so the two are found from either side.
		words := "the condition " + found.conditions[0]
		if len(found.conditions) > 1 {
			words = "the conditions " + strings.Join(found.conditions, ", ")
		}
		r.records.Claim("claim:"+from+"/condition", append([]string{from}, gates...),
			pipeline.SafeText(w.said(path)+" depends on "+words+".", 1000), stated(evidence))
	}
	depends := &w.depends
	if w.perLeaf {
		depends = &dependencies{}
	}
	var resources [][2]string
	for _, resource := range found.resources {
		target := r.id("resource", resource[0])
		depends.add(target, evidence)
		resourceType := r.resources[resource[0]]
		resources = append(resources, [2]string{target, resourceType})
		r.facts.names = append(r.facts.names, namedTarget{config: from, target: target, targetType: resourceType, cited: citedOf(evidence)})
		if output, read := strings.CutPrefix(resource[1], "Outputs."); read && (resourceType == stackResource || resourceType == applicationResource) {
			r.facts.reads = append(r.facts.reads, outputRead{from: from, stack: target, output: output, cited: citedOf(evidence)})
		}
	}
	for _, name := range found.undeclared {
		if !r.transformed {
			// An edge to nothing, which the run drops and reports.
			depends.add(r.id("resource", name), evidence)
			continue
		}
		if key := w.owner + "\n" + name; !r.undeclared[key] {
			r.undeclared[key] = true
			r.records.Claim("claim:"+w.owner+"/undeclared@"+pipeline.RecordKey(name), []string{w.owner},
				pipeline.SafeText(w.said(path)+" names "+name+", which "+r.path+" does not declare. The template has a transform, which may make it; what it is is not recorded.", 1000),
				pipeline.Asserted{Status: core.Unknown})
		}
	}
	for _, imported := range found.imports {
		pattern, _ := exportName(imported)
		r.facts.imports = append(r.facts.imports, importRead{from: from, owner: w.owner, pattern: pattern, cited: citedOf(evidence)})
	}
	if w.perLeaf {
		r.depend(from, *depends)
	}
	if w.names != nil {
		w.names(path, evidence, resources)
	}
}

// remark records the comments that stand with something as a claim about an entity: what
// someone wrote next to it. That it was written is in the cited lines; whether it is so, and
// whether it is a decision, the text of a comment cannot settle, so the claim is an inference
// whatever the comment says. where is empty for a comment on what the entity itself declares,
// and otherwise names the part of the declaration the comment stands on.
//
// A comment next to a value that is withheld may be that value: an assignment left as a
// comment, a note of what it was before. With withheld set, and for a comment that reads as if
// it gave a secret, the claim says where the comment is and does not repeat it.
func (r *reading) remark(id, where, name string, comments []Comment, withheld bool) {
	if len(comments) == 0 {
		return
	}
	var texts []string
	var evidence []core.Evidence
	for _, comment := range comments {
		texts = append(texts, comment.Text)
		evidence = cite(evidence, r.records.Evidence(&core.Lines{Start: comment.Line, End: comment.EndLine}, pipeline.SafeText("comment on "+name, 300)))
	}
	claimID := "claim:" + id + "/comment"
	if where != "" {
		claimID += "@" + pipeline.RecordKey(where)
	}
	text := strings.Join(texts, " ")
	statement := "A comment on " + name + " says: " + pipeline.SafeText(text, maxCommentLength)
	if withheld || pipeline.ReadsAsSecret(text) {
		statement = "A comment on " + name + commentNotRepeated
	}
	r.records.Claim(claimID, []string{id}, pipeline.SafeText(statement, 1000),
		pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: commentConfidence})
}

// entries reports whether a value is read entry by entry: a mapping that is no call of a
// function, or a sequence that holds one. Anything else is one value.
func entries(node Node) bool {
	if _, _, called := intrinsic(node); called {
		return false
	}
	if node.Kind == Mapping {
		return len(node.Entries) > 0
	}
	for _, item := range node.Items {
		if _, _, called := intrinsic(item); item.Kind == Mapping && !called {
			return true
		}
	}
	return false
}

// walk reads what stands at a path of a whole: entry by entry down to the values, each of
// which becomes configuration of its own. An item of a sequence is told apart by its position,
// counted from one.
func (r *reading) walk(w *whole, at part, path string, depth int) {
	if depth >= maxLeafDepth || !entries(at.value) {
		r.leaf(w, at, path, true)
		return
	}
	// What is read entry by entry is no entity of its own: a comment on it is one on the whole.
	r.remark(w.id, path, w.said(path), at.comments, secretName.MatchString(w.name(path)))
	for _, entry := range at.value.Entries {
		r.walk(w, partOf(entry), path+"."+entry.Key, depth+1)
	}
	for position, item := range at.value.Items {
		r.walk(w, part{item.Line, item.Comments, item}, path+"."+strconv.Itoa(position+1), depth+1)
	}
}

// leaf records one value as a configuration entity that is part of the whole, states it, and
// records what it names when refers is set. It returns the ID of the entity and its evidence.
func (r *reading) leaf(w *whole, at part, path string, refers bool) (string, core.Evidence) {
	id := r.id("config", w.key(path))
	said := w.said(path)
	evidence := r.records.Evidence(at.lines(), pipeline.SafeText(said, 300))
	r.records.Entity(id, "configuration", pipeline.SafeText(w.name(path), 200),
		pipeline.SafeText(said+".", 500), pipeline.SafeText(w.name(path), 500), stated(evidence))
	r.records.Relationship("part_of", id, w.id, stated(w.evidence))
	value, withheld := statedValue(at.value, w.name(path))
	guarded := maySayASecret(w.name(path), at.value)
	switch {
	case w.isName != nil && w.isName(path):
		// Stated as written when it is nothing but a name. A comment next to it stands under
		// the name of the whole, like any other.
		if written := render(at.value); nameOnly(at.value, 0) && len([]rune(written)) <= maxValueLength {
			value, withheld = pipeline.SafeText(written, 300), false
		}
	case w.elsewhere != nil && w.elsewhere(path, at, evidence):
		value, withheld, guarded = givenElsewhere, true, true
	}
	r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(isValue(said, value, withheld), 1000), stated(evidence))
	r.remark(id, "", said, at.comments, guarded)
	if refers {
		r.refer(w, id, path, at.value, evidence)
	}
	return id, evidence
}

// ---------------------------------------------------------------------------------------------
// Sections
// ---------------------------------------------------------------------------------------------

// isNoEcho reports whether a parameter is to be taken for one whose value is never shown: it
// says `NoEcho`, and what it says is anything but a plain `false`.
func isNoEcho(parameter Node) bool {
	noEcho, found := parameter.Get("NoEcho")
	return found && !(noEcho.Kind == Scalar && noEcho.Tag == "" && strings.EqualFold(noEcho.Value, "false"))
}

func (r *reading) parameter(entry Entry) {
	name := "Parameters." + entry.Key
	id := r.id("config", name)
	evidence := r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(name, 300))
	description, described := entry.Value.Get("Description")
	noEcho := isNoEcho(entry.Value)
	said := pipeline.SafeText(plain(description), 500, "Parameter declared in "+pipeline.SafeText(r.path, 300)+".")
	if noEcho && described {
		// What a parameter declared NoEcho is described as is not stored (ADR 0099, decision 7).
		said = pipeline.WithheldSensitiveDescription
	}
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200), said, "", stated(evidence))
	r.records.Relationship("part_of", id, r.stack, stated(evidence))
	r.facts.parameters = append(r.facts.parameters, declaredParameter{name: entry.Key, noEcho: noEcho})
	guarded := noEcho || secretName.MatchString(name)
	r.remark(id, "", name, entry.Comments, guarded)
	var declared []string
	for _, attribute := range entry.Value.Entries {
		r.remark(id, attribute.Key, attribute.Key+" of "+name, attribute.Comments, guarded || maySayASecret(attribute.Key, attribute.Value))
		switch attribute.Key {
		case "Description", "Default", "NoEcho":
			continue
		}
		// Of a parameter whose value is never shown, only its type is said: what it allows
		// may say what it is.
		if guarded && attribute.Key != "Type" {
			continue
		}
		if written := rendered(attribute.Value, 0); !attribute.Value.Block && len(written) <= 100 && !secretName.MatchString(written) {
			declared = append(declared, attribute.Key+" "+written)
		}
	}
	if len(declared) > 0 {
		r.records.Claim("claim:"+id+"/declared", []string{id},
			pipeline.SafeText(name+" is declared with "+strings.Join(declared, ", ")+".", 1000), stated(evidence))
	}
	fallback, found := entry.Value.Get("Default")
	if !found {
		return
	}
	value, withheld := statedValue(fallback, name)
	var statement string
	switch {
	case noEcho:
		statement = name + noEchoDefaultText
	case !withheld:
		statement = name + " defaults to " + value + "."
	default:
		statement = name + " has a default: " + value
	}
	r.records.Claim("claim:"+id+"/default", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))
}

func (r *reading) mapping(entry Entry) {
	name := "Mappings." + entry.Key
	id := r.id("config", name)
	evidence := r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(name, 300))
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		"Mapping declared in "+pipeline.SafeText(r.path, 300)+".", "", stated(evidence))
	r.records.Relationship("part_of", id, r.stack, stated(evidence))
	r.remark(id, "", name, entry.Comments, secretName.MatchString(name))
	if entry.Value.Kind != Mapping || entry.Value.Tag != "" {
		return
	}
	w := &whole{
		id: id, owner: id, evidence: evidence,
		key:  func(path string) string { return name + "/" + path },
		name: func(path string) string { return name + "." + path },
		said: func(path string) string { return name + "." + path },
	}
	for _, top := range entry.Value.Entries {
		r.walk(w, partOf(top), top.Key, 1)
	}
	r.depend(id, w.depends)
}

func (r *reading) condition(entry Entry) {
	name := "Conditions." + entry.Key
	id := r.id("config", name)
	evidence := r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(name, 300))
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		"Condition declared in "+pipeline.SafeText(r.path, 300)+".", "", stated(evidence))
	r.records.Relationship("part_of", id, r.stack, stated(evidence))
	r.remark(id, "", name, entry.Comments, secretName.MatchString(name))
	value, withheld := statedValue(entry.Value, name)
	r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(isValue(name, value, withheld), 1000), stated(evidence))
	w := &whole{id: id, owner: id, evidence: evidence, conditional: true, said: func(string) string { return name }, name: func(string) string { return name }}
	r.refer(w, id, "", entry.Value, evidence)
	r.depend(id, w.depends)
}

// related is an edge of the vocabulary, with the lines it rests on.
type related struct {
	relationship, from, to string
	evidence               []core.Evidence
}

// propertyOf is the path of a property as a rule of the vocabulary names it: inside
// `Properties`, without the positions of a list.
func propertyOf(path string) (string, bool) {
	inside, isProperty := strings.CutPrefix(path, "Properties.")
	if !isProperty {
		return "", false
	}
	var segments []string
	for _, segment := range strings.Split(inside, ".") {
		if !position.MatchString(segment) {
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "."), true
}

func (r *reading) resource(entry Entry) {
	logical, resourceType := entry.Key, r.resources[entry.Key]
	id := r.id("resource", logical)
	evidence := r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(logical, 300))
	fallback := "Resource declared in " + pipeline.SafeText(r.path, 300) + "; its type is not stated."
	if resourceType != "" {
		fallback = pipeline.SafeText(resourceType, 100) + " resource declared in " + pipeline.SafeText(r.path, 300) + "."
	}
	r.records.Entity(id, r.vocabulary.entityTypeFor(resourceType), pipeline.SafeText(logical, 200), fallback, "", stated(evidence))
	r.records.Relationship("part_of", id, r.stack, stated(evidence))
	r.facts.declares = append(r.facts.declares, id)
	r.remark(id, "", logical, entry.Comments, false)

	relations := map[string]*related{}
	var relationOrder []string
	relate := func(relationship, from, to string, evidence core.Evidence) {
		key := relationship + "\n" + from + "\n" + to
		known, seen := relations[key]
		if !seen {
			known = &related{relationship: relationship, from: from, to: to}
			relations[key] = known
			relationOrder = append(relationOrder, key)
		}
		known.evidence = cite(known.evidence, evidence)
	}
	// What each property names, for the rules that join what two properties name.
	type naming struct {
		target   string
		evidence core.Evidence
	}
	namedAt := map[string][]naming{}
	w := &whole{
		id: id, owner: id, evidence: evidence,
		key: func(path string) string { return logical + "/" + path },
		// A property is named as it is written inside `Properties`.
		name: func(path string) string { return strings.TrimPrefix(path, "Properties.") },
		said: func(path string) string { return strings.TrimPrefix(path, "Properties.") + " of " + logical },
	}
	w.names = func(path string, evidence core.Evidence, resources [][2]string) {
		property, isProperty := propertyOf(path)
		if !isProperty {
			return
		}
		for _, target := range resources {
			namedAt[property] = append(namedAt[property], naming{target[0], evidence})
		}
		for _, rule := range r.vocabulary.EdgeRules {
			if rule.OwnerType != resourceType || rule.Property != property {
				continue
			}
			// Where a rule applies, whatever the property names: when that is a parameter,
			// what the rule means is only known from who sets it, which a pass over the
			// project follows.
			r.facts.sites = append(r.facts.sites, ruleSite{
				owner: id, relationship: rule.Relationship, fromOwner: rule.FromOwner, targetType: rule.TargetType,
				config: r.id("config", logical+"/"+path), cited: citedOf(evidence),
			})
			for _, target := range resources {
				if (rule.TargetType != "" && rule.TargetType != target[1]) || target[0] == id {
					continue
				}
				if rule.FromOwner {
					relate(rule.Relationship, id, target[0], evidence)
				} else {
					relate(rule.Relationship, target[0], id, evidence)
				}
			}
		}
	}

	if resourceType == stackResource || resourceType == applicationResource {
		// A value a stack is given may be one its template never shows. Whether it is, the
		// template says, so a value that is more than a pointer elsewhere is not repeated
		// here; a pass over the project states it when the template allows.
		w.elsewhere = func(path string, at part, evidence core.Evidence) bool {
			parameter, given := strings.CutPrefix(path, "Properties.Parameters.")
			if !given || pointsElsewhere(at.value, 0) {
				return false
			}
			r.facts.given = append(r.facts.given, givenValue{resource: id, name: logical, parameter: parameter, cited: citedOf(evidence)})
			return true
		}
	}
	for _, attribute := range entry.Value.Entries {
		at := partOf(attribute)
		switch attribute.Key {
		case "Type":
			r.remark(id, "Type", "Type of "+logical, attribute.Comments, false)
		case "Properties":
			if !entries(attribute.Value) {
				// A call of a function in place of the properties, or nothing: one value.
				if attribute.Value.Kind != Scalar || attribute.Value.Value != "" || attribute.Value.Tag != "" {
					r.leaf(w, at, "Properties", true)
				}
				continue
			}
			r.remark(id, "Properties", "Properties of "+logical, attribute.Comments, false)
			for _, property := range attribute.Value.Entries {
				r.walk(w, partOf(property), "Properties."+property.Key, 1)
			}
		case "DependsOn":
			_, lines := r.leaf(w, at, "DependsOn", false)
			names := []Node{attribute.Value}
			if attribute.Value.Kind == Sequence {
				names = attribute.Value.Items
			}
			for _, name := range names {
				if target := plain(name); target != "" {
					w.depends.add(r.id("resource", target), lines)
				}
			}
		case "Condition":
			config, lines := r.leaf(w, at, "Condition", false)
			if name := plain(attribute.Value); name != "" {
				condition := r.id("config", "Conditions."+name)
				r.records.Relationship("references", config, condition, stated(lines))
				r.records.Claim("claim:"+id+"/condition", []string{id, condition},
					pipeline.SafeText(logical+" exists only if the condition "+name+" holds.", 1000), stated(lines))
			}
		case "Metadata":
			// What a template keeps for other tools: anything at all. It is located, never copied.
			config := r.id("config", logical+"/Metadata")
			lines := r.records.Evidence(at.lines(), pipeline.SafeText("Metadata of "+logical, 300))
			r.records.Entity(config, "configuration", "Metadata", pipeline.SafeText("Metadata of "+logical+".", 500), "Metadata", stated(lines))
			r.records.Relationship("part_of", config, id, stated(evidence))
			r.records.Claim("claim:"+config+"/value", []string{config},
				pipeline.SafeText(isValue("Metadata of "+logical, locatedOnly(attribute.Value, attribute.Line), true), 1000), stated(lines))
		default:
			// What a resource says about its deletion, its replacement, its updates and its
			// creation, and what a transform lets it say besides.
			r.walk(w, at, attribute.Key, 1)
		}
	}
	if resourceType == stackResource || resourceType == applicationResource {
		r.nested(entry, id, logical, resourceType, evidence)
	}
	// A resource that joins two others names one on each side. One that names several is not
	// read as joining every pair, which would be a guess, and as many edges as the square of
	// what it names.
	for _, rule := range r.vocabulary.JoinRules {
		if rule.OwnerType != resourceType {
			continue
		}
		from, to := namedAt[rule.FromProperty], namedAt[rule.ToProperty]
		if len(from) != 1 || len(to) != 1 || from[0].target == to[0].target {
			continue
		}
		relate(rule.Relationship, from[0].target, to[0].target, from[0].evidence)
		relate(rule.Relationship, from[0].target, to[0].target, to[0].evidence)
	}
	r.depend(id, w.depends)
	for _, key := range relationOrder {
		found := relations[key]
		r.records.Relationship(found.relationship, found.from, found.to, pipeline.Asserted{Evidence: capped(found.evidence)})
	}
}

// localTemplate says where a stack in a stack reads its template from, when that is written
// as a path beside this template that stays inside the source: how a template is written
// before it is packaged. An address of a bucket, or one that is worked out, is no file of the
// source.
func (r *reading) localTemplate(written Node) (string, bool) {
	return resolve(directoryOf(r.path), plain(written))
}

// nested records what a stack in a stack says about the template it is made from. Each
// parameter it is given sets a parameter of that template, so that parameter depends on the
// value given: an edge from one file into another, which is dropped and reported like any
// other when the template declares no such parameter. What the template declares is not known
// from this document; a pass over the whole project adds it, from what is kept here.
func (r *reading) nested(entry Entry, id, logical, resourceType string, evidence core.Evidence) {
	properties, _ := entry.Value.Get("Properties")
	from := "TemplateURL"
	if resourceType == applicationResource {
		from = "Location"
	}
	location, _ := properties.Get(from)
	template, local := r.localTemplate(location)
	if !local {
		// "Not read" is recorded, so that it is never taken for "declares nothing".
		r.records.Claim("claim:"+id+"/not-read", []string{id},
			pipeline.SafeText(logical+" is a stack whose template is not read from a file of this source. What it declares, and what its outputs are, is not recorded.", 1000),
			pipeline.Asserted{Status: core.Unknown})
		return
	}
	r.facts.nested = append(r.facts.nested, nestedStack{resource: id, name: logical, template: template, cited: citedOf(evidence)})
	given, _ := properties.Get("Parameters")
	if !entries(given) || given.Kind != Mapping {
		return
	}
	for _, parameter := range given.Entries {
		set := r.records.Evidence(partOf(parameter).lines(), pipeline.SafeText("Parameters."+parameter.Key+" of "+logical, 300))
		declared, by := idOf(template, "config", "Parameters."+parameter.Key), r.id("config", logical+"/Properties.Parameters."+parameter.Key)
		r.records.Relationship("depends_on", declared, by, stated(set))
		r.facts.sets = append(r.facts.sets, [2]string{declared, by})
	}
}

func (r *reading) output(entry Entry) {
	name := "Outputs." + entry.Key
	id := r.id("config", name)
	evidence := r.records.Evidence(partOf(entry).lines(), pipeline.SafeText(name, 300))
	description, _ := entry.Value.Get("Description")
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		pipeline.SafeText(plain(description), 500, "Output declared in "+pipeline.SafeText(r.path, 300)+"."), "", stated(evidence))
	r.records.Relationship("part_of", id, r.stack, stated(evidence))
	guarded := secretName.MatchString(name)
	r.remark(id, "", name, entry.Comments, guarded)
	w := &whole{
		id: id, owner: id, evidence: evidence,
		key:  func(path string) string { return name + "/" + path },
		name: func(path string) string { return name + "." + path },
		said: func(path string) string { return path + " of " + name },
		// The name an output is exported under is a name, whatever the output holds.
		isName: func(path string) bool { return path == "Export.Name" },
	}
	for _, attribute := range entry.Value.Entries {
		at := partOf(attribute)
		switch attribute.Key {
		case "Value":
			lines := r.records.Evidence(at.lines(), pipeline.SafeText("Value of "+name, 300))
			value, withheld := statedValue(attribute.Value, name)
			r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(isValue(name, value, withheld), 1000), stated(lines))
			r.remark(id, "Value", "Value of "+name, attribute.Comments, guarded || maySayASecret(name, attribute.Value))
			saidAs := w.said
			w.said = func(string) string { return name }
			r.refer(w, id, "Value", attribute.Value, lines)
			w.said = saidAs
		case "Condition":
			lines := r.records.Evidence(at.lines(), pipeline.SafeText("Condition of "+name, 300))
			if condition := plain(attribute.Value); condition != "" {
				target := r.id("config", "Conditions."+condition)
				r.records.Relationship("references", id, target, stated(lines))
				r.records.Claim("claim:"+id+"/condition", []string{id, target},
					pipeline.SafeText(name+" is declared only if the condition "+condition+" holds.", 1000), stated(lines))
			}
			r.remark(id, "Condition", "Condition of "+name, attribute.Comments, false)
		case "Export":
			r.walk(w, at, "Export", 1)
			for _, exported := range attribute.Value.Entries {
				if pattern, known := exportName(exported.Value); exported.Key == "Name" && known {
					lines := r.records.Evidence(partOf(exported).lines(), pipeline.SafeText("Export.Name of "+name, 300))
					r.facts.exports = append(r.facts.exports, export{output: id, pattern: pattern, cited: citedOf(lines)})
				}
			}
		default:
			r.remark(id, attribute.Key, attribute.Key+" of "+name, attribute.Comments, guarded)
		}
	}
	r.depend(id, w.depends)
}
