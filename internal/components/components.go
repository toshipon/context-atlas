// Package components works out the architecture of a project at the level a reader starts
// from (ADR 0027, ADR 0028): for each environment, the components its resources make up, and
// the flows between them. A component is the resources of the module instances or stacks that
// are one thing to a reader: the calls of one module, or calls whose names say they are the
// same thing (`cost_budget` and `cost_management_budget`), of one family (networking,
// containers, messaging, ...). Resources declared in the environment itself make one component
// per family. A flow is every relationship from a resource or a setting of one component to one
// of another, counted by type and status.
//
// The result is a view, worked out from the index each time and stored nowhere. The grouping
// is a rule, not a record, and every component lists the resources it was made of.
//
// The package computes. It is handed a graph and returns values.
package components

import (
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// MaxBoxes is the number of components an environment is drawn with at most before it is
// drawn by family.
const MaxBoxes = 30

// SplitAbove is the number of resources a module instance or a stack holds at most and is still
// one component. A larger one is a component per family.
const SplitAbove = 15

// Supporting families serve what another resource of the same instance is for.
var supporting = map[string]bool{"networking": true, "identity": true, "secrets": true, "monitoring": true, "management": true, "cost": true, Other: true}

// dominant is the family with the most resources, a family that is not only supporting before
// one that is, and the earlier in the order of Families on a tie.
func dominant(counts map[string]int) string {
	best := ""
	better := func(family string) bool {
		if best == "" {
			return true
		}
		if supporting[family] != supporting[best] {
			return !supporting[family]
		}
		return counts[family] > counts[best]
	}
	for _, family := range Families {
		if counts[family] > 0 && better(family) {
			best = family
		}
	}
	return best
}

// Other is the family of a resource no prefix names.
const Other = "other"

// Families lists the family names in the order they are drawn, from where a request enters to
// what watches over the rest.
var Families = []string{"edge", "networking", "compute", "containers", "messaging", "database", "storage", "secrets", "identity", "monitoring", "management", "cost", Other}

// Options of one architecture.
type Options struct {
	// Prefix of a resource type to family. The longest prefix that matches wins.
	Families map[string]string
	// What a source calls the type of an entity: `azurerm_container_app`, `AWS::SQS::Queue`.
	ResourceTypeOf func(*core.Entity) string
}

// Component is the resources of the instances that are one thing, of one family, in one
// environment.
type Component struct {
	// Unique in the architecture.
	ID string
	// The same component in another environment has the same key.
	Key string
	// The module calls and stacks it was made of, by name; none for resources declared in the
	// environment itself.
	Instances []Instance
	Family    string
	// Entity IDs, in ID order.
	Resources []string
	// Resource types by how many of the resources are of each, most first.
	ResourceTypes []Count
}

// Instance is a module call or a stack, by its name without `module.` and its entity.
type Instance struct {
	Name, ID string
}

// Count is a name and how many.
type Count struct {
	Name  string
	Count int
}

// Flow is the relationships from one component to another.
type Flow struct {
	From, To string
	Count    int
	// By relationship type, and by status, most first.
	Types    []Count
	Statuses []Count
	// The first relationships, in ID order, for a reader to follow.
	RelationshipIDs []string
	// The same, for each type of relationship, in the order of Types (ADR 0125).
	ByType []TypeFlow
}

// TypeFlow is the relationships of one type of a flow.
type TypeFlow struct {
	Type            string
	Count           int
	Statuses        []Count
	RelationshipIDs []string
}

// addType counts relationships of a type into a flow, by status, keeping the first IDs.
func (f *Flow) addType(kind string, count int, statuses []Count, ids []string) {
	at := -1
	for i := range f.ByType {
		if f.ByType[i].Type == kind {
			at = i
		}
	}
	if at < 0 {
		f.ByType = append(f.ByType, TypeFlow{Type: kind})
		at = len(f.ByType) - 1
	}
	typed := &f.ByType[at]
	typed.Count += count
	for _, status := range statuses {
		add(&typed.Statuses, status.Name, status.Count)
	}
	for _, id := range ids {
		if len(typed.RelationshipIDs) < maxRelationshipIDs {
			typed.RelationshipIDs = append(typed.RelationshipIDs, id)
		}
	}
}

// FamilyGroup is the components of one family, as a box when an environment has more than
// MaxBoxes components.
type FamilyGroup struct {
	Family     string
	Components []string
	Resources  int
}

// Environment is a place that holds infrastructure and that nothing calls into.
type Environment struct {
	ID       string
	SourceID string
	// The directory, `.` for the root of the source.
	Path string
	// The last part of the path.
	Name       string
	Components []Component
	Flows      []Flow
	// Families and the flows between them, for an environment drawn by family.
	Groups      []FamilyGroup
	GroupFlows  []Flow
	ByFamily    bool
	Revision    string
	Resources   int
	Unassigned  int
	SharedPaths []string
}

// Architecture is the environments of a project.
type Architecture struct {
	Environments []Environment
}

// Relationships a flow keeps the IDs of, at most.
const maxRelationshipIDs = 20

type place struct{ sourceID, path string }

func (p place) key() string { return p.sourceID + "/" + p.path }

func directoryOf(path string) string {
	slash := strings.LastIndexByte(path, '/')
	if slash < 0 {
		return "."
	}
	return path[:slash]
}

func lastPart(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// FamilyOf says what a resource type is for, by the longest prefix of the table that matches.
func FamilyOf(families map[string]string, resourceType string) string {
	best, family := -1, Other
	for prefix, name := range families {
		if len(prefix) > best && strings.HasPrefix(resourceType, prefix) {
			best, family = len(prefix), name
		}
	}
	return family
}

type instance struct {
	root    *core.Entity
	name    string
	members map[string]bool
	visited map[string]bool
	modules map[place]bool
	// The modules the call leads into itself, not through another call.
	direct   map[place]bool
	families map[string]*Component
	primary  *Component
}

// world is what every environment is worked out from.
type world struct {
	graph                   *core.Graph
	index                   *core.Index
	placeOf                 map[string]place
	callsInto, partsOf      map[string][]string
	parentOf                map[string]string
	isResource, isComponent func(string) bool
	resourceTypeOf          func(*core.Entity) string
	families                map[string]string
}

// build is an environment while it is worked out: its instances, each by family.
type build struct {
	at         place
	instances  []*instance
	instanceOf map[string]*instance
	revisions  map[string]int
}

// Of works out the architecture of a graph.
func Of(index *core.Index, graph *core.Graph, options Options) Architecture {
	placeOf := map[string]place{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		for _, id := range entity.EvidenceIDs {
			if resolved := graph.Evidence(id); resolved != nil {
				placeOf[entity.ID] = place{resolved.Record.Locator.SourceID, directoryOf(resolved.Record.Locator.Path)}
				break
			}
		}
	}
	types := coreTypes(graph)
	isResource := func(id string) bool { e := graph.Entity(id); return e != nil && types[e.Type] == "resource" }
	isComponent := func(id string) bool { e := graph.Entity(id); return e != nil && types[e.Type] == "component" }

	// What a call leads into: what it depends on in another place.
	callsInto := map[string][]string{}
	partsOf := map[string][]string{}
	parentOf := map[string]string{}
	shared := map[place]bool{}
	for _, entity := range graph.EntitiesOfCoreType("component") {
		at, known := placeOf[entity.ID]
		if !known {
			continue
		}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.From != entity.ID || edge.Type != "depends_on" {
				continue
			}
			if there, ok := placeOf[edge.To]; ok && there != at && (isResource(edge.To) || isComponent(edge.To)) {
				callsInto[entity.ID] = append(callsInto[entity.ID], edge.To)
				shared[there] = true
			}
		}
	}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		if edge.Type == "part_of" {
			if _, taken := parentOf[edge.From]; !taken {
				parentOf[edge.From] = edge.To
			}
			partsOf[edge.To] = append(partsOf[edge.To], edge.From)
		}
	}

	// Environments: places with resources that nothing calls into, and that are not in a
	// directory of modules (ADR 0084): a module called from elsewhere than the source, or by
	// nothing, is still a module.
	for at := range placeSet(placeOf) {
		if inModules(at.path) {
			shared[at] = true
		}
	}
	byPlace := map[place][]string{}
	for _, entity := range graph.EntitiesOfCoreType("resource") {
		if at, known := placeOf[entity.ID]; known && !shared[at] {
			byPlace[at] = append(byPlace[at], entity.ID)
		}
	}
	for _, entity := range graph.EntitiesOfCoreType("component") {
		if at, known := placeOf[entity.ID]; known && !shared[at] && len(callsInto[entity.ID]) > 0 {
			if _, has := byPlace[at]; !has {
				byPlace[at] = []string{}
			}
		}
	}
	var places []place
	for at := range byPlace {
		places = append(places, at)
	}
	sort.Slice(places, func(i, j int) bool { return jstext.Less(places[i].key(), places[j].key()) })

	w := &world{
		graph: graph, index: index, placeOf: placeOf, callsInto: callsInto, partsOf: partsOf, parentOf: parentOf,
		isResource: isResource, isComponent: isComponent, families: options.Families,
		resourceTypeOf: func(entity *core.Entity) string {
			if options.ResourceTypeOf == nil {
				return ""
			}
			return options.ResourceTypeOf(entity)
		},
	}
	var builds []*build
	for _, at := range places {
		builds = append(builds, w.gather(at, byPlace[at]))
	}
	keys := clusterKeys(builds)
	out := Architecture{Environments: []Environment{}}
	for _, b := range builds {
		out.Environments = append(out.Environments, w.finish(b, keys))
	}
	return out
}

