package wiki

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// How the system is built, as a reader draws it (ADR 0039): who uses it, where requests enter,
// the gateway, the apps, the messaging, the data and the systems outside, with what supports
// them drawn aside. A flowchart the documents draw of the whole is taken as it is drawn; without
// one, the boxes are worked out from the components and from the participants of the sequence
// diagrams, and the arrows from what a resource uses and from the messages of those diagrams.
// Every box and every arrow names the records it rests on.

// The layers of a drawing, in the order they are drawn.
const (
	RoleUsers     = "users"
	RoleEdge      = "edge"
	RoleGateway   = "gateway"
	RoleApps      = "apps"
	RoleMessaging = "messaging"
	RoleData      = "data"
	RoleExternal  = "external"
	RoleSupport   = "support"
	RoleOther     = "other"
)

// Roles are the layers in the order they are drawn.
var Roles = []string{RoleUsers, RoleEdge, RoleGateway, RoleApps, RoleMessaging, RoleData, RoleExternal, RoleOther, RoleSupport}

// The sources of a drawing.
const (
	FromDocument = "document"
	FromRecords  = "records"
)

// What an arrow worked out from the records carries, said by what it reaches.
const (
	CarriesRequest = "request"
	CarriesMessage = "message"
	CarriesData    = "data"
	CarriesCache   = "cache"
	CarriesFile    = "file"
	// From those who use the service to where it enters, and from a system outside to an app.
	CarriesHTTPS   = "https"
	CarriesWebhook = "webhook"
)

// Layer is a column of the drawing.
type Layer struct {
	ID, Role string
	// The title a document gives the group; empty for a layer worked out from the records.
	Title string
	// Of a drawing of the code: what the layer is, in the words of the page (ADR 0055).
	Named string
}

// Box is a part of the system as the drawing shows it.
type Box struct {
	ID string
	// The name of its role or what the document labels it, and the name of its resource, its
	// module call or what the document writes under the label.
	Label, Detail string
	Layer         string
	// The records it rests on, and their evidence.
	Records, Evidence []string
	// The key of the component it is, or is part of, when one is known.
	Component string
	// Whether the sources contradict the record it stands for or a part of it: a claim or a
	// relationship of status conflict (the seventh interviews). The explorer, the Mermaid of the
	// wiki and draw.io mark it by this one flag.
	Contradicted bool
	// The group inside its layer a document draws it in (a subgraph in a subgraph), if any.
	Group string
	// Of a box that stands for several of the drawing: how many (ADR 0040), and, when no name of
	// the document says what they are, the kind they are of (ADR 0042), which a reader is shown in
	// the words of the page: storage, payment, notification...
	Members int
	Kind    string
	// Of a box that stands for a layer whole: the kinds of what it stands for; of a part outside
	// the system by its own name: the kind it is. A sentence says what they are by them (ADR 0043).
	Kinds []string
	// Drawn as a cylinder, as a store of data is drawn (ADR 0044).
	Store bool
	// Of a part of a drawing of the code: the claim of what the directory it is named for is
	// for, when one is recorded (ADR 0081).
	Role string
}

// Arrow is something that goes from one box to another.
type Arrow struct {
	From, To string
	// The words of the document or of the message; empty when worked out from the records.
	Label string
	// For an arrow worked out from the records: what it carries, by what it reaches.
	Carries string
	// For an arrow of a drawing by resource: the types of the relationships recorded between its
	// two ends, in the order of their IDs (ADR 0079).
	Relations         []string
	Records, Evidence []string
	// Whether something goes the other way along it too, in the drawing of the containers and of
	// the context (ADR 0045).
	Both bool
	// Of an arrow of a drawing by resource: every relationship it stands for is an inference, and
	// it is drawn as one (ADR 0091).
	Inferred bool
	// Of an arrow of a rule that lets in what it names: the ports and the protocols the rule's
	// settings state, as they state them (ADR 0119, ADR 0125).
	Ports, Protocols []string
	// Of an arrow a rule is said on rather than drawn as a box (ADR 0125): the record of the rule,
	// and its name.
	Rule, RuleName string
}

// Architecture is the drawing of the system.
type Architecture struct {
	// FromDocument or FromRecords; empty when there is nothing to draw.
	Source string
	// "resources" when every resource is its own box, because the parts are few (ADR 0077);
	// empty when the boxes are parts.
	Level string
	// The record of the flowchart a document draws.
	Diagram string
	Layers  []Layer
	Boxes   []Box
	Arrows  []Arrow
}

// LayerOf is the layer of an ID, or nil.
func (a Architecture) LayerOf(id string) *Layer {
	for i := range a.Layers {
		if a.Layers[i].ID == id {
			return &a.Layers[i]
		}
	}
	return nil
}

// BoxOf is the box of an ID, or nil.
func (a Architecture) BoxOf(id string) *Box {
	for i := range a.Boxes {
		if a.Boxes[i].ID == id {
			return &a.Boxes[i]
		}
	}
	return nil
}

var (
	// A drawing of the whole system, by its name, its heading or its file.
	wholeWords = jstext.MustCompile(`構成|アーキテクチャ|全体|architecture|overview|system`, "i")
	// What a group of a drawing is, by its title, in the order they are tried.
	groupRoles = []struct {
		role  string
		words *regexp.Regexp
	}{
		{RoleExternal, jstext.MustCompile(`外部|external|third|partner|saas`, "i")},
		{RoleSupport, jstext.MustCompile(`支え|共通基盤|基盤|運用|監視|セキュリティ|support|shared|platform|operations|security`, "i")},
		{RoleUsers, jstext.MustCompile(`利用者|ユーザ|顧客|会員|クライアント|users?|clients?|customers?|actors?`, "i")},
		{RoleGateway, jstext.MustCompile(`ゲートウェイ|gateway|api\s*管理`, "i")},
		{RoleEdge, jstext.MustCompile(`入口|エッジ|edge|cdn|waf|ingress`, "i")},
		{RoleMessaging, jstext.MustCompile(`メッセージ|キュー|イベント|messaging|queues?|events?|bus`, "i")},
		{RoleData, jstext.MustCompile(`データ|ストレージ|保存|data|storage|stores?|db|database`, "i")},
		{RoleApps, jstext.MustCompile(`アプリ|サービス|処理|バッチ|通知|apps?|applications?|services?|compute|backend|jobs?|notifications?`, "i")},
	}
	// A group that is the system itself, around its parts: a network, a region (ADR 0044). What it
	// holds is neither someone who uses the system nor a system outside.
	systemWords = jstext.MustCompile(`仮想ネットワーク|サブネット|リージョン|リソースグループ|virtual ?network|vnet|vpc|subnet|region|resource ?group`, "i")
	// What a part is by its own words, whatever group it is drawn in (ADR 0044).
	jobWords     = jstext.MustCompile(`バッチ|ジョブ|マイグレーション|(?:^|[^a-z])(?:jobs?|batch|cron|migrations?)(?:$|[^a-z])`, "i")
	edgeWords    = jstext.MustCompile(`(?:^|[^a-z])(?:cdn|waf|front ?door|cloud ?front|akamai|fastly|ddos)(?:$|[^a-z])`, "i")
	gatewayWords = jstext.MustCompile(`api ?管理|(?:^|[^a-z])(?:api ?management|api ?gateway|application ?gateway|apim)(?:$|[^a-z])`, "i")
	// The layer a role of a resource is drawn in.
	layerOfRole = map[string]string{
		"edge": RoleEdge, "gateway": RoleGateway, "app": RoleApps, "job": RoleApps, "messaging": RoleMessaging,
		"database": RoleData, "cache": RoleData, "storage": RoleData,
		"identity": RoleSupport, "secrets": RoleSupport, "monitoring": RoleSupport, "networking": RoleSupport,
	}
	// The role of a resource no prefix names, by the family of its component.
	roleOfFamily = map[string]string{
		"edge": "edge", "compute": "app", "containers": "app", "messaging": "messaging", "database": "database", "storage": "storage",
		"secrets": "secrets", "identity": "identity", "monitoring": "monitoring", "networking": "networking",
	}
	// What an arrow carries, by the role of what it reaches.
	carriedTo = map[string]string{
		"edge": CarriesRequest, "gateway": CarriesRequest, "app": CarriesRequest, "job": CarriesRequest,
		"messaging": CarriesMessage, "database": CarriesData, "cache": CarriesCache, "storage": CarriesFile,
	}
)

