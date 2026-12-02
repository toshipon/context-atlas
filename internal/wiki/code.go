package wiki

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// The drawing of a project that is mostly code (ADR 0055): when no document draws the system and
// no infrastructure declares it, the boxes are the packages of the code and the arrows what they
// import. Who uses the system and the systems outside are read from the names of the packages, by
// the table below: a command line is used by a developer, a server of the Model Context Protocol
// by an agent, a package named for a service reaches it. Every box names the directories it
// stands for and every arrow the imports it rests on.

// FromCode is a drawing worked out from the packages of the code and their imports.
const FromCode = "code"

// What a layer of a drawing of the code is, in the words of the page (ADR 0055).
const (
	NamedCommands   = "commands"
	NamedProcessing = "processing"
	NamedCore       = "core"
	NamedStorage    = "storage"
	NamedShared     = "shared"
)

// The kinds of those who use the code and of what it reaches that no name of a service says.
const (
	KindDeveloper = "developer"
	KindAgent     = "agent"
	KindModel     = "model"
)

// What an arrow from a developer to a command carries.
const CarriesCommand = "command"

// callsBetween marks an import between packages while the drawing is worked out; it is shown
// with no words.
const callsBetween = "calls"

var (
	// A file of tests, never part of what the code is.
	testFile = jstext.MustCompile(`(?:_test\.go|\.(?:test|spec|e2e)\.[cm]?[jt]sx?)$`, "")
	// A directory of tests, fixtures, examples or tools, by one of its names.
	asideDirectory = jstext.MustCompile(`^(?:tests?|testdata|e2e|__tests__|fixtures?|examples?|tools?|scripts?|mocks?|\w*test|fake\w*)$`, "i")
	// Where a program starts.
	entryDirectory = jstext.MustCompile(`^cmd(?:/|$)`, "")
	// How people and agents reach the code, by the name of its package.
	entryName = jstext.MustCompile(`^(?:cli|cmd|commands?|mcp|serve|server|web|api|handlers?|routes?|ui)$`, "i")
	// A package that keeps what the code writes.
	storeName = jstext.MustCompile(`^(?:storage|store|stores|db|database|persist\w*|repository|cache)$`, "i")
	// A package that reads from outside the code, whatever it reads.
	adapterName = jstext.MustCompile(`^(?:source|adapter|connector|client|provider|integration)`, "i")
	// The model of the code at its centre, by the name of its package.
	coreName = jstext.MustCompile(`^(?:core|domain|model|models|entity|entities|types|kernel)$`, "i")
	// A server of the Model Context Protocol: what an agent uses.
	agentEntry = jstext.MustCompile(`^mcp$`, "i")
)

// outsideNames are the services a package reaches, by a word of its name: a vocabulary, read
// from names only. A row without a label is a kind the page names.
var outsideNames = []struct {
	words       *regexp.Regexp
	label, kind string
}{
	{jstext.MustCompile(`github`, "i"), "GitHub", ""},
	{jstext.MustCompile(`gitlab`, "i"), "GitLab", ""},
	{jstext.MustCompile(`bitbucket`, "i"), "Bitbucket", ""},
	{jstext.MustCompile(`jira`, "i"), "Jira", ""},
	{jstext.MustCompile(`confluence`, "i"), "Confluence", ""},
	{jstext.MustCompile(`gdrive|googledrive`, "i"), "Google Drive", ""},
	{jstext.MustCompile(`slack`, "i"), "Slack", ""},
	{jstext.MustCompile(`notion`, "i"), "Notion", ""},
	// A program or an API that answers in place of a person: a model.
	{jstext.MustCompile(`openai|anthropic|llm|^(?:agent|model)(?:cmd|http|api)$`, "i"), "model", KindModel},
}

// MaxCodeProcessing is how many boxes of processing a drawing of the code shows one by one; the
// rest are one box.
const MaxCodeProcessing = 8

// KindMorePackages is the kind of the box that stands for the rest of the processing.
const KindMorePackages = "packages"

// moreID is the box that stands for the rest of the processing.
const moreID = "box:code:more"

// A shared name of packages, at least this long, makes them one box.
const minSharedName = 5

// codeUnit is a package of the code: a directory, or a package a manifest declares.
type codeUnit struct {
	path      string
	records   []string
	evidence  []string
	imports   map[string][]string // by the path of the unit it imports: the relationships
	importers int
	entry     bool
}

