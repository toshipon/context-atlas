package wiki

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// The flows of a wiki (ADR 0039), chosen as the Overview chooses them (ADR 0038): a flow is how
// the service works or a procedure of operations, and the flows of the service of the features a
// user reaches come first, in the order of the map, one of each feature before a second.

const (
	ofService    = "service"
	ofOperations = "operations"
)

var (
	// Words of a procedure of operations (ADR 0038), as the explorer has them.
	operationsWords = jstext.MustCompile(`障害|インシデント|アラート|監視|設定手順|設定の手順|構築手順|バックアップ|リストア|復旧|復元|テスト|試験|デプロイ|配備|リリース|切り戻し|負荷|運用|保守|メンテナンス|オンコール|当番|(?:^|[^a-z])(?:backup|restore|deploy(?:ment)?|release|incident|alerts?|monitoring|tests?|rollback|runbook|maintenance|setup)(?:$|[^a-z])`, "i")
	sequenceWords   = jstext.MustCompile(`シーケンス|sequence`, "i")
	flowingWords    = jstext.MustCompile(`流れ|フロー|flow`, "i")
)

// flowOf is a flow of the documents, with its steps, its feature and what it is of.
type flowOf struct {
	entity  *core.Entity
	steps   []*core.Entity
	feature *domainfeatures.MapFeature
	of      string
	path    string
	line    int
}

func (b *builder) locatorOf(entity *core.Entity) (string, int) {
	if entity == nil || len(entity.EvidenceIDs) == 0 {
		return "", 0
	}
	resolved := b.graph.Evidence(entity.EvidenceIDs[0])
	if resolved == nil {
		return "", 0
	}
	line := 0
	if resolved.Record.Locator.Lines != nil {
		line = resolved.Record.Locator.Lines.Start
	}
	return resolved.Record.Locator.Path, line
}

// mapped are the features of the map of users and of operators.
func (b *builder) mapped() []*domainfeatures.MapFeature {
	var out []*domainfeatures.MapFeature
	for i := range b.options.Features {
		if feature := &b.options.Features[i]; feature.Type == domainfeatures.FeatureType || feature.Type == domainfeatures.OperatorType {
			out = append(out, feature)
		}
	}
	return out
}

// featureByID is the feature of the map of an ID, or nil.
func (b *builder) featureByID(id string) *domainfeatures.MapFeature {
	for i := range b.options.Features {
		if b.options.Features[i].ID == id {
			return &b.options.Features[i]
		}
	}
	return nil
}

// featureOfFlow is the feature whose requirements or design hold a flow (for a mechanism, the
// feature it is part of), else the feature of users or operators whose name the flow's name or
// its file bears.
func (b *builder) featureOfFlow(path, name string) *domainfeatures.MapFeature {
	for i := range b.index.Relationships {
		edge := &b.index.Relationships[i]
		if edge.Type != domainfeatures.SpecifiedIn && edge.Type != domainfeatures.DesignedIn {
			continue
		}
		if at, _ := b.locatorOf(b.graph.Entity(edge.To)); at != path {
			continue
		}
		owner := b.featureByID(edge.From)
		if owner == nil {
			continue
		}
		if owner.Type == domainfeatures.MechanismType && owner.PartOf != "" {
			for _, feature := range b.mapped() {
				if feature.Name == owner.PartOf {
					return feature
				}
			}
		}
		return owner
	}
	file := path[strings.LastIndexByte(path, '/')+1:]
	candidates := b.mapped()
	sort.SliceStable(candidates, func(i, j int) bool { return len(candidates[i].Name) > len(candidates[j].Name) })
	for _, feature := range candidates {
		if strings.Contains(name, feature.Name) || strings.Contains(file, feature.Name) {
			return feature
		}
	}
	return nil
}