func roleOfGroup(title string) string {
	for _, candidate := range groupRoles {
		if candidate.words.MatchString(title) {
			return candidate.role
		}
	}
	return RoleOther
}

func roleRank(role string) int {
	for i, known := range Roles {
		if known == role {
			return i
		}
	}
	return len(Roles)
}

// folded is a name as it is compared: width folded, lower case, without spaces, `_`, `-` and `.`.
func folded(text string) string {
	text = jstext.ToLower(jstext.FoldWidth(text))
	return strings.NewReplacer(" ", "", "_", "", "-", "", ".", "", "　", "").Replace(text)
}

func (b *builder) architecture(architecture components.Architecture) Architecture {
	drawn := b.unmarkedArchitecture(architecture)
	for i, box := range drawn.Boxes {
		drawn.Boxes[i].Contradicted = b.contradicted(box.ID)
	}
	return drawn
}

// contradicted is whether the sources contradict the record a box of one record stands for, or a
// part of it.
func (b *builder) contradicted(boxID string) bool {
	id, ofRecord := strings.CutPrefix(boxID, "box:")
	return ofRecord && b.graph.Entity(id) != nil && b.graph.Contradicted(id)
}

// unmarkedArchitecture is the drawing of the system, before what is contradicted is marked.
func (b *builder) unmarkedArchitecture(architecture components.Architecture) Architecture {
	if drawn, found := b.drawnArchitecture(architecture); found {
		return drawn
	}
	if worked := b.workedOutArchitecture(architecture, false); len(worked.Boxes) > 0 {
		// A system of few parts is drawn by its resources (ADR 0077).
		if mainBoxes(worked) < FewParts && b.resourcesDrawn(architecture) <= MaxResourcesDrawn {
			if resources := b.workedOutArchitecture(architecture, true); len(resources.Boxes) > 0 {
				resources.Level = LevelResources
				return resources
			}
		}
		return worked
	}
	return b.codeArchitecture()
}

// children are the records part of each record.
func (b *builder) children() map[string][]string {
	out := map[string][]string{}
	for i := range b.index.Relationships {
		if edge := &b.index.Relationships[i]; edge.Type == "part_of" {
			out[edge.To] = append(out[edge.To], edge.From)
		}
	}
	return out
}

func (b *builder) firstEvidence(ids ...string) []string {
	var out []string
	for _, id := range ids {
		if entity := b.graph.Entity(id); entity != nil && len(entity.EvidenceIDs) > 0 {
			out = append(out, entity.EvidenceIDs[0])
		}
	}
	return out
}

// componentKeys are the keys of the components, the longest first, with the names of their
// resources.
func componentKeys(architecture components.Architecture) []string {
	seen := map[string]bool{}
	var keys []string
	for _, environment := range architecture.Environments {
		for _, component := range environment.Components {
			if !seen[component.Key] && len(folded(component.Key)) >= 4 {
				seen[component.Key] = true
				keys = append(keys, component.Key)
			}
		}
	}
	sort.SliceStable(keys, func(i, j int) bool { return len(folded(keys[i])) > len(folded(keys[j])) })
	return keys
}

// drawnArchitecture is the flowchart of the whole system a document draws, the one with the
// most boxes, taken as it is drawn.
func (b *builder) drawnArchitecture(architecture components.Architecture) (Architecture, bool) {
	children := b.children()
	type drawing struct {
		entity *core.Entity
		nodes  []string
	}
	var best *drawing
	for i := range b.index.Entities {
		entity := &b.index.Entities[i]
		if entity.Type != domaindocs.DiagramType {
			continue
		}
		path, _ := b.locatorOf(entity)
		if !wholeWords.MatchString(entity.Name + " " + entity.Description + " " + path) {
			continue
		}
		var nodes []string
		var walk func(string)
		walk = func(id string) {
			for _, child := range children[id] {
				if found := b.graph.Entity(child); found != nil {
					switch found.Type {
					case domaindocs.DiagramNodeType, domaindocs.DiagramStoreType:
						nodes = append(nodes, child)
					case domaindocs.DiagramGroupType:
						walk(child)
					}
				}
			}
		}
		walk(entity.ID)
		if len(nodes) >= 3 && (best == nil || len(nodes) > len(best.nodes)) {
			best = &drawing{entity: entity, nodes: nodes}
		}
	}
	if best == nil {
		return Architecture{}, false
	}
	out := Architecture{Source: FromDocument, Diagram: best.entity.ID}
	// The group a box is drawn in, at the top of the drawing.
	topGroup := map[string]string{}
	// The group inside a layer a box is drawn in, and every group around it inside its layer, the
	// outermost first.
	innerGroup := map[string]string{}
	chains := map[string][]string{}
	// The groups that are the system itself (a network, a region).
	system := map[string]bool{}
	for _, id := range children[best.entity.ID] {
		if group := b.graph.Entity(id); group != nil && group.Type == domaindocs.DiagramGroupType {
			// A group named only by its identifier in the drawing (clients, external) has no title:
			// the page says its layer in its own words (ADR 0042).
			title := group.Name
			if identifierOnly.MatchString(title) {
				title = ""
			}
			role := roleOfGroup(group.Name)
			out.Layers = append(out.Layers, Layer{ID: group.ID, Role: role, Title: title})
			system[group.ID] = role == RoleOther && systemWords.MatchString(group.Name)
			var walk func(string, []string)
			walk = func(parent string, around []string) {
				for _, child := range children[parent] {
					topGroup[child] = group.ID
					chains[child] = around
					if len(around) > 0 {
						innerGroup[child] = around[len(around)-1]
					}
					if nested := b.graph.Entity(child); nested != nil && nested.Type == domaindocs.DiagramGroupType {
						walk(child, append(append([]string{}, around...), nested.Name))
					}
				}
			}
			walk(group.ID, nil)
		}
	}
	sort.SliceStable(out.Layers, func(i, j int) bool {
		_, a := b.locatorOf(b.graph.Entity(out.Layers[i].ID))
		_, c := b.locatorOf(b.graph.Entity(out.Layers[j].ID))
		return a < c
	})
	known := true
	for _, layer := range out.Layers {
		known = known && layer.Role != RoleOther
	}
	sort.SliceStable(out.Layers, func(i, j int) bool {
		// Drawn in the order of the roles when every group says what it is; else as the
		// document orders them, what supports the rest last.
		if known {
			return roleRank(out.Layers[i].Role) < roleRank(out.Layers[j].Role)
		}
		return out.Layers[i].Role != RoleSupport && out.Layers[j].Role == RoleSupport
	})
	keys := componentKeys(architecture)
	loose := false
	for _, id := range best.nodes {
		node := b.graph.Entity(id)
		layer := topGroup[id]
		if layer == "" {
			layer, loose = "loose", true
		}
		detail := node.Description
		if detail == node.Name {
			detail = ""
		}
		box := Box{ID: id, Label: node.Name, Detail: detail, Layer: layer, Records: []string{id}, Evidence: b.firstEvidence(id), Group: innerGroup[id], Store: node.Type == domaindocs.DiagramStoreType}
		for _, key := range keys {
			if strings.Contains(folded(node.Name+" "+detail), folded(key)) {
				box.Component = key
				break
			}
		}
		out.Boxes = append(out.Boxes, box)
	}
	if loose {
		out.Layers = append(out.Layers, Layer{ID: "loose", Role: RoleOther})
	}
	placeByWhatItIs(&out, chains, system)
	splitMixed(&out)
	placeByKind(&out)
	outsideByName(&out)
	oneLayerARole(&out)
	// Boxes in the order the document draws them.
	sort.SliceStable(out.Boxes, func(i, j int) bool {
		_, a := b.locatorOf(b.graph.Entity(out.Boxes[i].ID))
		_, c := b.locatorOf(b.graph.Entity(out.Boxes[j].ID))
		return a < c
	})
	inDrawing := map[string]bool{}
	for _, id := range best.nodes {
		inDrawing[id] = true
	}
	for _, linkID := range children[best.entity.ID] {
		link := b.graph.Entity(linkID)
		if link == nil || link.Type != domaindocs.DiagramLinkType {
			continue
		}
		var from, to string
		for _, edge := range b.graph.RelationshipsOf(linkID) {
			if edge.From != linkID {
				continue
			}
			switch edge.Type {
			case domaindocs.DiagramFrom:
				from = edge.To
			case domaindocs.DiagramTo:
				to = edge.To
			}
		}
		if !inDrawing[from] || !inDrawing[to] {
			continue
		}
		label := link.Name
		if label == domaindocs.UnlabelledLink {
			label = ""
		}
		out.Arrows = append(out.Arrows, Arrow{From: from, To: to, Label: label, Records: []string{linkID}, Evidence: b.firstEvidence(linkID)})
	}
	sort.SliceStable(out.Arrows, func(i, j int) bool {
		_, a := b.locatorOf(b.graph.Entity(out.Arrows[i].Records[0]))
		_, c := b.locatorOf(b.graph.Entity(out.Arrows[j].Records[0]))
		return a < c
	})
	sayWhatGoes(&out)
	return out, true
}

