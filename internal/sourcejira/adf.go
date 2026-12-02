package sourcejira

import (
	"encoding/json"
	"strings"
)

// The API gives the text of a description or a comment as a tree of nodes. What a reader sees
// of it is written out here as plain text, so that it has lines that can be cited: a block to
// a paragraph, an empty line between blocks, a list item to a line. Marks (bold, links) are
// not text and are left out. A node this does not know is read for the text inside it.

type node struct {
	Type    string         `json:"type"`
	Text    string         `json:"text"`
	Attrs   map[string]any `json:"attrs"`
	Content []node         `json:"content"`
}

// Deeper than anyone writes. What is nested further is left out.
const maxDepth = 60

func plain(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func attribute(n node, names ...string) string {
	for _, name := range names {
		if value, ok := n.Attrs[name].(string); ok && value != "" {
			return plain(value)
		}
	}
	return ""
}

func isInline(n node) bool {
	switch n.Type {
	case "text", "hardBreak", "mention", "emoji", "inlineCard", "status", "date":
		return true
	}
	return false
}

// inline is the text of what stands within a line.
func inline(n node, depth int) string {
	if depth > maxDepth {
		return ""
	}
	switch n.Type {
	case "text":
		return plain(n.Text)
	case "hardBreak":
		return "\n"
	case "mention", "status":
		return attribute(n, "text")
	case "emoji":
		return attribute(n, "text", "shortName")
	case "inlineCard":
		return attribute(n, "url")
	case "date":
		return attribute(n, "timestamp")
	}
	var out strings.Builder
	for _, child := range n.Content {
		out.WriteString(inline(child, depth+1))
	}
	return out.String()
}

func inlineOf(children []node, depth int) []string {
	var out strings.Builder
	for _, child := range children {
		out.WriteString(inline(child, depth+1))
	}
	if out.Len() == 0 {
		return nil
	}
	return strings.Split(out.String(), "\n")
}

// blocksOf is the lines of a run of blocks, with an empty line between two of them.
func blocksOf(children []node, depth int) []string {
	var out []string
	for _, child := range children {
		lines := block(child, depth+1)
		if len(lines) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	return out
}

// block is the lines of one block.
func block(n node, depth int) []string {
	if depth > maxDepth {
		return nil
	}
	switch n.Type {
	case "paragraph", "heading", "codeBlock":
		return inlineOf(n.Content, depth)
	case "rule":
		return []string{"---"}
	case "bulletList", "orderedList":
		var out []string
		for _, item := range n.Content {
			// The blocks of an item follow each other without an empty line, so a list stays
			// one block. The first line carries the mark.
			var lines []string
			for _, child := range item.Content {
				lines = append(lines, block(child, depth+2)...)
			}
			for position, line := range lines {
				if position == 0 {
					out = append(out, "- "+line)
				} else {
					out = append(out, "  "+line)
				}
			}
		}
		return out
	case "blockquote":
		lines := blocksOf(n.Content, depth)
		for position := range lines {
			lines[position] = strings.TrimRight("> "+lines[position], " ")
		}
		return lines
	case "table":
		var out []string
		for _, row := range n.Content {
			var cells []string
			for _, cell := range row.Content {
				cells = append(cells, strings.Join(blocksOf(cell.Content, depth+2), " "))
			}
			out = append(out, strings.Join(cells, " | "))
		}
		return out
	}
	if isInline(n) {
		return inlineOf([]node{n}, depth)
	}
	for _, child := range n.Content {
		if !isInline(child) {
			return blocksOf(n.Content, depth)
		}
	}
	return inlineOf(n.Content, depth)
}

// textOf returns what the API gave as text, as a reader sees it: lines that end with a line
// feed. Plain text is kept; a tree is written out; anything else is nothing.
func textOf(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		text = plain(text)
	} else {
		var tree node
		if json.Unmarshal(raw, &tree) != nil {
			return ""
		}
		text = strings.Join(blocksOf(tree.Content, 0), "\n")
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text
}