// ModuleDirectories are the names of a part of a path that make a place a module, or in one:
// never an environment. The explorer holds the same rule (`environmentRule.moduleDirectories`
// of `packages/explorer/src/places.ts`).
var ModuleDirectories = []string{"modules", "module"}

func inModules(path string) bool {
	for _, part := range strings.Split(strings.ToLower(path), "/") {
		for _, name := range ModuleDirectories {
			if part == name {
				return true
			}
		}
	}
	return false
}

func placeSet(placeOf map[string]place) map[place]bool {
	out := map[place]bool{}
	for _, at := range placeOf {
		out[at] = true
	}
	return out
}

func coreTypes(graph *core.Graph) map[string]string {
	out := map[string]string{}
	for _, coreType := range []string{"resource", "component", "configuration"} {
		for _, entity := range graph.EntitiesOfCoreType(coreType) {
			out[entity.Type] = coreType
		}
	}
	return out
}

// gather finds the instances of an environment and splits each into its families.
func (w *world) gather(at place, local []string) *build {
	graph, placeOf, callsInto := w.graph, w.placeOf, w.callsInto
	b := &build{at: at, instanceOf: map[string]*instance{}, revisions: map[string]int{}}
	inInstance := map[string]bool{}

	// Module calls of the environment, followed into the modules and the calls in them.
	var calls []*core.Entity
	for _, entity := range graph.EntitiesOfCoreType("component") {
		if placeOf[entity.ID] == at && len(callsInto[entity.ID]) > 0 {
			calls = append(calls, entity)
		}
	}
	for _, call := range calls {
		one := &instance{root: call, name: strings.TrimPrefix(call.Name, "module."), members: map[string]bool{}, visited: map[string]bool{call.ID: true}, modules: map[place]bool{}, direct: map[place]bool{}}
		for _, target := range callsInto[call.ID] {
			one.direct[placeOf[target]] = true
		}
		var follow func(id string)
		follow = func(id string) {
			for _, target := range callsInto[id] {
				if one.visited[target] {
					continue
				}
				one.visited[target] = true
				one.modules[placeOf[target]] = true
				if w.isResource(target) {
					one.members[target] = true
				}
				if w.isComponent(target) {
					follow(target)
				}
			}
		}
		follow(call.ID)
		b.instances = append(b.instances, one)
		b.instanceOf[call.ID] = one
	}
	// Stacks: components of the environment that resources of it are part of.
	for _, entity := range graph.EntitiesOfCoreType("component") {
		if placeOf[entity.ID] != at || b.instanceOf[entity.ID] != nil {
			continue
		}
		var members []string
		for _, part := range w.partsOf[entity.ID] {
			if w.isResource(part) && placeOf[part] == at {
				members = append(members, part)
			}
		}
		if len(members) == 0 {
			continue
		}
		one := &instance{root: entity, name: entity.Name, members: map[string]bool{}, visited: map[string]bool{entity.ID: true}, modules: map[place]bool{}, direct: map[place]bool{}}
		for _, member := range members {
			one.members[member] = true
			inInstance[member] = true
		}
		b.instances = append(b.instances, one)
		b.instanceOf[entity.ID] = one
	}
	loose := &instance{members: map[string]bool{}, visited: map[string]bool{}, modules: map[place]bool{}, direct: map[place]bool{}}
	for _, id := range local {
		if !inInstance[id] {
			loose.members[id] = true
		}
	}
	if len(loose.members) > 0 {
		b.instances = append(b.instances, loose)
	}

	// Each instance, by family.
	for _, one := range b.instances {
		one.families = map[string]*Component{}
		ids := sortedKeys(one.members)
		familyOf := map[string]string{}
		counts := map[string]int{}
		for _, id := range ids {
			familyOf[id] = FamilyOf(w.families, w.resourceTypeOf(graph.Entity(id)))
			counts[familyOf[id]]++
		}
		// An instance is one component, of the family it is mostly for, unless it is large:
		// then it is a component per family. What only supports the rest (an identity, an
		// endpoint, a rule) does not name what an instance is for while something else is in
		// it.
		whole := one.root != nil && len(ids) <= SplitAbove
		main := dominant(counts)
		for _, id := range ids {
			entity := graph.Entity(id)
			family := familyOf[id]
			if whole {
				family = main
			}
			component := one.families[family]
			if component == nil {
				component = &Component{Family: family}
				if one.root != nil {
					component.Instances = []Instance{{Name: one.name, ID: one.root.ID}}
				}
				one.families[family] = component
			}
			component.Resources = append(component.Resources, id)
			for _, evidenceID := range entity.EvidenceIDs {
				if resolved := graph.Evidence(evidenceID); resolved != nil {
					b.revisions[resolved.Record.Revision]++
					break
				}
			}
		}
	}
	return b
}