// layerFor is the layer of a role: the first the drawing has, or a new one.
func layerFor(out *Architecture, role string) string {
	for _, layer := range out.Layers {
		if layer.Role == role {
			return layer.ID
		}
	}
	out.Layers = append(out.Layers, Layer{ID: role, Role: role})
	return role
}

// placeByWhatItIs puts each box in the layer of what it is, not of the group it is drawn in
// (ADR 0044). First its own words and its shape: a job is an app; a cylinder, storage, a database
// or a cache is data; a queue is messaging. Then the innermost group around it that says a role
// (Data Layer, API Services). In a group that is the system itself (a network, a region), or in no
// group, the words of a way in (a CDN, a gateway); what a group of the system holds is never
// someone who uses it nor a system outside, so the rest of it is an app. A box of a group that
// says it is outside the system, or that it supports the rest, stays there; what nothing places,
// in a group that says neither (Internet), is split by splitMixed. An arrow never decides.
func placeByWhatItIs(out *Architecture, chains map[string][]string, system map[string]bool) {
	for i := range out.Boxes {
		box := &out.Boxes[i]
		role := RoleOther
		if layer := out.LayerOf(box.Layer); layer != nil {
			role = layer.Role
		}
		for _, name := range chains[box.ID] {
			if said := roleOfGroup(name); said != RoleOther {
				role = said
			}
		}
		text := box.Label + " " + box.Detail
		outside := system[box.Layer] || box.Layer == "loose"
		switch kind := kindOf(*box); {
		case role == RoleExternal || role == RoleSupport:
		case jobWords.MatchString(text):
			role = RoleApps
		case box.Store || kind == "storage" || kind == "database" || kind == "cache":
			role = RoleData
		case kind == "queue":
			role = RoleMessaging
		case role != RoleOther:
		case outside && edgeWords.MatchString(text):
			role = RoleEdge
		case outside && gatewayWords.MatchString(text):
			role = RoleGateway
		case box.Layer == "loose" && isUser(*box):
			role = RoleUsers
		case system[box.Layer]:
			role = RoleApps
		}
		if layer := out.LayerOf(box.Layer); role != RoleOther && (layer == nil || layer.Role != role) {
			box.Layer = layerFor(out, role)
		}
	}
	pruneLayers(out)
}

// A first word of a name that names no one in particular.
var genericFirst = jstext.MustCompile(`^(?:api|apis|app|apps|the|cloud|service|services|web|data|mobile|internet|main|backend|frontend|azure|aws|gcp)$`, "i")

// outsideByName puts among the systems outside a store of data a document draws in a group named
// for a system outside, or names for one itself (ADR 0046): a card company's store of card data, in
// a group named for the company's API, is the company's, not the system's. A cache is the system's
// wherever it is drawn. A system outside is known by the first word of its name (Zカード of Zカード 決済
// API), unless that word names no one (API, App, Cloud…).
func outsideByName(out *Architecture) {
	var names []string
	for _, box := range out.Boxes {
		if layer := out.LayerOf(box.Layer); layer != nil && layer.Role == RoleExternal {
			if words := strings.Fields(box.Label); len(words) > 0 && len([]rune(words[0])) >= 2 && !genericFirst.MatchString(words[0]) {
				names = append(names, folded(words[0]))
			}
		}
	}
	for i := range out.Boxes {
		box := &out.Boxes[i]
		if layer := out.LayerOf(box.Layer); layer == nil || layer.Role != RoleData || kindOf(*box) == "cache" {
			continue
		}
		for _, name := range names {
			if strings.HasPrefix(folded(box.Label), name) || strings.HasPrefix(folded(box.Group), name) {
				box.Layer = layerFor(out, RoleExternal)
				break
			}
		}
	}
	pruneLayers(out)
}

// oneLayerARole draws each role once: the boxes of a role in the first layer of it.
func oneLayerARole(out *Architecture) {
	first := map[string]string{}
	for _, layer := range out.Layers {
		if _, seen := first[layer.Role]; !seen && layer.Role != RoleOther {
			first[layer.Role] = layer.ID
		}
	}
	for i := range out.Boxes {
		if layer := out.LayerOf(out.Boxes[i].Layer); layer != nil && layer.Role != RoleOther {
			out.Boxes[i].Layer = first[layer.Role]
		}
	}
	pruneLayers(out)
	// In the order of their roles, the way of a request first, never in the order of the groups of
	// the document (ADR 0045); layers of no role keep theirs among themselves.
	sort.SliceStable(out.Layers, func(i, j int) bool { return roleRank(out.Layers[i].Role) < roleRank(out.Layers[j].Role) })
}

// pruneLayers leaves out a layer with no box.
func pruneLayers(out *Architecture) {
	var kept []Layer
	for _, layer := range out.Layers {
		for _, box := range out.Boxes {
			if box.Layer == layer.ID {
				kept = append(kept, layer)
				break
			}
		}
	}
	out.Layers = kept
}

// Someone who uses the service, or what they use it through (ADR 0041, 0042): a person, a screen,
// an app on a phone, a browser.
var userWords = jstext.MustCompile(`利用者|顧客|会員|投資家|保護者|子ども|こども|お子さま|運営者|管理者|担当者|オペレーター|クライアント|ブラウザ|スマホ|端末|モバイル|アプリ|画面|コンソール|(?:^|[^a-z])(?:users?|clients?|customers?|browsers?|mobile|operators?|consoles?|ios|android|iphone|ipad|web ?app|pc)(?:$|[^a-z])`, "i")

// What runs on the server side, however it is named (User API, Admin Service): never a user.
var serverWords = jstext.MustCompile(`サーバ|サービス|バックエンド|バッチ|ゲートウェイ|(?:^|[^a-z])(?:api|apis|services?|servers?|backend|batch|functions?|lambda|gateway|queue|database|db|worker|job)(?:$|[^a-z])`, "i")

// A group named only by an identifier.
var identifierOnly = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// What a part outside the system or a store is: never someone who uses the system, whatever the
// words of its role say (アプリ内課金, Androidプッシュ通知; ADR 0044).
var notUserKinds = map[string]bool{"store": true, "notification": true, "analytics": true, "storage": true, "database": true, "cache": true, "queue": true}

// isUser says whether a box is someone who uses the service or what they use it through: its
// label says so, or what it says under the label does and nothing says what else it is.
func isUser(box Box) bool {
	if box.Store || serverWords.MatchString(box.Label) {
		return false
	}
	kind := kindOf(box)
	return (userWords.MatchString(box.Label) && !notUserKinds[kind]) || (userWords.MatchString(box.Detail) && kind == "")
}

// placeByKind keeps among those who use the service only what people use (ADR 0042, 0043): any
// other box a document draws there, or in a group that says neither, is in the layer of what it
// is, however it is grouped: a service of the server among the apps; storage, a database or a
// cache among the data; a queue in messaging; a service outside (payment, a store, push
// notifications) among the systems outside.
func placeByKind(out *Architecture) {
	layerOfRole := func(role string) string {
		for _, layer := range out.Layers {
			if layer.Role == role && !strings.HasPrefix(layer.ID, RoleExternal+":") {
				return layer.ID
			}
		}
		for _, layer := range out.Layers {
			if layer.Role == role {
				return layer.ID
			}
		}
		out.Layers = append(out.Layers, Layer{ID: role, Role: role})
		sort.SliceStable(out.Layers, func(i, j int) bool { return roleRank(out.Layers[i].Role) < roleRank(out.Layers[j].Role) })
		return role
	}
	for i := range out.Boxes {
		box := &out.Boxes[i]
		layer := out.LayerOf(box.Layer)
		if layer == nil {
			continue
		}
		mixed := strings.HasPrefix(layer.ID, RoleExternal+":")
		if !(layer.Role == RoleUsers && !isUser(*box)) && !mixed {
			continue
		}
		role := RoleExternal
		switch kind := kindOf(*box); {
		case serverWords.MatchString(box.Label) && kind == "":
			role = RoleApps
		case kind == "storage" || kind == "database" || kind == "cache":
			role = RoleData
		case kind == "queue":
			role = RoleMessaging
		}
		if mixed && role == RoleExternal {
			continue
		}
		box.Layer = layerOfRole(role)
	}
	pruneLayers(out)
}

