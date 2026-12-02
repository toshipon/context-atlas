package domaindocs

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// A flowchart a document draws (ADR 0039): how the authors drew the system, box by box and
// arrow by arrow. It is recorded as it is drawn: each box with its label, what the label says
// under a line break, and the group it is drawn in; each arrow with the words on it. Nothing is
// worked out of it here.

// The types of a drawing.
const (
	DiagramType      = "guide:diagram"
	DiagramGroupType = "guide:diagram_group"
	DiagramNodeType  = "guide:diagram_node"
	// A box a flowchart draws as a cylinder, as a store of data is drawn (ADR 0044).
	DiagramStoreType = "guide:diagram_store"
	DiagramLinkType  = "guide:diagram_link"
	// An arrow of a drawing from the box it leaves and to the box it reaches.
	DiagramFrom = "guide:from"
	DiagramTo   = "guide:to"
	// The name of an arrow with no words on it.
	UnlabelledLink = "→"
)

const (
	// Boxes and arrows of one drawing, at most.
	maxNodes = 80
	maxLinks = 160
)

var (
	flowchartStart = regexp.MustCompile(`^(?:flowchart|graph)(?:\s|$)`)
	subgraphLine   = regexp.MustCompile(`^subgraph\s+([^\s\[]+)\s*(?:\[\s*(.*?)\s*\])?\s*$`)
	skippedLine    = regexp.MustCompile(`^(?:classDef|class|style|linkStyle|click|direction|accTitle|accDescr)\b`)
	nodeID         = regexp.MustCompile(`^[\p{L}\p{N}_]+`)
	// An arrow, with the words written in it or after it between bars.
	arrow     = regexp.MustCompile(`^(?:--\s*([^\->|\s][^|]*?)\s*-->|==\s*([^=>|\s][^|]*?)\s*==>|-\.\s*([^.|\s][^|]*?)\s*\.->|<?(?:-{2,}>|-{3,}|={2,}>|={3,}|-\.+->|-\.+-|--[xo]|==[xo]))\s*(?:\|([^|]*)\|)?`)
	lineBreak = jstext.MustCompile(`<br\s*/?>|\\n`, "i")
)

// Shapes of a box, the longest opening first, with how each closes.
var shapes = [][2]string{
	{"(((", ")))"}, {"((", "))"}, {"([", "])"}, {"[(", ")]"}, {"[[", "]]"}, {"[/", "/]"}, {`[\`, `\]`},
	{"{{", "}}"}, {"[", "]"}, {"(", ")"}, {"{", "}"}, {">", "]"},
}

type drawnNode struct {
	id, label, detail, group string
	line                     int
	labelled                 bool
	// Drawn as a cylinder.
	store bool
}

type drawnLink struct {
	from, to, label string
	line            int
}

type drawnGroup struct {
	id, title     string
	start, end    int
	parentGroupID string
}

// drawing is what is read of one flowchart.
type drawing struct {
	nodes  []*drawnNode
	byID   map[string]*drawnNode
	links  []drawnLink
	groups []*drawnGroup
}

// labelOf is the label of a box and what it says under its first line break, as a reader reads
// them.
func labelOf(text string) (string, string) {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`) {
		text = text[1 : len(text)-1]
	}
	parts := lineBreak.Split(text, -1)
	label := plain(parts[0])
	detail := plain(strings.Join(parts[1:], " "))
	return label, detail
}

// node reads a box at the start of text: its ID and, when drawn, its shape and label. It returns
// what is left of the text.
func (d *drawing) node(text string, line int, group string) (*drawnNode, string, bool) {
	id := nodeID.FindString(text)
	if id == "" {
		return nil, text, false
	}
	rest := text[len(id):]
	label, labelled, store := "", false, false
	for _, shape := range shapes {
		if !strings.HasPrefix(rest, shape[0]) {
			continue
		}
		inner := rest[len(shape[0]):]
		var end int
		if strings.HasPrefix(inner, `"`) {
			closing := strings.Index(inner[1:], `"`)
			if closing < 0 {
				return nil, text, false
			}
			end = 1 + closing + 1 + strings.Index(inner[1+closing+1:], shape[1])
			if end < 1+closing+1 {
				return nil, text, false
			}
		} else if end = strings.Index(inner, shape[1]); end < 0 {
			return nil, text, false
		}
		label, labelled, store = inner[:end], true, shape[0] == "[("
		rest = inner[end+len(shape[1]):]
		break
	}
	found := d.byID[id]
	if found == nil {
		if len(d.nodes) >= maxNodes {
			// Read, and not kept: a drawing keeps no more boxes than its limit.
			return nil, rest, true
		}
		found = &drawnNode{id: id, label: id, group: group, line: line}
		d.byID[id] = found
		d.nodes = append(d.nodes, found)
	}
	if labelled && !found.labelled {
		found.label, found.detail = labelOf(label)
		found.labelled, found.line, found.store = true, line, store
	}
	return found, rest, true
}

// nodes reads boxes joined by `&`.
func (d *drawing) nodesAt(text string, line int, group string) ([]*drawnNode, string) {
	var out []*drawnNode
	for {
		found, rest, ok := d.node(strings.TrimSpace(text), line, group)
		if !ok {
			return out, text
		}
		if found != nil && !slices.Contains(out, found) {
			out = append(out, found)
		}
		text = strings.TrimSpace(rest)
		if !strings.HasPrefix(text, "&") {
			return out, text
		}
		text = text[1:]
	}
}

