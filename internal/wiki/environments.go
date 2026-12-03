package wiki

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/terms"
)

// The environments of the wiki (ADR 0091): which roots are environments, how the settings of a
// family of them differ, why a root is not one, and which modules each environment calls. The
// rules are the explorer's (`packages/explorer/src/places.ts` and `compare.ts`, ADR 0025, 0060,
// 0084), and `tests/integration/environments-conformance.test.ts` holds the two to each other.

// NamedEnvironments is what the configuration of one source says its families of environments are.
type NamedEnvironments struct {
	SourceID string
	Families []NamedFamily
}

// NamedFamily is a family of environments by name, with the directories of its environments.
type NamedFamily struct {
	Name  string
	Roots []string
}

// Environments is what page 6 says of the environments.
type Environments struct {
	Families []EnvironmentFamily
	// The roots of the architecture that are not environments, and why.
	Apart []RootApart
	// The environments and the modules they call (ADR 0091 decision 4).
	Drawing Architecture
	// The files of values the sources hold and do not read (ADR 0084), by source and path, as
	// the command line lists them for the Markdown; the explorer reads them from its document.
	Unread []EnvironmentOf
	// The records are the confirmed ones only (--confirmed-only): a reason a comment gives, an
	// inference, is not shown, and the Markdown does not say where one can be written.
	ConfirmedOnly bool
	// The reasons that may be out of date, by the claim of each, with how the value changed
	// ("30 → 60"), as the command line knows them for the Markdown (ADR 0176); the explorer
	// reads them from its document.
	StaleReasons map[string]string
}

// EnvironmentFamily is the environments of one family and the settings whose values differ.
type EnvironmentFamily struct {
	Path         string
	Environments []EnvironmentOf
	Rows         []SettingRow
}

// EnvironmentOf is one environment of a family: where it is and its name.
type EnvironmentOf struct {
	SourceID, Path, Name string
}

// SettingRow is one setting whose cells read differently in the environments of a family.
type SettingRow struct {
	Entity, Label string
	Cells         []SettingCell
	Reasons       []SettingReason
}

// SettingCell is what the records of one environment come to: its state (set, default, unset,
// unknown, absent, records) and the claims that show it.
type SettingCell struct {
	State  string
	Claims []string
	// Of a cell of an environment that calls the module and passes it nothing: the default of the
	// module's declaration is what applies (the eighth interviews).
	FromModule bool
	// What the claims say, in their order; not in the data document, which holds the claims.
	Statements []string
	// Where the line of each claim is, `path:line`, in their order; "" when it has none. Not in
	// the data document either.
	Where []string
}

// SettingReason is records that say why a row is as it is, of one entity and one status.
type SettingReason = core.Reason

// RootApart is a root of the architecture that is not an environment, with the rule that left
// it out.
type RootApart struct {
	SourceID, Path, Reason string
}

// Why a root is not an environment (ADR 0091 decision 6).
const (
	// Beside a family of environments, it shares too little with them: applied on its own.
	ApartStandalone = "standalone"
	// The only root of its directory: nothing to set it against.
	ApartAlone = "alone"
	// No call of a module, no file of values, no name of a stage, not in a directory of
	// environments.
	ApartNoSign = "no-sign"
	// The root of its source.
	ApartSourceRoot = "source-root"
	// The configuration of its source names its environments, and not this one.
	ApartNamed = "named"
)

// The rule for environments, as data; `environmentRule` of places.ts holds the same.
var (
	moduleDirectoryNames = map[string]bool{"modules": true, "module": true}
	stageNames           = map[string]bool{}
	environmentDirs      = map[string]bool{}
)

// The names of stages, from the first a change goes through to the last.
var stages = []string{"dev", "develop", "development", "test", "testing", "qa", "int", "integration", "sit", "uat",
	"stg", "stage", "staging", "preprod", "pre-prod", "perf", "load", "prd", "prod", "production", "dr", "sandbox", "sbx", "demo"}

// StageRank is where an environment of that name is in the order a change goes through the
// stages (dev before stg before prod); a name that is no stage comes after every stage.
func StageRank(name string) int {
	if at := slices.Index(stages, name); at >= 0 {
		return at
	}
	return len(stages)
}

func init() {
	for _, name := range stages {
		stageNames[name] = true
	}
	for _, name := range []string{"env", "envs", "environment", "environments", "live", "stages"} {
		environmentDirs[name] = true
	}
}

// Two roots of one directory are alike when at least this share of the declarations of either is
// declared by both.
const alikeShare = 0.5

type envPlace struct{ sourceID, path string }

func envDirectoryOf(path string) string {
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		return path[:slash]
	}
	return "."
}