// splitMixed draws apart what a document draws in one group that says neither (Internet, the
// world outside): each box of it that is someone who uses the service is a user, every other
// one a system outside (ADR 0041).
func splitMixed(out *Architecture) {
	var layers []Layer
	for _, layer := range out.Layers {
		if layer.Role != RoleOther || layer.ID == "loose" {
			layers = append(layers, layer)
			continue
		}
		users, external := 0, 0
		for i := range out.Boxes {
			box := &out.Boxes[i]
			if box.Layer != layer.ID {
				continue
			}
			if isUser(*box) {
				box.Layer = RoleUsers + ":" + layer.ID
				users++
			} else {
				box.Layer = RoleExternal + ":" + layer.ID
				external++
			}
		}
		if users == 0 {
			// Nothing in it uses the service: a group of its own.
			for i := range out.Boxes {
				if out.Boxes[i].Layer == RoleExternal+":"+layer.ID {
					out.Boxes[i].Layer = layer.ID
				}
			}
			layers = append(layers, layer)
			continue
		}
		layers = append(layers, Layer{ID: RoleUsers + ":" + layer.ID, Role: RoleUsers})
		if external > 0 {
			layers = append(layers, Layer{ID: RoleExternal + ":" + layer.ID, Role: RoleExternal})
		}
	}
	sort.SliceStable(layers, func(i, j int) bool {
		if layers[i].Role == RoleOther || layers[j].Role == RoleOther {
			return false
		}
		return roleRank(layers[i].Role) < roleRank(layers[j].Role)
	})
	out.Layers = layers
}

// carriesBetween is what goes along an arrow a document drew without words, by the layers it
// joins (ADR 0041): an inference, drawn as one.
func carriesBetween(from, to string) string {
	switch {
	case from == RoleUsers && (to == RoleEdge || to == RoleGateway || to == RoleApps):
		return CarriesHTTPS
	case from == RoleExternal && (to == RoleApps || to == RoleGateway || to == RoleEdge):
		return CarriesWebhook
	case to == RoleMessaging || from == RoleMessaging:
		return CarriesMessage
	case to == RoleData || from == RoleData:
		return CarriesData
	}
	return CarriesRequest
}

// sayWhatGoes gives an arrow without words what goes along it, by the layers it joins.
func sayWhatGoes(out *Architecture) {
	roleOf := map[string]string{}
	for _, box := range out.Boxes {
		if layer := out.LayerOf(box.Layer); layer != nil {
			roleOf[box.ID] = layer.Role
		}
	}
	for i := range out.Arrows {
		if out.Arrows[i].Label == "" && out.Arrows[i].Carries == "" {
			out.Arrows[i].Carries = carriesBetween(roleOf[out.Arrows[i].From], roleOf[out.Arrows[i].To])
		}
	}
}

// roleOf is the role of a resource: by the longest prefix of its type, else by the family of its
// component. The second result is false for a resource that is not drawn.
func (b *builder) roleOf(entity *core.Entity, family string) string {
	resourceType := ""
	if b.options.ResourceTypeOf != nil {
		resourceType = b.options.ResourceTypeOf(entity)
	}
	best, role := -1, ""
	for prefix, candidate := range b.options.Roles {
		if strings.HasPrefix(resourceType, prefix) && len(prefix) > best {
			best, role = len(prefix), candidate
		}
	}
	if best >= 0 {
		return role
	}
	return roleOfFamily[family]
}

// shortName is the name of a resource without its type: `api` of `azurerm_container_app.api`.
func shortName(name string) string {
	return name[strings.LastIndexByte(name, '.')+1:]
}

// workedOutArchitecture is the drawing worked out from the components of the largest
// environment and from the sequence diagrams.
func (b *builder) workedOutArchitecture(architecture components.Architecture, byResource bool) Architecture {
	environment := largestEnvironment(architecture)
	out := Architecture{Source: FromRecords}
	boxOf := map[string]string{}
	add := func(box Box) {
		if out.BoxOf(box.ID) == nil {
			out.Boxes = append(out.Boxes, box)
		}
	}
	split := map[string]bool{}
	if environment != nil {
		for _, component := range environment.Components {
			var main string
			primary := map[string][]string{}
			var order []string
			var aside []string
			for _, id := range component.Resources {
				entity := b.graph.Entity(id)
				if entity == nil {
					continue
				}
				role := b.roleOf(entity, component.Family)
				switch layer := layerOfRole[role]; {
				case role == "":
				case byResource:
					boxID := "box:" + id
					add(Box{ID: boxID, Label: entity.Name, Detail: component.Key, Layer: layer, Records: []string{id}, Evidence: b.firstEvidence(id), Component: component.Key})
					boxOf[id] = boxID
				case role == "app" || role == "job":
					boxID := "box:" + id
					add(Box{ID: boxID, Label: shortName(entity.Name), Detail: component.Key, Layer: RoleApps, Records: []string{id}, Evidence: b.firstEvidence(id), Component: component.Key})
					boxOf[id] = boxID
					split[component.Key] = true
				case layer == RoleSupport:
					aside = append(aside, id)
				default:
					if _, known := primary[role]; !known {
						order = append(order, role)
					}
					primary[role] = append(primary[role], id)
				}
			}
			instances := make([]string, len(component.Instances))
			for i, instance := range component.Instances {
				instances[i] = instance.ID
			}
			for _, role := range order {
				boxID := "box:" + component.Key + ":" + role
				if main == "" {
					main = boxID
				}
				records := append(append([]string{}, instances...), primary[role]...)
				add(Box{ID: boxID, Label: component.Key, Detail: "", Layer: layerOfRole[role], Records: records, Evidence: b.firstEvidence(records...), Component: component.Key})
				for _, id := range primary[role] {
					boxOf[id] = boxID
				}
			}
			if main == "" && len(aside) > 0 && !split[component.Key] {
				main = "box:" + component.Key + ":support"
				records := append(append([]string{}, instances...), aside...)
				add(Box{ID: main, Label: component.Key, Layer: RoleSupport, Records: records, Evidence: b.firstEvidence(records...), Component: component.Key})
			}
			for _, id := range aside {
				if main != "" {
					boxOf[id] = main
				}
			}
		}
	}
	b.usesOf(&out, boxOf)
	if byResource {
		b.relationsOf(&out, boxOf)
	}
	b.sequencesInto(&out, architecture)
	present := map[string]bool{}
	for _, box := range out.Boxes {
		present[box.Layer] = true
	}
	for _, role := range Roles {
		if present[role] {
			out.Layers = append(out.Layers, Layer{ID: role, Role: role})
		}
	}
	if len(out.Boxes) == 0 {
		return Architecture{}
	}
	return out
}

// A drawing worked out from the records with fewer boxes than this, apart from those that
// support the others, is drawn by resource instead, when the resources are few (ADR 0077).
const (
	FewParts          = 4
	MaxResourcesDrawn = 12
	LevelResources    = "resources"
)

// largestEnvironment is the environment of the most components, which a drawing is worked out
// from; nil when there is none.
func largestEnvironment(architecture components.Architecture) *components.Environment {
	var environment *components.Environment
	for i := range architecture.Environments {
		if candidate := &architecture.Environments[i]; environment == nil || len(candidate.Components) > len(environment.Components) {
			environment = candidate
		}
	}
	return environment
}

// resourcesDrawn is how many resources of that environment a drawing by resource would draw.
func (b *builder) resourcesDrawn(architecture components.Architecture) int {
	environment := largestEnvironment(architecture)
	if environment == nil {
		return 0
	}
	n := 0
	for _, component := range environment.Components {
		for _, id := range component.Resources {
			if entity := b.graph.Entity(id); entity != nil && b.roleOf(entity, component.Family) != "" {
				n++
			}
		}
	}
	return n
}

