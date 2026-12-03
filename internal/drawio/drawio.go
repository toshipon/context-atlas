// Package drawio writes the structure of a project as a draw.io diagram: one vertex for each
// resource and component, the relationships between them as edges drawn in the line of their
// status, inside the boundaries the index knows (a network, a subnet, a group of resources, a
// template, a directory), laid out in layers. Icons are named from draw.io's own libraries, so
// the file holds no picture (ADR 0019).
//
// The package computes. It is handed a graph and returns text.
package drawio

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Options of one diagram. The limits are input and are checked by the caller.
type Options struct {
	// Where the walk starts. Empty: every resource and component, in the order of their IDs.
	SeedIDs []string
	// Edges away from a seed. Only with seeds.
	MaxDepth int
	// Vertices drawn at most.
	MaxEntities int
	// What a source calls the type of an entity: `aws_db_instance`, `AWS::RDS::DBInstance`. ""
	// when it is not known.
	ResourceTypeOf func(*core.Entity) string
	// The language of the words of the file: "ja", or English (ADR 0096).
	Language string
	// A drawing of the whole (ADR 0077): a rule that lets in one resource and is attached to
	// another is said on a line between them, not drawn as a vertex (ADR 0125).
	Fold bool
	// What the sources say of an entity they contradict, in a line of the language of the file,
	// or "" when they do not contradict it (Contradiction). Nil: core.Graph.Contradicted, said
	// without a line.
	Contradiction Contradiction
}

// Contradiction says, of an entity, what its sources say where they contradict it or a part of
// it, in one line, and "" when they do not (the ninth interviews).
type Contradiction func(entityID string) string

// The core types that are drawn. Everything else is configuration, documents and claims,
// which a structure diagram does not show.
var drawnCoreTypes = []string{"component", "resource"}

// The relationships at least this many of which, from one vertex to every vertex inside one
// box, are drawn as one edge to the box.
const bundleAt = 3

// node is a cell that holds or is a vertex: an entity, or a directory that entities are
// declared in.
type node struct {
	cell     string
	entity   *core.Entity
	label    string
	parent   *node
	children []*node
	// For an entity.
	resourceType string
	shape        shape
	seed         bool
	component    bool
	// Whether the sources contradict it or a part of it (core.Graph.Contradicted), and what they
	// say, in a line, when it is known.
	contradicted  bool
	contradiction string
	// The box an entity is placed in before boundaries are looked at: what it is part of, or
	// its directory.
	base *node
	// Of the layout, relative to the parent.
	x, y, width, height int
}

func (n *node) isContainer() bool {
	return n.entity == nil || len(n.children) > 0 || n.shape.container != ""
}

// edge is one line: the relationships of one status between two vertices, either way, or
// several of one type from one vertex to a box (a bundle).
type edge struct {
	cell          string
	from, to      *node
	relationships []*core.Relationship
	bundle        bool
	// What a rule lets through (`TCP 5432`), of a line of a rule or of one a rule is said on.
	through string
	// Of a line a rule is said on (ADR 0125): the name of the rule, and the type and the status
	// the line is drawn with.
	rule, kind, status string
	// How many lines between the same two vertices come before it.
	alongside int
}

func (e *edge) typeAndStatus() (string, string) {
	if e.rule != "" {
		return e.kind, e.status
	}
	return e.relationships[0].Type, e.relationships[0].Status
}

// Diagram is what is drawn, and how much of what the index holds that is.
type Diagram struct {
	root  *node
	nodes []*node
	edges []*edge
	// Relationships drawn as one vertex inside another, not as a line.
	contained []*core.Relationship
	// Empty when everything the walk reaches is drawn.
	LimitsHit []string
	// Entities one step beyond what is drawn, with seeds; how many were left out, without.
	Frontier []string
	Omitted  int
	// The words of the file, in its language.
	words words
	// What the sources say of a box they contradict; nil when only whether they do is known.
	contradiction Contradiction
}