// flows are every flow the documents list, with its steps in the order of their lines.
func (b *builder) flows() []flowOf {
	steps := map[string][]*core.Entity{}
	for i := range b.index.Relationships {
		edge := &b.index.Relationships[i]
		if edge.Type != "part_of" {
			continue
		}
		if step := b.graph.Entity(edge.From); step != nil && step.Type == domaindocs.StepType {
			steps[edge.To] = append(steps[edge.To], step)
		}
	}
	var out []flowOf
	for i := range b.index.Entities {
		entity := &b.index.Entities[i]
		if entity.Type != domaindocs.FlowType {
			continue
		}
		own := steps[entity.ID]
		sort.SliceStable(own, func(i, j int) bool {
			_, a := b.locatorOf(own[i])
			_, c := b.locatorOf(own[j])
			return a < c
		})
		path, line := b.locatorOf(entity)
		feature := b.featureOfFlow(path, entity.Name)
		of := ofService
		switch {
		case feature != nil && feature.Type == domainfeatures.ProcedureType, operationsWords.MatchString(entity.Name):
			of = ofOperations
		case feature != nil && (feature.Type == domainfeatures.FeatureType || feature.Type == domainfeatures.OperatorType):
		case operationsWords.MatchString(entity.Description + " " + path):
			of = ofOperations
		}
		if feature != nil && feature.Type != domainfeatures.FeatureType && feature.Type != domainfeatures.OperatorType {
			feature = nil
		}
		out = append(out, flowOf{entity: entity, steps: own, feature: feature, of: of, path: path, line: line})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].path != out[j].path {
			return jstext.Less(out[i].path, out[j].path)
		}
		return out[i].line < out[j].line
	})
	return out
}

// featureOrder is the place of each feature in the map: those of users, then of operators.
func (b *builder) featureOrder() map[string]int {
	out := map[string]int{}
	for n, feature := range b.pageFeatures() {
		out[feature.ID] = n
	}
	return out
}

// ordered are the flows of the service as a reader is shown them: those of features a user
// reaches, then of operators, then of no feature; by feature in the order of the map; within a
// feature its sequences first, then its flows; one of each feature before a second.
func ordered(flows []flowOf, order map[string]int) []flowOf {
	rank := func(flow flowOf) (int, int, int) {
		audience, place := 2, len(order)
		if flow.feature != nil {
			audience = 0
			if flow.feature.Type == domainfeatures.OperatorType {
				audience = 1
			}
			if at, found := order[flow.feature.ID]; found {
				place = at
			}
		}
		kind := 2
		if sequenceWords.MatchString(flow.entity.Name) {
			kind = 0
		} else if flowingWords.MatchString(flow.entity.Name) {
			kind = 1
		}
		return audience, place, kind
	}
	sorted := append([]flowOf{}, flows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a1, p1, k1 := rank(sorted[i])
		a2, p2, k2 := rank(sorted[j])
		if a1 != a2 {
			return a1 < a2
		}
		if p1 != p2 {
			return p1 < p2
		}
		return k1 < k2
	})
	var first, rest []flowOf
	seen := map[string]bool{}
	for _, flow := range sorted {
		key := ""
		if flow.feature != nil {
			key = flow.feature.ID
		}
		if key != "" && seen[key] {
			rest = append(rest, flow)
			continue
		}
		seen[key] = key != ""
		first = append(first, flow)
	}
	return append(first, rest...)
}

// flowDiagram is a flow as its page draws it: a sequence when its steps are messages between
// participants (`A → B`), else its steps in order.
func (b *builder) flowDiagram(flow flowOf, page string) FlowDiagram {
	diagram := FlowDiagram{Page: page, Flow: flow.entity.ID, Kind: "steps", Of: flow.of}
	if flow.feature != nil {
		diagram.Feature = flow.feature.ID
	}
	participants := map[string]int{}
	sequence := len(flow.steps) > 0
	for _, step := range flow.steps {
		from, to, found := strings.Cut(step.Description, " → ")
		if !found || from == "" || to == "" || strings.Contains(to, " › ") {
			sequence = false
			break
		}
		for _, name := range []string{from, to} {
			if _, known := participants[name]; !known {
				participants[name] = len(diagram.Participants)
				diagram.Participants = append(diagram.Participants, name)
			}
		}
	}
	if !sequence {
		diagram.Participants = nil
	} else {
		diagram.Kind = "sequence"
	}
	for _, step := range flow.steps {
		evidence := ""
		if len(step.EvidenceIDs) > 0 {
			evidence = step.EvidenceIDs[0]
		}
		item := Step{Text: step.Name, From: -1, To: -1, EvidenceID: evidence}
		if sequence {
			from, to, _ := strings.Cut(step.Description, " → ")
			item.From, item.To = participants[from], participants[to]
		}
		diagram.Steps = append(diagram.Steps, item)
	}
	return diagram
}