// usesOf adds an arrow wherever a resource of one box uses what another box holds: through its
// settings, the variables they name, the arguments of the calls that set them and the outputs
// those name, as the records connect them. What supports the rest gets no arrow.
func (b *builder) usesOf(out *Architecture, boxOf map[string]string) {
	children := b.children()
	type pair struct{ from, to string }
	seen := map[pair]bool{}
	var starts []string
	for id := range boxOf {
		starts = append(starts, id)
	}
	sort.Strings(starts)
	for _, start := range starts {
		from := out.BoxOf(boxOf[start])
		if from == nil || from.Layer == RoleSupport {
			continue
		}
		// The resource and its settings, and from them what they name, a few steps at most.
		frontier := []string{start}
		var walk func(string)
		walk = func(id string) {
			for _, child := range children[id] {
				if entity := b.graph.Entity(child); entity != nil && entity.Type == "configuration" {
					frontier = append(frontier, child)
					walk(child)
				}
			}
		}
		walk(start)
		visited := map[string]bool{}
		for depth := 0; depth < 6 && len(frontier) > 0; depth++ {
			var next []string
			for _, id := range frontier {
				if visited[id] {
					continue
				}
				visited[id] = true
				for _, edge := range b.graph.RelationshipsOf(id) {
					if edge.From != id || (edge.Type != "references" && edge.Type != "depends_on") {
						continue
					}
					if boxID, found := boxOf[edge.To]; found {
						to := out.BoxOf(boxID)
						if to == nil || boxID == from.ID || to.Layer == RoleSupport || seen[pair{from.ID, boxID}] {
							continue
						}
						seen[pair{from.ID, boxID}] = true
						role := ""
						if entity := b.graph.Entity(edge.To); entity != nil {
							role = b.roleOf(entity, "")
						}
						carries := carriedTo[role]
						if carries == "" {
							carries = CarriesRequest
						}
						out.Arrows = append(out.Arrows, Arrow{From: from.ID, To: boxID, Carries: carries, Records: []string{start, edge.To}, Evidence: append([]string{}, edge.EvidenceIDs...)})
						continue
					}
					if target := b.graph.Entity(edge.To); target != nil && target.Type == "configuration" {
						next = append(next, edge.To)
					}
				}
			}
			frontier = next
		}
	}
	sort.SliceStable(out.Arrows, func(i, j int) bool {
		if out.Arrows[i].From != out.Arrows[j].From {
			return jstext.Less(out.Arrows[i].From, out.Arrows[j].From)
		}
		return jstext.Less(out.Arrows[i].To, out.Arrows[j].To)
	})
}

// relationsOf adds to a drawing by resource every relationship recorded between two of its
// resources, those that support the rest included (ADR 0079): one arrow for each pair of boxes,
// whichever way the relationships go, to the arrow between the two when there is one. The arrow
// goes the way of the dependency, from what depends on or refers to the other to what it names,
// and both ways only when each depends on the other; with no dependency between them, the way of
// the first relationship (ADR 0091). An arrow whose relationships are all inferences is drawn as
// one. What a box is made of (`part_of`) is not a line.
func (b *builder) relationsOf(out *Architecture, boxOf map[string]string) {
	folds := b.foldRules(out, boxOf)
	var edges []*core.Relationship
	for id := range boxOf {
		for _, edge := range b.graph.RelationshipsOf(id) {
			if edge.From == id && edge.Type != "part_of" && boxOf[edge.To] != "" && boxOf[edge.To] != boxOf[id] {
				edges = append(edges, edge)
			}
		}
	}
	sort.SliceStable(edges, func(i, j int) bool { return jstext.Less(edges[i].ID, edges[j].ID) })
	dependency := func(kind string) bool { return kind == "depends_on" || kind == "references" }
	// A rule that lets in what it names is drawn the way the traffic goes: from what it lets in
	// (ADR 0119).
	ends := func(edge *core.Relationship) (string, string) {
		if LetsIn(edge.Type) {
			return boxOf[edge.To], boxOf[edge.From]
		}
		return boxOf[edge.From], boxOf[edge.To]
	}
	// The way of each pair, by the first dependency between its boxes, else its first relationship.
	type pair struct{ from, to string }
	way := map[pair]pair{}
	both := map[pair]bool{}
	for _, edge := range edges {
		from, to := ends(edge)
		key := pair{from, to}
		if jstext.Less(to, from) {
			key = pair{to, from}
		}
		known, found := way[key]
		switch {
		case !found:
			way[key] = pair{from, to}
		case dependency(edge.Type) && known != (pair{from, to}):
			if b.dependsBetween(edges, boxOf, known) {
				both[key] = true
			} else {
				way[key] = pair{from, to}
			}
		}
	}
	// The words of an arrow say its dependencies first, then the rest, each in the order of IDs.
	sort.SliceStable(edges, func(i, j int) bool { return dependency(edges[i].Type) && !dependency(edges[j].Type) })
	inferred := map[int]bool{}
	for _, edge := range edges {
		from, to := ends(edge)
		key := pair{from, to}
		if jstext.Less(to, from) {
			key = pair{to, from}
		}
		oriented := way[key]
		at := -1
		for i := range out.Arrows {
			arrow := out.Arrows[i]
			if arrow.Label == "" && ((arrow.From == from && arrow.To == to) || (arrow.From == to && arrow.To == from)) {
				at = i
				break
			}
		}
		if at < 0 {
			out.Arrows = append(out.Arrows, Arrow{From: oriented.from, To: oriented.to, Records: []string{edge.From, edge.To}})
			at = len(out.Arrows) - 1
			inferred[at] = true
		}
		arrow := &out.Arrows[at]
		if len(arrow.Relations) == 0 && arrow.Carries == "" {
			arrow.From, arrow.To = oriented.from, oriented.to
		}
		arrow.Both = arrow.Both || both[key]
		arrow.Relations = appendNew(arrow.Relations, edge.Type)
		arrow.Records = appendNew(arrow.Records, edge.From, edge.To)
		arrow.Evidence = appendNew(arrow.Evidence, edge.EvidenceIDs...)
		if LetsIn(edge.Type) {
			protocols, ports := components.Through(b.graph, edge.From)
			arrow.Ports = appendNew(arrow.Ports, ports...)
			arrow.Protocols = appendNew(arrow.Protocols, protocols...)
		}
		if edge.Status == core.ConfirmedFact || edge.Status == core.ConfirmedDecision {
			inferred[at] = false
		}
	}
	for at, all := range inferred {
		out.Arrows[at].Inferred = all
	}
	out.Arrows = append(out.Arrows, folds...)
	sort.SliceStable(out.Arrows, func(i, j int) bool {
		if out.Arrows[i].From != out.Arrows[j].From {
			return jstext.Less(out.Arrows[i].From, out.Arrows[j].From)
		}
		return jstext.Less(out.Arrows[i].To, out.Arrows[j].To)
	})
}

// LetsIn says whether a type of relationship is a rule that lets in what it names, in any
// vocabulary (`aws:allows`): its record goes from the rule to what it lets in (ADR 0119).
func LetsIn(kind string) bool { return components.LetsIn(kind) }

// foldRules takes out of a drawing by resource the boxes of the rules it says on a line instead
// (ADR 0125), and returns those lines: one from each box a rule lets in to each it is attached
// to, the way the traffic goes, resting on the records of the rule and of its relationships.
func (b *builder) foldRules(out *Architecture, boxOf map[string]string) []Arrow {
	var arrows []Arrow
	removed := map[string]bool{}
	for _, box := range out.Boxes {
		if len(box.Records) != 1 || boxOf[box.Records[0]] != box.ID {
			continue
		}
		rule := box.Records[0]
		fold := components.FoldOf(b.graph, rule, func(id string) bool { return boxOf[id] != "" && boxOf[id] != box.ID })
		if fold == nil {
			continue
		}
		var evidence []string
		for _, edge := range fold.Relationships {
			evidence = appendNew(evidence, edge.EvidenceIDs...)
		}
		name := rule
		if entity := b.graph.Entity(rule); entity != nil {
			name = entity.Name
		}
		for _, letIn := range fold.LetsIn {
			for _, attached := range fold.Attached {
				relations := []string{}
				for _, edge := range fold.Relationships {
					if LetsIn(edge.Type) && edge.To == letIn {
						relations = appendNew(relations, edge.Type)
					}
				}
				arrows = append(arrows, Arrow{From: boxOf[letIn], To: boxOf[attached], Relations: relations, Records: []string{letIn, rule, attached},
					Evidence: evidence, Inferred: fold.Inferred, Ports: fold.Ports, Protocols: fold.Protocols, Rule: rule, RuleName: name})
			}
		}
		removed[box.ID] = true
		delete(boxOf, rule)
	}
	if len(removed) > 0 {
		out.Boxes = slices.DeleteFunc(out.Boxes, func(box Box) bool { return removed[box.ID] })
		out.Arrows = slices.DeleteFunc(out.Arrows, func(arrow Arrow) bool { return removed[arrow.From] || removed[arrow.To] })
	}
	return arrows
}

