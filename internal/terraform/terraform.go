package terraform

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// Vocabulary is what a provider's vocabulary adds to the reading of Terraform, which is
// otherwise generic.
type Vocabulary struct {
	// The entity type for a resource type such as `aws_db_instance`. A resource of a type that
	// is not listed is a `resource`. A data source is typed like the resource it reads.
	EntityTypes map[string]string
	// Attributes whose reference means more than "depends on".
	EdgeRules []EdgeRule
	// Resources that exist to join two others.
	JoinRules []JoinRule
}

// EdgeRule says: when a resource of OwnerType names a resource or a data source in Attribute,
// the two are related by Relationship, in addition to the dependency.
type EdgeRule struct {
	OwnerType string
	// The path of the attribute in the block, without the position of a block that is
	// repeated. `name.*` is every entry of the object `name`.
	Attribute string
	// The type of what is named. Empty for a rule that holds whatever is named.
	TargetType   string
	Relationship string
	// The edge goes from what is named to the owner, as a security group is attached to the
	// instance that names it. With FromOwner it goes from the owner to what is named, as an
	// endpoint connects to its target.
	FromOwner bool
}

// JoinRule says: a resource of OwnerType exists to join what it names in FromAttribute to what
// it names in ToAttribute, and those two are related by Relationship. The resource itself
// stays what it is, with its two dependencies.
type JoinRule struct {
	OwnerType     string
	FromAttribute string
	ToAttribute   string
	Relationship  string
}

// holdsAt reports whether a rule that names an attribute holds at the path of a property. A
// block that is written a second time has its position in the path (`ingress.2.cidr`), which
// no rule names: the rule holds for every block of the kind. An attribute that ends in `.*`
// holds for every entry of an object, whatever it is called.
func holdsAt(attribute, path string) bool {
	if attribute == path {
		return true
	}
	segments := strings.Split(path, ".")
	kept := make([]string, 0, len(segments))
	for _, segment := range segments {
		if !blockPosition.MatchString(segment) {
			kept = append(kept, segment)
		}
	}
	plain := strings.Join(kept, ".")
	if object, every := strings.CutSuffix(attribute, ".*"); every {
		return strings.HasPrefix(plain, object+".")
	}
	return plain == attribute
}

func (v Vocabulary) entityTypeFor(resourceType string) string {
	if entityType, known := v.EntityTypes[resourceType]; known {
		return entityType
	}
	return "resource"
}

// Merge returns one vocabulary for several: Terraform is read once, with everything the
// domains of a project add. Where two give a resource type a type, the first does.
func Merge(vocabularies ...Vocabulary) Vocabulary {
	merged := Vocabulary{EntityTypes: map[string]string{}}
	for _, vocabulary := range vocabularies {
		for resourceType, entityType := range vocabulary.EntityTypes {
			if _, taken := merged.EntityTypes[resourceType]; !taken {
				merged.EntityTypes[resourceType] = entityType
			}
		}
		merged.EdgeRules = append(merged.EdgeRules, vocabulary.EdgeRules...)
		merged.JoinRules = append(merged.JoinRules, vocabulary.JoinRules...)
	}
	return merged
}

const extractorID = "terraform"

// ResourceTypeOf says what the provider calls the type of the resource an entity of this
// reading stands for, or of what its data source reads: `aws_db_instance`. It is "" for any
// other entity. The type is the first part of the address the entity is named by.
func ResourceTypeOf(entity *core.Entity) string {
	if entity.AssertedBy.ID != extractorID || !strings.HasPrefix(entity.ID, "resource:") {
		return ""
	}
	resourceType, _, named := strings.Cut(strings.TrimPrefix(entity.Name, "data."), ".")
	if !named {
		return ""
	}
	return resourceType
}

// References in the code of an expression. Each starts at the start of a traversal: not after
// a word character or a dot. The character before it, when there is one, is part of the match.
var (
	variableReference = regexp.MustCompile(`(?:^|[^\w.])(var\.([A-Za-z_][\w-]*))`)
	localReference    = regexp.MustCompile(`(?:^|[^\w.])local\.([A-Za-z_][\w-]*)`)
	// `type.name`, where a resource type always has an underscore after its provider prefix.
	resourceReference = regexp.MustCompile(`(?:^|[^\w.])(([a-z][a-z0-9]*_[a-z0-9_]+)\.([A-Za-z_][\w-]*))`)
	dataReference     = regexp.MustCompile(`(?:^|[^\w.])data\.([A-Za-z_][\w-]*)\.([A-Za-z_][\w-]*)`)
	// `module.name`, and what is read of it: `module.name.output`, also behind an index.
	moduleReference = regexp.MustCompile(`(?:^|[^\w.])module\.([A-Za-z_][\w-]*)(?:\[[^\]]*\])?(?:\.([A-Za-z_][\w-]*))?`)

	// `condition ? 1 : 0` and `condition ? 0 : 1`: how a declaration is switched on or off.
	onWhen  = regexp.MustCompile(`^(.*\S)\s*\?\s*1\s*:\s*0$`)
	offWhen = regexp.MustCompile(`^(.*\S)\s*\?\s*0\s*:\s*1$`)

	// An address as `moved`, `removed` and `import` write it: a resource or a module, in any
	// number of modules, each with or without an index.
	address = regexp.MustCompile(`^(?:module\.[A-Za-z_][\w-]*(?:\[[^\]]*\])?\.)*(?:module\.[A-Za-z_][\w-]*|[A-Za-z_][\w-]*\.[A-Za-z_][\w-]*)(?:\[[^\]]*\])?$`)
	index   = regexp.MustCompile(`\[[^\]]*\]`)

	identifier = regexp.MustCompile(`^[A-Za-z_][\w-]*$`)
	// The position of a block that is written more than once, as a segment of a path.
	blockPosition = regexp.MustCompile(`^\d+$`)
	// `for name in` and `for key, name in`.
	forNames = regexp.MustCompile(`\bfor\s+([A-Za-z_][\w-]*)\s*(?:,\s*([A-Za-z_][\w-]*)\s*)?\bin\b`)

	// The words of a name that suggests a secret: those of the pipeline, the one list of them.
	secretName = pipeline.SecretWord
	// A value that only points elsewhere cannot itself be the secret.
	pureReference = regexp.MustCompile(`^(?:[a-z][a-z0-9_]*)(?:\.[\w*-]+|\[[\w"*-]+\])+$`)
	plainText     = jstext.MustCompile(`^"((?:[^"\\$%]|\\.)*)"$`, "")
	escaped       = jstext.MustCompile(`\\(.)`, "g")
)