// statement reads a line of boxes and arrows between them.
func (d *drawing) statement(text string, line int, group string) {
	left, rest := d.nodesAt(text, line, group)
	for len(left) > 0 {
		found := arrow.FindStringSubmatch(rest)
		if found == nil {
			return
		}
		label := plain(strings.Trim(found[1]+found[2]+found[3]+found[4], `" `))
		right, after := d.nodesAt(rest[len(found[0]):], line, group)
		for _, from := range left {
			for _, to := range right {
				if len(d.links) >= maxLinks {
					return
				}
				d.links = append(d.links, drawnLink{from: from.id, to: to.id, label: label, line: line})
			}
		}
		left, rest = right, after
	}
}

// readFlowchart reads the lines of a flowchart, from its first line to its last; false when the
// lines are not a flowchart.
func readFlowchart(raw []string, from, to int) (*drawing, bool) {
	d := &drawing{byID: map[string]*drawnNode{}}
	started := false
	var open []*drawnGroup
	for line := from; line <= min(to, len(raw)); line++ {
		text := jstext.Trim(raw[line-1])
		if comment := strings.Index(text, "%%"); comment >= 0 {
			text = jstext.Trim(text[:comment])
		}
		if text == "" {
			continue
		}
		if !started {
			if !flowchartStart.MatchString(text) {
				return nil, false
			}
			started = true
			continue
		}
		group := ""
		if len(open) > 0 {
			group = open[len(open)-1].id
		}
		switch {
		case text == "end":
			if len(open) > 0 {
				open[len(open)-1].end = line
				open = open[:len(open)-1]
			}
		case subgraphLine.MatchString(text):
			found := subgraphLine.FindStringSubmatch(text)
			title := plain(strings.Trim(found[2], `"`))
			if title == "" {
				title = plain(strings.Trim(found[1], `"`))
			}
			opened := &drawnGroup{id: found[1], title: title, start: line, end: to, parentGroupID: group}
			d.groups = append(d.groups, opened)
			open = append(open, opened)
		case strings.HasPrefix(text, "subgraph "):
			// A group whose title is its words.
			title := plain(strings.Trim(jstext.Trim(text[len("subgraph "):]), `"`))
			opened := &drawnGroup{id: title, title: title, start: line, end: to, parentGroupID: group}
			d.groups = append(d.groups, opened)
			open = append(open, opened)
		case skippedLine.MatchString(text):
		default:
			for _, piece := range strings.Split(text, ";") {
				d.statement(piece, line, group)
			}
		}
	}
	return d, started && len(d.nodes) > 0
}

// diagram records a flowchart, its groups, its boxes and its arrows.
func (g *guide) diagram(name, description string, lines core.Lines, d *drawing) {
	key := "diagram:" + g.item.Locator.SourceID + "/" + g.item.Locator.Path + ":" + strconv.Itoa(lines.Start)
	id := pipeline.RecordKey(key)
	if g.seen[id] {
		return
	}
	g.seen[id] = true
	at := func(start, end int) pipeline.Asserted {
		return pipeline.Asserted{Evidence: []core.Evidence{g.records.Evidence(&core.Lines{Start: start, End: end}, name)}}
	}
	g.records.Entity(id, DiagramType, pipeline.SafeText(plain(name), 200, "(untitled)"), pipeline.SafeText(plain(description), 500, name), "", at(lines.Start, lines.End))
	groupIDs := map[string]string{}
	for _, group := range d.groups {
		groupID := pipeline.RecordKey(key + "/group:" + group.id)
		groupIDs[group.id] = groupID
		asserted := at(group.start, group.end)
		g.records.Entity(groupID, DiagramGroupType, pipeline.SafeText(group.title, 200, "(untitled)"), pipeline.SafeText(group.title, 500, "(untitled)"), "", asserted)
		parent := id
		if group.parentGroupID != "" && groupIDs[group.parentGroupID] != "" {
			parent = groupIDs[group.parentGroupID]
		}
		g.records.Relationship("part_of", groupID, parent, asserted)
	}
	nodeIDs := map[string]string{}
	for _, node := range d.nodes {
		nodeID := pipeline.RecordKey(key + "/node:" + node.id)
		nodeIDs[node.id] = nodeID
		asserted := at(node.line, node.line)
		label := pipeline.SafeText(node.label, 200, node.id)
		kind := DiagramNodeType
		if node.store {
			kind = DiagramStoreType
		}
		g.records.Entity(nodeID, kind, label, pipeline.SafeText(node.detail, 500, label), "", asserted)
		parent := id
		if node.group != "" && groupIDs[node.group] != "" {
			parent = groupIDs[node.group]
		}
		g.records.Relationship("part_of", nodeID, parent, asserted)
	}
	for n, link := range d.links {
		linkID := pipeline.RecordKey(key + "/link-" + strconv.Itoa(n+1))
		asserted := at(link.line, link.line)
		from, to := d.byID[link.from], d.byID[link.to]
		g.records.Entity(linkID, DiagramLinkType, pipeline.SafeText(link.label, 200, UnlabelledLink),
			pipeline.SafeText(from.label+" → "+to.label, 500, UnlabelledLink), "", asserted)
		g.records.Relationship("part_of", linkID, id, asserted)
		g.records.Relationship(DiagramFrom, linkID, nodeIDs[link.from], asserted)
		g.records.Relationship(DiagramTo, linkID, nodeIDs[link.to], asserted)
	}
}