// dependsBetween says whether a dependency goes from the first box of a pair to the second.
func (b *builder) dependsBetween(edges []*core.Relationship, boxOf map[string]string, way struct{ from, to string }) bool {
	for _, edge := range edges {
		if (edge.Type == "depends_on" || edge.Type == "references") && boxOf[edge.From] == way.from && boxOf[edge.To] == way.to {
			return true
		}
	}
	return false
}

// sequencesInto adds the participants of the sequence diagrams and their messages: a
// participant that names a component is its box (or a box of its own when the component is
// several apps); one before the first part of the system the sequence reaches is a user, one
// after it a system outside.
func (b *builder) sequencesInto(out *Architecture, architecture components.Architecture) {
	keys := componentKeys(architecture)
	boxOfName := func(name string) (string, string) {
		for _, box := range out.Boxes {
			if box.Layer == RoleApps && folded(box.Label) == folded(name) {
				return box.ID, ""
			}
		}
		for _, key := range keys {
			if !strings.Contains(folded(name), folded(key)) {
				continue
			}
			var owned []string
			for _, box := range out.Boxes {
				if box.Component == key {
					owned = append(owned, box.ID)
				}
			}
			if len(owned) == 1 {
				return owned[0], key
			}
			return "", key
		}
		return "", ""
	}
	type pair struct{ from, to, label string }
	seen := map[pair]bool{}
	for _, flow := range b.flows() {
		diagram := b.flowDiagram(flow, "")
		if diagram.Kind != "sequence" || flow.of != ofService {
			continue
		}
		boxes := make([]string, len(diagram.Participants))
		// The participants met before the first part of the system the sequence reaches use it.
		users := map[int]bool{}
		for _, step := range diagram.Steps {
			fromID, fromKey := boxOfName(diagram.Participants[step.From])
			toID, toKey := boxOfName(diagram.Participants[step.To])
			if fromID != "" || fromKey != "" {
				break
			}
			users[step.From] = true
			if toID != "" || toKey != "" {
				break
			}
			users[step.To] = true
		}
		for _, step := range diagram.Steps {
			for _, at := range []int{step.From, step.To} {
				if boxes[at] != "" {
					continue
				}
				name := diagram.Participants[at]
				boxID, key := boxOfName(name)
				if boxID != "" {
					boxes[at] = boxID
					continue
				}
				boxes[at] = "box:participant:" + folded(name)
				if out.BoxOf(boxes[at]) != nil {
					continue
				}
				layer := RoleExternal
				switch {
				case key != "":
					layer = RoleApps
				case users[at]:
					layer = RoleUsers
				}
				out.Boxes = append(out.Boxes, Box{ID: boxes[at], Label: name, Layer: layer, Records: []string{flow.entity.ID}, Evidence: []string{step.EvidenceID}, Component: key})
			}
			key := pair{boxes[step.From], boxes[step.To], step.Text}
			if boxes[step.From] == boxes[step.To] || seen[key] {
				continue
			}
			seen[key] = true
			records := []string{}
			for _, s := range flow.steps {
				if len(s.EvidenceIDs) > 0 && s.EvidenceIDs[0] == step.EvidenceID {
					records = append(records, s.ID)
				}
			}
			out.Arrows = append(out.Arrows, Arrow{From: boxes[step.From], To: boxes[step.To], Label: step.Text, Records: records, Evidence: []string{step.EvidenceID}})
		}
	}
}

// JSON is the drawing as the data document of the explorer holds it.
func (a Architecture) JSON() jsonx.Object {
	layers := make([]any, len(a.Layers))
	for i, layer := range a.Layers {
		object := jsonx.Object{{Key: "id", Value: layer.ID}, {Key: "role", Value: layer.Role}}
		if layer.Title != "" {
			object = append(object, jsonx.Member{Key: "title", Value: layer.Title})
		}
		if layer.Named != "" {
			object = append(object, jsonx.Member{Key: "named", Value: layer.Named})
		}
		layers[i] = object
	}
	boxes := make([]any, len(a.Boxes))
	for i, box := range a.Boxes {
		object := jsonx.Object{{Key: "id", Value: box.ID}, {Key: "label", Value: box.Label}}
		if box.Detail != "" {
			object = append(object, jsonx.Member{Key: "detail", Value: box.Detail})
		}
		object = append(object, jsonx.Member{Key: "layer", Value: box.Layer}, jsonx.Member{Key: "records", Value: strings_(box.Records)}, jsonx.Member{Key: "evidence", Value: strings_(box.Evidence)})
		if box.Component != "" {
			object = append(object, jsonx.Member{Key: "component", Value: box.Component})
		}
		if box.Members > 1 {
			object = append(object, jsonx.Member{Key: "members", Value: box.Members})
		}
		if box.Kind != "" {
			object = append(object, jsonx.Member{Key: "kind", Value: box.Kind})
		}
		if len(box.Kinds) > 0 {
			object = append(object, jsonx.Member{Key: "kinds", Value: strings_(box.Kinds)})
		}
		if box.Role != "" {
			object = append(object, jsonx.Member{Key: "role", Value: box.Role})
		}
		if box.Contradicted {
			object = append(object, jsonx.Member{Key: "contradicted", Value: true})
		}
		boxes[i] = object
	}
	arrows := make([]any, len(a.Arrows))
	for i, arrow := range a.Arrows {
		object := jsonx.Object{{Key: "from", Value: arrow.From}, {Key: "to", Value: arrow.To}}
		if arrow.Label != "" {
			object = append(object, jsonx.Member{Key: "label", Value: arrow.Label})
		}
		if arrow.Carries != "" {
			object = append(object, jsonx.Member{Key: "carries", Value: arrow.Carries})
		}
		if len(arrow.Relations) > 0 {
			object = append(object, jsonx.Member{Key: "relations", Value: strings_(arrow.Relations)})
		}
		if arrow.Both {
			object = append(object, jsonx.Member{Key: "both", Value: true})
		}
		if arrow.Inferred {
			object = append(object, jsonx.Member{Key: "inferred", Value: true})
		}
		if len(arrow.Ports) > 0 {
			object = append(object, jsonx.Member{Key: "ports", Value: strings_(arrow.Ports)})
		}
		if len(arrow.Protocols) > 0 {
			object = append(object, jsonx.Member{Key: "protocols", Value: strings_(arrow.Protocols)})
		}
		if arrow.Rule != "" {
			object = append(object, jsonx.Member{Key: "rule", Value: arrow.Rule})
		}
		object = append(object, jsonx.Member{Key: "records", Value: strings_(arrow.Records)}, jsonx.Member{Key: "evidence", Value: strings_(arrow.Evidence)})
		arrows[i] = object
	}
	out := jsonx.Object{{Key: "source", Value: a.Source}}
	if a.Level != "" {
		out = append(out, jsonx.Member{Key: "level", Value: a.Level})
	}
	if a.Diagram != "" {
		out = append(out, jsonx.Member{Key: "diagram", Value: a.Diagram})
	}
	return append(out, jsonx.Member{Key: "layers", Value: layers}, jsonx.Member{Key: "boxes", Value: boxes}, jsonx.Member{Key: "arrows", Value: arrows})
}

// isOperations says whether a role is of what runs the system rather than of the way of a request:
// what supports the rest, and a layer that says no role (analytics, DevOps; ADR 0045).
func isOperations(role string) bool {
	return role == RoleSupport || role == RoleOther
}

// SystemID stands for the system in the drawing of its context (ADR 0045).
const SystemID = "system"

// MaxContextOutside is how many systems outside the context draws one by one, at most; more are
// drawn by kind.
const MaxContextOutside = 16

// shortWords are the words of an arrow cut to what a line of the C4 drawings says: the first of
// what it says, two words at most (ADR 0045).
func shortWords(label string) string {
	first, _, _ := strings.Cut(label, " / ")
	words := strings.Fields(first)
	if len(words) > 2 {
		words = words[:2]
	}
	return strings.Join(words, " ")
}

