package query

import (
	pathpkg "path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// A walk for impact is wide by default: the question is "what could this reach", and a walk
// cut at two steps would answer a smaller question. Evidence is not part of the answer, so
// the walk takes none: a record that is taken with its evidence would spend the budget of an
// answer on what the answer does not hold.
var impactLimits = jsonx.Object{
	{Key: "maxDepth", Value: 8.0},
	{Key: "maxEntities", Value: 200.0},
	{Key: "maxEvidence", Value: 0.0},
	{Key: "maxTokens", Value: 200_000.0},
}

// ImpactRequestSchema is what an impact answer may be asked for.
var ImpactRequestSchema = schema.Object(
	schema.Field{Key: "entityId", Schema: core.IDSchema},
	schema.Field{Key: "limits", Schema: schema.Default(schema.Object(
		schema.Field{Key: "maxDepth", Schema: schema.Optional(schema.Int())},
		schema.Field{Key: "maxEntities", Schema: schema.Optional(schema.Int())},
		schema.Field{Key: "maxTokens", Schema: schema.Optional(schema.Int())},
	), jsonx.Object{})},
	// How many unanalysed entities are listed. All are counted.
	schema.Field{Key: "maxListed", Schema: schema.Default(schema.Int().Min(1).Max(100), 20.0)},
)

// ImpactRequest asks what depends on an entity.
type ImpactRequest struct {
	EntityID string
	// Any of maxDepth, maxEntities and maxTokens. Validated.
	Limits jsonx.Object
	// Nil for the default of 20. Validated.
	MaxListed *float64
}

// Via is an edge that takes a dependent one step closer to the target. An inferred edge is a
// weaker tie.
type Via struct {
	// Empty for ViaDeclared, which is not an edge.
	RelationshipID string
	Type           string
	Status         string
	To             string
}

// ViaDeclared is the type of a Via that says the dependent is declared in the target, a file or
// a directory (ADR 0107).
const ViaDeclared = "declared_in"

// How many entities a walk of an impact may start from (core.RetrievalRequest); what a directory
// declares beyond them is where the walk would go on.
const maxSeeds = 50

// Dependent is an entity that depends on the target.
type Dependent struct {
	ID   string
	Type string
	Name string
	// Edges between it and the target, on a shortest path.
	Distance int
	Via      []Via
}

// NotAnalysed is something recorded as unknown about an entity of the target's kind.
type NotAnalysed struct {
	ClaimID    string
	SubjectIDs []string
	Statement  string
}

// Impact is what depends on an entity, and what makes that answer incomplete.
type Impact struct {
	TargetID, TargetType, TargetName string
	// What depends on the target, directly or through others, nearest first.
	Dependents []Dependent
	// The identifiers of the dependents of each kind (GroupCode, GroupTest, GroupDocument),
	// nearest first, and the records of the conflicts among them (ADR 0063).
	Groups    map[string][]string
	Conflicts []string
	// What is unknown, disputed or uncheckable among the target and its dependents.
	Gaps []core.Gap
	// Entities of the target's kind, outside the walk, about which something is recorded as
	// unknown. If what is unknown is what they depend on, they may depend on the target too.
	NotAnalysedTotal  int
	NotAnalysedListed []NotAnalysed
	LimitsHit         []string
	Frontier          []string
	// The limits the walk was given.
	limits map[string]int
	// What was not analysed or could not be tied about the target itself, as the caller knows it
	// (a constant whose uses are not read, a value whose variable is not found).
	Unanalysed []Reason
	// True only when no limit cut the walk, nothing in it is in doubt, no entity of the target's
	// kind has an unknown recorded, and nothing of the target is unanalysed. Otherwise the list of
	// dependents is a lower bound.
	Complete bool
}

// Leave says that something of the target was not analysed: the answer is not complete (the
// eighth interviews).
func (i *Impact) Leave(reason Reason) {
	i.Unanalysed = append(i.Unanalysed, reason)
	i.Complete = false
}

// SetBy counts a record that sets the value of the target, a variable, in an environment with what
// depends on it, a step from it (the ninth interviews): a line of a file of values, or the
// argument of a call of the module, by the relationship that says so when one does.
func (i *Impact) SetBy(entity *core.Entity, relationshipID, status string) {
	at := 0
	for position, dependent := range i.Dependents {
		if dependent.ID == entity.ID {
			return
		}
		if dependent.Distance <= 1 {
			at = position + 1
		}
	}
	set := Dependent{ID: entity.ID, Type: entity.Type, Name: entity.Name, Distance: 1, Via: []Via{{RelationshipID: relationshipID, Type: ViaSets, Status: status, To: i.TargetID}}}
	i.Dependents = slices.Insert(i.Dependents, at, set)
	if i.Groups == nil {
		i.Groups = map[string][]string{}
	}
	i.Groups[GroupCode] = append(i.Groups[GroupCode], entity.ID)
}

// ViaSets is the type of a Via that says the dependent sets the value of the target, a variable,
// in an environment (SetBy).
const ViaSets = "sets"

// ImpactOf returns what depends on an entity: everything with an edge that points at it, and
// everything that depends on those. The answer says what makes it incomplete, because "nothing
// depends on this" must never be read from "nobody looked" (ADR 0007). The failure codes are
// invalid_request and unknown_entity.
func ImpactOf(index *core.Index, graph *core.Graph, request ImpactRequest) (*Impact, *core.Failure) {
	input := jsonx.Object{{Key: "entityId", Value: request.EntityID}}
	if request.Limits != nil {
		input = append(input, jsonx.Member{Key: "limits", Value: request.Limits})
	}
	if request.MaxListed != nil {
		input = append(input, jsonx.Member{Key: "maxListed", Value: *request.MaxListed})
	}
	parsed, issues := schema.Parse(ImpactRequestSchema, input)
	if len(issues) > 0 {
		return nil, &core.Failure{Code: "invalid_request", Message: schema.Prettify(issues)}
	}
	valid := parsed.(jsonx.Object)
	entityID := request.EntityID
	listedValue, _ := valid.Get("maxListed")
	maxListed := int(listedValue.(float64))
	target := graph.Entity(entityID)
	if target == nil {
		return nil, &core.Failure{Code: "unknown_entity", Message: `No entity "` + entityID + `" in the index`}
	}
	// The defaults for impact, with what was asked for in their place.
	limits := append(jsonx.Object(nil), impactLimits...)
	requested, _ := valid.Get("limits")
	for _, member := range requested.(jsonx.Object) {
		for i := range limits {
			if limits[i].Key == member.Key {
				limits[i].Value = member.Value
			}
		}
	}
	pathOf := func(entity *core.Entity) string {
		if len(entity.EvidenceIDs) > 0 {
			if resolved := graph.Evidence(entity.EvidenceIDs[0]); resolved != nil {
				return resolved.Record.Locator.Path
			}
		}
		return ""
	}
	// What the target implements and the package it is in change with it (ADR 0063): one step
	// along the edges that leave it, then against the edges as from the target.
	seeds := []string{entityID}
	lifted := map[string]*core.Relationship{}
	packages := map[string]bool{}
	for _, edge := range graph.RelationshipsOf(entityID) {
		if edge.From != entityID || lifted[edge.To] != nil || edge.To == entityID {
			continue
		}
		to := graph.Entity(edge.To)
		if to == nil {
			continue
		}
		inPackage := edge.Type == "part_of" && codePackageTypes[to.Type]
		if edge.Type == "implements" || inPackage {
			lifted[edge.To] = edge
			packages[edge.To] = inPackage
			seeds = append(seeds, edge.To)
		}
	}
	// What a file or a directory declares changes with it (ADR 0107): every record of a core type
	// whose first line is in it. A setting of what is declared is reached from that.
	declared := map[string]bool{}
	var beyondSeeds []string
	if within := declaresIn(target); within != nil {
		candidates := map[string]bool{}
		var order []string
		for _, entity := range graph.Entities() {
			coreType := graph.CoreTypeOf(entity.Type)
			if entity.ID == entityID || lifted[entity.ID] != nil || coreType == "" || coreType == "project" || !within(pathOf(entity)) {
				continue
			}
			candidates[entity.ID] = true
			order = append(order, entity.ID)
		}
		for _, id := range order {
			if owner := ownerOf(graph, id); owner != "" && candidates[owner] {
				continue
			}
			if len(seeds) >= maxSeeds {
				beyondSeeds = append(beyondSeeds, id)
				continue
			}
			declared[id] = true
			seeds = append(seeds, id)
		}
	}
	// A document is affected, and what only mentions a document is not (ADR 0107): the walk goes on
	// against the edges, but not along a reference to a document that is not a seed.
	isDocument := func(entity *core.Entity) bool {
		return kindOf(graph.CoreTypeOf(entity.Type), pathOf(entity)) == GroupDocument
	}
	seed := map[string]bool{}
	for _, id := range seeds {
		seed[id] = true
	}
	// A constant is a line of its file and is not walked to (ADR 0176): the constants of a
	// package would fill the walk before what depends on it.
	follows := func(at *core.Entity, edge *core.Relationship) bool {
		if from := graph.Entity(edge.From); from != nil && from.Type == constantType {
			return false
		}
		return edge.To == at.ID && (seed[at.ID] || edge.Type != "references" || !isDocument(at))
	}
	walk, failure := core.RetrieveContext(graph, core.RetrievalRequest{SeedIDs: seeds, Direction: core.DirectionIncoming, Limits: limits, Follows: follows})
	if failure != nil {
		return nil, &core.Failure{Code: "invalid_request", Message: failure.Message}
	}
	// Of a package the target is in, only its tests are affected among its own files.
	followed := func(edge *core.Relationship) bool {
		if edge.Type != "part_of" || !packages[edge.To] {
			return true
		}
		from := graph.Entity(edge.From)
		return from != nil && isTest(pathOf(from))
	}
	// Distances over the edges of the walk, each followed from its end to its start.
	distance := map[string]int{entityID: 0}
	queue := []string{entityID}
	for _, id := range seeds[1:] {
		distance[id] = 1
		queue = append(queue, id)
	}
	for position := 0; position < len(queue); position++ {
		current := queue[position]
		for _, edge := range walk.Relationships {
			if edge.To != current || !followed(edge) {
				continue
			}
			if _, seen := distance[edge.From]; seen {
				continue
			}
			distance[edge.From] = distance[current] + 1
			queue = append(queue, edge.From)
		}
	}
	dependents := []Dependent{}
	groups := map[string][]string{GroupCode: {}, GroupTest: {}, GroupDocument: {}}
	for _, entity := range walk.Entities {
		steps, reached := distance[entity.ID]
		// A constant of a file is a line of it, not something that depends on it (ADR 0176).
		if entity.ID == entityID || !reached || entity.Type == constantType {
			continue
		}
		dependent := Dependent{ID: entity.ID, Type: entity.Type, Name: entity.Name, Distance: steps, Via: []Via{}}
		if edge := lifted[entity.ID]; edge != nil {
			dependent.Via = append(dependent.Via, Via{RelationshipID: edge.ID, Type: edge.Type, Status: edge.Status, To: edge.To})
		}
		if declared[entity.ID] {
			dependent.Via = append(dependent.Via, Via{Type: ViaDeclared, Status: entity.Status, To: entityID})
		}
		for _, edge := range walk.Relationships {
			if edge.From != entity.ID || !followed(edge) {
				continue
			}
			if nearer, known := distance[edge.To]; known && nearer == steps-1 {
				dependent.Via = append(dependent.Via, Via{RelationshipID: edge.ID, Type: edge.Type, Status: edge.Status, To: edge.To})
			}
		}
		dependents = append(dependents, dependent)
	}
	sort.SliceStable(dependents, func(i, j int) bool {
		if dependents[i].Distance != dependents[j].Distance {
			return dependents[i].Distance < dependents[j].Distance
		}
		return jstext.Less(dependents[i].ID, dependents[j].ID)
	})
	for _, dependent := range dependents {
		entity := graph.Entity(dependent.ID)
		kind := kindOf(graph.CoreTypeOf(entity.Type), pathOf(entity))
		groups[kind] = append(groups[kind], dependent.ID)
	}
	// A disagreement a claim says and a relationship draws is one, the claim's (ADR 0084).
	said := SaidTwice(index)
	gaps := []core.Gap{}
	for _, gap := range walk.Gaps {
		if _, twice := said[gap.RecordID]; !twice {
			gaps = append(gaps, gap)
		}
	}
	conflicts := []string{}
	for _, gap := range gaps {
		if gap.Kind == "conflict" {
			conflicts = append(conflicts, gap.RecordID)
		}
	}

	// Entities of the target's kind: those under the same core type, or of the same type.
	var peers []string
	underCoreType := false
	for _, coreType := range core.CoreEntityTypes {
		candidates := graph.EntitiesOfCoreType(coreType)
		for _, entity := range candidates {
			underCoreType = underCoreType || entity.ID == entityID
		}
		if underCoreType {
			for _, entity := range candidates {
				peers = append(peers, entity.ID)
			}
			break
		}
	}
	if !underCoreType {
		for i := range index.Entities {
			if index.Entities[i].Type == target.Type {
				peers = append(peers, index.Entities[i].ID)
			}
		}
	}
	walked := map[string]bool{}
	for _, entity := range walk.Entities {
		walked[entity.ID] = true
	}
	outside := map[string]bool{}
	for _, id := range peers {
		if !walked[id] {
			outside[id] = true
		}
	}
	var unknownElsewhere []*core.Claim
	for i := range index.Claims {
		claim := &index.Claims[i]
		if claim.Status != core.Unknown {
			continue
		}
		for _, id := range claim.SubjectIDs {
			if outside[id] {
				unknownElsewhere = append(unknownElsewhere, claim)
				break
			}
		}
	}
	sort.SliceStable(unknownElsewhere, func(i, j int) bool { return jstext.Less(unknownElsewhere[i].ID, unknownElsewhere[j].ID) })

	// Evidence is not part of this answer, so a cut in the evidence is not a cut in it.
	limitsHit := []string{}
	for _, limit := range walk.Truncation.LimitsHit {
		if limit != "maxEvidence" {
			limitsHit = append(limitsHit, limit)
		}
	}
	frontier := walk.Truncation.Frontier
	if len(beyondSeeds) > 0 {
		limitsHit = append(limitsHit, "maxSeeds")
		frontier = append(append([]string{}, beyondSeeds...), frontier...)
	}
	impact := &Impact{
		TargetID: target.ID, TargetType: target.Type, TargetName: target.Name,
		Dependents:        dependents,
		Groups:            groups,
		Conflicts:         conflicts,
		Gaps:              gaps,
		NotAnalysedTotal:  len(unknownElsewhere),
		NotAnalysedListed: []NotAnalysed{},
		LimitsHit:         limitsHit,
		Frontier:          frontier,
		limits:            map[string]int{"maxDepth": walk.Limits.MaxDepth, "maxEntities": walk.Limits.MaxEntities, "maxTokens": walk.Limits.MaxTokens},
		Complete:          len(limitsHit) == 0 && len(gaps) == 0 && len(unknownElsewhere) == 0,
	}
	for _, claim := range unknownElsewhere[:min(len(unknownElsewhere), maxListed)] {
		impact.NotAnalysedListed = append(impact.NotAnalysedListed, NotAnalysed{ClaimID: claim.ID, SubjectIDs: claim.SubjectIDs, Statement: claim.Statement})
	}
	return impact, nil
}

// JSON returns the impact as a JSON object.
func (i *Impact) JSON() any {
	dependents := make([]any, len(i.Dependents))
	for position, dependent := range i.Dependents {
		via := make([]any, len(dependent.Via))
		for at, edge := range dependent.Via {
			object := jsonx.Object{}
			if edge.RelationshipID != "" {
				object = append(object, jsonx.Member{Key: "relationshipId", Value: edge.RelationshipID})
			}
			object = append(object, jsonx.Member{Key: "type", Value: edge.Type}, jsonx.Member{Key: "status", Value: edge.Status}, jsonx.Member{Key: "to", Value: edge.To})
			via[at] = object
		}
		dependents[position] = jsonx.Object{
			{Key: "id", Value: dependent.ID},
			{Key: "type", Value: dependent.Type},
			{Key: "name", Value: dependent.Name},
			{Key: "distance", Value: dependent.Distance},
			{Key: "via", Value: via},
		}
	}
	gaps := make([]any, len(i.Gaps))
	for position, gap := range i.Gaps {
		gaps[position] = gap
	}
	listed := make([]any, len(i.NotAnalysedListed))
	for position, item := range i.NotAnalysedListed {
		listed[position] = jsonx.Object{
			{Key: "claimId", Value: item.ClaimID},
			{Key: "subjectIds", Value: item.SubjectIDs},
			{Key: "statement", Value: item.Statement},
		}
	}
	groups, counts := jsonx.Object{}, jsonx.Object{}
	for _, kind := range GroupOrder {
		groups = append(groups, jsonx.Member{Key: kind, Value: i.Groups[kind]})
		counts = append(counts, jsonx.Member{Key: kind, Value: len(i.Groups[kind])})
	}
	counts = append(counts, jsonx.Member{Key: "conflict", Value: len(i.Conflicts)})
	incomplete := []any{}
	for _, reason := range i.Incomplete() {
		incomplete = append(incomplete, jsonx.Object{{Key: "reason", Value: reason.Reason}, {Key: "detail", Value: reason.Detail}, {Key: "resolve", Value: reason.Resolve}})
	}
	return jsonx.Object{
		{Key: "target", Value: jsonx.Object{{Key: "id", Value: i.TargetID}, {Key: "type", Value: i.TargetType}, {Key: "name", Value: i.TargetName}}},
		{Key: "counts", Value: counts},
		{Key: "groups", Value: groups},
		{Key: "conflicts", Value: i.Conflicts},
		{Key: "dependents", Value: dependents},
		{Key: "gaps", Value: gaps},
		{Key: "notAnalysed", Value: jsonx.Object{{Key: "total", Value: i.NotAnalysedTotal}, {Key: "listed", Value: listed}}},
		{Key: "truncation", Value: jsonx.Object{{Key: "limitsHit", Value: i.LimitsHit}, {Key: "frontier", Value: i.Frontier}}},
		{Key: "complete", Value: i.Complete},
		{Key: "incomplete", Value: incomplete},
	}
}

// The kinds an impact is said by (ADR 0063).
const (
	GroupCode     = "code"
	GroupTest     = "test"
	GroupDocument = "document"
)

// GroupOrder is the order the kinds are said in.
var GroupOrder = []string{GroupCode, GroupTest, GroupDocument}

// The options of the command line for the limits of a walk, and the most each may be
// (core.RetrievalLimitsSchema).
var (
	limitFlags = map[string]string{"maxDepth": "depth", "maxEntities": "max-entities", "maxTokens": "max-tokens"}
	limitMost  = map[string]int{"maxDepth": 8, "maxEntities": 500, "maxTokens": 200_000}
)

// declaresIn is whether a path is in a file or a directory the target is, or nil when the target
// is neither.
func declaresIn(target *core.Entity) func(path string) bool {
	switch {
	case target.Type == "code:file":
		return func(path string) bool { return path == target.Name }
	case codePackageTypes[target.Type] && target.Name == ".":
		return func(path string) bool { return path != "" }
	case codePackageTypes[target.Type]:
		prefix := target.Name + "/"
		return func(path string) bool { return strings.HasPrefix(path, prefix) }
	}
	return nil
}

// ownerOf is what a setting is part of, a resource or a component, or "" for what is not a
// setting.
func ownerOf(graph *core.Graph, id string) string {
	entity := graph.Entity(id)
	if entity == nil || graph.CoreTypeOf(entity.Type) != "configuration" {
		return ""
	}
	for _, edge := range graph.RelationshipsOf(id) {
		if edge.Type == "part_of" && edge.From == id {
			if parent := graph.Entity(edge.To); parent != nil {
				if coreType := graph.CoreTypeOf(parent.Type); coreType == "resource" || coreType == "component" {
					return parent.ID
				}
			}
		}
	}
	return ""
}

// The types of a package of code: a file part of one changes it.
var codePackageTypes = map[string]bool{"code:directory": true, "code:package": true}

// The core types of what is written about a system rather than what it is made of.
var documentCoreTypes = map[string]bool{"decision": true, "requirement": true, "issue": true, "risk": true, "capability": true, "constraint": true}

var (
	documentPath = jstext.MustCompile(`\.(md|markdown|txt|adoc|rst)$`, "i")
	// How tests are named, by file or by the directory they lie in.
	testPath = jstext.MustCompile(`(_test\.go|\.(test|spec)\.[cm]?[jt]sx?|(^|\/)test_[^/]*\.py|_test\.py|Test\.java|Tests?\.cs)$|(^|\/)(test|tests|__tests__)\/`, "i")
)

func isTest(path string) bool { return path != "" && testPath.MatchString(path) }

// kindOf is the kind of a dependent: by its core type when it has one (a component is code
// wherever it is written down), otherwise by the path it is found at.
func kindOf(coreType, path string) string {
	switch {
	case documentCoreTypes[coreType]:
		return GroupDocument
	case coreType != "":
		return GroupCode
	case isTest(path):
		return GroupTest
	case documentPath.MatchString(path):
		return GroupDocument
	}
	return GroupCode
}

// Counts are the number of dependents of each kind.
func (i *Impact) Counts() map[string]int {
	out := map[string]int{}
	for _, kind := range GroupOrder {
		out[kind] = len(i.Groups[kind])
	}
	return out
}

// Reason is one reason an impact is incomplete, and what to run to resolve it.
type Reason struct {
	// limit, gap or not_analysed, or what a caller left (Leave).
	Reason  string
	Detail  string
	Resolve string
}

// Incomplete are the reasons the answer is incomplete, each with how to resolve it (ADR 0063).
func (i *Impact) Incomplete() []Reason {
	var out []Reason
	if len(i.LimitsHit) > 0 {
		// A limit below its most is raised; one at its most is gone past by going on from where
		// the walk stopped.
		var raise []string
		for _, limit := range i.LimitsHit {
			if flag, most := limitFlags[limit], limitMost[limit]; flag != "" && i.limits[limit] < most {
				raise = append(raise, "--"+flag+" "+strconv.Itoa(most))
			}
		}
		resolve := "atlas impact " + i.TargetID + " " + strings.Join(raise, " ")
		if len(raise) == 0 && len(i.Frontier) > 0 {
			resolve = "the limits are at their most; go on from where the walk stopped: atlas impact " + i.Frontier[0]
		}
		out = append(out, Reason{Reason: "limit", Detail: strings.Join(i.LimitsHit, ", "), Resolve: resolve})
	}
	if len(i.Gaps) > 0 {
		var records []string
		for _, gap := range i.Gaps {
			records = append(records, gap.RecordID)
		}
		out = append(out, Reason{Reason: "gap", Detail: strings.Join(records, ", "),
			Resolve: "atlas inspect <id> on each, and record what is unknown or disputed in the sources"})
	}
	if i.NotAnalysedTotal > 0 {
		var subjects []string
		for _, item := range i.NotAnalysedListed {
			subjects = append(subjects, item.SubjectIDs...)
		}
		out = append(out, Reason{Reason: "not_analysed", Detail: strings.Join(subjects, ", "),
			Resolve: "atlas inspect <id> on each: what is unknown about them may be that they depend on " + i.TargetID})
	}
	return append(out, i.Unanalysed...)
}

// AtMost is the request of an impact a limit cut, with each limit it hit that is below its most
// raised to it, and the options that ask for that; false when no limit it hit can be raised (the
// ninth interviews).
func (i *Impact) AtMost() (ImpactRequest, string, bool) {
	limits := jsonx.Object{}
	var raise []string
	for name, value := range i.limits {
		most := limitMost[name]
		if slices.Contains(i.LimitsHit, name) && limitFlags[name] != "" && value < most {
			value = most
		}
		limits = append(limits, jsonx.Member{Key: name, Value: float64(value)})
	}
	slices.SortFunc(limits, func(a, b jsonx.Member) int { return strings.Compare(a.Key, b.Key) })
	for _, limit := range i.LimitsHit {
		if flag, most := limitFlags[limit], limitMost[limit]; flag != "" && i.limits[limit] < most {
			raise = append(raise, "--"+flag+" "+strconv.Itoa(most))
		}
	}
	return ImpactRequest{EntityID: i.TargetID, Limits: limits}, strings.Join(raise, " "), len(raise) > 0
}

// How many tests the page of a file names to look at first (the ninth interviews).
const fileFirstTests = 3

// FileImpacts are what a change of each file of code reaches, by the ID of the file, as the page of
// the file says it (the ninth interviews): the counts, whether they are complete and why not, and
// the first tests to look at with why. Nil when no file is of code.
func FileImpacts(index *core.Index, graph *core.Graph, reading TestReading) any {
	// A test is read once, however many files it is a test of.
	if text := reading.Text; text != nil {
		type read struct {
			text string
			ok   bool
		}
		kept := map[string]read{}
		reading.Text = func(id string) (string, bool) {
			if known, found := kept[id]; found {
				return known.text, known.ok
			}
			content, ok := text(id)
			kept[id] = read{content, ok}
			return content, ok
		}
	}
	out := jsonx.Object{}
	for _, entity := range graph.Entities() {
		if entity.Type != "code:file" || documentPath.MatchString(entity.Name) {
			continue
		}
		impact, failure := ImpactOf(index, graph, ImpactRequest{EntityID: entity.ID})
		if failure != nil {
			continue
		}
		counts := impact.Counts()
		reasons := []string{}
		for _, reason := range impact.Incomplete() {
			if !slices.Contains(reasons, reason.Reason) {
				reasons = append(reasons, reason.Reason)
			}
		}
		first := FirstTests(graph, impact, reading)
		tests := []any{}
		for _, test := range first[:min(len(first), fileFirstTests)] {
			tests = append(tests, test.JSON())
		}
		out = append(out, jsonx.Member{Key: entity.ID, Value: jsonx.Object{
			{Key: "counts", Value: jsonx.Object{{Key: "code", Value: counts[GroupCode]}, {Key: "test", Value: counts[GroupTest]}, {Key: "document", Value: counts[GroupDocument]}}},
			{Key: "complete", Value: impact.Complete}, {Key: "incomplete", Value: reasons}, {Key: "firstTests", Value: tests},
		}})
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortStableFunc(out, func(a, b jsonx.Member) int { return jstext.Compare(a.Key, b.Key) })
	return out
}

// The most tests an impact names to look at first (ADR 0176).
const maxFirstTests = 10

// Words of a name too common to tie a test to what is changed.
var commonNameWords = map[string]bool{"main": true, "index": true, "test": true, "tests": true, "util": true, "utils": true, "doc": true, "types": true, "default": true}

// Why a test is among those to look at first (the ninth interviews), nearest first.
const (
	// Its text names a name the target declares.
	TestUses = "uses"
	// An edge leads from it straight to the target.
	TestImports = "imports"
	// It is in the directory of the target.
	TestSamePackage = "same_package"
	// Its file name, or the names of the tests it declares, hold a word of the name of the target.
	TestName = "name"
	// None of those: it is among the nearest by the path of dependencies.
	TestNearest = "nearest"
)

// The shortest name a test is said to use: a shorter one is too common a word.
const minUsedName = 4

// How many of the nearest by the path of dependencies alone are looked at first.
const nearestFirstTests = 3

// FirstTest is a test of an impact to look at first, and why.
type FirstTest struct {
	ID  string
	Why string
	// The name the target declares that its text uses, for TestUses.
	Uses string
	// The edges between it and the target, and the dependent it reaches the target through.
	Distance int
	Through  string
	// The name of what it reaches the target through.
	ThroughName string
}

// TestReading is what a caller may read to choose the tests to look at first: the names a target
// declares and the text of a test, each false or nil where it is not read.
type TestReading struct {
	Declared func(targetID string) []string
	Text     func(id string) (string, bool)
}

// JSON returns a test to look at first as a JSON object.
func (f FirstTest) JSON() any {
	out := jsonx.Object{{Key: "id", Value: f.ID}, {Key: "why", Value: f.Why}, {Key: "distance", Value: f.Distance}}
	if f.Uses != "" {
		out = append(out, jsonx.Member{Key: "uses", Value: f.Uses})
	}
	if f.Through != "" {
		out = append(out, jsonx.Member{Key: "through", Value: f.Through})
	}
	return out
}

// FirstTestIDs are the IDs of tests to look at first.
func FirstTestIDs(tests []FirstTest) []string {
	out := make([]string, len(tests))
	for i, test := range tests {
		out[i] = test.ID
	}
	return out
}

// FirstTests are the tests of an impact a reader looks at first (ADR 0176, the ninth
// interviews), each with why: those whose text uses a name the target declares and those an edge
// leads from straight to it, then those of its package, then those named for it, nearest first
// and at most maxFirstTests; where fewer than nearestFirstTests are, the nearest by the path of
// dependencies follow. Within a reason, the one whose name holds a word of the name of the target
// comes first, then the nearer.
func FirstTests(graph *core.Graph, impact *Impact, reading TestReading) []FirstTest {
	target := graph.Entity(impact.TargetID)
	if target == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, word := range nameWordsOf(strings.TrimSuffix(pathpkg.Base(target.Name), pathpkg.Ext(target.Name))) {
		if len(word) >= 3 && !commonNameWords[word] {
			wanted[word] = true
		}
	}
	var declared []string
	if reading.Declared != nil {
		for _, name := range reading.Declared(impact.TargetID) {
			if len(name) >= minUsedName && !slices.Contains(declared, name) {
				declared = append(declared, name)
			}
		}
	}
	byID := map[string]Dependent{}
	for _, dependent := range impact.Dependents {
		byID[dependent.ID] = dependent
	}
	directory := pathpkg.Dir(target.Name)
	if strings.HasPrefix(target.ID, "dir:") {
		directory = target.Name
	}
	rank := map[string]int{TestUses: 0, TestImports: 0, TestSamePackage: 1, TestName: 2, TestNearest: 3}
	type candidate struct {
		test  FirstTest
		named bool
		at    int
	}
	var candidates []candidate
	for at, id := range impact.Groups[GroupTest] {
		entity := graph.Entity(id)
		if entity == nil {
			continue
		}
		held := func(words []string) bool {
			return slices.ContainsFunc(words, func(word string) bool { return wanted[word] })
		}
		named := held(nameWordsOf(strings.TrimSuffix(pathpkg.Base(entity.Name), pathpkg.Ext(entity.Name))))
		for _, claim := range graph.ClaimsAbout(id) {
			if names, ok := strings.CutPrefix(claim.Statement, "It declares: "); ok {
				names, _, _ = strings.Cut(names, " (")
				named = named || held(nameWordsOf(names))
			}
		}
		dependent := byID[id]
		test := FirstTest{ID: id, Why: TestNearest, Distance: dependent.Distance}
		for _, via := range dependent.Via {
			if via.To != id && via.To != impact.TargetID && test.Through == "" {
				test.Through = via.To
			}
		}
		used := ""
		if len(declared) > 0 && reading.Text != nil {
			if text, read := reading.Text(id); read {
				// The longest name it uses says most of what it uses.
				// A name a Go file does not export is used only in its package.
				samePackage := pathpkg.Dir(entity.Name) == directory
				for _, name := range declared {
					unexported := strings.HasSuffix(target.Name, ".go") && name[0] >= 'a' && name[0] <= 'z'
					if len(name) > len(used) && (samePackage || !unexported) && namesWord(text, name) {
						used = name
					}
				}
			}
		}
		switch {
		case used != "":
			test.Why, test.Uses = TestUses, used
		case slices.ContainsFunc(dependent.Via, func(via Via) bool { return via.To == impact.TargetID && via.Type != "part_of" }):
			test.Why = TestImports
		case strings.HasPrefix(id, "file:") && pathpkg.Dir(entity.Name) == directory:
			test.Why = TestSamePackage
		case named:
			test.Why = TestName
		}
		if test.Why != TestNearest || test.Distance <= 1 {
			test.Through = ""
		}
		if through := graph.Entity(test.Through); through != nil {
			test.ThroughName = through.Name
		}
		candidates = append(candidates, candidate{test: test, named: named, at: at})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		switch {
		case rank[a.test.Why] != rank[b.test.Why]:
			return rank[a.test.Why] - rank[b.test.Why]
		case a.named != b.named:
			if a.named {
				return -1
			}
			return 1
		case a.test.Distance != b.test.Distance:
			return a.test.Distance - b.test.Distance
		}
		return a.at - b.at
	})
	var out []FirstTest
	for _, c := range candidates {
		if len(out) == maxFirstTests || (c.test.Why == TestNearest && len(out) >= nearestFirstTests) {
			break
		}
		out = append(out, c.test)
	}
	return out
}

// namesWord says whether a text uses a name as code does: the whole name, called, built or
// selected from (followed by `(`, `{`, `[` or `.`), not a word of a sentence.
func namesWord(text, word string) bool {
	identifier := func(b byte) bool {
		return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		at += from
		end := at + len(word)
		selected := end+1 < len(text) && text[end] == '.' && identifier(text[end+1])
		if (at == 0 || !identifier(text[at-1]) && text[at-1] != '.') && end < len(text) && (strings.IndexByte("({[", text[end]) >= 0 || selected) {
			return true
		}
		from = at + 1
	}
}

var nameBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z]+)([A-Z][a-z])`)

// nameWordsOf are the words of names in camel case, with underscores, hyphens or dots, in lower
// case.
func nameWordsOf(text string) []string {
	spaced := nameBoundary.ReplaceAllString(text, "$1$3 $2$4")
	return strings.FieldsFunc(jstext.ToLower(spaced), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x7f)
	})
}