func lastSegment(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

type environmentAt struct {
	at           envPlace
	family, name string
}

type cluster struct {
	path   string
	places []envPlace
	names  []string
}

// placesOfIndex is the environments of an index, as the explorer works them out.
type placesOfIndex struct {
	index        *core.Index
	graph        *core.Graph
	of           map[string]envPlace
	environments []environmentAt
	environment  map[envPlace]int
	clusters     []cluster
	standalone   map[envPlace]bool
	roots        map[envPlace]bool
	rootLike     map[envPlace]bool
	namedSources map[string]bool
	shared       map[envPlace]bool
	counterparts map[string][]string
	calls        map[envPlace][]envPlace
}

func (b *builder) placesOf() *placesOfIndex {
	index, graph := b.index, b.graph
	p := &placesOfIndex{index: index, graph: graph, of: map[string]envPlace{}, environment: map[envPlace]int{}, standalone: map[envPlace]bool{},
		roots: map[envPlace]bool{}, rootLike: map[envPlace]bool{}, namedSources: map[string]bool{}, shared: map[envPlace]bool{},
		counterparts: map[string][]string{}, calls: map[envPlace][]envPlace{}}
	type count struct{ configuration bool }
	counts := map[envPlace]*count{}
	documentOf := map[string]string{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		if len(entity.EvidenceIDs) == 0 {
			continue
		}
		resolved := graph.Evidence(entity.EvidenceIDs[0])
		if resolved == nil {
			continue
		}
		at := envPlace{resolved.Record.Locator.SourceID, envDirectoryOf(resolved.Record.Locator.Path)}
		p.of[entity.ID] = at
		documentOf[entity.ID] = resolved.Record.Locator.Path
		if counts[at] == nil {
			counts[at] = &count{}
		}
		switch graph.CoreTypeOf(entity.Type) {
		case "resource", "component", "configuration":
			counts[at].configuration = true
		}
	}
	coreOf := func(id string) string {
		if entity := graph.Entity(id); entity != nil {
			return graph.CoreTypeOf(entity.Type)
		}
		return ""
	}
	called := map[envPlace]bool{}
	for _, edge := range index.Relationships {
		if edge.Type == "part_of" || coreOf(edge.From) != "component" {
			continue
		}
		from, known := p.of[edge.From]
		to, reached := p.of[edge.To]
		if !known || !reached || from == to {
			continue
		}
		if !containsPlace(p.calls[from], to) {
			p.calls[from] = append(p.calls[from], to)
		}
		called[to] = true
	}
	var placeList []envPlace
	for at := range counts {
		placeList = append(placeList, at)
	}
	sort.Slice(placeList, func(i, j int) bool {
		if placeList[i].sourceID != placeList[j].sourceID {
			return jstext.Less(placeList[i].sourceID, placeList[j].sourceID)
		}
		return jstext.Less(placeList[i].path, placeList[j].path)
	})
	declaresCall := map[envPlace]bool{}
	for i := range index.Entities {
		if at, known := p.of[index.Entities[i].ID]; known && graph.CoreTypeOf(index.Entities[i].Type) == "component" {
			declaresCall[at] = true
		}
	}
	contained := map[string]bool{}
	suppliesValues := map[envPlace]bool{}
	for _, edge := range index.Relationships {
		if edge.Type == "part_of" {
			contained[edge.From] = true
			continue
		}
		if edge.Type != "depends_on" || graph.Entity(edge.From) == nil || graph.Entity(edge.To) == nil {
			continue
		}
		at, known := p.of[edge.From]
		if there, ok := p.of[edge.To]; !known || !ok || there != at {
			continue
		}
		if coreOf(edge.From) == "configuration" && coreOf(edge.To) == "configuration" && documentOf[edge.From] != documentOf[edge.To] {
			suppliesValues[at] = true
		}
	}
	segments := func(path string) []string { return strings.Split(jstext.ToLower(path), "/") }
	inModules := func(at envPlace) bool {
		for _, part := range segments(at.path) {
			if moduleDirectoryNames[part] {
				return true
			}
		}
		return false
	}
	for _, at := range placeList {
		parts := segments(at.path)
		name := parts[len(parts)-1]
		parent := ""
		if len(parts) > 1 {
			parent = parts[len(parts)-2]
		}
		p.rootLike[at] = len(p.calls[at]) > 0 || declaresCall[at] || suppliesValues[at] || stageNames[name] || (len(parts) > 1 && environmentDirs[parent])
	}
	// The families a configuration names. A source that names any has no other environment.
	for _, source := range b.options.Environments {
		p.namedSources[source.SourceID] = true
		for _, family := range source.Families {
			var found []envPlace
			for _, root := range family.Roots {
				if at := (envPlace{source.SourceID, root}); counts[at] != nil {
					found = append(found, at)
				}
			}
			if len(found) < 2 {
				continue
			}
			paths := make([]string, len(found))
			for i, at := range found {
				paths[i] = at.path
			}
			p.clusters = append(p.clusters, cluster{path: family.Name, places: found, names: environmentNames(paths)})
		}
	}
	var roots []envPlace
	for _, at := range placeList {
		if !p.namedSources[at.sourceID] && at.path != "." && counts[at].configuration && !called[at] && !inModules(at) && p.rootLike[at] {
			roots = append(roots, at)
			p.roots[at] = true
		}
	}
	declarations := map[envPlace]map[string]bool{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		at, known := p.of[entity.ID]
		if contained[entity.ID] || !known {
			continue
		}
		if address, ok := addressIn(entity.ID, at); ok {
			if declarations[at] == nil {
				declarations[at] = map[string]bool{}
			}
			declarations[at][address] = true
		}
	}
	alike := func(a, b envPlace) bool {
		both := 0
		for key := range declarations[a] {
			if declarations[b][key] {
				both++
			}
		}
		larger := max(len(declarations[a]), len(declarations[b]))
		return larger > 0 && float64(both)/float64(larger) >= alikeShare
	}
	var groupOrder []string
	groups := map[string][]envPlace{}
	for _, at := range roots {
		key := at.sourceID + "\n" + envDirectoryOf(at.path)
		if _, seen := groups[key]; !seen {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], at)
	}
	for _, key := range groupOrder {
		members := groups[key]
		var found [][]envPlace
		for _, indices := range joinedGroups(len(members), func(i, j int) bool { return alike(members[i], members[j]) }) {
			var group []envPlace
			for _, i := range indices {
				group = append(group, members[i])
			}
			found = append(found, group)
		}
		several := 0
		for _, group := range found {
			if len(group) > 1 {
				several++
			}
		}
		for _, group := range found {
			if len(group) < 2 {
				if several > 0 {
					for _, at := range group {
						p.standalone[at] = true
					}
				}
				continue
			}
			directory := envDirectoryOf(group[0].path)
			names := make([]string, len(group))
			for i, at := range group {
				names[i] = lastSegment(at.path)
			}
			path := directory
			if several > 1 {
				path = directory + " (" + strings.Join(names, ", ") + ")"
			}
			p.clusters = append(p.clusters, cluster{path: path, places: group, names: names})
		}
	}
	for _, c := range p.clusters {
		for i, at := range c.places {
			p.environment[at] = len(p.environments)
			p.environments = append(p.environments, environmentAt{at: at, family: c.path, name: c.names[i]})
		}
	}
	// What an environment reaches through the places it calls.
	for _, environment := range p.environments {
		seen := map[envPlace]bool{}
		queue := append([]envPlace{}, p.calls[environment.at]...)
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			if seen[at] {
				continue
			}
			seen[at] = true
			p.shared[at] = true
			queue = append(queue, p.calls[at]...)
		}
	}
	// The same entity in the other environments of its family: the same address.
	byKey := map[string][]string{}
	keyOf := map[string]string{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		at, known := p.of[entity.ID]
		n, isEnvironment := p.environment[at]
		if !known || !isEnvironment {
			continue
		}
		address, ok := addressIn(entity.ID, at)
		if !ok {
			continue
		}
		key := at.sourceID + "\n" + p.environments[n].family + "\n" + address
		keyOf[entity.ID] = key
		byKey[key] = append(byKey[key], entity.ID)
	}
	for id, key := range keyOf {
		for _, other := range byKey[key] {
			if other != id {
				p.counterparts[id] = append(p.counterparts[id], other)
			}
		}
	}
	return p
}

