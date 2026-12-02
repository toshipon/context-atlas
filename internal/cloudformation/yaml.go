// Package cloudformation reads CloudFormation templates: a structural reader for YAML and JSON,
// an extractor that turns what a template declares into records, and a linker for what joins
// one template to another. What a service means beyond a resource is a Vocabulary it is handed.
package cloudformation

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// A reader for the structure of YAML, and of JSON, which is written in the flow syntax of YAML:
// mappings, sequences and scalars, with the lines they span, the tags they bear and the
// comments that stand with them.
//
// Nothing is evaluated. A tag is kept as a name and constructs nothing; an anchor is dropped
// and an alias is kept as the text it was written as, so no input can make the reader build
// more than it was given. Scalars are text: `true`, `1` and `null` are what was written.
//
// It never fails: on input it cannot make sense of it skips ahead and returns what it found.
// A document that nests deeper than maxDepth is refused as a whole.

// Kind says what a node is.
type Kind int

const (
	Scalar Kind = iota
	Mapping
	Sequence
)

// Node is a scalar, a mapping or a sequence.
type Node struct {
	Kind Kind
	// The tag the node bears, without the `!`: `Ref`, `GetAtt`. Empty when it bears none, and
	// for a tag of the language itself (`!!str`).
	Tag string

	// For a scalar: its text, without quotes and with escapes resolved.
	Value string
	// The scalar was written in quotes.
	Quoted bool
	// The scalar was written as a block (`|` or `>`).
	Block bool
	// The scalar is an alias (`*name`), kept as written. What it stands for is not looked up.
	Alias bool

	// For a mapping, in the order written. A key that is written twice is there twice.
	Entries []Entry
	// For a sequence.
	Items []Node

	// For an item of a sequence: the comments that stand with it. See Entry.Comments.
	Comments []Comment

	// 1-based. An item of a block sequence starts at its dash.
	Line    int
	EndLine int
}

// Entry is one key of a mapping with its value.
type Entry struct {
	Key string
	// The line of the key. The entry ends where its value ends.
	Line  int
	Value Node
	// The comments that stand with the entry: the lines of comment directly above it, with no
	// empty line between, as one comment, and the one behind it on its line.
	Comments []Comment
}

// Comment is a comment as written, without its markers, on one line.
type Comment struct {
	Text string
	// 1-based.
	Line    int
	EndLine int
}

// Get returns the value of the first entry of a mapping with a key.
func (n Node) Get(key string) (Node, bool) {
	for _, entry := range n.Entries {
		if entry.Key == key {
			return entry.Value, true
		}
	}
	return Node{}, false
}

// Collections nested deeper than this are not read, and the document is refused: the reader
// calls itself once per level, and a stack that runs out ends the process. No template written
// by a person comes near it.
const maxDepth = 64

type line struct {
	// Offsets into the text. end is where the line break starts.
	start, end int
	// The offset of the first character that is not indentation, and how far it is indented.
	first, indent int
	// The line is inside a scalar or a flow collection that spans lines: whatever it looks
	// like, it is no comment.
	consumed bool
	// The comments above the line were given to what starts on it.
	aboveTaken bool
}

type parser struct {
	text    string
	lines   []line
	tooDeep bool
}

// ParseYAML reads the first document of a text. The second result is false for a document that
// nests too deeply to be read.
func ParseYAML(text string) (Node, bool) {
	p := &parser{text: strings.TrimPrefix(text, "\xef\xbb\xbf")}
	for start := 0; start <= len(p.text); {
		end := strings.IndexByte(p.text[start:], '\n')
		next := len(p.text) + 1
		if end < 0 {
			end = len(p.text)
		} else {
			end += start
			next = end + 1
		}
		if end > start && p.text[end-1] == '\r' {
			end--
		}
		first := start
		for first < end && (p.text[first] == ' ' || p.text[first] == '\t') {
			first++
		}
		p.lines = append(p.lines, line{start: start, end: end, first: first, indent: first - start})
		start = next
	}
	// Directives and the marker that starts a document; then the document ends at the next
	// marker.
	start := p.skip(0)
	for start < len(p.lines) && (p.marker(start, "---") || p.text[p.lines[start].first] == '%') {
		start = p.skip(start + 1)
	}
	for i := start; i < len(p.lines); i++ {
		if p.lines[i].indent == 0 && (p.marker(i, "---") || p.marker(i, "...")) {
			p.lines = p.lines[:i]
			break
		}
	}
	if start >= len(p.lines) {
		return Node{Line: 1, EndLine: 1}, true
	}
	node, _ := p.block(start, 0)
	return node, !p.tooDeep
}