var (
	// The kind of a document before the name of what it is about: アプリ設計_, 決済要件 .
	kindBefore = jstext.MustCompile(`^[^\s_]{0,12}?(?:設計|要件|仕様)[\s_]+`, "")
	// What says the kind of a document or a drawing after the name: _シーケンス図, 設計書.
	kindAfter = jstext.MustCompile(`[\s_]*(?:シーケンス図|シーケンス|フロー図|構成図|要件定義書|設計書|仕様書|定義書)$`, "")
	flowAfter = jstext.MustCompile(`[\s_]*(?:フロー|の流れ)$`, "")
	// A heading that names only a flow, with what it is of, if anything: 申込の流れ, 処理フロー, 手順.
	plainFlow = jstext.MustCompile(`^(?:(.{1,6}?)の?)?(?:流れ|フロー|手順|ステップ|シーケンス)$`, "")
	cjk       = `\p{Han}\p{Hiragana}\p{Katakana}ー`
	between   = regexp.MustCompile(`([` + cjk + `])_([` + cjk + `])`)
	latinCJK  = regexp.MustCompile(`([A-Za-z0-9]{2,})([` + cjk + `])`)
)

// subjectOf is what a name of a document or a file is about, as a reader reads it: without the
// kind of the document before it and after it, フロー at the end, with の for an underscore
// between Japanese words and a space elsewhere, and a space between a Latin word (ATM, not the Y
// of Yペイ) and a Japanese one.
func subjectOf(name string) string {
	name = strings.TrimSpace(name)
	for previous := ""; previous != name; {
		previous = name
		name = strings.TrimSpace(kindAfter.ReplaceAllString(kindBefore.ReplaceAllString(name, ""), ""))
	}
	if trimmed := strings.TrimSpace(flowAfter.ReplaceAllString(name, "")); trimmed != "" {
		name = trimmed
	}
	name = between.ReplaceAllString(between.ReplaceAllString(name, "${1}の${2}"), "${1}の${2}")
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	return latinCJK.ReplaceAllString(name, "$1 $2")
}

// readableTitle is the name a reader is shown of a flow (ADR 0040): a flow named for its file is
// what its file is about; one whose heading only says it is a flow is what its document is about,
// with what the heading adds (申込, 処理) unless the subject already says it.
func readableTitle(flow flowOf) string {
	name := flow.entity.Name
	document := flow.entity.Description
	if at := strings.Index(document, " › "); at >= 0 {
		document = document[:at]
	} else {
		document = ""
	}
	found := plainFlow.FindStringSubmatch(name)
	if found == nil || document == "" {
		if strings.Contains(name, "_") || kindAfter.MatchString(name) {
			return subjectOf(name)
		}
		return name
	}
	subject := subjectOf(document)
	if subject == "" {
		return name
	}
	word := found[1]
	if word == "" || strings.HasSuffix(subject, word) {
		return subject
	}
	return subject + "の" + word
}

// featureTitle is the name a reader is shown of a feature: its name in the map, with の for an
// underscore between Japanese words and a space elsewhere (運営画面_お知らせ一斉送信 →
// 運営画面のお知らせ一斉送信).
func featureTitle(name string) string {
	name = between.ReplaceAllString(between.ReplaceAllString(name, "${1}の${2}"), "${1}の${2}")
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	return latinCJK.ReplaceAllString(name, "$1 $2")
}