const (
	maxEvidencePerEdge   = 5
	withheldForName      = "a value that is withheld because its name suggests a secret."
	withheldForMention   = "a value that is withheld because it mentions a secret-like name."
	sensitiveDefaultText = " has a default, withheld because the variable is sensitive."
	sensitiveOutputText  = " has a value, withheld because the output is sensitive."
	// A comment is repeated up to this many characters. The lines it stands on are cited.
	maxCommentLength = 400
	// What someone wrote next to something may no longer be so.
	commentConfidence  = 0.5
	commentNotRepeated = " is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source."
)

// statedValue says how a value is stated. The index holds pointers, not content, so only a
// short value on one line is repeated. A value that spans lines (a policy, a script, a map of
// settings) is described by its location; a value that may be a secret is described as
// withheld. Either way the evidence still points at the lines, for a reader who is allowed to
// read them. The second result is true when the value is withheld.
func statedValue(attribute Node, name string) (string, bool) {
	if attribute.EndLine > attribute.Line {
		return "a value that spans lines " + strconv.Itoa(attribute.Line) + "-" + strconv.Itoa(attribute.EndLine) + ". It is not copied here; read the source.", true
	}
	if !pureReference.MatchString(attribute.Expression) {
		if secretName.MatchString(name) {
			return withheldForName, true
		}
		if secretName.MatchString(attribute.Expression) {
			return withheldForMention, true
		}
	}
	return pipeline.SafeText(attribute.Expression, 300), false
}

type property struct {
	path      string
	attribute Node
	// True for a nested block, which is listed for the comment it may bear: it is no
	// configuration of its own. attribute is then the block.
	block bool
	// Names that stand for an element where this property is: the iterators of the `dynamic`
	// blocks it is in. They look like references and are not.
	iterators []string
}

// propertiesOf returns the attributes of a block and of its nested blocks, each with its
// dotted path.
func propertiesOf(body []Node, prefix string, iterators []string) []property {
	var properties []property
	seen := map[string]int{}
	for _, node := range body {
		if !node.IsBlock {
			properties = append(properties, property{path: prefix + node.Name, attribute: node, iterators: iterators})
			continue
		}
		// A block has no name of its own, so a repeated block is told apart by its position
		// among blocks of its kind. The first keeps the plain path.
		kind := strings.Join(append([]string{node.Type}, node.Labels...), ".")
		seen[kind]++
		segment := kind
		if count := seen[kind]; count > 1 {
			segment = kind + "." + strconv.Itoa(count)
		}
		inner := iterators
		if node.Type == "dynamic" && len(node.Labels) == 1 {
			// Each element is named after the block, or as `iterator` says.
			name := node.Labels[0]
			if renamed, found := attributeOf(node, "iterator"); found && identifier.MatchString(renamed.Expression) {
				name = renamed.Expression
			}
			inner = append(append([]string{}, iterators...), name)
		}
		if len(node.Comments) > 0 {
			properties = append(properties, property{path: prefix + segment, attribute: node, block: true})
		}
		properties = append(properties, propertiesOf(node.Body, prefix+segment+".", inner)...)
	}
	return properties
}

// notReferences returns the names that stand for an element in the code of a property: the
// iterators of the `dynamic` blocks around it, and the names its `for` expressions give.
func notReferences(entry property) map[string]bool {
	names := map[string]bool{}
	for _, name := range entry.iterators {
		names[name] = true
	}
	for _, found := range forNames.FindAllStringSubmatch(entry.attribute.Code, -1) {
		names[found[1]] = true
		if found[2] != "" {
			names[found[2]] = true
		}
	}
	return names
}

// isSensitive reports whether a variable or an output is to be taken for sensitive: it says
// `sensitive`, and what it says is anything but a plain `false`. A value that is true only
// when it is worked out is not worked out here, so it is taken for true.
func isSensitive(block Node) bool {
	sensitive, found := attributeOf(block, "sensitive")
	return found && sensitive.Expression != "false"
}