func (p *parser) marker(i int, mark string) bool {
	content := p.text[p.lines[i].first:p.lines[i].end]
	return content == mark || strings.HasPrefix(content, mark+" ")
}

func (p *parser) blank(i int) bool { return p.lines[i].first == p.lines[i].end }

func (p *parser) commentOnly(i int) bool {
	return !p.blank(i) && !p.lines[i].consumed && p.text[p.lines[i].first] == '#'
}

// skip returns the first line at or after i that holds something to read.
func (p *parser) skip(i int) int {
	for i < len(p.lines) && (p.blank(i) || p.commentOnly(i)) {
		i++
	}
	return i
}

// lineAt returns the index of the line an offset is on.
func (p *parser) lineAt(offset int) int {
	found := sort.Search(len(p.lines), func(i int) bool { return p.lines[i].start > offset })
	return max(found-1, 0)
}

func space(b byte) bool { return b == ' ' || b == '\t' }

func commentText(written string) string {
	return strings.TrimSpace(strings.TrimLeft(written, "#"))
}

// above returns the lines of comment directly above a line, as one comment.
func (p *parser) above(i int) []Comment {
	if p.lines[i].aboveTaken {
		return nil
	}
	first := i
	for first > 0 && p.commentOnly(first-1) {
		first--
	}
	var texts []string
	for j := first; j < i; j++ {
		if text := commentText(p.text[p.lines[j].first:p.lines[j].end]); text != "" {
			texts = append(texts, text)
		}
	}
	if len(texts) == 0 {
		return nil
	}
	return []Comment{{Text: strings.Join(texts, " "), Line: first + 1, EndLine: i}}
}

// behind returns the comment that stands at an offset of a line or behind the whitespace
// there, when nothing else does.
func (p *parser) behind(offset int) []Comment {
	if offset > len(p.text) {
		return nil
	}
	i := p.lineAt(offset)
	end := p.lines[i].end
	at := offset
	for at < end && space(p.text[at]) {
		at++
	}
	if at >= end || p.text[at] != '#' || (at > p.lines[i].first && !space(p.text[at-1])) {
		return nil
	}
	if text := commentText(p.text[at:end]); text != "" {
		return []Comment{{Text: text, Line: i + 1, EndLine: i + 1}}
	}
	return nil
}

// dash reports whether a sequence item starts at an offset of a line that ends at end.
func (p *parser) dash(offset, end int) bool {
	return offset < end && p.text[offset] == '-' && (offset+1 == end || space(p.text[offset+1]))
}

// keyAt reads the key of a mapping that starts at an offset of a line: a plain or a quoted
// scalar and a colon, followed by whitespace or the end of the line. It returns the key and
// the offset behind the colon.
func (p *parser) keyAt(offset, end int) (string, int, bool) {
	if offset >= end {
		return "", 0, false
	}
	colonAt := func(at int) bool {
		return at < end && p.text[at] == ':' && (at+1 == end || space(p.text[at+1]))
	}
	switch p.text[offset] {
	case '"', '\'':
		key, after := p.quoted(offset, end)
		for after < end && space(p.text[after]) {
			after++
		}
		if colonAt(after) {
			return key, after + 1, true
		}
		return "", 0, false
	case '[', '{', '!', '&', '*', '|', '>', '#', '%', '@', '`':
		return "", 0, false
	case '-', '?':
		if offset+1 == end || space(p.text[offset+1]) {
			return "", 0, false
		}
	}
	for at := offset; at < end; at++ {
		if colonAt(at) {
			key := strings.TrimSpace(p.text[offset:at])
			return key, at + 1, key != ""
		}
		if p.text[at] == '#' && at > offset && space(p.text[at-1]) {
			break
		}
	}
	return "", 0, false
}