func containsPlace(list []envPlace, at envPlace) bool {
	for _, known := range list {
		if known == at {
			return true
		}
	}
	return false
}

// addressIn is where an entity is in its place: its kind and its ID with the path of the place
// taken out, when the ID names that path.
func addressIn(id string, at envPlace) (string, bool) {
	colon := strings.IndexByte(id, ':')
	if colon < 0 {
		return "", false
	}
	rest := id[colon+1:]
	if rest != at.path && !strings.HasPrefix(rest, at.path+"/") {
		return "", false
	}
	return id[:colon] + ":" + rest[len(at.path):], true
}

// environmentNames are the names of the environments of a family, from their paths: what is left
// when the segments all of them begin and end with are taken out.
func environmentNames(paths []string) []string {
	split := make([][]string, len(paths))
	shortest := -1
	for i, path := range paths {
		split[i] = strings.Split(path, "/")
		if shortest < 0 || len(split[i]) < shortest {
			shortest = len(split[i])
		}
	}
	same := func(at func([]string) string) bool {
		for _, parts := range split {
			if at(parts) != at(split[0]) {
				return false
			}
		}
		return true
	}
	start := 0
	for start < shortest-1 && same(func(parts []string) string { return parts[start] }) {
		start++
	}
	end := 0
	for end < shortest-1-start && same(func(parts []string) string { return parts[len(parts)-1-end] }) {
		end++
	}
	out := make([]string, len(paths))
	for i, parts := range split {
		if name := strings.Join(parts[start:len(parts)-end], "/"); name != "" {
			out[i] = name
		} else {
			out[i] = paths[i]
		}
	}
	return out
}

// joinedGroups are the groups of indices joined, directly or through others, as places.ts
// groups them.
func joinedGroups(count int, joined func(i, j int) bool) [][]int {
	parent := make([]int, count)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		at := i
		for parent[at] != at {
			at = parent[at]
		}
		return at
	}
	for i := 0; i < count; i++ {
		for j := i + 1; j < count; j++ {
			if !joined(i, j) {
				continue
			}
			first, second := find(i), find(j)
			if second < first {
				first, second = second, first
			}
			if first != second {
				parent[second] = first
			}
		}
	}
	var order []int
	groups := map[int][]int{}
	for i := 0; i < count; i++ {
		root := find(i)
		if _, seen := groups[root]; !seen {
			order = append(order, root)
		}
		groups[root] = append(groups[root], i)
	}
	out := make([][]int, len(order))
	for i, root := range order {
		out[i] = groups[root]
	}
	return out
}

// The comparison of a family, as compare.ts makes it.

const maxSettingDepth = 4

type setting struct {
	entity    *core.Entity
	claims    []*core.Claim
	depth     int
	reachedBy string
	last      bool
}

type cell struct {
	environment environmentAt
	entity      *core.Entity
	settings    []setting
	state       string
	setBy       []setting
	declaration *setting
	fromModule  bool
}

func followed(kind string) bool { return kind == "references" || kind == "depends_on" }

func (p *placesOfIndex) settingsOf(start *core.Entity, allowed func(envPlace, bool) bool) []setting {
	var settings []setting
	seen := map[string]bool{start.ID: true}
	type step struct {
		entity    *core.Entity
		reachedBy string
	}
	level := []step{{entity: start}}
	for depth := 0; depth <= maxSettingDepth && len(level) > 0; depth++ {
		var next []step
		for _, current := range level {
			onward := 0
			for _, edge := range p.graph.RelationshipsOf(current.entity.ID) {
				if edge.From != current.entity.ID || !followed(edge.Type) {
					continue
				}
				other := p.graph.Entity(edge.To)
				if other == nil || p.graph.CoreTypeOf(other.Type) != "configuration" {
					continue
				}
				at, known := p.of[other.ID]
				if !allowed(at, known) {
					continue
				}
				onward++
				if seen[edge.To] || depth == maxSettingDepth {
					continue
				}
				seen[other.ID] = true
				next = append(next, step{entity: other, reachedBy: edge.Type})
			}
			settings = append(settings, setting{entity: current.entity, claims: p.graph.ClaimsAbout(current.entity.ID), depth: depth, reachedBy: current.reachedBy, last: onward == 0})
		}
		level = next
	}
	return settings
}

func ownClaims(s setting) []*core.Claim {
	var out []*core.Claim
	for _, claim := range s.claims {
		if len(claim.SubjectIDs) > 0 && claim.SubjectIDs[0] == s.entity.ID {
			out = append(out, claim)
		}
	}
	return out
}

func isConfirmed(status string) bool { return strings.HasPrefix(status, "confirmed_") }