// Build walks the graph from the seeds and lays out what it reaches.
func Build(graph *core.Graph, options Options) (*Diagram, *core.Failure) {
	drawn := map[string]bool{}
	coreTypes := map[string]string{}
	var all []*core.Entity
	for _, coreType := range drawnCoreTypes {
		for _, entity := range graph.EntitiesOfCoreType(coreType) {
			drawn[entity.ID] = true
			coreTypes[entity.ID] = coreType
			all = append(all, entity)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return jstext.Less(all[i].ID, all[j].ID) })
	neighbours := func(id string) []string {
		var out []string
		for _, relationship := range graph.RelationshipsOf(id) {
			other := relationship.To
			if other == id {
				other = relationship.From
			}
			if drawn[other] && other != id {
				out = append(out, other)
			}
		}
		return out
	}

	diagram := &Diagram{LimitsHit: []string{}, Frontier: []string{}, words: wordsOf(options.Language), contradiction: options.Contradiction}
	var chosen []*core.Entity
	seeds := map[string]bool{}
	if len(options.SeedIDs) == 0 {
		chosen = all[:min(len(all), options.MaxEntities)]
		if diagram.Omitted = len(all) - len(chosen); diagram.Omitted > 0 {
			diagram.LimitsHit = append(diagram.LimitsHit, "maxEntities")
		}
	} else {
		var unknown, notDrawn []string
		for _, id := range options.SeedIDs {
			switch {
			case graph.Entity(id) == nil:
				unknown = append(unknown, id)
			case !drawn[id]:
				notDrawn = append(notDrawn, id)
			}
		}
		if len(unknown) > 0 {
			return nil, &core.Failure{Code: "unknown_seed", Message: "Unknown entity IDs: " + strings.Join(unknown, ", ")}
		}
		if len(notDrawn) > 0 {
			return nil, &core.Failure{Code: "invalid_request", Message: "A diagram starts at a resource or a component, not at: " + strings.Join(notDrawn, ", ")}
		}
		depth := map[string]int{}
		var queue []string
		for _, id := range options.SeedIDs {
			if _, seen := depth[id]; !seen {
				depth[id] = 0
				seeds[id] = true
				queue = append(queue, id)
			}
		}
		included := map[string]bool{}
		frontier := map[string]bool{}
		hit := map[string]bool{}
		for position := 0; position < len(queue); position++ {
			id := queue[position]
			if len(chosen) == options.MaxEntities {
				hit["maxEntities"] = true
				frontier[id] = true
				continue
			}
			included[id] = true
			chosen = append(chosen, graph.Entity(id))
			for _, other := range neighbours(id) {
				if _, seen := depth[other]; seen {
					continue
				}
				if depth[id] == options.MaxDepth {
					hit["maxDepth"] = true
					frontier[other] = true
					continue
				}
				depth[other] = depth[id] + 1
				queue = append(queue, other)
			}
		}
		for _, limit := range []string{"maxDepth", "maxEntities"} {
			if hit[limit] {
				diagram.LimitsHit = append(diagram.LimitsHit, limit)
			}
		}
		for id := range frontier {
			if !included[id] {
				diagram.Frontier = append(diagram.Frontier, id)
			}
		}
		sort.Slice(diagram.Frontier, func(i, j int) bool { return jstext.Less(diagram.Frontier[i], diagram.Frontier[j]) })
	}
	var folds []*components.Fold
	if options.Fold {
		inside := map[string]bool{}
		for _, entity := range chosen {
			inside[entity.ID] = true
		}
		chosen = slices.DeleteFunc(chosen, func(entity *core.Entity) bool {
			fold := components.FoldOf(graph, entity.ID, func(id string) bool { return inside[id] && id != entity.ID })
			if fold != nil {
				folds = append(folds, fold)
				delete(inside, entity.ID)
			}
			return fold != nil
		})
	}
	diagram.place(graph, chosen, seeds, coreTypes, options.ResourceTypeOf, folds)
	diagram.layout()
	return diagram, nil
}