// block reads the node that starts on a line: a sequence, a mapping, or a value written out.
// It returns the node and the line behind it.
func (p *parser) block(i, depth int) (Node, int) {
	if depth > maxDepth {
		p.tooDeep = true
		return Node{Line: i + 1, EndLine: i + 1}, len(p.lines)
	}
	current := p.lines[i]
	if p.dash(current.first, current.end) {
		return p.sequence(i, depth)
	}
	if _, _, isKey := p.keyAt(current.first, current.end); isKey {
		return p.mapping(i, depth)
	}
	node, next, _ := p.value(i, current.first, current.indent-1, false, depth)
	return node, next
}

func (p *parser) mapping(i, depth int) (Node, int) {
	indent := p.lines[i].indent
	node := Node{Kind: Mapping, Line: i + 1, EndLine: i + 1}
	for i < len(p.lines) && p.lines[i].indent >= indent {
		key, after, isKey := p.keyAt(p.lines[i].first, p.lines[i].end)
		if p.lines[i].indent > indent || !isKey {
			// Something that belongs to nothing: it is passed over.
			i = p.skip(i + 1)
			continue
		}
		entry := Entry{Key: key, Line: i + 1, Comments: p.above(i)}
		value, next, behind := p.value(i, after, indent, true, depth)
		entry.Value = value
		entry.Comments = append(entry.Comments, behind...)
		node.Entries = append(node.Entries, entry)
		node.EndLine = max(node.EndLine, value.EndLine)
		i = p.skip(max(next, i+1))
	}
	return node, i
}

func (p *parser) sequence(i, depth int) (Node, int) {
	indent := p.lines[i].indent
	node := Node{Kind: Sequence, Line: i + 1, EndLine: i + 1}
	for i < len(p.lines) && p.lines[i].indent >= indent {
		current := p.lines[i]
		if current.indent > indent {
			i = p.skip(i + 1)
			continue
		}
		// A sequence may stand at the indentation of its key, so the next key ends it.
		if !p.dash(current.first, current.end) {
			break
		}
		above := p.above(i)
		content := current.first + 1
		for content < current.end && space(p.text[content]) {
			content++
		}
		var item Node
		var next int
		var behind []Comment
		_, _, isKey := p.keyAt(content, current.end)
		if content < current.end && (isKey || p.dash(content, current.end)) {
			// A mapping or a sequence that starts behind the dash is read as if the dash were
			// indentation.
			p.lines[i].first, p.lines[i].indent, p.lines[i].aboveTaken = content, content-current.start, true
			item, next = p.block(i, depth+1)
		} else {
			item, next, behind = p.value(i, current.first+1, indent, false, depth)
		}
		item.Line = i + 1
		item.EndLine = max(item.EndLine, item.Line)
		item.Comments = append(above, behind...)
		node.Items = append(node.Items, item)
		node.EndLine = max(node.EndLine, item.EndLine)
		i = p.skip(max(next, i+1))
	}
	return node, i
}

// properties reads the tags and anchors written at an offset. It returns the tag, when there is
// one that is not of the language itself, and the offset behind them.
func (p *parser) properties(offset, end int) (string, int) {
	tag := ""
	for offset < end && (p.text[offset] == '!' || p.text[offset] == '&') {
		word := offset
		for word < end && !space(p.text[word]) && !strings.ContainsRune(",[]{}\n\r", rune(p.text[word])) {
			word++
		}
		if written := p.text[offset:word]; written[0] == '!' && !strings.HasPrefix(written, "!!") && len(written) > 1 {
			tag = written[1:]
		}
		offset = word
		for offset < end && space(p.text[offset]) {
			offset++
		}
	}
	return tag, offset
}