// Containers is the drawing of the containers (C4 level 2, ADR 0045): the drawing a reader is
// shown without the parts of operations, which it returns apart, and one arrow for each pair of
// boxes it joins, either way, with the words of the first that says some, cut to two words.
func Containers(shown Architecture) (Architecture, Architecture) {
	containers := Architecture{Source: shown.Source, Level: shown.Level, Diagram: shown.Diagram}
	operations := Architecture{Source: shown.Source, Diagram: shown.Diagram}
	apart := map[string]bool{}
	for _, layer := range shown.Layers {
		// A drawing by resource draws every resource, those that support the rest too (ADR 0077).
		if isOperations(layer.Role) && shown.Level != LevelResources {
			operations.Layers = append(operations.Layers, layer)
			apart[layer.ID] = true
		} else {
			containers.Layers = append(containers.Layers, layer)
		}
	}
	inOperations := map[string]bool{}
	for _, box := range shown.Boxes {
		if apart[box.Layer] {
			operations.Boxes = append(operations.Boxes, box)
			inOperations[box.ID] = true
		} else {
			containers.Boxes = append(containers.Boxes, box)
		}
	}
	containers.Arrows = joined(shown.Arrows, func(arrow Arrow) bool { return !inOperations[arrow.From] && !inOperations[arrow.To] })
	return containers, operations
}

// joined is one arrow for each pair of ends, either way, of the arrows kept: the first, with the
// words of the first that says some, cut to two words, and the records of them all.
func joined(arrows []Arrow, keep func(Arrow) bool) []Arrow {
	var out []Arrow
	at := map[string]int{}
	for _, arrow := range arrows {
		if !keep(arrow) {
			continue
		}
		n, found := at[arrow.From+"\n"+arrow.To]
		if back, reverse := at[arrow.To+"\n"+arrow.From]; reverse {
			n, found = back, true
			out[n].Both = true
		}
		if !found {
			arrow.Label = shortWords(arrow.Label)
			arrow.Records = append([]string{}, arrow.Records...)
			arrow.Evidence = append([]string{}, arrow.Evidence...)
			arrow.Relations = append([]string(nil), arrow.Relations...)
			at[arrow.From+"\n"+arrow.To] = len(out)
			out = append(out, arrow)
			continue
		}
		if out[n].Label == "" && arrow.Label != "" {
			out[n].Label = shortWords(arrow.Label)
		}
		if out[n].Carries == "" {
			out[n].Carries = arrow.Carries
		}
		if len(arrow.Relations) == 0 {
			out[n].Records = append(out[n].Records, arrow.Records...)
			if len(out[n].Evidence) < 6 {
				out[n].Evidence = append(out[n].Evidence, arrow.Evidence...)
			}
			continue
		}
		// The relationships of a drawing by resource, either way, each once (ADR 0079).
		out[n].Relations = appendNew(out[n].Relations, arrow.Relations...)
		out[n].Records = appendNew(out[n].Records, arrow.Records...)
		out[n].Evidence = appendNew(out[n].Evidence, arrow.Evidence...)
	}
	return out
}

// appendNew is a list with the values it does not hold yet, in their order.
func appendNew(list []string, values ...string) []string {
	for _, value := range values {
		if !slices.Contains(list, value) {
			list = append(list, value)
		}
	}
	return list
}

// ContextOf is the system among those who use it and the systems outside (C4 level 1, ADR 0045):
// each of them a box (the systems outside as the drawing draws them, or by kind as the drawing a
// reader is shown has them when they are more than MaxContextOutside), and one line for each, to or
// from the system, from the arrows the drawing draws between it and a part of the system. A system
// outside that no part of the system reaches is joined to those who use the system that reach it;
// no line is drawn that the drawing does not draw. Empty when nobody uses the system and nothing
// outside is drawn.
func ContextOf(drawn, shown Architecture) Architecture {
	base := drawn
	outside := 0
	for _, box := range drawn.Boxes {
		if layer := drawn.LayerOf(box.Layer); layer != nil && layer.Role == RoleExternal {
			outside++
		}
	}
	if outside > MaxContextOutside {
		base = shown
	}
	out := Architecture{Source: base.Source, Diagram: base.Diagram}
	roleOf := map[string]string{}
	for _, box := range base.Boxes {
		if layer := base.LayerOf(box.Layer); layer != nil {
			roleOf[box.ID] = layer.Role
		}
	}
	for _, role := range []string{RoleUsers, RoleExternal} {
		for _, box := range base.Boxes {
			if roleOf[box.ID] == role {
				box.Layer = role
				out.Boxes = append(out.Boxes, box)
			}
		}
		for _, box := range out.Boxes {
			if box.Layer == role {
				out.Layers = append(out.Layers, Layer{ID: role, Role: role})
				break
			}
		}
	}
	if len(out.Boxes) == 0 {
		return Architecture{}
	}
	inSystem := func(id string) bool { return roleOf[id] != RoleUsers && roleOf[id] != RoleExternal && roleOf[id] != "" }
	reaches := map[string]bool{}
	var lines []Arrow
	for _, arrow := range base.Arrows {
		switch from, to := arrow.From, arrow.To; {
		case !inSystem(from) && inSystem(to):
			arrow.To = SystemID
			reaches[from] = true
		case inSystem(from) && !inSystem(to):
			arrow.From = SystemID
			reaches[to] = true
		default:
			continue
		}
		lines = append(lines, arrow)
	}
	for _, arrow := range base.Arrows {
		from, to := roleOf[arrow.From], roleOf[arrow.To]
		if (from == RoleUsers && to == RoleExternal && !reaches[arrow.To]) || (from == RoleExternal && to == RoleUsers && !reaches[arrow.From]) {
			lines = append(lines, arrow)
		}
	}
	out.Arrows = joined(lines, func(Arrow) bool { return true })
	return out
}

// MaxMainBoxes is how many boxes a reader is shown, at most, outside the supporting parts.
const MaxMainBoxes = 15

var (
	// What tells boxes of one kind apart, after their shared name: a word after a space, or
	// what stands in parentheses.
	distinguished = regexp.MustCompile(`^(.+?)\s*(?:[（(]([^）)]+)[）)]|\s+(\S+))$`)
)

// stemOf is the shared name of a box of a kind and what tells it apart, or the label and nothing.
func stemOf(label string) (string, string) {
	if found := distinguished.FindStringSubmatch(label); found != nil && strings.TrimSpace(found[1]) != "" {
		return strings.TrimSpace(found[1]), found[2] + found[3]
	}
	return label, ""
}

func mainBoxes(architecture Architecture) int {
	n := 0
	for _, box := range architecture.Boxes {
		if layer := architecture.LayerOf(box.Layer); layer == nil || !isOperations(layer.Role) {
			n++
		}
	}
	return n
}

// withKinds gives each part outside the system that stands by its own name the kind it is, when
// the words of a kind say one (ADR 0043).
func withKinds(architecture Architecture) Architecture {
	out := architecture
	out.Boxes = append([]Box{}, architecture.Boxes...)
	for i, box := range out.Boxes {
		layer := out.LayerOf(box.Layer)
		if layer == nil || layer.Role != RoleExternal || box.Kind != "" || len(box.Kinds) > 0 {
			continue
		}
		if kind := kindOf(box); kind != "" {
			out.Boxes[i].Kinds = []string{kind}
		}
	}
	return out
}

