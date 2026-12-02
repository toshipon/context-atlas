package drawio

import (
	"sort"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// Sizes, in draw.io's units (pixels at 100 %).
const (
	iconSize    = 48
	labelHeight = 36
	boxWidth    = 180
	boxHeight   = 48
	gapX        = 60
	gapY        = 24
	padding     = 20
	// Below the label of a box.
	paddingTop = 44
	// A column holds at most this many cells; a longer layer takes more columns.
	columnLength = 8
	// What a character of a label is wide, about, at 12 px.
	characterWidth = 7
	widestLabel    = 320
)

// slot is the room a node takes in its column: its cell and the label below an icon.
func (n *node) slot() (int, int) {
	if n.isContainer() {
		return n.width, n.height
	}
	if n.shape.style == "" {
		return n.width, n.height
	}
	wide := min(max(n.width, jstext.Len16(n.label)*characterWidth), widestLabel)
	return wide, n.height + labelHeight
}

// layout gives every node its size and its place inside its parent.
func (d *Diagram) layout() {
	d.arrange(d.root)
}

func (d *Diagram) arrange(box *node) {
	for _, child := range box.children {
		switch {
		case child.isContainer():
			d.arrange(child)
		case child.shape.style != "":
			child.width, child.height = iconSize, iconSize
		default:
			child.width, child.height = boxWidth, boxHeight
		}
	}
	top := paddingTop
	if box == d.root {
		top = padding
	}
	if len(box.children) == 0 {
		box.width, box.height = boxWidth, paddingTop+padding
		return
	}

	// The edges between what is inside, each lifted to the children of this box it leaves
	// from and arrives at.
	index := map[*node]int{}
	for i, child := range box.children {
		index[child] = i
	}
	childOf := func(n *node) (*node, bool) {
		for at := n; at != nil; at = at.parent {
			if at.parent == box {
				return at, true
			}
		}
		return nil, false
	}
	next := make([][]int, len(box.children))
	for _, e := range d.edges {
		from, inFrom := childOf(e.from)
		to, inTo := childOf(e.to)
		if inFrom && inTo && from != to {
			next[index[from]] = append(next[index[from]], index[to])
		}
	}

	// Layers by the longest path, with the edges that close a cycle left out: what depends on
	// something is to the left of it.
	const (
		unvisited = iota
		open
		done
	)
	state := make([]int, len(box.children))
	var order []int
	var visit func(int)
	forward := make([][]int, len(box.children))
	visit = func(i int) {
		state[i] = open
		for _, j := range next[i] {
			switch state[j] {
			case unvisited:
				forward[i] = append(forward[i], j)
				visit(j)
			case done:
				forward[i] = append(forward[i], j)
			}
		}
		state[i] = done
		order = append(order, i)
	}
	for i := range box.children {
		if state[i] == unvisited {
			visit(i)
		}
	}
	layer := make([]int, len(box.children))
	for k := len(order) - 1; k >= 0; k-- {
		i := order[k]
		for _, j := range forward[i] {
			layer[j] = max(layer[j], layer[i]+1)
		}
	}

	// Within a layer, near what leads to it.
	deepest := 0
	for _, l := range layer {
		deepest = max(deepest, l)
	}
	row := make([]float64, len(box.children))
	var columns [][]int
	for l := 0; l <= deepest; l++ {
		var members []int
		for i := range box.children {
			if layer[i] == l {
				members = append(members, i)
			}
		}
		weight := map[int]float64{}
		for _, i := range members {
			total, count := 0.0, 0
			for p := range box.children {
				for _, j := range forward[p] {
					if j == i && layer[p] < l {
						total += row[p]
						count++
					}
				}
			}
			weight[i] = float64(i)
			if count > 0 {
				weight[i] = total / float64(count)
			}
		}
		sort.SliceStable(members, func(a, b int) bool { return weight[members[a]] < weight[members[b]] })
		for r, i := range members {
			row[i] = float64(r)
		}
		for start := 0; start < len(members); start += columnLength {
			columns = append(columns, members[start:min(start+columnLength, len(members))])
		}
	}

	x, tallest := padding, 0
	for _, column := range columns {
		wide := 0
		for _, i := range column {
			w, _ := box.children[i].slot()
			wide = max(wide, w)
		}
		y := top
		for _, i := range column {
			child := box.children[i]
			w, h := child.slot()
			child.x, child.y = x+(wide-w)/2+(w-child.width)/2, y
			y += h + gapY
		}
		tallest = max(tallest, y-gapY-top)
		x += wide + gapX
	}
	box.width = max(x-gapX+padding, boxWidth)
	box.height = top + tallest + padding
}