// value reads the node whose text starts at an offset of line i, or, when nothing stands
// there, on the lines below. parent is the indentation of what the node belongs to: what
// continues the node is indented more. A sequence may also stand at the indentation of the key
// it is the value of, which sameIndent allows. It returns the node, the line behind it and the
// comment behind it on its line.
func (p *parser) value(i, offset, parent int, sameIndent bool, depth int) (Node, int, []Comment) {
	end := p.lines[i].end
	for offset < end && space(p.text[offset]) {
		offset++
	}
	tag, offset := p.properties(offset, end)
	tagged := func(node Node) Node {
		if tag != "" {
			node.Tag = tag
		}
		return node
	}
	empty := offset >= end || (p.text[offset] == '#' && (offset == p.lines[i].first || space(p.text[offset-1])))
	if empty {
		behind := p.behind(offset)
		next := p.skip(i + 1)
		if next < len(p.lines) && (p.lines[next].indent > parent ||
			(sameIndent && p.lines[next].indent == parent && p.dash(p.lines[next].first, p.lines[next].end))) {
			node, after := p.block(next, depth+1)
			return tagged(node), after, behind
		}
		return tagged(Node{Line: i + 1, EndLine: i + 1}), i + 1, behind
	}
	switch p.text[offset] {
	case '|', '>':
		node, next := p.blockScalar(i, offset, parent)
		return tagged(node), next, nil
	case '[', '{':
		node, after := p.flow(offset, depth+1)
		return tagged(node), p.through(i, after), p.behind(after)
	case '"', '\'':
		text, after := p.quoted(offset, len(p.text))
		last := p.lineAt(max(after-1, offset))
		return tagged(Node{Value: text, Quoted: true, Line: i + 1, EndLine: last + 1}), p.through(i, after), p.behind(after)
	}
	// A plain scalar: to the end of the line or to a comment, and on over the lines that are
	// indented more than what it belongs to.
	text, behind := p.plain(offset, end)
	node := Node{Value: text, Alias: strings.HasPrefix(text, "*"), Line: i + 1, EndLine: i + 1}
	next := i + 1
	for len(behind) == 0 && next < len(p.lines) && !p.blank(next) && !p.commentOnly(next) && p.lines[next].indent > parent {
		more, comment := p.plain(p.lines[next].first, p.lines[next].end)
		node.Value += " " + more
		node.EndLine = next + 1
		behind = comment
		next++
	}
	return tagged(node), next, behind
}

// through marks the lines a value runs over as no comments, and returns the line behind it.
func (p *parser) through(i, after int) int {
	last := p.lineAt(max(after-1, 0))
	for j := i + 1; j <= last && j < len(p.lines); j++ {
		p.lines[j].consumed = true
	}
	return max(last, i) + 1
}

// plain reads a plain scalar on one line, and the comment behind it.
func (p *parser) plain(offset, end int) (string, []Comment) {
	for at := offset + 1; at < end; at++ {
		if p.text[at] == '#' && space(p.text[at-1]) {
			return strings.TrimSpace(p.text[offset:at]), p.behind(at)
		}
	}
	return strings.TrimSpace(p.text[offset:end]), nil
}

// blockScalar reads a scalar written as a block: the lines below its header that are indented
// more than what it belongs to.
func (p *parser) blockScalar(i, offset, parent int) (Node, int) {
	folded := p.text[offset] == '>'
	strip, indent := false, -1
	for at := offset + 1; at < p.lines[i].end && !space(p.text[at]); at++ {
		switch c := p.text[at]; {
		case c == '-':
			strip = true
		case c >= '1' && c <= '9':
			indent = parent + int(c-'0')
		}
	}
	node := Node{Block: true, Line: i + 1, EndLine: i + 1}
	var rows []string
	next := i + 1
	for j := i + 1; j < len(p.lines); j++ {
		if p.blank(j) {
			rows = append(rows, "")
			continue
		}
		if indent < 0 {
			indent = p.lines[j].indent
		}
		if p.lines[j].indent <= parent || p.lines[j].indent < indent {
			break
		}
		rows = append(rows, p.text[p.lines[j].start+indent:p.lines[j].end])
		p.lines[j].consumed = true
		node.EndLine, next = j+1, j+1
	}
	// Empty lines behind the last line of text are not part of the scalar.
	rows = rows[:max(node.EndLine-node.Line, 0)]
	var text strings.Builder
	for position, row := range rows {
		text.WriteString(row)
		switch {
		case position == len(rows)-1:
			if !strip {
				text.WriteByte('\n')
			}
		case !folded || row == "" || rows[position+1] == "":
			text.WriteByte('\n')
		default:
			text.WriteByte(' ')
		}
	}
	node.Value = text.String()
	return node, next
}

