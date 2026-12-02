// Package terraform reads Terraform: a structural reader for HCL and an extractor that turns
// resources and their properties into records. What a provider adds is a Vocabulary.
package terraform

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// A reader for the structure of HCL (the Terraform language): blocks, labels and attributes,
// with the lines they span. Expressions are not evaluated. Each is kept as text, together with
// the part of it that is code (traversals and calls, without the contents of string literals),
// which is what a search for references needs.
//
// It never fails: on input it cannot make sense of it skips ahead and returns what it found.

// Node is an attribute or a block.
type Node struct {
	// True for a block, false for an attribute.
	IsBlock bool

	// For an attribute: its name, the expression as written (comments removed and whitespace
	// collapsed), and the expression without the contents of string literals (interpolated
	// code is kept).
	Name       string
	Expression string
	Code       string

	// For a block.
	Type   string
	Labels []string
	Body   []Node

	// For an attribute whose value is an object written out (`{ key = value, ... }`): its
	// entries, each an attribute. Nil for any other value.
	Entries []Node

	// The comments that stand with the node: the one directly above it, with no empty line
	// between, and the one behind it on its line.
	Comments []Comment

	// 1-based.
	Line    int
	EndLine int

	// The offset behind which a comment on the same line stands with this node: the end of the
	// expression of an attribute, the brace that opens a block.
	tail int
}

// Comment is a comment as written, without its markers, on one line.
type Comment struct {
	Text string
	// 1-based.
	Line    int
	EndLine int
}

// Blocks nested deeper than this are skipped, so that hostile input cannot exhaust the stack.
const maxDepth = 64

// An object in an object is read entry by entry this deep. Below that it is one value.
const maxObjectDepth = 16

// A string that interpolates a string may nest this deep. A document that goes deeper is not
// read at all: the reader would have to call itself once per level, and a stack that runs out
// ends the process. No configuration written by a person comes near it.
const maxStringDepth = 10_000

// collapsed is text built up piece by piece, in which any run of whitespace is one space.
type collapsed struct{ text strings.Builder }

func (c *collapsed) add(piece string) { c.text.WriteString(piece) }

func (c *collapsed) addByte(b byte) { c.text.WriteByte(b) }

func (c *collapsed) space() {
	if text := c.text.String(); text != "" && !strings.HasSuffix(text, " ") {
		c.text.WriteByte(' ')
	}
}

func (c *collapsed) String() string { return jstext.Trim(c.text.String()) }

var (
	whitespaceRun = jstext.MustCompile(`\s+`, "g")
	interpolation = regexp.MustCompile(`[$%]\{([^}]*)\}`)
)

type hclParser struct {
	text     string
	position int
	line     int
	// How many strings are open, one inside the other.
	strings int
	// Set when the document nests strings deeper than maxStringDepth. The reader then stops.
	refused bool
	// Every comment passed so far. A reader that goes over text a second time notes none.
	comments []noted
	quiet    bool
}

// noted is a comment where it was found.
type noted struct {
	text          string
	line, endLine int
	start         int
	// Nothing but blanks stands before it on its line.
	ownLine bool
}

func (p *hclParser) atEnd() bool { return p.position >= len(p.text) }

// peek returns the byte at an offset from the position, or 0 past the end. Every character the
// reader decides on is ASCII; anything else is copied through byte by byte.
func (p *hclParser) peek(offset int) byte {
	if p.position+offset >= len(p.text) {
		return 0
	}
	return p.text[p.position+offset]
}

func (p *hclParser) advance(count int) {
	for step := 0; step < count && !p.atEnd(); step++ {
		if p.text[p.position] == '\n' {
			p.line++
		}
		p.position++
	}
}