// Grouped is the drawing a reader is shown (ADR 0040): with more than MaxMainBoxes boxes outside
// the supporting parts, the boxes a document draws in a group of their own inside a layer are one
// box, then the boxes of one layer that share a name before what tells them apart, then those of
// one layer under one name under the label, then the boxes of the largest layer; each such box
// says how many it stands for. One arrow goes for each pair of boxes the drawing connects, none
// within a box. The second result is false when nothing was grouped.
func Grouped(architecture Architecture) (Architecture, bool) {
	if mainBoxes(architecture) <= MaxMainBoxes {
		return architecture, false
	}
	out := architecture
	out.Boxes = append([]Box{}, architecture.Boxes...)
	into := map[string]string{}
	// The parts of the drawing a merged box stands for, by its ID (ADR 0045).
	partsOf := map[string][]string{}
	// What may be grouped: what a document groups inside a layer, anywhere but among those who
	// use the service; by kind, name or layer, only the stores, the systems outside and messaging,
	// whose parts are many of one kind (ADR 0042).
	byKindOrName := func(box Box) bool {
		layer := out.LayerOf(box.Layer)
		return layer != nil && (layer.Role == RoleData || layer.Role == RoleExternal || layer.Role == RoleMessaging)
	}
	merge := func(keyOf func(Box) (string, string, string, string)) {
		type cluster struct {
			key, label, kind string
			members          []int
			names            []string
		}
		var clusters []*cluster
		byKey := map[string]*cluster{}
		for i, box := range out.Boxes {
			if layer := out.LayerOf(box.Layer); layer == nil || isOperations(layer.Role) || layer.Role == RoleUsers {
				continue
			}
			key, label, kind, name := keyOf(box)
			if key == "" {
				continue
			}
			key = box.Layer + "\n" + key
			found := byKey[key]
			if found == nil {
				found = &cluster{key: key, label: label, kind: kind}
				byKey[key] = found
				clusters = append(clusters, found)
			}
			found.members = append(found.members, i)
			found.names = append(found.names, name)
		}
		taken := map[int]string{}
		var added []Box
		for _, found := range clusters {
			if len(found.members) < 2 {
				continue
			}
			first := out.Boxes[found.members[0]]
			merged := Box{ID: "group:" + found.key, Label: found.label, Kind: found.kind, Layer: first.Layer, Component: first.Component}
			for _, at := range found.members {
				box := out.Boxes[at]
				merged.Records = append(merged.Records, box.Records...)
				if len(merged.Evidence) < 6 {
					merged.Evidence = append(merged.Evidence, box.Evidence...)
				}
				if box.Component != merged.Component {
					merged.Component = ""
				}
				members := box.Members
				if members == 0 {
					members = 1
				}
				merged.Members += members
				taken[at] = merged.ID
				if parts, found := partsOf[box.ID]; found {
					partsOf[merged.ID] = append(partsOf[merged.ID], parts...)
				} else {
					partsOf[merged.ID] = append(partsOf[merged.ID], box.Label)
				}
			}
			// What it holds: the parts of the drawing, never the groups they were drawn in.
			names := partsOf[merged.ID]
			if len(names) > 3 {
				names = append(append([]string{}, names[:3]...), "…")
			}
			merged.Detail = strings.Join(names, ", ")
			added = append(added, merged)
		}
		if len(added) == 0 {
			return
		}
		var kept []Box
		placed := map[string]bool{}
		for i, box := range out.Boxes {
			if id, merged := taken[i]; merged {
				into[box.ID] = id
				if !placed[id] {
					placed[id] = true
					for _, candidate := range added {
						if candidate.ID == id {
							kept = append(kept, candidate)
						}
					}
				}
				continue
			}
			kept = append(kept, box)
		}
		out.Boxes = kept
	}
	// A group a document draws inside a layer, by its name.
	merge(func(box Box) (string, string, string, string) {
		if box.Group == "" || identifierOnly.MatchString(box.Group) {
			return "", "", "", ""
		}
		// The data and the systems outside by kind, never by a group a document draws them in: a
		// cache in a group named for an API outside is not that API (ADR 0045).
		if layer := out.LayerOf(box.Layer); layer != nil && (layer.Role == RoleData || layer.Role == RoleExternal) {
			return "", "", "", ""
		}
		return "group:" + box.Group, box.Group, "", box.Label
	})
	// Boxes of one kind, by the kind (ストレージ, 決済・カードの外部サービス...).
	if mainBoxes(out) > MaxMainBoxes {
		merge(func(box Box) (string, string, string, string) {
			kind := kindOf(box)
			if kind == "" || box.Members > 0 || !byKindOrName(box) {
				return "", "", "", ""
			}
			return "kind:" + kind, "", kind, box.Label
		})
	}
	// A shared name before what tells boxes apart.
	if mainBoxes(out) > MaxMainBoxes {
		merge(func(box Box) (string, string, string, string) {
			stem, apart := stemOf(box.Label)
			if apart == "" || box.Members > 0 || !byKindOrName(box) {
				return "", "", "", ""
			}
			return "stem:" + stem, stem, "", apart
		})
	}
	// One name under the label.
	if mainBoxes(out) > MaxMainBoxes {
		merge(func(box Box) (string, string, string, string) {
			if box.Detail == "" || box.Members > 0 || !byKindOrName(box) {
				return "", "", "", ""
			}
			return "detail:" + box.Detail, box.Detail, "", box.Label
		})
	}
	// A layer is never merged whole: a box of 「外部システム (10)」 or 「データ (14)」 says nothing of
	// what it holds (ADR 0047). Past MaxMainBoxes the drawing shows more.
	// Arrows between what a reader is shown, one for each pair.
	resolve := func(id string) string {
		for {
			next, merged := into[id]
			if !merged {
				return id
			}
			id = next
		}
	}
	type pair struct{ from, to string }
	at := map[pair]int{}
	out.Arrows = nil
	for _, arrow := range architecture.Arrows {
		from, to := resolve(arrow.From), resolve(arrow.To)
		if from == to {
			continue
		}
		key := pair{from, to}
		if known, found := at[key]; found {
			out.Arrows[known].Records = append(out.Arrows[known].Records, arrow.Records...)
			// The words of the arrows it stands for, two at most.
			if arrow.Label != "" && !strings.Contains(" / "+out.Arrows[known].Label+" / ", " / "+arrow.Label+" / ") {
				switch said := out.Arrows[known].Label; {
				case said == "":
					out.Arrows[known].Label = arrow.Label
				case strings.Count(said, " / ") == 0:
					out.Arrows[known].Label = said + " / " + arrow.Label
				}
			}
			continue
		}
		at[key] = len(out.Arrows)
		arrow.From, arrow.To = from, to
		arrow.Records = append([]string{}, arrow.Records...)
		out.Arrows = append(out.Arrows, arrow)
	}
	return out, true
}

// The kinds a box of the stores, the systems outside or messaging may be of (ADR 0042), by the
// words of its label and what it says under it, the first that matches.
var kinds = []struct {
	kind  string
	words *regexp.Regexp
}{
	{"store", jstext.MustCompile(`ストア|アプリ内課金|アプリ内購入|(?:^|[^a-z])(?:app ?store|google ?play|play ?store|itunes|in-?app ?purchases?)(?:$|[^a-z])`, "i")},
	// What a part is before whose it is: a cache of a card company's tokens is a cache (ADR 0046).
	{"cache", jstext.MustCompile(`キャッシュ|(?:^|[^a-z])(?:cache|redis|memcached?)(?:$|[^a-z])`, "i")},
	{"payment", jstext.MustCompile(`決済|カード|課金|請求|(?:^|[^a-z])(?:payments?|cards?|charge|billing|stripe|paypay|apple ?pay|google ?pay|pay)(?:$|[^a-z])`, "i")},
	{"notification", jstext.MustCompile(`通知|プッシュ|メール|(?:^|[^a-z])(?:push|apns|fcm|firebase|cloud ?messaging|notifications?|mail|e-?mail|sms|sendgrid)(?:$|[^a-z])`, "i")},
	{"analytics", jstext.MustCompile(`分析|集計|可視化|データレイク|(?:^|[^a-z])(?:analytics|bigquery|looker|data ?lake|redshift|athena|snowflake|tableau)(?:$|[^a-z])`, "i")},
	{"storage", jstext.MustCompile(`ストレージ|(?:^|[^a-z])(?:blob|storage|bucket|s3|files?)(?:$|[^a-z])`, "i")},
	{"database", jstext.MustCompile(`データベース|(?:^|[^a-z])(?:database|postgres(?:ql)?|mysql|sql|cosmos ?db|dynamo ?db|db)(?:$|[^a-z])`, "i")},
	{"queue", jstext.MustCompile(`キュー|(?:^|[^a-z])(?:queues?|service ?bus|kafka|sqs|sns|event ?hub|pub/?sub)(?:$|[^a-z])`, "i")},
}

var (
	// A container of storage, not one that runs apps (Container Apps).
	containerWords = jstext.MustCompile(`コンテナ|(?:^|[^a-z])containers?(?:$|[^a-z])`, "i")
	appContainer   = jstext.MustCompile(`コンテナアプリ|レジストリ|container ?apps?|container ?instances?|registry`, "i")
)

// kindOf is the kind of a box, or empty.
func kindOf(box Box) string {
	text := box.Label + " " + box.Detail
	if containerWords.MatchString(text) && !appContainer.MatchString(text) && !userWords.MatchString(box.Label) {
		return "storage"
	}
	for _, candidate := range kinds {
		if candidate.words.MatchString(box.Label + " " + box.Detail) {
			return candidate.kind
		}
	}
	return ""
}