// quoted reads a scalar in quotes that starts at an offset and ends before limit. It returns
// the text and the offset behind the closing quote, or the limit when there is none.
func (p *parser) quoted(offset, limit int) (string, int) {
	quote := p.text[offset]
	var text strings.Builder
	at := offset + 1
	for at < limit {
		c := p.text[at]
		switch {
		case c == quote && quote == '\'' && at+1 < limit && p.text[at+1] == '\'':
			text.WriteByte('\'')
			at += 2
		case c == quote:
			return text.String(), at + 1
		case c == '\\' && quote == '"' && at+1 < limit:
			at = p.escape(at+1, limit, &text)
		case c == '\n' || c == '\r':
			// A line break in quotes is a space, and the indentation behind it is not text.
			folded := strings.TrimRight(text.String(), " \t")
			text.Reset()
			text.WriteString(folded)
			text.WriteByte(' ')
			for at < limit && (space(p.text[at]) || p.text[at] == '\n' || p.text[at] == '\r') {
				at++
			}
		default:
			text.WriteByte(c)
			at++
		}
	}
	return text.String(), limit
}

// escape resolves the escape whose character stands at an offset, behind the backslash.
func (p *parser) escape(at, limit int, text *strings.Builder) int {
	hex := func(digits int) int {
		value := 0
		for i := 0; i < digits; i++ {
			if at+1+i >= limit {
				return -1
			}
			c := p.text[at+1+i]
			switch {
			case c >= '0' && c <= '9':
				value = value*16 + int(c-'0')
			case c >= 'a' && c <= 'f':
				value = value*16 + int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				value = value*16 + int(c-'A') + 10
			default:
				return -1
			}
		}
		return value
	}
	digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[p.text[at]]
	if digits > 0 {
		value := hex(digits)
		if value < 0 {
			text.WriteByte(p.text[at])
			return at + 1
		}
		// Two escapes that are one character between them, as JSON writes what is beyond the
		// basic plane.
		if digits == 4 && value >= 0xD800 && value < 0xDC00 && at+10 < limit && p.text[at+5] == '\\' && p.text[at+6] == 'u' {
			at += 6
			if low := hex(4); low >= 0xDC00 && low < 0xE000 {
				text.WriteRune(rune(0x10000 + (value-0xD800)<<10 + (low - 0xDC00)))
				return at + 5
			}
			at -= 6
		}
		if value > utf8.MaxRune || (value >= 0xD800 && value < 0xE000) {
			value = utf8.RuneError
		}
		text.WriteRune(rune(value))
		return at + 1 + digits
	}
	switch c := p.text[at]; c {
	case 'n':
		text.WriteByte('\n')
	case 't', '\t':
		text.WriteByte('\t')
	case 'r':
		text.WriteByte('\r')
	case '0':
		text.WriteByte(0)
	case 'a':
		text.WriteByte(7)
	case 'b':
		text.WriteByte(8)
	case 'v':
		text.WriteByte(11)
	case 'f':
		text.WriteByte(12)
	case 'e':
		text.WriteByte(27)
	case 'N':
		text.WriteRune(0x85)
	case '_':
		text.WriteRune(0xA0)
	case 'L':
		text.WriteRune(0x2028)
	case 'P':
		text.WriteRune(0x2029)
	case '\n':
		// A backslash at the end of a line joins it to the next.
		for at+1 < limit && space(p.text[at+1]) {
			at++
		}
	default:
		text.WriteByte(c)
	}
	return at + 1
}