func confirmedOf(claims []*core.Claim) []*core.Claim {
	var out []*core.Claim
	for _, claim := range claims {
		if isConfirmed(claim.Status) {
			out = append(out, claim)
		}
	}
	return out
}

func (p *placesOfIndex) stateOf(settings []setting, environment environmentAt) (string, []setting, *setting) {
	here := func(s setting) bool { at, known := p.of[s.entity.ID]; return known && at == environment.at }
	var setBy []setting
	for _, s := range settings {
		if s.reachedBy == "depends_on" && s.last && here(s) {
			setBy = append(setBy, s)
		}
	}
	if len(setBy) > 0 {
		return "set", setBy, nil
	}
	deepest := -1
	for _, s := range settings {
		if s.last && s.depth > deepest {
			deepest = s.depth
		}
	}
	var declaration *setting
	for i := range settings {
		if settings[i].last && settings[i].depth == deepest {
			if declaration == nil {
				declaration = &settings[i]
			}
			if here(settings[i]) {
				declaration = &settings[i]
				break
			}
		}
	}
	for _, s := range settings {
		for _, claim := range ownClaims(s) {
			if claim.Status == core.Unknown {
				return "unknown", nil, declaration
			}
		}
	}
	if declaration != nil && len(confirmedOf(ownClaims(*declaration))) > 0 {
		return "default", nil, declaration
	}
	return "unset", nil, declaration
}

// decisive is the claims that show what a cell comes to: of what sets it, or of its declaration.
func decisive(c cell) []*core.Claim {
	var from []setting
	switch {
	case c.state == "set":
		from = c.setBy
	case c.declaration != nil:
		from = []setting{*c.declaration}
	}
	var out []*core.Claim
	for _, s := range from {
		for _, claim := range ownClaims(s) {
			if c.state == "unknown" || isConfirmed(claim.Status) {
				out = append(out, claim)
			}
		}
	}
	return out
}

// shownClaims are the claims a cell is read and shown by.
func shownClaims(c cell) []*core.Claim {
	if c.state != "records" {
		return decisive(c)
	}
	var out []*core.Claim
	for _, s := range c.settings {
		out = append(out, confirmedOf(s.claims)...)
	}
	return out
}

func readingOf(c cell) string {
	pattern := regexp.MustCompile(regexp.QuoteMeta(c.environment.at.path) + `|\b` + regexp.QuoteMeta(c.environment.name) + `\b`)
	var statements []string
	for _, claim := range shownClaims(c) {
		statements = append(statements, pattern.ReplaceAllString(claim.Statement, "*"))
	}
	sort.SliceStable(statements, func(i, j int) bool { return jstext.Less(statements[i], statements[j]) })
	return strings.Join(append([]string{c.state}, statements...), "\n")
}

func (p *placesOfIndex) inEnvironment(entity *core.Entity, environment environmentAt) *core.Entity {
	if at, known := p.of[entity.ID]; known && at == environment.at {
		return entity
	}
	for _, other := range p.counterparts[entity.ID] {
		if at, known := p.of[other]; known && at == environment.at {
			return p.graph.Entity(other)
		}
	}
	return nil
}

// row is the comparison of one entity of an environment across its family.
func (p *placesOfIndex) row(entity *core.Entity, family []environmentAt) (SettingRow, bool) {
	type walk struct {
		environment environmentAt
		here        *core.Entity
		settings    []setting
	}
	var walked []walk
	supplied := false
	for _, environment := range family {
		here := p.inEnvironment(entity, environment)
		allowed := func(at envPlace, known bool) bool { return known && (at == environment.at || p.shared[at]) }
		var settings []setting
		if here != nil {
			settings = p.settingsOf(here, allowed)
		}
		for _, s := range settings {
			supplied = supplied || s.reachedBy == "depends_on"
		}
		walked = append(walked, walk{environment, here, settings})
	}
	var present []*core.Entity
	for _, w := range walked {
		if w.here != nil {
			present = append(present, w.here)
		}
	}
	var cells []cell
	readings := map[string]bool{}
	for _, w := range walked {
		c := cell{environment: w.environment, entity: w.here, settings: w.settings, state: "absent"}
		if w.here != nil {
			c.state = "records"
			if supplied {
				c.state, c.setBy, c.declaration = p.stateOf(w.settings, w.environment)
			}
			readings[readingOf(c)] = true
		} else if declared := p.moduleDefault(present, w.environment); supplied && declared != nil {
			c.state, c.declaration, c.fromModule = "default", declared, true
		}
		cells = append(cells, c)
	}
	row := SettingRow{Entity: entity.ID, Label: entity.Name, Reasons: p.reasonsOf(cells)}
	for _, c := range cells {
		var claims, statements, where []string
		if c.entity != nil {
			for _, claim := range shownClaims(c) {
				claims = append(claims, claim.ID)
				statements = append(statements, claim.Statement)
				where = append(where, p.lineOf(claim))
			}
		}
		if c.fromModule {
			for _, claim := range decisive(c) {
				claims = append(claims, claim.ID)
				statements = append(statements, claim.Statement)
				where = append(where, p.lineOf(claim))
			}
		}
		row.Cells = append(row.Cells, SettingCell{State: c.state, Claims: claims, Statements: statements, Where: where, FromModule: c.fromModule})
	}
	return row, len(readings) > 1
}