// place makes a node for every chosen entity and puts it in its box.
func (d *Diagram) place(graph *core.Graph, chosen []*core.Entity, seeds map[string]bool, coreTypes map[string]string, resourceTypeOf func(*core.Entity) string, folds []*components.Fold) {
	d.root = &node{}
	byID := map[string]*node{}
	for _, entity := range chosen {
		n := &node{entity: entity, label: entity.Name, seed: seeds[entity.ID], component: coreTypes[entity.ID] == "component", contradicted: graph.Contradicted(entity.ID)}
		if d.contradiction != nil {
			n.contradiction = d.contradiction(entity.ID)
			n.contradicted = n.contradiction != ""
		}
		if resourceTypeOf != nil {
			n.resourceType = resourceTypeOf(entity)
		}
		n.shape, _ = shapeOf(n.resourceType)
		byID[entity.ID] = n
		d.nodes = append(d.nodes, n)
	}
	directories := map[string]*node{}
	directoryOf := func(entity *core.Entity) *node {
		path := ""
		if len(entity.EvidenceIDs) > 0 {
			if evidence := graph.Evidence(entity.EvidenceIDs[0]); evidence != nil {
				path = evidence.Record.Locator.Path
			}
		}
		if path == "" {
			return d.root
		}
		directory := "."
		if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
			directory = path[:slash]
		}
		group, known := directories[directory]
		if !known {
			group = &node{label: directory, parent: d.root}
			directories[directory] = group
		}
		return group
	}

	// What an entity is part of comes first; failing that, the directory it is declared in.
	for _, n := range d.nodes {
		for _, relationship := range graph.RelationshipsOf(n.entity.ID) {
			if relationship.Type == "part_of" && relationship.From == n.entity.ID && byID[relationship.To] != nil {
				n.base = byID[relationship.To]
				break
			}
		}
	}
	for _, n := range d.nodes {
		if n.base == nil {
			n.base = directoryOf(n.entity)
		}
	}
	// A part that would hold what it is part of is put in its directory instead.
	for _, n := range d.nodes {
		for seen, at := map[*node]bool{n: true}, n.base; at != nil && at.entity != nil; at = at.base {
			if seen[at] {
				n.base = directoryOf(n.entity)
				break
			}
			seen[at] = true
		}
	}

	// A resource that a confirmed relationship ties to a boundary in the same box is drawn
	// inside the tightest such boundary; two of the same rank leave it where it was.
	parent := map[*node]*node{}
	for _, n := range d.nodes {
		parent[n] = n.base
	}
	inBoundary := map[*core.Relationship]bool{}
	for _, n := range d.nodes {
		if coreTypes[n.entity.ID] != "resource" {
			continue
		}
		var best []*node
		bestRank := notABoundary
		ties := map[*node][]*core.Relationship{}
		for _, relationship := range graph.RelationshipsOf(n.entity.ID) {
			target := byID[relationship.To]
			if relationship.From != n.entity.ID || target == nil || target == n || relationship.Type == "part_of" ||
				!confirmed(relationship.Status) || target.base != n.base {
				continue
			}
			rank := boundaries[target.resourceType]
			if rank == notABoundary {
				continue
			}
			ties[target] = append(ties[target], relationship)
			switch {
			case rank > bestRank:
				best, bestRank = []*node{target}, rank
			case rank == bestRank && !slices.Contains(best, target):
				best = append(best, target)
			}
		}
		if len(best) != 1 || holds(parent, n, best[0]) {
			continue
		}
		parent[n] = best[0]
		for _, relationship := range ties[best[0]] {
			inBoundary[relationship] = true
		}
	}
	for _, n := range d.nodes {
		n.parent = parent[n]
	}
	for _, directory := range sortedKeys(directories) {
		d.nodes = append(d.nodes, directories[directory])
	}
	for _, n := range d.nodes {
		n.parent.children = append(n.parent.children, n)
	}
	// Directories that hold nothing drawn are not drawn.
	d.nodes = slices.DeleteFunc(d.nodes, func(n *node) bool { return n.entity == nil && len(n.children) == 0 })
	d.root.children = slices.DeleteFunc(d.root.children, func(n *node) bool { return n.entity == nil && len(n.children) == 0 })

	d.connect(graph, byID, inBoundary, folds)
	for i, n := range d.nodes {
		n.cell = "v" + strconv.Itoa(i+1)
	}
	for i, e := range d.edges {
		e.cell = "e" + strconv.Itoa(i+1)
	}
}

// holds says whether n is, or would be, an ancestor of other.
func holds(parent map[*node]*node, n, other *node) bool {
	for at := other; at != nil; at = parent[at] {
		if at == n {
			return true
		}
	}
	return false
}

// letsIn says whether a type of relationship is a rule that lets in what it names (`aws:allows`).
func letsIn(kind string) bool { return components.LetsIn(kind) }

func dependency(kind string) bool { return kind == "depends_on" || kind == "references" }

func confirmed(status string) bool {
	return status == core.ConfirmedFact || status == core.ConfirmedDecision
}