// ---------------------------------------------------------------------------------------------
// Instances that are one thing (ADR 0028)
//
// Across the project, the instances of one family are one component when they call the same
// module, or when their names say they are the same thing: the words of one are all words of
// the other (`cost_budget`, `cost_management_budget`; `network`, `networking`), or they begin
// with the same two words (`action_group_critical`, `action_group_dev_team_warning`). The
// component is named for what they share. An instance that is large enough to be split by
// family keeps its own name.
// ---------------------------------------------------------------------------------------------

// node is an instance of one family, by its name, across the environments.
type node struct {
	family, name string
	modules      map[place]bool
}

func (n *node) id() string { return n.family + "\n" + n.name }

// words of a name: lower case, split at anything that is not a letter or a digit, and each
// without the ending of a plural or of `-ing`, so that `networking` and `network` are one.
func words(name string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(jstext.ToLower(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127)
	}) {
		switch {
		case len(word) > 5 && strings.HasSuffix(word, "ing"):
			word = word[:len(word)-3]
		case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
			word = word[:len(word)-1]
		}
		out = append(out, word)
	}
	return out
}

func within(some, all []string) bool {
	if len(some) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, word := range all {
		set[word] = true
	}
	for _, word := range some {
		if !set[word] {
			return false
		}
	}
	return true
}