// moduleDefault is the declaration of a module whose default applies in an environment that does
// not declare a setting: the setting is an argument of a call of the module in another
// environment, or what one refers to, the module's declaration takes its value from that argument,
// and the environment calls the same module without it (the eighth interviews). Nil otherwise.
func (p *placesOfIndex) moduleDefault(present []*core.Entity, environment environmentAt) *setting {
	for _, entity := range present {
		arguments := []string{entity.ID}
		for _, edge := range p.graph.RelationshipsOf(entity.ID) {
			if edge.Type == "references" && edge.To == entity.ID {
				arguments = append(arguments, edge.From)
			}
		}
		for _, argument := range arguments {
			var call *core.Entity
			for _, edge := range p.graph.RelationshipsOf(argument) {
				if edge.Type == "part_of" && edge.From == argument {
					call = p.graph.Entity(edge.To)
				}
			}
			if call == nil || p.inEnvironment(call, environment) == nil {
				continue
			}
			for _, edge := range p.graph.RelationshipsOf(argument) {
				declaration := p.graph.Entity(edge.From)
				if edge.Type != "depends_on" || edge.To != argument || declaration == nil {
					continue
				}
				if at, known := p.of[declaration.ID]; !known || !p.shared[at] {
					continue
				}
				found := setting{entity: declaration, claims: p.graph.ClaimsAbout(declaration.ID), last: true}
				if len(confirmedOf(ownClaims(found))) > 0 {
					return &found
				}
			}
		}
	}
	return nil
}

// lineOf is where the first line a claim cites is, `path:line`; "" when it cites none.
func (p *placesOfIndex) lineOf(claim *core.Claim) string {
	for _, id := range claim.EvidenceIDs {
		if evidence := p.graph.Evidence(id); evidence != nil && evidence.Record != nil {
			where := evidence.Record.Locator.Path
			if lines := evidence.Record.Locator.Lines; lines != nil {
				where += ":" + strconv.Itoa(lines.Start)
			}
			return where
		}
	}
	return ""
}

// The value a statement of a setting states: `1` of "app_replicas is 1 in infra/envs/dev/terraform.tfvars."
// and `false` of "var.enable_overseer defaults to false.". A statement of another form is not a value.
var valueStated = regexp.MustCompile(`^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$`)

// reasonsOf are the records that say why the cells of a row are as they are (core.ReasonsOf):
// of the entities of every cell, and of what sets them.
func (p *placesOfIndex) reasonsOf(cells []cell) []SettingReason {
	var related, setters []string
	for _, c := range cells {
		if c.entity != nil {
			related = append(related, c.entity.ID)
		}
		for _, s := range c.settings {
			related = append(related, s.entity.ID)
		}
		for _, s := range c.setBy {
			setters = append(setters, s.entity.ID)
		}
		if c.declaration != nil {
			related = append(related, c.declaration.entity.ID)
		}
	}
	return core.ReasonsOf(p.graph, related, setters)
}

// settingsThatDiffer are the rows of a family's settings whose cells read differently, or that an
// environment of the family does not declare (the ninth interviews), in the
// order of the comparison: each entity of its environments that nothing contains and that no
// other such entity leads to, once for all the environments that declare it.
func (p *placesOfIndex) settingsThatDiffer(c cluster) []SettingRow {
	var family []environmentAt
	inFamily := map[envPlace]bool{}
	for _, at := range c.places {
		family = append(family, p.environments[p.environment[at]])
		inFamily[at] = true
	}
	var candidates []*core.Entity
	for i := range p.index.Entities {
		entity := &p.index.Entities[i]
		if p.graph.CoreTypeOf(entity.Type) != "configuration" {
			continue
		}
		if at, known := p.of[entity.ID]; !known || !inFamily[at] {
			continue
		}
		part := false
		for _, edge := range p.graph.RelationshipsOf(entity.ID) {
			if edge.Type == "part_of" && edge.From == entity.ID {
				part = true
				break
			}
		}
		if !part {
			candidates = append(candidates, entity)
		}
	}
	reached := map[string]bool{}
	for _, entity := range candidates {
		for _, edge := range p.graph.RelationshipsOf(entity.ID) {
			if edge.From == entity.ID && followed(edge.Type) {
				reached[edge.To] = true
			}
		}
	}
	type compared struct {
		row     SettingRow
		name    string
		differs bool
		partial bool
		// Some environment of the family does not declare it (the ninth interviews).
		absent bool
	}
	var all []compared
	once := map[string]bool{}
	for _, entity := range candidates {
		if reached[entity.ID] {
			continue
		}
		keys := append([]string{entity.ID}, p.counterparts[entity.ID]...)
		sort.SliceStable(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
		if once[keys[0]] {
			continue
		}
		once[keys[0]] = true
		row, differs := p.row(entity, family)
		partial, absent, valued := false, false, false
		for _, c := range row.Cells {
			partial = partial || c.State == "absent" || c.FromModule
			absent = absent || c.State == "absent"
			valued = valued || (c.State != "absent" && c.State != "records")
		}
		// A setting with a value that some environment does not declare; an output, a block of
		// import or a move of one environment is not a value of the family.
		absent = absent && valued
		all = append(all, compared{row: row, name: entity.Name, differs: differs, partial: partial, absent: absent})
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].partial != all[j].partial {
			return !all[i].partial
		}
		if all[i].differs != all[j].differs {
			return all[i].differs
		}
		return jstext.Less(all[i].name, all[j].name)
	})
	var rows []SettingRow
	for _, one := range all {
		if one.differs || one.absent {
			rows = append(rows, one.row)
		}
	}
	return rows
}

// EnvironmentsOf are the environments page 6 names, family by family, each with where it is
// (ADR 0173): what an impact says it reaches.
func EnvironmentsOf(index *core.Index, graph *core.Graph, options Options) []EnvironmentOf {
	p := (&builder{index: index, graph: graph, options: options, operators: map[string]bool{}}).placesOf()
	var out []EnvironmentOf
	for _, c := range p.clusters {
		for i, at := range c.places {
			out = append(out, EnvironmentOf{SourceID: at.sourceID, Path: at.path, Name: c.names[i]})
		}
	}
	return out
}