// connect turns the relationships between drawn entities into edges.
func (d *Diagram) connect(graph *core.Graph, byID map[string]*node, inBoundary map[*core.Relationship]bool, folds []*components.Fold) {
	var lines []*core.Relationship
	seen := map[string]bool{}
	for _, n := range d.nodes {
		if n.entity == nil {
			continue
		}
		for _, relationship := range graph.RelationshipsOf(n.entity.ID) {
			from, to := byID[relationship.From], byID[relationship.To]
			if seen[relationship.ID] || from == nil || to == nil || from == to {
				continue
			}
			seen[relationship.ID] = true
			switch {
			case inBoundary[relationship]:
				d.contained = append(d.contained, relationship)
			case relationship.Type == "part_of" && within(from, to):
				d.contained = append(d.contained, relationship)
			default:
				lines = append(lines, relationship)
			}
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return jstext.Less(lines[i].ID, lines[j].ID) })

	// One vertex's relationships of one type and status to every vertex inside a box it is not
	// in are one edge to the box.
	bundled := map[*core.Relationship]bool{}
	type key struct {
		from         *node
		kind, status string
		box          *node
	}
	var boxes []*node
	for _, n := range d.nodes {
		if n.isContainer() {
			boxes = append(boxes, n)
		}
	}
	// Bigger boxes first, so that one edge takes as much as it can.
	sort.SliceStable(boxes, func(i, j int) bool { return len(vertices(boxes[i])) > len(vertices(boxes[j])) })
	var bundles []*edge
	for _, box := range boxes {
		inside := vertices(box)
		if len(inside) < bundleAt {
			continue
		}
		groups := map[key][]*core.Relationship{}
		var order []key
		for _, relationship := range lines {
			from, to := byID[relationship.From], byID[relationship.To]
			if bundled[relationship] || !slices.Contains(inside, to) || from == box || within(from, box) {
				continue
			}
			k := key{from, relationship.Type, relationship.Status, box}
			if _, known := groups[k]; !known {
				order = append(order, k)
			}
			groups[k] = append(groups[k], relationship)
		}
		for _, k := range order {
			members := groups[k]
			reached := map[*node]bool{}
			for _, relationship := range members {
				reached[byID[relationship.To]] = true
			}
			if len(members) < bundleAt || len(reached) != len(inside) {
				continue
			}
			for _, relationship := range members {
				bundled[relationship] = true
			}
			bundles = append(bundles, &edge{from: k.from, to: box, relationships: members, bundle: true})
		}
	}
	// The relationships of one type and status between two vertices, either way, are one edge,
	// the way their records go (ADR 0091, ADR 0125); a rule that lets in what it names, the way
	// the traffic goes (ADR 0119), saying what it lets through.
	type pair struct {
		from, to     *node
		kind, status string
	}
	pairs := map[pair]*edge{}
	for _, relationship := range lines {
		if bundled[relationship] {
			continue
		}
		from, to := byID[relationship.From], byID[relationship.To]
		if letsIn(relationship.Type) {
			from, to = to, from
		}
		e := pairs[pair{from, to, relationship.Type, relationship.Status}]
		if e == nil {
			e = pairs[pair{to, from, relationship.Type, relationship.Status}]
		}
		if e == nil {
			e = &edge{from: from, to: to}
			if letsIn(relationship.Type) {
				e.through = components.LetThrough(components.Through(graph, relationship.From))
			}
			pairs[pair{from, to, relationship.Type, relationship.Status}] = e
			d.edges = append(d.edges, e)
		}
		e.relationships = append(e.relationships, relationship)
	}
	// A rule said on a line: from what it lets in to what it is attached to (ADR 0125).
	for _, fold := range folds {
		name := fold.Rule
		if entity := graph.Entity(fold.Rule); entity != nil {
			name = entity.Name
		}
		status, kind := core.ConfirmedFact, ""
		if fold.Inferred {
			status = core.Inference
		}
		for _, relationship := range fold.Relationships {
			if letsIn(relationship.Type) {
				kind = relationship.Type
				break
			}
		}
		for _, letIn := range fold.LetsIn {
			for _, attached := range fold.Attached {
				from, to := byID[letIn], byID[attached]
				if from == nil || to == nil {
					continue
				}
				var relationships []*core.Relationship
				for _, relationship := range fold.Relationships {
					other := relationship.To
					if other == fold.Rule {
						other = relationship.From
					}
					if other == letIn || other == attached {
						relationships = append(relationships, relationship)
					}
				}
				d.edges = append(d.edges, &edge{from: from, to: to, relationships: relationships, rule: name, kind: kind, status: status,
					through: components.LetThrough(fold.Protocols, fold.Ports)})
			}
		}
	}
	d.edges = append(d.edges, bundles...)
	// The words of lines between the same two vertices go to different places along them.
	type ends struct{ a, b *node }
	between := map[ends]int{}
	for _, e := range d.edges {
		key := ends{e.from, e.to}
		if _, known := between[key]; !known {
			key = ends{e.to, e.from}
		}
		e.alongside = between[key]
		between[key]++
	}
}

// vertices are the entities inside a box, at any depth.
func vertices(box *node) []*node {
	var out []*node
	for _, child := range box.children {
		if child.entity != nil {
			out = append(out, child)
		}
		out = append(out, vertices(child)...)
	}
	return out
}

func within(n, box *node) bool {
	for at := n.parent; at != nil; at = at.parent {
		if at == box {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
	return keys
}