func identifierStart(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// identifier returns the identifier at the position: [A-Za-z_][A-Za-z0-9_-]*.
func (p *hclParser) identifier() (string, bool) {
	if p.atEnd() || !identifierStart(p.text[p.position]) {
		return "", false
	}
	end := p.position + 1
	for end < len(p.text) {
		c := p.text[end]
		if !identifierStart(c) && c != '-' && (c < '0' || c > '9') {
			break
		}
		end++
	}
	return p.text[p.position:end], true
}

// heredoc returns the marker of the heredoc that starts at the position: `<<` or `<<-`, an
// identifier, spaces or tabs, and a line break.
func (p *hclParser) heredoc() (string, bool) {
	rest := p.text[p.position:]
	if !strings.HasPrefix(rest, "<<") {
		return "", false
	}
	at := 2
	if at < len(rest) && rest[at] == '-' {
		at++
	}
	start := at
	if at >= len(rest) || !identifierStart(rest[at]) {
		return "", false
	}
	for at < len(rest) && (identifierStart(rest[at]) || (rest[at] >= '0' && rest[at] <= '9')) {
		at++
	}
	marker := rest[start:at]
	for at < len(rest) && (rest[at] == ' ' || rest[at] == '\t') {
		at++
	}
	if at >= len(rest) || rest[at] != '\n' {
		return "", false
	}
	return marker, true
}

func (p *hclParser) skipToEndOfLine() {
	for !p.atEnd() && p.peek(0) != '\n' {
		p.advance(1)
	}
}

// skipComment skips a comment if one starts here.
func (p *hclParser) skipComment() bool {
	start, line := p.position, p.line
	if p.peek(0) == '#' || (p.peek(0) == '/' && p.peek(1) == '/') {
		p.skipToEndOfLine()
		p.note(start, line)
		return true
	}
	if p.peek(0) == '/' && p.peek(1) == '*' {
		p.advance(2)
		for !p.atEnd() && !(p.peek(0) == '*' && p.peek(1) == '/') {
			p.advance(1)
		}
		p.advance(2)
		p.note(start, line)
		return true
	}
	return false
}

// note keeps the comment that was just passed.
func (p *hclParser) note(start, line int) {
	if p.quiet {
		return
	}
	text := p.text[start:p.position]
	switch {
	case strings.HasPrefix(text, "/*"):
		text = strings.TrimSuffix(text[2:], "*/")
	case strings.HasPrefix(text, "//"):
		text = text[2:]
	default:
		text = strings.TrimLeft(text, "#")
	}
	ownLine := true
	for at := start - 1; at >= 0 && p.text[at] != '\n'; at-- {
		if p.text[at] != ' ' && p.text[at] != '\t' {
			ownLine = false
			break
		}
	}
	p.comments = append(p.comments, noted{
		text: jstext.Trim(whitespaceRun.ReplaceAllString(text, " ")), line: line, endLine: p.line, start: start, ownLine: ownLine,
	})
}

func (p *hclParser) skipTrivia(acrossLines bool) {
	for {
		c := p.peek(0)
		if !p.atEnd() && (c == ' ' || c == '\t' || (acrossLines && c == '\n')) {
			p.advance(1)
		} else if !p.skipComment() {
			return
		}
	}
}

// scanString is called at an opening quote. It returns the literal as written and the code it
// interpolates.
func (p *hclParser) scanString() (string, string) {
	var raw, code strings.Builder
	p.strings++
	defer func() { p.strings-- }()
	if p.strings > maxStringDepth {
		p.refused = true
		p.position = len(p.text)
		return "", ""
	}
	raw.WriteByte('"')
	p.advance(1)
	for !p.atEnd() && p.peek(0) != '\n' {
		c := p.peek(0)
		switch {
		case c == '\\':
			// The backslash and what follows it. When that is a character of several bytes, the
			// rest of it is copied by the last case, one byte at a time.
			raw.WriteString(p.text[p.position:min(p.position+2, len(p.text))])
			p.advance(2)
		case (c == '$' || c == '%') && p.peek(1) == c && p.peek(2) == '{':
			// `$${` and `%%{` are escapes for a literal `${` and `%{`.
			raw.WriteString(p.text[p.position : p.position+3])
			p.advance(3)
		case (c == '$' || c == '%') && p.peek(1) == '{':
			raw.WriteByte(c)
			raw.WriteByte('{')
			p.advance(2)
			depth := 1
			for !p.atEnd() && p.peek(0) != '\n' && depth > 0 {
				inner := p.peek(0)
				if inner == '"' {
					nestedRaw, nestedCode := p.scanString()
					raw.WriteString(nestedRaw)
					code.WriteString(" " + nestedCode + " ")
					continue
				}
				if inner == '{' {
					depth++
				}
				if inner == '}' {
					depth--
				}
				raw.WriteByte(inner)
				if depth > 0 {
					code.WriteByte(inner)
				}
				p.advance(1)
			}
			code.WriteByte(' ')
		case c == '"':
			raw.WriteByte('"')
			p.advance(1)
			return raw.String(), code.String()
		default:
			raw.WriteByte(c)
			p.advance(1)
		}
	}
	return raw.String(), code.String()
}

// scanExpression is called after `=`. The expression ends at a line break outside brackets, or
// at the brace that closes the block; that of an entry of an object also at a comma. The last
// result is the offset at which the expression itself ends, before any comment behind it.
func (p *hclParser) scanExpression(entry bool) (string, string, int, int) {
	var expression, code collapsed
	depth := 0
	endLine := p.line
	tail := p.position

	for !p.atEnd() {
		c := p.peek(0)
		if c == '\n' {
			if depth == 0 {
				break
			}
			p.advance(1)
			expression.space()
			code.space()
		} else if c == ' ' || c == '\t' {
			p.advance(1)
			expression.space()
			code.space()
		} else if p.skipComment() {
			expression.space()
		} else if c == '"' {
			raw, interpolated := p.scanString()
			expression.add(raw)
			code.space()
			code.add(interpolated)
			code.space()
			endLine = p.line
			tail = p.position
		} else if marker, ok := p.heredocAt(c); ok {
			expression.add("<<" + marker)
			p.skipToEndOfLine()
			p.advance(1)
			for {
				end := strings.IndexByte(p.text[p.position:], '\n')
				current := p.text[p.position:]
				if end != -1 {
					current = current[:end]
				}
				endLine = p.line
				if jstext.Trim(current) == marker || p.atEnd() {
					expression.space()
					expression.add(marker)
					p.position += len(current)
					tail = p.position
					break
				}
				expression.space()
				expression.add(whitespaceRun.ReplaceAllString(jstext.Trim(current), " "))
				for _, found := range interpolation.FindAllStringSubmatch(current, -1) {
					code.space()
					code.add(found[1])
				}
				p.position += len(current)
				p.advance(1)
			}
		} else if (c == '}' || (entry && c == ',')) && depth == 0 {
			break
		} else {
			if c == '(' || c == '[' || c == '{' {
				depth++
			}
			if (c == ')' || c == ']' || c == '}') && depth > 0 {
				depth--
			}
			expression.addByte(c)
			code.addByte(c)
			p.advance(1)
			endLine = p.line
			tail = p.position
		}
	}
	return expression.String(), code.String(), endLine, tail
}

// value scans the expression of an attribute or of an entry and returns the node for it,
// without its name. A value that is an object written out is read a second time for its
// entries.
func (p *hclParser) value(entry bool, objectDepth int) Node {
	for p.peek(0) == ' ' || p.peek(0) == '\t' {
		p.advance(1)
	}
	start, line := p.position, p.line
	expression, code, endLine, tail := p.scanExpression(entry)
	node := Node{Expression: expression, Code: code, EndLine: endLine, tail: tail}
	if start < len(p.text) && p.text[start] == '{' && objectDepth < maxObjectDepth {
		inner := hclParser{text: p.text[:tail], position: start + 1, line: line, quiet: true}
		node.Entries = inner.entries(objectDepth + 1)
	}
	return node
}

// entries is called behind the brace that opens an object. It returns the entries of the
// object, or nil for what is not a list of `key = value`: an object built by a `for`, a key
// that is computed, an entry without a value.
func (p *hclParser) entries(objectDepth int) []Node {
	var entries []Node
	for {
		for p.skipTrivia(true); p.peek(0) == ','; p.skipTrivia(true) {
			p.advance(1)
		}
		if p.atEnd() || p.peek(0) == '}' {
			return entries
		}
		line := p.line
		var name string
		if p.peek(0) == '"' {
			raw, code := p.scanString()
			if code != "" || len(raw) < 2 || !strings.HasSuffix(raw, `"`) {
				return nil
			}
			name = raw[1 : len(raw)-1]
		} else if found, ok := p.identifier(); ok {
			name = found
			p.advance(len(found))
		}
		p.skipTrivia(false)
		assigned := (p.peek(0) == '=' && p.peek(1) != '=' && p.peek(1) != '>') || p.peek(0) == ':'
		if name == "" || !assigned {
			return nil
		}
		p.advance(1)
		node := p.value(true, objectDepth)
		if node.Expression == "" {
			return nil
		}
		node.Name, node.Line = name, line
		entries = append(entries, node)
	}
}

func (p *hclParser) heredocAt(c byte) (string, bool) {
	if c != '<' {
		return "", false
	}
	return p.heredoc()
}

// skipBlock is called after an opening brace that is not parsed: it moves to the brace that
// closes it.
func (p *hclParser) skipBlock() {
	depth := 1
	for !p.atEnd() && depth > 0 {
		if p.skipComment() {
			continue
		}
		if p.peek(0) == '"' {
			p.scanString()
			continue
		}
		if p.peek(0) == '{' {
			depth++
		}
		if p.peek(0) == '}' {
			depth--
		}
		if depth > 0 {
			p.advance(1)
		}
	}
}

func (p *hclParser) parseBody(depth int) []Node {
	nodes := []Node{}
	for {
		p.skipTrivia(true)
		if p.atEnd() {
			break
		}
		if p.peek(0) == '}' {
			// The brace that closes this body is left for the caller. At the top level it is
			// stray.
			if depth > 0 {
				break
			}
			p.advance(1)
			continue
		}
		name, ok := p.identifier()
		if !ok {
			p.skipToEndOfLine()
			continue
		}
		startLine := p.line
		p.advance(len(name))
		p.skipTrivia(false)

		if p.peek(0) == '=' && p.peek(1) != '=' {
			p.advance(1)
			node := p.value(false, 0)
			node.Name, node.Line = name, startLine
			nodes = append(nodes, node)
			continue
		}

		labels := []string{}
		for {
			p.skipTrivia(false)
			if p.peek(0) == '"' {
				raw, _ := p.scanString()
				labels = append(labels, strings.ReplaceAll(raw, `"`, ""))
				continue
			}
			label, ok := p.identifier()
			if !ok {
				break
			}
			labels = append(labels, label)
			p.advance(len(label))
		}
		if p.peek(0) != '{' {
			p.skipToEndOfLine()
			continue
		}
		p.advance(1)
		opened := p.position
		body := []Node{}
		if depth < maxDepth {
			body = p.parseBody(depth + 1)
		} else {
			p.skipBlock()
		}
		endLine := p.line
		if p.peek(0) == '}' {
			p.advance(1)
		}
		nodes = append(nodes, Node{IsBlock: true, Type: name, Labels: labels, Body: body, Line: startLine, EndLine: endLine, tail: opened})
	}
	return nodes
}

// attach gives every node the comments that stand with it: the comments on lines of their own
// that end on the line above it, one directly under the other, and the comment that follows
// its text on the same line. A comment stands with one node, the first that starts on the line
// under it or the one whose text it follows, so the work is linear in the document.
func (p *hclParser) attach(nodes []Node) {
	if len(p.comments) == 0 {
		return
	}
	// The comment on a line of its own, by the line it ends on; and the first comment behind
	// some text, by the offset at which that text ends.
	above := map[int]int{}
	behind := map[int]int{}
	for position, comment := range p.comments {
		if comment.ownLine {
			above[comment.endLine] = position
			continue
		}
		end := comment.start
		for end > 0 && (p.text[end-1] == ' ' || p.text[end-1] == '\t' || p.text[end-1] == ',') {
			end--
		}
		if _, known := behind[end]; !known {
			behind[end] = position
		}
	}
	// Lines whose comment above has been given to a node.
	given := map[int]bool{}
	var walk func(nodes []Node)
	walk = func(nodes []Node) {
		for i := range nodes {
			node := &nodes[i]
			if !given[node.Line] {
				given[node.Line] = true
				// From the line above the node upwards, then written in the order of the document.
				var run []int
				for line := node.Line - 1; ; {
					position, found := above[line]
					if !found {
						break
					}
					run = append(run, position)
					line = p.comments[position].line - 1
				}
				texts := make([]string, 0, len(run))
				for at := len(run) - 1; at >= 0; at-- {
					texts = append(texts, p.comments[run[at]].text)
				}
				if text := jstext.Trim(strings.Join(texts, " ")); text != "" {
					node.Comments = append(node.Comments, Comment{Text: text, Line: p.comments[run[len(run)-1]].line, EndLine: p.comments[run[0]].endLine})
				}
			}
			if position, found := behind[node.tail]; found && p.comments[position].text != "" {
				comment := p.comments[position]
				node.Comments = append(node.Comments, Comment{Text: comment.text, Line: comment.line, EndLine: comment.endLine})
			}
			walk(node.Body)
			walk(node.Entries)
		}
	}
	walk(nodes)
}

// ParseHCL reads the structure of an HCL document. It returns false for a document it refuses
// to read: one that nests strings deeper than maxStringDepth.
func ParseHCL(content string) ([]Node, bool) {
	parser := hclParser{text: strings.ReplaceAll(content, "\r\n", "\n"), line: 1}
	nodes := parser.parseBody(0)
	parser.attach(nodes)
	return nodes, !parser.refused
}