// environments is what page 6 says of the environments of an index, for the roots of its
// architecture.
func (b *builder) environments(roots []envPlace) Environments {
	p := b.placesOf()
	var out Environments
	for _, c := range p.clusters {
		family := EnvironmentFamily{Path: c.path, Rows: p.settingsThatDiffer(c)}
		for i, at := range c.places {
			family.Environments = append(family.Environments, EnvironmentOf{SourceID: at.sourceID, Path: at.path, Name: c.names[i]})
		}
		out.Families = append(out.Families, family)
	}
	// What is left out is said beside what is compared: with no family, nothing is.
	for _, at := range roots {
		if len(out.Families) == 0 {
			break
		}
		if _, isEnvironment := p.environment[at]; isEnvironment {
			continue
		}
		reason := ApartNoSign
		switch {
		case p.namedSources[at.sourceID]:
			reason = ApartNamed
		case p.standalone[at]:
			reason = ApartStandalone
		case at.path == ".":
			reason = ApartSourceRoot
		case p.roots[at]:
			reason = ApartAlone
		}
		out.Apart = append(out.Apart, RootApart{SourceID: at.sourceID, Path: at.path, Reason: reason})
	}
	out.Drawing = p.modulesDrawing(b)
	return out
}

// Of the drawing of the environments and the modules they call.
const (
	LayerEnvironments    = "environments"
	LayerModules         = "modules"
	NamedEnvironmentsRow = "environments"
	NamedModulesRow      = "modules"
)

// modulesDrawing is the environments in a row, the modules they call under them, and a line from
// each environment to each module it calls, resting on the record of the call (ADR 0091). Empty
// with fewer than two environments, when none calls a module, and with more than MaxMainBoxes
// modules.
func (p *placesOfIndex) modulesDrawing(b *builder) Architecture {
	if len(p.environments) < 2 {
		return Architecture{}
	}
	out := Architecture{Source: FromRecords, Layers: []Layer{
		{ID: LayerEnvironments, Role: RoleOther, Named: NamedEnvironmentsRow},
		{ID: LayerModules, Role: RoleOther, Named: NamedModulesRow},
	}}
	callsOf := map[envPlace][]*core.Entity{}
	for _, entity := range p.graph.EntitiesOfCoreType("component") {
		if at, known := p.of[entity.ID]; known && strings.HasPrefix(entity.Name, "module.") {
			callsOf[at] = append(callsOf[at], entity)
		}
	}
	var modules []Box
	moduleOf := map[string]int{}
	for _, environment := range p.environments {
		calls := callsOf[environment.at]
		if len(calls) == 0 {
			continue
		}
		envID := "env:" + environment.at.sourceID + ":" + environment.at.path
		out.Boxes = append(out.Boxes, Box{ID: envID, Label: environment.name, Detail: environment.at.path, Layer: LayerEnvironments, Records: b.placeRecord(environment.at), Evidence: b.firstEvidence(calls[0].ID)})
		for _, call := range calls {
			// Where the call leads: the directory of what it depends on in another place.
			into := ""
			for _, edge := range p.graph.RelationshipsOf(call.ID) {
				if edge.From == call.ID && edge.Type == "depends_on" {
					if there, known := p.of[edge.To]; known && there != environment.at {
						into = there.path
						break
					}
				}
			}
			name := strings.TrimPrefix(call.Name, "module.")
			key := name + ":" + into
			n, known := moduleOf[key]
			if !known {
				n = len(modules)
				moduleOf[key] = n
				modules = append(modules, Box{ID: "module:" + key, Label: name, Detail: into, Layer: LayerModules})
			}
			modules[n].Records = append(modules[n].Records, call.ID)
			if len(modules[n].Evidence) == 0 {
				modules[n].Evidence = b.firstEvidence(call.ID)
			}
			out.Arrows = append(out.Arrows, Arrow{From: envID, To: modules[n].ID, Records: []string{call.ID}, Evidence: b.firstEvidence(call.ID)})
		}
	}
	// More modules than a reader is shown boxes would be a maze of lines; the page of each
	// environment lists what it calls.
	if len(out.Arrows) == 0 || len(modules) > MaxMainBoxes {
		return Architecture{}
	}
	sort.SliceStable(modules, func(i, j int) bool { return jstext.Less(modules[i].Label, modules[j].Label) })
	out.Boxes = append(out.Boxes, modules...)
	return out
}

// placeRecord is the entity of a directory, when the index records one.
func (b *builder) placeRecord(at envPlace) []string {
	if entity := b.graph.Entity("dir:" + at.path); entity != nil {
		return []string{entity.ID}
	}
	return []string{}
}

// JSON is the environments as the data document holds them.
func (e Environments) JSON() jsonx.Object {
	families := make([]any, len(e.Families))
	for i, family := range e.Families {
		environments := make([]any, len(family.Environments))
		for j, environment := range family.Environments {
			environments[j] = jsonx.Object{{Key: "sourceId", Value: environment.SourceID}, {Key: "path", Value: environment.Path}, {Key: "name", Value: environment.Name}}
		}
		rows := make([]any, len(family.Rows))
		for j, row := range family.Rows {
			cells := make([]any, len(row.Cells))
			for k, c := range row.Cells {
				cells[k] = jsonx.Object{{Key: "state", Value: c.State}, {Key: "claims", Value: strings_(c.Claims)}}
				if c.FromModule {
					cells[k] = append(cells[k].(jsonx.Object), jsonx.Member{Key: "fromModule", Value: true})
				}
			}
			reasons := make([]any, len(row.Reasons))
			for k, reason := range row.Reasons {
				reasons[k] = jsonx.Object{{Key: "entity", Value: reason.Entity}, {Key: "status", Value: reason.Status}, {Key: "records", Value: strings_(reason.Records)}}
			}
			rows[j] = jsonx.Object{{Key: "entity", Value: row.Entity}, {Key: "label", Value: row.Label}, {Key: "cells", Value: cells}, {Key: "reasons", Value: reasons}}
		}
		families[i] = jsonx.Object{{Key: "path", Value: family.Path}, {Key: "environments", Value: environments}, {Key: "rows", Value: rows}}
	}
	apart := make([]any, len(e.Apart))
	for i, root := range e.Apart {
		apart[i] = jsonx.Object{{Key: "sourceId", Value: root.SourceID}, {Key: "path", Value: root.Path}, {Key: "reason", Value: root.Reason}}
	}
	out := jsonx.Object{{Key: "families", Value: families}, {Key: "apart", Value: apart}}
	if len(e.Drawing.Boxes) > 0 {
		out = append(out, jsonx.Member{Key: "drawing", Value: e.Drawing.JSON()})
	}
	return out
}