// sameThing says whether two names of instances of one family name the same thing.
func sameThing(a, b string) bool {
	first, second := words(a), words(b)
	if within(first, second) || within(second, first) {
		return true
	}
	return len(first) >= 2 && len(second) >= 2 && first[0] == second[0] && first[1] == second[1]
}

// nameOf is the name of instances that are one thing: the start of the names they share, cut
// where a word ends, when it is two words or more or one of the names (`action_group`,
// `storage_account`); else the name whose words are words of all the others, the shortest
// first (`cost_budget`, `network`); else the start they share; else the module they all call;
// else the first name.
func nameOf(names []string, modules map[place]bool) string {
	shared := sharedStart(names)
	for _, name := range names {
		if shared != "" && (shared == name || len(words(shared)) >= 2) {
			return shared
		}
	}
	best := ""
	for _, name := range names {
		all := true
		for _, other := range names {
			if !within(words(name), words(other)) {
				all = false
				break
			}
		}
		if all && (best == "" || len(name) < len(best) || len(name) == len(best) && jstext.Less(name, best)) {
			best = name
		}
	}
	switch {
	case best != "":
		return best
	case shared != "":
		return shared
	case len(modules) == 1:
		for module := range modules {
			return lastPart(module.path)
		}
	}
	return names[0]
}