func attributeOf(block Node, name string) (Node, bool) {
	for _, node := range block.Body {
		if !node.IsBlock && node.Name == name {
			return node, true
		}
	}
	return Node{}, false
}

// plainString returns the text of an attribute that is a string literal without interpolation.
func plainString(attribute Node, found bool) string {
	if !found {
		return ""
	}
	match := plainText.FindStringSubmatch(attribute.Expression)
	if match == nil {
		return ""
	}
	return escaped.ReplaceAllString(match[1], "$1")
}

// related is an edge of a vocabulary, with the lines it rests on.
type related struct {
	relationship, from, to string
	evidence               []core.Evidence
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

type extractor struct{ vocabulary Vocabulary }

// NewExtractor returns an extractor for Terraform files, read deterministically.
//
//   - A `resource` block becomes a resource entity, and so does a `data` block: what it reads
//     is a resource, managed elsewhere. A `module` block becomes a component. Each attribute of
//     one of these, including those of nested blocks, becomes a configuration entity that is
//     part of it and cites its own lines.
//   - A `variable` block, each value of a `locals` block and an `output` block become
//     configuration entities.
//   - What names a variable or a local value references it. What names a resource, a data
//     source or a module depends on it: the resource, the data source or the module call the
//     name stands in, or the local value or the output itself.
//
// Addresses are unique within a module, and a module is a directory, so IDs carry the
// directory. A reference to something declared in another file of the module is an edge to
// that ID; if nothing declares it, the pipeline drops the edge and reports it.
func NewExtractor(vocabulary Vocabulary) core.Extractor {
	return extractor{vocabulary}
}

func (extractor) ExtractorID() string { return extractorID }

func (extractor) AppliesTo(item core.SourceItem) bool {
	return isConfiguration(item.Locator.Path) || isVariableFile(item.Locator.Path)
}

func isConfiguration(path string) bool { return strings.HasSuffix(path, ".tf") }

// A variable file, in HCL or in JSON, is listed only by a source that reads such files.
func isVariableFile(path string) bool {
	return strings.HasSuffix(path, ".tfvars") || strings.HasSuffix(path, ".tfvars.json")
}

// parseVariableFile reads the assignments of a variable file, in the syntax its name says.
func parseVariableFile(path, content string) ([]Node, bool) {
	if strings.HasSuffix(path, ".json") {
		return parseVariablesJSON(content)
	}
	return ParseHCL(content)
}

func (e extractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	r, ok := read(e.vocabulary, extractorID, item, string(untrusted), nil)
	if !ok {
		return core.ExtractionResult{}, errors.New("the document nests strings too deeply to be read")
	}
	// What a call gives a variable of a module of this source is stated by the linker, which
	// knows whether the module declares that variable sensitive (ADR 0099).
	result := r.records.Result()
	result.Claims = slices.DeleteFunc(result.Claims, func(claim core.Claim) bool { return r.arguments[claim.ID] })
	return result, nil
}

// read works one document through. It returns false for a document the reader refuses.
// withheld says why what a call gives a variable of a module of this source is not to be
// stated, or nothing when it may be; it is nil where that is not known.
func read(vocabulary Vocabulary, asserter string, item core.SourceItem, content string, withheld func(directory, variable string) string) (*reading, bool) {
	path := item.Locator.Path
	parse := ParseHCL
	if isVariableFile(path) {
		parse = func(content string) ([]Node, bool) { return parseVariableFile(path, content) }
	}
	nodes, ok := parse(content)
	if !ok {
		return nil, false
	}
	r := &reading{
		vocabulary: vocabulary,
		records:    pipeline.NewRecordBuilder(asserter, item, content),
		path:       path,
		directory:  path[:strings.LastIndexByte(path, '/')+1],
		withheld:   withheld,
		arguments:  map[string]bool{},
	}
	if isVariableFile(path) {
		r.assignments(nodes)
		return r, true
	}
	for _, block := range nodes {
		if !block.IsBlock {
			continue
		}
		switch {
		case block.Type == "variable" && len(block.Labels) == 1:
			r.variable(block)
		case block.Type == "resource" && len(block.Labels) == 2:
			r.declared(block, block.Labels[0]+"."+block.Labels[1])
		case block.Type == "data" && len(block.Labels) == 2:
			r.declared(block, "data."+block.Labels[0]+"."+block.Labels[1])
		case block.Type == "module" && len(block.Labels) == 1:
			r.declared(block, "module."+block.Labels[0])
		case block.Type == "locals" && len(block.Labels) == 0:
			r.locals(block)
		case block.Type == "output" && len(block.Labels) == 1:
			r.output(block)
		case (block.Type == "moved" || block.Type == "removed" || block.Type == "import") && len(block.Labels) == 0:
			r.intent(block)
		}
	}
	return r, true
}

// reading is one document being read: where it is, the records made of it so far, and what a
// pass over the whole project needs of it.
type reading struct {
	vocabulary Vocabulary
	records    *pipeline.RecordBuilder
	path       string
	// The directory of the document, with the slash that ends it; empty at the root.
	directory string
	facts     facts
	// Why what a call gives a variable of a module is not stated (see read), and the IDs of
	// the claims made of what calls give: the value of an argument, of an entry of it, and a
	// comment on either.
	withheld  func(directory, variable string) string
	arguments map[string]bool
	// While an argument is read whose value is not stated: why.
	withholding string
}

// idIn is the ID of what a directory declares under a key.
func idIn(directory, kind, key string) string {
	return kind + ":" + pipeline.RecordKey(directory+key)
}

func (r *reading) id(kind, key string) string { return idIn(r.directory, kind, key) }

// Arguments of a `module` block that are not variables of the module.
var metaArguments = map[string]bool{"source": true, "version": true, "count": true, "for_each": true, "providers": true, "depends_on": true}

// moduleDirectory says where a module call reads its module from: the directory, with the
// slash that ends it, when the source is a path that stays inside the source. A module from a
// registry, from a repository, or from a path that leaves the source is not a directory of it.
func (r *reading) moduleDirectory(block Node) (string, bool) {
	source, found := attributeOf(block, "source")
	written := plainString(source, found)
	if !strings.HasPrefix(written, "./") && !strings.HasPrefix(written, "../") {
		return "", false
	}
	var segments []string
	for _, segment := range strings.Split(r.directory+written, "/") {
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
	if len(segments) == 0 {
		return "", true
	}
	return strings.Join(segments, "/") + "/", true
}

func linesOf(node Node) *core.Lines { return &core.Lines{Start: node.Line, End: node.EndLine} }

func stated(evidence core.Evidence) pipeline.Asserted {
	return pipeline.Asserted{Evidence: []core.Evidence{evidence}}
}

// named is what the code of an expression names, each thing once, in the order it appears.
type named struct {
	// Names of variables and of local values.
	variables, locals []string
	// The type and the name of resources and of data sources.
	resources, data [][2]string
	// The name of a module call, and the output that is read of it; empty when the call is
	// named as a whole.
	modules [][2]string
}

// namesIn finds what code names. elements are names that stand for an element where the code
// is, and are no resources.
func namesIn(code string, elements map[string]bool) named {
	var found named
	seen := map[string]bool{}
	once := func(kind string, parts ...string) bool {
		key := kind + "\n" + strings.Join(parts, "\n")
		if seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	for _, match := range variableReference.FindAllStringSubmatch(code, -1) {
		if once("var", match[2]) {
			found.variables = append(found.variables, match[2])
		}
	}
	for _, match := range localReference.FindAllStringSubmatch(code, -1) {
		if once("local", match[1]) {
			found.locals = append(found.locals, match[1])
		}
	}
	for _, match := range resourceReference.FindAllStringSubmatch(code, -1) {
		if !elements[match[2]] && once("resource", match[2], match[3]) {
			found.resources = append(found.resources, [2]string{match[2], match[3]})
		}
	}
	for _, match := range dataReference.FindAllStringSubmatch(code, -1) {
		if once("data", match[1], match[2]) {
			found.data = append(found.data, [2]string{match[1], match[2]})
		}
	}
	for _, match := range moduleReference.FindAllStringSubmatch(code, -1) {
		if once("module", match[1], match[2]) {
			found.modules = append(found.modules, [2]string{match[1], match[2]})
		}
	}
	return found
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

// refer records what the code of one expression names. A variable or a local value is
// referenced by `from`, the configuration entity the expression belongs to. A resource, a data
// source or a module call is something the declaration around it depends on, so those are
// collected in depends, to be recorded once for the declaration; self is the declaration.
// It returns the resources and the data sources the code names, as IDs, with their types.
func (r *reading) refer(from, self string, code string, elements map[string]bool, evidence core.Evidence, depends *dependencies) [][2]string {
	names := namesIn(code, elements)
	for _, variable := range names.variables {
		r.records.Relationship("references", from, r.id("config", "var."+variable), stated(evidence))
	}
	for _, local := range names.locals {
		if target := r.id("config", "local."+local); target != from {
			r.records.Relationship("references", from, target, stated(evidence))
		}
	}
	var resources [][2]string
	for _, resource := range names.resources {
		target := r.id("resource", resource[0]+"."+resource[1])
		if target == self {
			continue
		}
		depends.add(target, evidence)
		resources = append(resources, [2]string{target, resource[0]})
	}
	for _, data := range names.data {
		if target := r.id("resource", "data."+data[0]+"."+data[1]); target != self {
			depends.add(target, evidence)
			resources = append(resources, [2]string{target, data[0]})
		}
	}
	for _, target := range resources {
		r.facts.names = append(r.facts.names, namedTarget{config: from, target: target[0], targetType: target[1], cited: citedOf(evidence)})
	}
	for _, module := range names.modules {
		if target := r.id("module", "module."+module[0]); target != self {
			depends.add(target, evidence)
		}
		if module[1] != "" {
			r.facts.reads = append(r.facts.reads, outputRead{from: from, module: module[0], output: module[1], cited: citedOf(evidence)})
		}
	}
	return resources
}

func (r *reading) depend(from string, depends dependencies) {
	for _, target := range depends.order {
		r.records.Relationship("depends_on", from, target, pipeline.Asserted{Evidence: capped(depends.evidence[target])})
	}
}

// maySayASecret reports whether what stands under a name may be a secret: the name suggests
// one, or the value mentions one and is more than a pointer elsewhere. It is the rule by which
// a value is withheld, without the case of a value that is merely long.
func maySayASecret(name string, node Node) bool {
	if secretName.MatchString(name) {
		return true
	}
	return !node.IsBlock && !pureReference.MatchString(node.Expression) && secretName.MatchString(node.Expression)
}

// remark records the comments that stand with a node as a claim about an entity: what someone
// wrote next to it. That it was written is in the cited lines; whether it is so, and whether it
// is a decision, the text of a comment cannot settle, so the claim is an inference whatever the
// comment says. where is empty for a comment on what the entity itself declares, and otherwise
// names the part of the declaration the comment stands on.
//
// A comment next to a value that is withheld may be that value: an assignment left as a
// comment, a note of what it was before. With withheld set, and for a comment that reads as if
// it gave a secret, the claim says where the comment is and does not repeat it.
func (r *reading) remark(id, where, name string, node Node, withheld bool) {
	if len(node.Comments) == 0 {
		return
	}
	var texts []string
	var evidence []core.Evidence
	for _, comment := range node.Comments {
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

// remarks records the comments on what a block holds, where that is no entity of its own, as
// claims about the entity the block declares. withheld says that nothing in the block may be
// repeated.
func (r *reading) remarks(id, name string, block Node, withheld bool) {
	for _, node := range block.Body {
		part := node.Name
		if node.IsBlock {
			part = strings.Join(append([]string{node.Type}, node.Labels...), ".")
		}
		r.remark(id, part, part+" of "+name, node, withheld || maySayASecret(part, node))
	}
}

// whole is a declaration that configuration is part of: a resource with its properties, a
// variable with what its default holds, a local value or an output with what its value holds.
type whole struct {
	// The entity everything nested is part of, and its lines.
	id       string
	evidence core.Evidence
	// The key, the name and the description of the configuration at a path in it. The
	// description is written without the full stop that ends it.
	key, name, described func(path string) string
	// The last segment of the ID of a claim about a value, and how a value is stated.
	claim  string
	states func(name, value string, withheld bool) string
	// What the declaration depends on, collected while its values are read.
	depends dependencies
	// Called for the resources a value names, where that means more than a dependency.
	names func(path string, evidence core.Evidence, resources [][2]string)
}

func isValue(name, value string, withheld bool) string {
	if withheld {
		return name + " is set to " + value
	}
	return name + " is " + value + "."
}

func isDefault(name, value string, withheld bool) string {
	if withheld {
		return name + " has a default: " + value
	}
	return name + " defaults to " + value + "."
}

// valueOf is for a declaration that is one value under a name: a variable, a local value, an
// output. What is nested in the value is keyed by the path in it and named in full.
func (r *reading) valueOf(id string, evidence core.Evidence, name, of, claim string, states func(string, string, bool) string) *whole {
	return &whole{
		id: id, evidence: evidence, claim: claim, states: states,
		key:       func(path string) string { return name + "/" + path },
		name:      func(path string) string { return name + "." + path },
		described: func(path string) string { return path + " of " + of },
	}
}

// expression records what the value of a configuration entity names. A value that is an
// object written out names nothing itself: its entries do, each as configuration of its own.
func (r *reading) expression(w *whole, id string, node Node, path string, iterators []string, evidence core.Evidence) {
	if len(node.Entries) == 0 {
		resources := r.refer(id, w.id, node.Code, notReferences(property{attribute: node, iterators: iterators}), evidence, &w.depends)
		if w.names != nil {
			w.names(path, evidence, resources)
		}
		return
	}
	for _, entry := range node.Entries {
		inner := entry.Name
		if path != "" {
			inner = path + "." + entry.Name
		}
		entryID := r.id("config", w.key(inner))
		described := w.described(inner)
		entryEvidence := r.records.Evidence(linesOf(entry), pipeline.SafeText(described, 300))
		r.records.Entity(entryID, "configuration", pipeline.SafeText(w.name(inner), 200),
			pipeline.SafeText(described+".", 500), pipeline.SafeText(inner, 500), stated(entryEvidence))
		r.records.Relationship("part_of", entryID, w.id, stated(w.evidence))
		// The name a value stands under is the whole of it: an entry of something that is
		// named like a secret is withheld like it.
		value, withheld := statedValue(entry, w.name(inner))
		if r.withholding != "" {
			value, withheld = r.withholding, true
		}
		r.records.Claim("claim:"+entryID+"/"+w.claim, []string{entryID},
			pipeline.SafeText(w.states(w.name(inner), value, withheld), 1000), stated(entryEvidence))
		r.remark(entryID, "", described, entry, r.withholding != "" || maySayASecret(w.name(inner), entry))
		r.expression(w, entryID, entry, inner, iterators, entryEvidence)
	}
}

// describedUnlessSensitive is the description of a variable or an output: what its block says,
// unless the block is declared sensitive, whose description is not stored (ADR 0099, decision 7),
// or the fallback when it says none.
func describedUnlessSensitive(block Node, sensitive bool, fallback string) string {
	description, hasDescription := attributeOf(block, "description")
	if sensitive && hasDescription {
		return pipeline.WithheldSensitiveDescription
	}
	return pipeline.SafeText(plainString(description, hasDescription), 500, fallback)
}

func (r *reading) variable(block Node) {
	name := "var." + block.Labels[0]
	id := r.id("config", name)
	evidence := r.records.Evidence(linesOf(block), pipeline.SafeText(name, 300))
	sensitive := isSensitive(block)
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		describedUnlessSensitive(block, sensitive, "Input variable declared in "+pipeline.SafeText(r.path, 300)+"."), "",
		stated(evidence))
	r.facts.variables = append(r.facts.variables, declaredVariable{name: block.Labels[0], sensitive: sensitive})
	guarded := sensitive || secretName.MatchString(name)
	r.remark(id, "", name, block, guarded)
	r.remarks(id, name, block, guarded)
	fallback, found := attributeOf(block, "default")
	if !found {
		return
	}
	value, withheld := statedValue(fallback, name)
	var statement string
	switch {
	case sensitive:
		statement = name + sensitiveDefaultText
	case !withheld:
		statement = name + " defaults to " + value + "."
	default:
		statement = name + " has a default: " + value
	}
	r.records.Claim("claim:"+id+"/default", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))
	// What a default holds is stated entry by entry, unless nothing of it may be stated.
	if !sensitive && len(fallback.Entries) > 0 {
		r.expression(r.valueOf(id, evidence, name, "the default of "+name, "default", isDefault), id, fallback, "", nil, evidence)
	}
}

// declared reads a block that declares something configuration is part of: a resource, a data
// source or a module call. address is how the rest of the module names it.
func (r *reading) declared(block Node, address string) {
	var id, entityType, fallback, resourceType string
	switch block.Type {
	case "resource":
		resourceType = block.Labels[0]
		id, entityType = r.id("resource", address), r.vocabulary.entityTypeFor(resourceType)
		fallback = pipeline.SafeText(resourceType, 100) + " resource declared in " + pipeline.SafeText(r.path, 300) + "."
	case "data":
		// What a data source reads is a resource like one that is declared; it is managed
		// elsewhere, and the description says so.
		id, entityType = r.id("resource", address), r.vocabulary.entityTypeFor(block.Labels[0])
		fallback = pipeline.SafeText(block.Labels[0], 100) + " data source declared in " + pipeline.SafeText(r.path, 300) + ": read, not managed here."
	default:
		id, entityType = r.id("module", address), "component"
		fallback = "Module call declared in " + pipeline.SafeText(r.path, 300) + "."
	}
	blockEvidence := r.records.Evidence(linesOf(block), pipeline.SafeText(address, 300))
	description, hasDescription := attributeOf(block, "description")
	if block.Type != "resource" {
		hasDescription = false
	}
	r.records.Entity(id, entityType, pipeline.SafeText(address, 200),
		pipeline.SafeText(plainString(description, hasDescription), 500, fallback), "", stated(blockEvidence))
	r.facts.declares = append(r.facts.declares, id)
	r.remark(id, "", address, block, false)
	r.switched(id, address, block)
	if block.Type == "module" {
		r.called(block, id, address, blockEvidence)
	}

	relations := map[string]*related{}
	var relationOrder []string
	relate := func(relationship, from, to string, evidence core.Evidence) {
		key := relationship + "\n" + from + "\n" + to
		entry, known := relations[key]
		if !known {
			entry = &related{relationship: relationship, from: from, to: to}
			relations[key] = entry
			relationOrder = append(relationOrder, key)
		}
		entry.evidence = cite(entry.evidence, evidence)
	}
	// What each attribute names, for the rules that join what two attributes name.
	type naming struct {
		target   string
		evidence core.Evidence
	}
	namedAt := map[string][]naming{}
	w := &whole{
		id: id, evidence: blockEvidence, claim: "value", states: isValue,
		key:       func(path string) string { return address + "/" + path },
		name:      func(path string) string { return path },
		described: func(path string) string { return path + " of " + address },
	}
	w.names = func(path string, evidence core.Evidence, resources [][2]string) {
		// Where a rule applies, whatever the attribute names: when that is a variable, what
		// the rule means is only known from the calls, which a pass over the project follows.
		for _, rule := range r.vocabulary.EdgeRules {
			if rule.OwnerType == resourceType && holdsAt(rule.Attribute, path) {
				r.facts.sites = append(r.facts.sites, ruleSite{
					owner: id, relationship: rule.Relationship, fromOwner: rule.FromOwner, targetType: rule.TargetType,
					config: r.id("config", address+"/"+path), cited: citedOf(evidence),
				})
			}
		}
		for _, target := range resources {
			namedAt[path] = append(namedAt[path], naming{target: target[0], evidence: evidence})
			for _, rule := range r.vocabulary.EdgeRules {
				if rule.OwnerType != resourceType || !holdsAt(rule.Attribute, path) || (rule.TargetType != "" && rule.TargetType != target[1]) {
					continue
				}
				if rule.FromOwner {
					relate(rule.Relationship, id, target[0], evidence)
				} else {
					relate(rule.Relationship, target[0], id, evidence)
				}
				break
			}
		}
	}

	moduleDirectory, local := "", false
	if block.Type == "module" {
		moduleDirectory, local = r.moduleDirectory(block)
	}
	for _, entry := range propertiesOf(block.Body, "", nil) {
		propertyPath, attribute := entry.path, entry.attribute
		if entry.block {
			r.remark(id, propertyPath, propertyPath+" of "+address, attribute, secretName.MatchString(propertyPath))
			continue
		}
		// What a call gives a variable of a module of this source.
		argument := local && !metaArguments[propertyPath]
		claimed := len(r.records.Result().Claims)
		// A value that only points elsewhere is not the secret, wherever it is given.
		if argument && r.withheld != nil && !pureReference.MatchString(attribute.Expression) {
			r.withholding = r.withheld(moduleDirectory, propertyPath)
		}
		configID := r.id("config", address+"/"+propertyPath)
		evidence := r.records.Evidence(linesOf(attribute), pipeline.SafeText(propertyPath+" of "+address, 300))
		r.records.Entity(configID, "configuration", pipeline.SafeText(propertyPath, 200),
			pipeline.SafeText(propertyPath+" of "+address+".", 500), pipeline.SafeText(propertyPath, 500),
			stated(evidence))
		r.records.Relationship("part_of", configID, id, stated(blockEvidence))

		value, withheld := statedValue(attribute, propertyPath)
		if r.withholding != "" {
			value, withheld = r.withholding, true
		}
		r.records.Claim("claim:"+configID+"/value", []string{configID}, pipeline.SafeText(isValue(propertyPath, value, withheld), 1000), stated(evidence))
		r.remark(configID, "", propertyPath+" of "+address, attribute, r.withholding != "" || maySayASecret(propertyPath, attribute))
		r.expression(w, configID, attribute, propertyPath, entry.iterators, evidence)
		if argument {
			for _, claim := range r.records.Result().Claims[claimed:] {
				r.arguments[claim.ID] = true
			}
		}
		r.withholding = ""
	}

	// A resource that joins two others names one on each side. One that names several is not
	// read as joining every pair, which would be a guess, and as many edges as the square of
	// what it names.
	for _, rule := range r.vocabulary.JoinRules {
		if rule.OwnerType != resourceType {
			continue
		}
		from, to := namedAt[rule.FromAttribute], namedAt[rule.ToAttribute]
		if len(from) != 1 || len(to) != 1 || from[0].target == to[0].target {
			continue
		}
		relate(rule.Relationship, from[0].target, to[0].target, from[0].evidence)
		relate(rule.Relationship, from[0].target, to[0].target, to[0].evidence)
	}
	r.depend(id, w.depends)
	for _, key := range relationOrder {
		entry := relations[key]
		r.records.Relationship(entry.relationship, entry.from, entry.to, pipeline.Asserted{Evidence: capped(entry.evidence)})
	}
}

// switched records what a declaration exists by: `count` or `for_each`. The claim is about the
// declaration and about every variable and local value that decides it, so that it is found
// from either side.
func (r *reading) switched(id, address string, block Node) {
	for _, meta := range []string{"count", "for_each"} {
		attribute, found := attributeOf(block, meta)
		if !found {
			continue
		}
		evidence := r.records.Evidence(linesOf(attribute), pipeline.SafeText(meta+" of "+address, 300))
		subjects := []string{id}
		names := namesIn(attribute.Code, nil)
		for _, variable := range names.variables {
			subjects = append(subjects, r.id("config", "var."+variable))
		}
		for _, local := range names.locals {
			subjects = append(subjects, r.id("config", "local."+local))
		}
		value, withheld := statedValue(attribute, meta)
		var statement string
		on, off := onWhen.FindStringSubmatch(attribute.Expression), offWhen.FindStringSubmatch(attribute.Expression)
		switch {
		case withheld:
			statement = address + " is switched or repeated by " + meta + ", set to " + value
		case meta == "count" && on != nil:
			statement = address + " exists only if " + pipeline.SafeText(on[1], 300) + " (count = " + value + ")."
		case meta == "count" && off != nil:
			statement = address + " exists only if not (" + pipeline.SafeText(off[1], 300) + ") (count = " + value + ")."
		default:
			statement = address + " is repeated by " + meta + " = " + value + "."
		}
		r.records.Claim("claim:"+id+"/"+meta, subjects, pipeline.SafeText(statement, 1000), stated(evidence))
	}
}

// called records what a module call says about its module. Each argument sets a variable of
// the module, so that variable depends on the argument: an edge from one directory into
// another, which is dropped and reported like any other when the module declares no such
// variable. What the module declares is not known from this document; a pass over the whole
// project adds it, from what is kept here.
func (r *reading) called(block Node, id, address string, evidence core.Evidence) {
	directory, local := r.moduleDirectory(block)
	if !local {
		// "Not read" is recorded, so that it is never taken for "declares nothing".
		r.records.Claim("claim:"+id+"/not-read", []string{id},
			pipeline.SafeText(address+" is not read from a directory of this source. What it declares, and what its outputs are, is not recorded.", 1000),
			pipeline.Asserted{Status: core.Unknown})
		return
	}
	r.facts.calls = append(r.facts.calls, call{name: block.Labels[0], directory: directory, cited: citedOf(evidence)})
	for _, argument := range block.Body {
		if argument.IsBlock || metaArguments[argument.Name] {
			continue
		}
		set := r.records.Evidence(linesOf(argument), pipeline.SafeText(argument.Name+" of "+address, 300))
		variable, by := idIn(directory, "config", "var."+argument.Name), r.id("config", address+"/"+argument.Name)
		r.records.Relationship("depends_on", variable, by, stated(set))
		r.facts.sets = append(r.facts.sets, [2]string{variable, by})
	}
}

// locals reads a `locals` block: each of its attributes is a local value.
func (r *reading) locals(block Node) {
	for _, attribute := range block.Body {
		if attribute.IsBlock {
			continue
		}
		name := "local." + attribute.Name
		id := r.id("config", name)
		evidence := r.records.Evidence(linesOf(attribute), pipeline.SafeText(name, 300))
		r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
			"Local value declared in "+pipeline.SafeText(r.path, 300)+".", "", stated(evidence))
		value, withheld := statedValue(attribute, attribute.Name)
		r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(isValue(name, value, withheld), 1000), stated(evidence))
		r.remark(id, "", name, attribute, maySayASecret(name, attribute))

		w := r.valueOf(id, evidence, name, name, "value", isValue)
		r.expression(w, id, attribute, "", nil, evidence)
		r.depend(id, w.depends)
	}
}

// output reads an `output` block: a value the module hands to whoever calls it.
func (r *reading) output(block Node) {
	name := "output." + block.Labels[0]
	id := r.id("config", name)
	blockEvidence := r.records.Evidence(linesOf(block), pipeline.SafeText(name, 300))
	sensitive := isSensitive(block)
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		describedUnlessSensitive(block, sensitive, "Output value declared in "+pipeline.SafeText(r.path, 300)+"."), "",
		stated(blockEvidence))

	guarded := sensitive || secretName.MatchString(name)
	r.remark(id, "", name, block, guarded)
	r.remarks(id, name, block, guarded)
	w := r.valueOf(id, blockEvidence, name, name, "value", isValue)
	for _, entry := range propertiesOf(block.Body, "", nil) {
		attribute := entry.attribute
		if entry.block {
			continue
		}
		evidence := r.records.Evidence(linesOf(attribute), pipeline.SafeText(entry.path+" of "+name, 300))
		if entry.path != "value" {
			r.refer(id, id, attribute.Code, notReferences(entry), evidence, &w.depends)
			continue
		}
		value, withheld := statedValue(attribute, block.Labels[0])
		statement := isValue(name, value, withheld)
		if sensitive {
			statement = name + sensitiveOutputText
			// Nothing of the value is stated; what it names is still named.
			attribute.Entries = nil
		}
		r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))
		r.expression(w, id, attribute, "", entry.iterators, evidence)
	}
	r.depend(id, w.depends)
}