// lastName is the last name of a path.
func lastName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// aside says whether a path is of tests, fixtures, examples or tools.
func aside(path string) bool {
	for _, name := range strings.Split(path, "/") {
		if asideDirectory.MatchString(name) {
			return true
		}
	}
	return false
}

// codeArchitecture is the drawing worked out from the packages of the code and their imports.
func (b *builder) codeArchitecture() Architecture {
	dirOf := map[string]string{}
	for i := range b.index.Relationships {
		edge := &b.index.Relationships[i]
		if edge.Type == "part_of" && strings.HasPrefix(edge.From, "file:") && strings.HasPrefix(edge.To, "dir:") {
			dirOf[edge.From] = edge.To
		}
	}
	// The directories of the packages a manifest declares, but the one at the root.
	var packages []string
	for i := range b.index.Entities {
		entity := &b.index.Entities[i]
		if entity.Type != "code:package" {
			continue
		}
		if path, _ := b.locatorOf(entity); strings.Contains(path, "/") && !aside(path) {
			packages = append(packages, path[:strings.LastIndexByte(path, '/')])
		}
	}
	sort.Slice(packages, func(i, j int) bool { return len(packages[i]) > len(packages[j]) })
	unitOf := func(id string) string {
		dir := id
		if strings.HasPrefix(id, "file:") {
			dir = dirOf[id]
		}
		path := strings.TrimPrefix(dir, "dir:")
		if dir == "" || path == "." || aside(path) {
			return ""
		}
		for _, root := range packages {
			if path == root || strings.HasPrefix(path, root+"/") {
				return root
			}
		}
		return path
	}
	units := map[string]*codeUnit{}
	evidenceOf := map[string]string{}
	unit := func(path string) *codeUnit {
		found := units[path]
		if found == nil {
			found = &codeUnit{path: path, imports: map[string][]string{}, entry: entryDirectory.MatchString(path)}
			if entity := b.graph.Entity("dir:" + path); entity != nil {
				found.records = []string{entity.ID}
				found.evidence = b.firstEvidence(entity.ID)
			}
			units[path] = found
		}
		return found
	}
	for i := range b.index.Relationships {
		edge := &b.index.Relationships[i]
		if edge.Type != "code:imports" || testFile.MatchString(edge.From) {
			continue
		}
		from, to := unitOf(edge.From), unitOf(edge.To)
		if from == "" || to == "" || from == to {
			continue
		}
		unit(from).imports[to] = append(unit(from).imports[to], edge.ID)
		if len(edge.EvidenceIDs) > 0 {
			evidenceOf[edge.ID] = edge.EvidenceIDs[0]
		}
		unit(to)
	}
	if len(units) < 2 {
		return Architecture{}
	}
	// What the programs reach; every unit when no program is known.
	kept := map[string]bool{}
	var walk func(string)
	walk = func(path string) {
		if kept[path] {
			return
		}
		kept[path] = true
		for to := range units[path].imports {
			walk(to)
		}
	}
	entries := 0
	for path, found := range units {
		if found.entry {
			entries++
			walk(path)
		}
	}
	for _, root := range packages {
		if units[root] != nil {
			walk(root)
		}
	}
	if entries == 0 {
		for path := range units {
			kept[path] = true
		}
	}
	var paths []string
	for path := range units {
		if kept[path] {
			paths = append(paths, path)
		}
	}
	sort.Slice(paths, func(i, j int) bool { return jstext.Less(paths[i], paths[j]) })
	for _, path := range paths {
		for to := range units[path].imports {
			if kept[to] {
				units[to].importers++
			}
		}
	}
	// The packages with a name in common are one box, named by what they share: sorted by name,
	// each joins the group before it when the two share at least minSharedName letters.
	boxOf := map[string]string{}
	type group struct {
		label string
		paths []string
	}
	var groups []*group
	sorted := append([]string{}, paths...)
	sort.Slice(sorted, func(i, j int) bool { return jstext.Less(lastName(sorted[i]), lastName(sorted[j])) })
	for _, path := range sorted {
		name := lastName(path)
		if n := len(groups); n > 0 && !entryName.MatchString(name) && !units[path].entry {
			last := groups[n-1]
			if shared := commonPrefix(last.label, name); len(shared) >= minSharedName && !units[last.paths[0]].entry {
				last.label = shared
				last.paths = append(last.paths, path)
				continue
			}
		}
		groups = append(groups, &group{label: name, paths: []string{path}})
	}
	// What each box is.
	out := Architecture{Source: FromCode}
	present := map[string]bool{}
	outside := map[string]*Box{}
	var outsideOrder []string
	reached := map[string][]string{}
	weight := map[string]int{}
	users := map[string]*Box{}
	var userOrder []string
	// What supports the rest: a package many use that uses nothing but what supports the rest.
	shared := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, path := range paths {
			name := lastName(path)
			if shared[path] || units[path].importers < 3 || units[path].entry || coreName.MatchString(name) || entryName.MatchString(name) || storeName.MatchString(name) || adapterName.MatchString(name) {
				continue
			}
			alone := true
			for to := range units[path].imports {
				alone = alone && (!kept[to] || shared[to])
			}
			if alone {
				shared[path], changed = true, true
			}
		}
	}
	for _, found := range groups {
		var records, evidence []string
		names := []string{}
		importers, imports, entry, support := 0, 0, false, true
		for _, path := range found.paths {
			records = append(records, units[path].records...)
			if len(evidence) < 3 {
				evidence = append(evidence, units[path].evidence...)
			}
			names = append(names, lastName(path))
			importers = max(importers, units[path].importers)
			for to := range units[path].imports {
				if kept[to] {
					imports++
				}
			}
			entry = entry || units[path].entry
			support = support && shared[path]
		}
		label := found.label
		layer := RoleApps
		store := false
		switch {
		case entry || entryName.MatchString(label):
			layer = RoleEdge
		case storeName.MatchString(label):
			layer, store = RoleData, true
		case adapterName.MatchString(label):
			layer = RoleData
		case support:
			layer = RoleSupport
		case len(found.paths) == 1 && coreName.MatchString(label):
			layer = RoleMessaging
		}
		id := "box:code:" + found.paths[0]
		box := Box{ID: id, Label: label, Layer: layer, Records: records, Evidence: evidence, Store: store}
		// What the part is for: what the directory it is named for says (ADR 0081).
		for _, path := range found.paths {
			if lastName(path) != label {
				continue
			}
			for _, claim := range b.graph.ClaimsAbout("dir:" + path) {
				if claim.ID == "claim:dir:"+path+"/role" {
					box.Role = claim.ID
				}
			}
		}
		if len(found.paths) > 1 {
			box.Members = len(found.paths)
			box.Detail = strings.Join(names, ", ")
		}
		// What it reaches outside, by the names of its packages.
		for _, name := range names {
			for _, row := range outsideNames {
				if !row.words.MatchString(name) {
					continue
				}
				key := row.label
				if outside[key] == nil {
					outside[key] = &Box{ID: "box:outside:" + folded(key), Label: row.label, Kind: row.kind, Layer: RoleExternal}
					outsideOrder = append(outsideOrder, key)
				}
				outside[key].Records = append(outside[key].Records, records...)
				if len(outside[key].Evidence) == 0 {
					outside[key].Evidence = evidence
				}
				if !containsString(reached[id], key) {
					reached[id] = append(reached[id], key)
				}
				break
			}
		}
		// Who uses it: a developer runs a program, an agent talks to a server of the protocol.
		for _, name := range names {
			kind := ""
			switch {
			case agentEntry.MatchString(name):
				kind = KindAgent
			case entry:
				kind = KindDeveloper
			}
			if kind == "" {
				continue
			}
			if users[kind] == nil {
				users[kind] = &Box{ID: "box:user:" + kind, Label: kind, Kind: kind, Layer: RoleUsers}
				userOrder = append(userOrder, kind)
			}
			users[kind].Records = append(users[kind].Records, records...)
			if len(users[kind].Evidence) == 0 {
				users[kind].Evidence = evidence
			}
			out.Arrows = append(out.Arrows, Arrow{From: users[kind].ID, To: id, Carries: map[string]string{KindAgent: CarriesRequest, KindDeveloper: CarriesCommand}[kind], Records: records, Evidence: evidence})
		}
		for _, path := range found.paths {
			boxOf[path] = id
		}
		weight[id] = importers + imports
		out.Boxes = append(out.Boxes, box)
		present[layer] = true
	}
	// The processing the most packages use or that uses the most, one box for the rest.
	var processing []string
	for _, box := range out.Boxes {
		if box.Layer == RoleApps {
			processing = append(processing, box.ID)
		}
	}
	if len(processing) > MaxCodeProcessing+1 {
		sort.SliceStable(processing, func(i, j int) bool { return weight[processing[i]] > weight[processing[j]] })
		folded := map[string]bool{}
		for _, id := range processing[MaxCodeProcessing:] {
			folded[id] = true
		}
		rest := Box{ID: moreID, Label: "more", Kind: KindMorePackages, Layer: RoleApps}
		var kept []Box
		var names []string
		for _, box := range out.Boxes {
			if !folded[box.ID] {
				kept = append(kept, box)
				continue
			}
			rest.Records = append(rest.Records, box.Records...)
			if len(rest.Evidence) < 3 {
				rest.Evidence = append(rest.Evidence, box.Evidence...)
			}
			rest.Members += max(box.Members, 1)
			names = append(names, box.Label)
			for _, key := range reached[box.ID] {
				if !containsString(reached[rest.ID], key) {
					reached[rest.ID] = append(reached[rest.ID], key)
				}
			}
		}
		if len(names) > 3 {
			names = append(names[:3], "…")
		}
		rest.Detail = strings.Join(names, ", ")
		out.Boxes = append(kept, rest)
		for path, id := range boxOf {
			if folded[id] {
				boxOf[path] = rest.ID
			}
		}
	}
	for _, kind := range userOrder {
		out.Boxes = append(out.Boxes, *users[kind])
		present[RoleUsers] = true
	}
	for _, key := range outsideOrder {
		out.Boxes = append(out.Boxes, *outside[key])
		present[RoleExternal] = true
	}
	// One arrow for each pair of boxes the imports join.
	type pair struct{ from, to string }
	at := map[pair]int{}
	for _, path := range paths {
		var targets []string
		for to := range units[path].imports {
			targets = append(targets, to)
		}
		sort.Slice(targets, func(i, j int) bool { return jstext.Less(targets[i], targets[j]) })
		for _, to := range targets {
			from, into := boxOf[path], boxOf[to]
			if !kept[to] || from == into {
				continue
			}
			key := pair{from, into}
			n, found := at[key]
			if !found {
				n = len(out.Arrows)
				at[key] = n
				out.Arrows = append(out.Arrows, Arrow{From: from, To: into, Carries: callsBetween})
			}
			for _, id := range units[path].imports[to] {
				out.Arrows[n].Records = append(out.Arrows[n].Records, id)
				if len(out.Arrows[n].Evidence) < 3 {
					if evidence := evidenceOf[id]; evidence != "" {
						out.Arrows[n].Evidence = append(out.Arrows[n].Evidence, evidence)
					}
				}
			}
		}
	}
	out.Arrows = reduced(out.Arrows)
	// An import says no words on its line: that a package uses another is what every line says.
	for i := range out.Arrows {
		if out.Arrows[i].Carries == callsBetween {
			out.Arrows[i].Carries = ""
		}
	}
	for _, box := range out.Boxes {
		for _, key := range reached[box.ID] {
			out.Arrows = append(out.Arrows, Arrow{From: box.ID, To: outside[key].ID, Carries: CarriesRequest, Records: box.Records, Evidence: box.Evidence})
		}
	}
	for _, role := range Roles {
		if present[role] {
			layer := Layer{ID: role, Role: role}
			layer.Named = map[string]string{RoleEdge: NamedCommands, RoleApps: NamedProcessing, RoleMessaging: NamedCore, RoleData: NamedStorage, RoleSupport: NamedShared}[role]
			out.Layers = append(out.Layers, layer)
		}
	}
	return out
}