func letterOrDigit(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// sharedStart is the start all the names share, cut where a word of each of them ends.
func sharedStart(names []string) string {
	prefix := names[0]
	for _, name := range names[1:] {
		n := 0
		for n < len(prefix) && n < len(name) && prefix[n] == name[n] {
			n++
		}
		prefix = prefix[:n]
	}
	for ; len(prefix) > 0; prefix = prefix[:len(prefix)-1] {
		whole := true
		for _, name := range names {
			if len(prefix) < len(name) && letterOrDigit(name[len(prefix)]) {
				whole = false
				break
			}
		}
		if whole {
			break
		}
	}
	for len(prefix) > 0 && !letterOrDigit(prefix[len(prefix)-1]) {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix
}

// clusterKeys names, for each instance of one family by its family and name, the component it
// is part of.
func clusterKeys(builds []*build) map[string]string {
	nodes := map[string]*node{}
	var order []string
	for _, b := range builds {
		for _, one := range b.instances {
			if one.root == nil || len(one.families) != 1 {
				continue
			}
			for family := range one.families {
				n := &node{family: family, name: one.name, modules: map[place]bool{}}
				if known := nodes[n.id()]; known != nil {
					n = known
				} else {
					nodes[n.id()] = n
					order = append(order, n.id())
				}
				for module := range one.direct {
					n.modules[module] = true
				}
			}
		}
	}
	sort.Slice(order, func(i, j int) bool { return jstext.Less(order[i], order[j]) })
	parent := map[string]string{}
	var find func(string) string
	find = func(id string) string {
		if parent[id] == "" || parent[id] == id {
			return id
		}
		parent[id] = find(parent[id])
		return parent[id]
	}
	for i, first := range order {
		for _, second := range order[i+1:] {
			a, b := nodes[first], nodes[second]
			if a.family != b.family {
				continue
			}
			shareModule := false
			for module := range a.modules {
				if b.modules[module] {
					shareModule = true
					break
				}
			}
			if shareModule || sameThing(a.name, b.name) {
				if ra, rb := find(first), find(second); ra != rb {
					if jstext.Less(rb, ra) {
						ra, rb = rb, ra
					}
					parent[rb] = ra
				}
			}
		}
	}
	members := map[string][]string{}
	for _, id := range order {
		root := find(id)
		members[root] = append(members[root], id)
	}
	out := map[string]string{}
	for _, ids := range members {
		var names []string
		modules := map[place]bool{}
		for _, id := range ids {
			names = append(names, nodes[id].name)
			for module := range nodes[id].modules {
				modules[module] = true
			}
		}
		sort.Slice(names, func(i, j int) bool { return jstext.Less(names[i], names[j]) })
		name := nameOf(names, modules)
		for _, id := range ids {
			out[id] = name
		}
	}
	return out
}

// finish merges the instances of an environment that are one thing and works out the flows.
func (w *world) finish(b *build, keys map[string]string) Environment {
	graph, index, placeOf, at := w.graph, w.index, w.placeOf, b.at
	env := Environment{ID: at.key(), SourceID: at.sourceID, Path: at.path, Name: lastPart(at.path), Components: []Component{}, Flows: []Flow{}, Groups: []FamilyGroup{}, GroupFlows: []Flow{}, SharedPaths: []string{}}
	if at.path == "." {
		env.Name = at.sourceID
	}

	// What each part of an instance becomes: the component of its key.
	merged := map[string]*Component{}
	members := map[*Component]map[string]bool{}
	var mergedOrder []string
	componentsOf := map[string][]*Component{}
	for _, one := range b.instances {
		var biggest *Component
		for _, family := range sortedKeys(one.families) {
			part := one.families[family]
			id, name := "loose\n"+family, family
			switch {
			case one.root != nil && len(one.families) == 1:
				id, name = "instance\n"+family+"\n"+keys[family+"\n"+one.name], keys[family+"\n"+one.name]
			case one.root != nil:
				id, name = "split\n"+one.name+"\n"+family, one.name+"/"+family
			}
			target := merged[id]
			if target == nil {
				target = &Component{Family: family, Key: name, Instances: []Instance{}}
				merged[id] = target
				members[target] = map[string]bool{}
				mergedOrder = append(mergedOrder, id)
			}
			target.Instances = append(target.Instances, part.Instances...)
			for _, resource := range part.Resources {
				members[target][resource] = true
			}
			if biggest == nil || len(part.Resources) > len(biggest.Resources) {
				biggest, one.primary = part, target
			}
		}
	}
	used := map[string]bool{}
	for _, id := range mergedOrder {
		component := merged[id]
		for base, n := component.Key, 2; used[component.Key]; n++ {
			component.Key = base + "~" + strconv.Itoa(n)
		}
		used[component.Key] = true
		component.ID = env.ID + "/" + component.Key
		component.Resources = sortedKeys(members[component])
		for _, resource := range component.Resources {
			resourceType := w.resourceTypeOf(graph.Entity(resource))
			if resourceType == "" {
				resourceType = graph.Entity(resource).Type
			}
			bump(&component.ResourceTypes, resourceType)
			componentsOf[resource] = append(componentsOf[resource], component)
		}
		sortCounts(component.ResourceTypes)
		sort.Slice(component.Instances, func(i, j int) bool { return jstext.Less(component.Instances[i].Name, component.Instances[j].Name) })
		env.Components = append(env.Components, *component)
		env.Resources += len(component.Resources)
	}
	sort.SliceStable(env.Components, func(i, j int) bool { return jstext.Less(env.Components[i].ID, env.Components[j].ID) })
	modulePlaces := map[place][]*instance{}
	for _, one := range b.instances {
		for module := range one.modules {
			modulePlaces[module] = append(modulePlaces[module], one)
		}
	}
	for module := range modulePlaces {
		env.SharedPaths = append(env.SharedPaths, module.key())
	}
	sort.Slice(env.SharedPaths, func(i, j int) bool { return jstext.Less(env.SharedPaths[i], env.SharedPaths[j]) })
	bestRevision := 0
	for revision, count := range b.revisions {
		if count > bestRevision || (count == bestRevision && jstext.Less(revision, env.Revision)) {
			env.Revision, bestRevision = revision, count
		}
	}

	// Which components an entity stands for in this environment: a resource, the primary
	// component of its instance for a call or a stack, or that of the owner a setting is part
	// of. A variable, a local value or an output of a module is what the module is handed or
	// hands back, not part of one component: what it carries is a flow between the calls.
	memo := map[string][]*Component{}
	var mapped func(id string, depth int) []*Component
	mapped = func(id string, depth int) []*Component {
		if found, ok := memo[id]; ok {
			return found
		}
		var out []*Component
		switch {
		case len(componentsOf[id]) > 0:
			out = componentsOf[id]
		case b.instanceOf[id] != nil:
			out = []*Component{b.instanceOf[id].primary}
		case w.parentOf[id] != "" && depth < 32:
			out = mapped(w.parentOf[id], depth+1)
		}
		memo[id] = out
		return out
	}

	type pair struct{ from, to string }
	flows := map[pair]*Flow{}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		if edge.Type == "part_of" {
			continue
		}
		// What defines an instance is not a flow out of it.
		if one := b.instanceOf[edge.From]; one != nil && one.visited[edge.To] {
			continue
		}
		fromPlace, toPlace := placeOf[edge.From], placeOf[edge.To]
		if (fromPlace != at && !isShared(fromPlace, modulePlaces)) || (toPlace != at && !isShared(toPlace, modulePlaces)) {
			continue
		}
		for _, from := range mapped(edge.From, 0) {
			for _, to := range mapped(edge.To, 0) {
				if from == nil || to == nil || from == to {
					continue
				}
				key := pair{from.ID, to.ID}
				flow := flows[key]
				if flow == nil {
					flow = &Flow{From: from.ID, To: to.ID}
					flows[key] = flow
				}
				flow.Count++
				bump(&flow.Types, edge.Type)
				bump(&flow.Statuses, edge.Status)
				flow.addType(edge.Type, 1, []Count{{Name: edge.Status, Count: 1}}, []string{edge.ID})
				if len(flow.RelationshipIDs) < maxRelationshipIDs {
					flow.RelationshipIDs = append(flow.RelationshipIDs, edge.ID)
				}
			}
		}
	}
	env.Flows = sortedFlows(flows)

	// By family, for an environment with many components.
	groups := map[string]*FamilyGroup{}
	familyOf := map[string]string{}
	for _, component := range env.Components {
		group := groups[component.Family]
		if group == nil {
			group = &FamilyGroup{Family: component.Family}
			groups[component.Family] = group
		}
		group.Components = append(group.Components, component.ID)
		group.Resources += len(component.Resources)
		familyOf[component.ID] = component.Family
	}
	for _, family := range Families {
		if group := groups[family]; group != nil {
			env.Groups = append(env.Groups, *group)
		}
	}
	groupFlows := map[pair]*Flow{}
	for _, flow := range env.Flows {
		from, to := familyOf[flow.From], familyOf[flow.To]
		if from == to {
			continue
		}
		key := pair{from, to}
		merged := groupFlows[key]
		if merged == nil {
			merged = &Flow{From: from, To: to}
			groupFlows[key] = merged
		}
		merged.Count += flow.Count
		for _, count := range flow.Types {
			add(&merged.Types, count.Name, count.Count)
		}
		for _, count := range flow.Statuses {
			add(&merged.Statuses, count.Name, count.Count)
		}
		for _, typed := range flow.ByType {
			merged.addType(typed.Type, typed.Count, typed.Statuses, typed.RelationshipIDs)
		}
		for _, id := range flow.RelationshipIDs {
			if len(merged.RelationshipIDs) < maxRelationshipIDs {
				merged.RelationshipIDs = append(merged.RelationshipIDs, id)
			}
		}
	}
	env.GroupFlows = sortedFlows(groupFlows)
	env.ByFamily = len(env.Components) > MaxBoxes
	return env
}

func isShared(at place, modulePlaces map[place][]*instance) bool { return len(modulePlaces[at]) > 0 }

func sortedFlows[K comparable](flows map[K]*Flow) []Flow {
	out := make([]Flow, 0, len(flows))
	for _, flow := range flows {
		sortCounts(flow.Types)
		sortCounts(flow.Statuses)
		sort.Slice(flow.RelationshipIDs, func(i, j int) bool { return jstext.Less(flow.RelationshipIDs[i], flow.RelationshipIDs[j]) })
		order := map[string]int{}
		for i, count := range flow.Types {
			order[count.Name] = i
		}
		sort.SliceStable(flow.ByType, func(i, j int) bool { return order[flow.ByType[i].Type] < order[flow.ByType[j].Type] })
		for i := range flow.ByType {
			sortCounts(flow.ByType[i].Statuses)
			ids := flow.ByType[i].RelationshipIDs
			sort.Slice(ids, func(a, b int) bool { return jstext.Less(ids[a], ids[b]) })
		}
		out = append(out, *flow)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return jstext.Less(out[i].From, out[j].From)
		}
		return jstext.Less(out[i].To, out[j].To)
	})
	return out
}

func bump(counts *[]Count, name string) { add(counts, name, 1) }

func add(counts *[]Count, name string, by int) {
	for i := range *counts {
		if (*counts)[i].Name == name {
			(*counts)[i].Count += by
			return
		}
	}
	*counts = append(*counts, Count{Name: name, Count: by})
}

func sortCounts(counts []Count) {
	sort.SliceStable(counts, func(i, j int) bool {
		if counts[i].Count != counts[j].Count {
			return counts[i].Count > counts[j].Count
		}
		return jstext.Less(counts[i].Name, counts[j].Name)
	})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Slice(out, func(i, j int) bool { return jstext.Less(out[i], out[j]) })
	return out
}