// intent reads a block that says what was done to something rather than what it is: `moved`,
// `removed`, `import`. It becomes configuration of its own, keyed by the address it is about,
// with a claim that states what the block states and nothing it leaves out. What was moved or
// imported is named, when it is a resource or a module of this directory. What was removed is
// no longer declared, so the block names nothing.
func (r *reading) intent(block Node) {
	about := "to"
	if block.Type == "removed" {
		about = "from"
	}
	subject, found := attributeOf(block, about)
	if !found || !address.MatchString(subject.Expression) {
		return
	}
	written := subject.Expression
	key := index.ReplaceAllString(written, "")
	name := block.Type + " " + key
	id := r.id("config", block.Type+"."+key)
	evidence := r.records.Evidence(linesOf(block), pipeline.SafeText(name, 300))
	r.records.Entity(id, "configuration", pipeline.SafeText(name, 200),
		block.Type+" block declared in "+pipeline.SafeText(r.path, 300)+".", "", stated(evidence))
	r.remark(id, "", name, block, false)
	r.remarks(id, name, block, false)

	var statement string
	switch block.Type {
	case "removed":
		statement = written + " is removed from this configuration; lifecycle.destroy is not stated."
		for _, entry := range propertiesOf(block.Body, "", nil) {
			if entry.path == "lifecycle.destroy" && !entry.block {
				statement = written + " is removed from this configuration; lifecycle.destroy is " + pipeline.SafeText(entry.attribute.Expression, 100) + "."
			}
		}
	case "moved":
		from, stated := attributeOf(block, "from")
		if !stated || !address.MatchString(from.Expression) {
			statement = written + " was moved; from where is not stated."
		} else {
			statement = written + " was moved from " + from.Expression + "."
		}
	default:
		statement = written + " is imported from what exists."
		if by, stated := attributeOf(block, "id"); stated {
			if value, withheld := statedValue(by, "id"); withheld {
				statement = written + " is imported from what exists, by an id that is set to " + value
			} else {
				statement = written + " is imported from what exists, by the id " + value + "."
			}
		}
	}
	r.records.Claim("claim:"+id+"/intent", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))

	// What the other attributes name: a variable in the id of an import.
	var unused dependencies
	for _, attribute := range block.Body {
		if attribute.IsBlock || attribute.Name == "from" || attribute.Name == "to" {
			continue
		}
		r.refer(id, id, attribute.Code, nil, r.records.Evidence(linesOf(attribute), pipeline.SafeText(attribute.Name+" of "+name, 300)), &unused)
	}
	if block.Type == "removed" {
		return
	}
	target := r.id("resource", key)
	if strings.HasPrefix(key, "module.") {
		target = r.id("module", "module."+strings.SplitN(key, ".", 3)[1])
	}
	r.records.Relationship("references", id, target,
		stated(r.records.Evidence(linesOf(subject), pipeline.SafeText(about+" of "+name, 300))))
}