func commonPrefix(a, b string) string {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return a[:n]
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// reduced keeps of the arrows between packages only those no other way through the packages
// stands for: an arrow from a to c goes when a reaches c through another box (a transitive
// reduction), so that a package every other uses is not joined to each of them.
func reduced(arrows []Arrow) []Arrow {
	next := map[string][]string{}
	for _, arrow := range arrows {
		if arrow.Carries == callsBetween {
			next[arrow.From] = append(next[arrow.From], arrow.To)
		}
	}
	// reaches says whether from reaches to in two steps or more.
	reaches := func(from, to string) bool {
		seen := map[string]bool{}
		var frontier []string
		for _, first := range next[from] {
			if first != to {
				frontier = append(frontier, first)
			}
		}
		for len(frontier) > 0 {
			id := frontier[len(frontier)-1]
			frontier = frontier[:len(frontier)-1]
			if id == to {
				return true
			}
			// Never through the box that stands for the rest: it is no one package.
			if seen[id] || id == moreID {
				continue
			}
			seen[id] = true
			frontier = append(frontier, next[id]...)
		}
		return false
	}
	var out []Arrow
	for _, arrow := range arrows {
		if arrow.Carries != callsBetween || !reaches(arrow.From, arrow.To) {
			out = append(out, arrow)
		}
	}
	return out
}