// The words of the environments in Markdown (ADR 0091), by language.
var environmentWords = map[string]map[string]string{
	"en": {
		"drawing": "Environments and the modules they call", "envRow": "Environments", "moduleRow": "Modules they call",
		"drawingNote": "A line is the record of a module call of an environment.", "module": "Module",
		"differ": "How the values differ between the environments", "setting": "Setting", "why": "A record of why", "stale": " (may be out of date: the value changed ", "staleEnd": ")",
		"state:default": "default: ", "state:unknown": "not known: ", "state:absent": "not declared", "fromModule": " (the module's default)", "state:unset": "no value recorded",
		"none": "none", "some": "yes", "same": "The values the records give are the same in every environment of the family.",
		"writeReason":              "A row whose reason is none gets one when a comment is written on the line before its value (for example `# Reason: …`): the next `atlas index` shows it as a reason, an inference.",
		"compare":                  "The whole comparison is on the page \"Compare environments\" of the explorer (`atlas explore`, `#/environments`).",
		"apart":                    "Not taken for environments",
		"unread":                   "Files of values of these environments are not read (take \"tfvars\": false off the source to read them): ",
		"unreadEnd":                ". A value said to be the same, or not set, may be set in them.",
		"apart:" + ApartStandalone: "a root applied on its own: it shares few declarations with the environments of its directory.",
		"apart:" + ApartNoSign:     "a root with no sign of an environment (a call of a module, a file of values, the name of a stage, a directory of environments).",
		"apart:" + ApartAlone:      "the only root of its directory: there is no environment to set it beside.",
		"apart:" + ApartSourceRoot: "the root of its source.",
		"apart:" + ApartNamed:      "the configuration of its source names its environments, and not this one.",
		core.ConfirmedFact:         "confirmed fact", core.ConfirmedDecision: "confirmed decision", core.Inference: "inference",
		core.Proposal: "proposal", core.Conflict: "conflict", core.Unknown: "unknown",
		"open": " (", "close": ")", "colon": ": ",
	},
	"ja": {
		"drawing": "環境と呼び出すモジュール", "envRow": "環境", "moduleRow": "呼び出すモジュール",
		"drawingNote": "線は、各環境のモジュール呼び出しの記録です。", "module": "モジュール",
		"differ": "環境ごとの値の違い", "setting": "設定", "why": "理由の記録", "stale": "（理由が古い可能性：値が ", "staleEnd": " に変わった）",
		"state:default": "既定値：", "state:unknown": "不明：", "state:absent": "宣言なし", "fromModule": "（モジュールの既定値）", "state:unset": "値の記録なし",
		"none": "なし", "some": "あり", "same": "記録にある値は、このまとまりのどの環境でも同じです。",
		"writeReason":              "理由が「なし」の行は、値の行の直前にコメントを書くと（例：`# 理由: …`）、次の `atlas index` で理由（推測）として出ます。",
		"compare":                  "比較の全体は explorer の「環境の比較」（`atlas explore`、`#/environments`）で見られます。",
		"apart":                    "環境として扱わなかったもの",
		"unread":                   "この環境の値ファイルを読んでいません（ソースの \"tfvars\": false を外すと読めます）：",
		"unreadEnd":                "。同じ値とした設定や値の記録がない設定も、そこで設定されているかもしれません。",
		"apart:" + ApartStandalone: "同じディレクトリの環境と共通の宣言が少なく、単独で適用するルートです。",
		"apart:" + ApartNoSign:     "環境のしるし（モジュールの呼び出し、値ファイル、段階の名前、環境のディレクトリ）がないルートです。",
		"apart:" + ApartAlone:      "同じディレクトリにほかのルートがなく、比べる相手がありません。",
		"apart:" + ApartSourceRoot: "ソースの最上位のディレクトリです。",
		"apart:" + ApartNamed:      "ソースの設定が環境を指定していて、そこに含まれていません。",
		"open":                     "（", "close": "）", "colon": "：",
	},
}

// EnvironmentsMermaid is the drawing of the environments and the modules they call as a Mermaid
// flowchart: the environments above, the modules under them.
func EnvironmentsMermaid(drawing Architecture, language string) string {
	words := environmentWords[language]
	if words == nil {
		words = environmentWords["en"]
	}
	ids := map[string]string{}
	lines := []string{"flowchart TB"}
	for _, row := range []struct{ layer, id, title, prefix string }{
		{LayerEnvironments, "envs", words["envRow"], "e"}, {LayerModules, "modules", words["moduleRow"], "m"},
	} {
		lines = append(lines, "  subgraph "+row.id+"[\""+mermaidText(row.title)+"\"]")
		n := 0
		for _, box := range drawing.Boxes {
			if box.Layer != row.layer {
				continue
			}
			n++
			ids[box.ID] = row.prefix + strconv.Itoa(n)
			label := mermaidText(box.Label)
			if box.Detail != "" {
				label += "<br/>" + mermaidText(box.Detail)
			}
			lines = append(lines, "    "+ids[box.ID]+"[\""+label+"\"]")
		}
		lines = append(lines, "  end")
	}
	for _, arrow := range drawing.Arrows {
		lines = append(lines, "  "+ids[arrow.From]+" --> "+ids[arrow.To])
	}
	return strings.Join(lines, "\n")
}