// gap skips whitespace, line breaks and comments inside a flow collection.
func (p *parser) gap(offset int) int {
	for offset < len(p.text) {
		switch c := p.text[offset]; {
		case space(c) || c == '\n' || c == '\r':
			offset++
		case c == '#' && (offset == 0 || space(p.text[offset-1]) || p.text[offset-1] == '\n'):
			for offset < len(p.text) && p.text[offset] != '\n' {
				offset++
			}
		default:
			return offset
		}
	}
	return offset
}

func flowEnd(c byte) bool { return c == ',' || c == ']' || c == '}' }

// flow reads a node in the flow syntax, which is also that of JSON: `[a, b]`, `{k: v}`, a
// scalar. It may span lines. It returns the node and the offset behind it.
func (p *parser) flow(offset, depth int) (Node, int) {
	offset = p.gap(offset)
	tag := ""
	if offset < len(p.text) && (p.text[offset] == '!' || p.text[offset] == '&') {
		tag, offset = p.properties(offset, len(p.text))
		offset = p.gap(offset)
	}
	line := p.lineAt(offset) + 1
	node := Node{Tag: tag, Line: line, EndLine: line}
	if offset >= len(p.text) || flowEnd(p.text[offset]) {
		return node, offset
	}
	ended := func(after int) (Node, int) {
		node.EndLine = p.lineAt(max(after-1, offset)) + 1
		return node, after
	}
	switch p.text[offset] {
	case '[', '{':
		if depth > maxDepth {
			p.tooDeep = true
			return node, len(p.text)
		}
		closing := byte(']')
		node.Kind = Sequence
		if p.text[offset] == '{' {
			closing, node.Kind = '}', Mapping
		}
		at := offset + 1
		for {
			at = p.gap(at)
			if at >= len(p.text) {
				return ended(at)
			}
			if p.text[at] == closing {
				return ended(at + 1)
			}
			if flowEnd(p.text[at]) {
				// A comma between two members, or a bracket that closes nothing.
				at++
				continue
			}
			if node.Kind == Sequence {
				item, after := p.flow(at, depth+1)
				node.Items = append(node.Items, item)
				at = max(after, at+1)
				continue
			}
			entry := Entry{Line: p.lineAt(at) + 1}
			after := at
			if p.text[at] == '"' || p.text[at] == '\'' {
				entry.Key, after = p.quoted(at, len(p.text))
			} else {
				for after < len(p.text) && !flowEnd(p.text[after]) && p.text[after] != '\n' &&
					!(p.text[after] == ':' && (after+1 == len(p.text) || space(p.text[after+1]) || p.text[after+1] == '\n' || p.text[after+1] == '\r' || flowEnd(p.text[after+1]))) {
					after++
				}
				entry.Key = strings.TrimSpace(p.text[at:after])
			}
			after = p.gap(after)
			entry.Value = Node{Line: entry.Line, EndLine: entry.Line}
			if after < len(p.text) && p.text[after] == ':' {
				entry.Value, after = p.flow(after+1, depth+1)
			}
			node.Entries = append(node.Entries, entry)
			at = max(after, at+1)
		}
	case '"', '\'':
		node.Quoted = true
		text, after := p.quoted(offset, len(p.text))
		node.Value = text
		return ended(after)
	}
	// A plain scalar, to the comma or the bracket that ends it. Over a line break it goes on
	// as one text.
	after := offset
	for after < len(p.text) && !flowEnd(p.text[after]) && !(p.text[after] == '#' && after > offset && space(p.text[after-1])) {
		after++
	}
	node.Value = strings.Join(strings.Fields(p.text[offset:after]), " ")
	node.Alias = strings.HasPrefix(node.Value, "*")
	// The scalar ends with its last character, not with the line break behind it.
	last := offset + len(strings.TrimRight(p.text[offset:after], " \t\r\n"))
	node.EndLine = p.lineAt(max(last-1, offset)) + 1
	return node, after
}