// environmentsDrawingMarkdown is the section of the drawing of the environments, or nothing.
func environmentsDrawingMarkdown(environments Environments, language string) []string {
	if len(environments.Drawing.Boxes) == 0 {
		return nil
	}
	words := environmentWords[language]
	if words == nil {
		words = environmentWords["en"]
	}
	lines := []string{"## " + words["drawing"], "", "```mermaid", EnvironmentsMermaid(environments.Drawing, language), "```", "", words["drawingNote"], ""}
	// The same calls as a table: a module a row, an environment a column.
	var envs, modules []Box
	for _, box := range environments.Drawing.Boxes {
		if box.Layer == LayerEnvironments {
			envs = append(envs, box)
		} else {
			modules = append(modules, box)
		}
	}
	calls := map[string]bool{}
	for _, arrow := range environments.Drawing.Arrows {
		calls[arrow.From+"\n"+arrow.To] = true
	}
	header, rule := "| "+words["module"]+" |", "|---|"
	for _, env := range envs {
		header += " " + markdownText(env.Label) + " |"
		rule += "---|"
	}
	lines = append(lines, header, rule)
	for _, module := range modules {
		row := "| " + markdownText(module.Label) + " |"
		for _, env := range envs {
			if calls[env.ID+"\n"+module.ID] {
				row += " ✓ |"
			} else {
				row += "  |"
			}
		}
		lines = append(lines, row)
	}
	return append(lines, "")
}

// environmentsMarkdown is what page 6 says of the environments: the list, the drawing, the
// settings whose values differ in each family, and the roots that are not environments.
func environmentsMarkdown(environments Environments, language string, heading string) []string {
	words := environmentWords[language]
	if words == nil {
		words = environmentWords["en"]
	}
	cellText := func(text string) string { return strings.ReplaceAll(markdownText(text), "|", "\\|") }
	var lines []string
	if len(environments.Families) > 0 {
		lines = append(lines, "## "+heading, "")
		for _, family := range environments.Families {
			for _, environment := range family.Environments {
				lines = append(lines, "- `"+codeText(environment.Path)+"`"+words["open"]+markdownText(environment.Name)+words["close"])
			}
		}
		lines = append(lines, "")
	}
	lines = append(lines, environmentsDrawingMarkdown(environments, language)...)
	for _, family := range environments.Families {
		lines = append(lines, "## "+words["differ"]+words["open"]+markdownText(family.Path)+words["close"], "")
		var unread []string
		for _, file := range environments.Unread {
			for _, environment := range family.Environments {
				if file.SourceID == environment.SourceID && strings.HasPrefix(file.Path, environment.Path+"/") {
					unread = append(unread, "`"+codeText(file.Path)+"`")
					break
				}
			}
		}
		if len(unread) > 0 {
			separator := map[string]string{"ja": "、"}[language]
			if separator == "" {
				separator = ", "
			}
			lines = append(lines, words["unread"]+strings.Join(unread, separator)+words["unreadEnd"], "")
		}
		if len(family.Rows) == 0 {
			lines = append(lines, words["same"], "")
		} else {
			header := "| " + words["setting"] + " |"
			rule := "|---|"
			for _, environment := range family.Environments {
				header += " " + cellText(environment.Name) + " |"
				rule += "---|"
			}
			lines = append(lines, header+" "+words["why"]+" |", rule+"---|")
			for _, row := range family.Rows {
				line := "| `" + codeText(row.Label) + "` |"
				for _, c := range row.Cells {
					// The value, with where it is set in small type; a statement of another form
					// as it is (2026-11-30 interview).
					var said []string
					for i, statement := range c.Statements {
						found := valueStated.FindStringSubmatch(statement)
						if found == nil {
							said = append(said, cellText(statement))
							continue
						}
						shown := "`" + strings.ReplaceAll(codeText(found[1]), "|", "\\|") + "`"
						if i < len(c.Where) && c.Where[i] != "" {
							shown += " <sub>" + cellText(c.Where[i]) + "</sub>"
						}
						said = append(said, shown)
					}
					text := strings.Join(said, "<br>")
					switch c.State {
					case "default", "unknown":
						text = words["state:"+c.State] + text
						if c.FromModule {
							text += words["fromModule"]
						}
					case "absent", "unset":
						text = words["state:"+c.State]
					}
					line += " " + text + " |"
				}
				why := words["none"]
				if len(row.Reasons) > 0 {
					counts := map[string]int{}
					var order []string
					for _, reason := range row.Reasons {
						if counts[reason.Status] == 0 {
							order = append(order, reason.Status)
						}
						counts[reason.Status] += len(reason.Records)
					}
					var parts []string
					for _, status := range order {
						said := words[status]
						if language == "ja" {
							said = terms.Status(status)
						}
						parts = append(parts, said+" "+strconv.Itoa(counts[status]))
					}
					why = words["some"] + words["open"] + strings.Join(parts, ", ") + words["close"]
				}
				// A reason whose value changed while it did not (ADR 0176).
				for _, reason := range row.Reasons {
					for _, record := range reason.Records {
						if change, stale := environments.StaleReasons[record]; stale {
							why += words["stale"] + cellText(change) + words["staleEnd"]
						}
					}
				}
				lines = append(lines, line+" "+why+" |")
			}
			lines = append(lines, "")
			if !environments.ConfirmedOnly && slices.ContainsFunc(family.Rows, func(row SettingRow) bool { return len(row.Reasons) == 0 }) {
				lines = append(lines, words["writeReason"], "")
			}
		}
		lines = append(lines, words["compare"], "")
	}
	if len(environments.Apart) > 0 {
		lines = append(lines, "## "+words["apart"], "")
		for _, root := range environments.Apart {
			lines = append(lines, "- `"+codeText(root.Path)+"`"+words["colon"]+words["apart:"+root.Reason])
		}
		lines = append(lines, "")
	}
	return lines
}
