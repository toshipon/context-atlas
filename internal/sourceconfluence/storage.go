package sourceconfluence

import (
	"encoding/xml"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/workitem"
)

// The API gives the body of a page or of a comment in the storage format: markup with
// elements of its own for links, images and macros. What a reader sees of it is written out
// here as lines that can be cited: a heading as a heading, a paragraph as a line, a list item
// as a line, a row of a table as a line, an empty line between blocks.
//
// Nothing of the markup is passed on, and nothing is run. A macro is read for the text it
// holds, or named where it stands; what it would show when a page is rendered (the text of
// another page, a query, a script) is not worked out. An element this does not know is read
// for the text inside it. What comes out is text from a source like any other.

const (
	// Deeper than anyone writes. What is nested further is left out.
	maxDepth = 60
	// Elements and runs of text that are read of one body.
	maxNodes = 200_000
	// Of the text that is written of one body. The rest is left out, at the end of a line.
	maxBodyBytes = 512 * 1024
	// An address longer than this is not written out.
	maxAddressBytes = 2000
)

type node struct {
	// In lower case, with its prefix, as in `ac:link`. Empty for a run of text.
	name     string
	text     string
	attrs    map[string]string
	children []*node
}

// converter is what the text of a body depends on besides the body.
type converter struct {
	// The key of the space the body belongs to: a link that names no space leads into it.
	space string
	// The host of the site. An address on it that has the shape of a page's is that page. Empty
	// means any host.
	host string
}

// The namespaces of the format, where a body declares them instead of using the prefixes bare.
func prefixOf(space string) string {
	switch {
	case space == "" || !strings.Contains(space, "/"):
		return space
	case strings.HasSuffix(space, "/resource/identifier"):
		return "ri"
	case strings.HasSuffix(space, "/content"):
		return "ac"
	}
	return "other"
}

func nameOf(name xml.Name) string {
	if prefix := prefixOf(name.Space); prefix != "" {
		return strings.ToLower(prefix + ":" + name.Local)
	}
	return strings.ToLower(name.Local)
}

// Elements that are written without an end. The list the standard library has for this names
// `link`, which here is an element with content (`ac:link`): a name is matched without its
// prefix.
var withoutAnEnd = []string{"br", "hr", "img", "col", "wbr", "area", "base", "meta", "input", "param"}

// readable makes text one the reader of markup accepts: a character it would refuse becomes a
// space.
func readable(text string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || r == 0xFFFE || r == 0xFFFF || (r < 0x20 && r != '\t' && r != '\n' && r != '\r') {
			return ' '
		}
		return r
	}, text)
}

// What is missing of a body that was not read whole: it goes on after what is read of
// anything, or it is not markup that can be read.
const (
	tooLarge    = workitem.ReasonTooLarge
	unsupported = workitem.ReasonUnsupported
)

// parse reads markup into a tree. The second result says what is missing when not all of it
// was read: it is not well formed, or nested too deep or too long.
func parse(storage string) (*node, string) {
	decoder := xml.NewDecoder(strings.NewReader(readable(storage)))
	decoder.Strict = false
	decoder.AutoClose = withoutAnEnd
	// Named characters, as in `&nbsp;`. A body cannot declare one of its own: a declaration is
	// not read.
	decoder.Entity = xml.HTMLEntity
	root := &node{}
	stack := []*node{root}
	count, missing, skipped := 0, "", 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return root, unsupported
		}
		switch found := token.(type) {
		case xml.StartElement:
			if skipped > 0 {
				skipped++
				continue
			}
			if len(stack) > maxDepth {
				missing, skipped = tooLarge, 1
				continue
			}
			if count++; count > maxNodes {
				return root, tooLarge
			}
			made := &node{name: nameOf(found.Name), attrs: map[string]string{}}
			for _, attribute := range found.Attr {
				made.attrs[nameOf(attribute.Name)] = attribute.Value
			}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, made)
			stack = append(stack, made)
		case xml.EndElement:
			if skipped > 0 {
				skipped--
				continue
			}
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if skipped > 0 {
				continue
			}
			if count++; count > maxNodes {
				return root, tooLarge
			}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, &node{text: string(found)})
		}
	}
	return root, missing
}

// ---------------------------------------------------------------------------------------------
// Text
// ---------------------------------------------------------------------------------------------

// unseen reports whether a character ends a line or cannot be seen.
func unseen(r rune) bool {
	return unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp) || r == utf8.RuneError
}

// spaced is text as it stands within a line: every character that ends a line or cannot be
// seen is a space.
func spaced(text string) string {
	return strings.Map(func(r rune) rune {
		if unseen(r) {
			return ' '
		}
		return r
	}, text)
}

// oneLine is text on one line: runs of spaces are one, and none stands at either end.
func oneLine(text string) string { return strings.Join(strings.Fields(spaced(text)), " ") }

// label is text that stands for a link or an image: one line that cannot end what it stands in.
func label(text string) string {
	return oneLine(strings.Map(func(r rune) rune {
		if r == '[' || r == ']' {
			return ' '
		}
		return r
	}, text))
}

var (
	blockNames = map[string]bool{
		"p": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "ul": true, "ol": true, "li": true,
		"blockquote": true, "pre": true, "table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true, "th": true,
		"hr": true, "div": true, "ac:layout": true, "ac:layout-section": true, "ac:layout-cell": true, "ac:rich-text-body": true,
		"ac:task-list": true, "ac:task": true,
	}
	// What is not for a reader: what a browser runs, what an editor shows only while a page is
	// written, and the parts of a macro and of a link that say how, not what.
	droppedNames = map[string]bool{
		"script": true, "style": true, "head": true, "iframe": true, "object": true, "embed": true, "noscript": true, "template": true,
		"ac:placeholder": true, "ac:parameter": true, "ac:default-parameter": true, "ac:adf-attribute": true, "ac:adf-fallback": true,
		"ac:task-id": true, "ac:task-status": true,
	}
	headingLevel = map[string]int{"h1": 1, "h2": 2, "h3": 3, "h4": 4, "h5": 5, "h6": 6}
)

func isMacro(n *node) bool { return n.name == "ac:structured-macro" || n.name == "ac:macro" }

func (n *node) child(name string) *node {
	for _, child := range n.children {
		if child.name == name {
			return child
		}
	}
	return nil
}

// parameter is the value of a parameter of a macro.
func (n *node) parameter(name string) string {
	for _, child := range n.children {
		if child.name == "ac:parameter" && child.attrs["ac:name"] == name {
			return oneLine(raw(child))
		}
	}
	return ""
}

// raw is all text beneath a node, as it is.
func raw(n *node) string {
	if n.name == "" {
		return n.text
	}
	var out strings.Builder
	for _, child := range n.children {
		out.WriteString(raw(child))
	}
	return out.String()
}

func dropped(n *node) bool { return droppedNames[n.name] || strings.HasPrefix(n.name, "ri:") }

func isBlock(n *node) bool {
	switch {
	case n.name == "":
		return false
	case blockNames[n.name]:
		return true
	case isMacro(n):
		return n.child("ac:rich-text-body") != nil || n.child("ac:plain-text-body") != nil
	case dropped(n):
		return false
	}
	for _, child := range n.children {
		if isBlock(child) {
			return true
		}
	}
	return false
}

// blocks is the lines of a run of nodes, with an empty line between two blocks. What stands
// within a line between two blocks is a paragraph.
func (c converter) blocks(children []*node) []string {
	var out []string
	add := func(lines []string) {
		if len(lines) == 0 {
			return
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	var run []*node
	for _, child := range children {
		switch {
		case dropped(child):
		case isBlock(child):
			add(c.paragraph(run))
			run = nil
			add(c.block(child))
		default:
			run = append(run, child)
		}
	}
	add(c.paragraph(run))
	return out
}

// paragraph is the lines of what stands within a line: one, unless a break divides it.
func (c converter) paragraph(run []*node) []string {
	var text strings.Builder
	for _, child := range run {
		c.inline(child, &text)
	}
	var out []string
	for _, line := range strings.Split(text.String(), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// words is what stands within a line beneath a node, on one line.
func (c converter) words(children []*node) string {
	return strings.Join(c.paragraph(children), " ")
}

// without returns lines without the empty ones.
func without(lines []string) []string {
	var out []string
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// item is the lines of an entry of a list: its blocks follow each other without an empty
// line, so that a list stays one block. The first line carries the mark.
func (c converter) item(mark string, children []*node) []string {
	lines := without(c.blocks(children))
	for position := range lines {
		if position == 0 {
			lines[position] = mark + lines[position]
		} else {
			lines[position] = "  " + lines[position]
		}
	}
	return lines
}

// fenced is text whose lines are kept as they are, between two lines that nothing in it can
// be taken for.
func fenced(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.Trim(strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && r != ' ' && unseen(r) {
			return ' '
		}
		return r
	}, text), "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	longest, current := 0, 0
	for _, r := range text {
		if r == '`' {
			current++
			longest = max(longest, current)
		} else {
			current = 0
		}
	}
	fence := strings.Repeat("`", max(3, longest+1))
	out := []string{fence}
	for _, line := range strings.Split(text, "\n") {
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return append(out, fence)
}

// rows collects the rows of a table, through the parts a table is divided into.
func rows(n *node, into *[]*node) {
	for _, child := range n.children {
		switch child.name {
		case "tr":
			*into = append(*into, child)
		case "thead", "tbody", "tfoot":
			rows(child, into)
		}
	}
}

// block is the lines of one block.
func (c converter) block(n *node) []string {
	if level, heading := headingLevel[n.name]; heading {
		text := c.words(n.children)
		if text == "" {
			return nil
		}
		// The title of the page is the first heading of its document; the headings of its body
		// stand beneath it.
		return []string{strings.Repeat("#", min(level+1, 6)) + " " + text}
	}
	switch n.name {
	case "hr":
		return []string{"---"}
	case "pre":
		return fenced(raw(n))
	case "ul", "ol":
		var out []string
		for _, child := range n.children {
			if child.name == "li" {
				out = append(out, c.item("- ", child.children)...)
			}
		}
		return out
	case "ac:task-list":
		var out []string
		for _, task := range n.children {
			if task.name != "ac:task" {
				continue
			}
			mark := "- [ ] "
			if status := task.child("ac:task-status"); status != nil && oneLine(raw(status)) == "complete" {
				mark = "- [x] "
			}
			if body := task.child("ac:task-body"); body != nil {
				out = append(out, c.item(mark, body.children)...)
			}
		}
		return out
	case "blockquote":
		lines := c.blocks(n.children)
		for position := range lines {
			lines[position] = strings.TrimRight("> "+lines[position], " ")
		}
		return lines
	case "table":
		var found []*node
		rows(n, &found)
		var out []string
		for _, row := range found {
			var cells []*node
			for _, cell := range row.children {
				if cell.name == "th" || cell.name == "td" {
					cells = append(cells, cell)
				}
			}
			texts := make([]string, len(cells))
			empty := true
			for position, cell := range cells {
				texts[position] = strings.Join(without(c.blocks(cell.children)), " ")
				empty = empty && texts[position] == ""
			}
			switch {
			case empty:
			case len(cells) == 2 && cells[0].name == "th" && cells[1].name == "td" && texts[0] != "":
				// A heading and a value: a row that says what something is.
				out = append(out, strings.TrimRight(texts[0]+": "+texts[1], " "))
			default:
				out = append(out, strings.Join(texts, " | "))
			}
		}
		return out
	}
	if isMacro(n) {
		name := n.attrs["ac:name"]
		if body := n.child("ac:plain-text-body"); body != nil && (name == "code" || name == "noformat") {
			return fenced(raw(body))
		}
		if body := n.child("ac:rich-text-body"); body != nil {
			return c.blocks(body.children)
		}
		// Text a macro is given to work on, such as markup or a query, is not what it shows.
		return []string{macroMark(name)}
	}
	return c.blocks(n.children)
}

var (
	notInAName  = regexp.MustCompile(`[^a-z0-9]+`)
	datePattern = regexp.MustCompile(`^[0-9T:.Z+-]{1,40}$`)
	issueKey    = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,14}$`)
	spaceKey    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,254}$`)
	// The address of a page, and of an issue of the tracker that belongs to the same product.
	pageAddress  = regexp.MustCompile(`^(?:/wiki)?/spaces/([A-Za-z][A-Za-z0-9_]{0,254})/pages/([1-9][0-9]{0,18})(?:/[^/]*)?/?$`)
	issueAddress = regexp.MustCompile(`^/browse/([A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,14})/?$`)
)

// macroMark says that a macro stands here, by its name. What it would show is not known.
func macroMark(name string) string {
	name = strings.Trim(notInAName.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(name) > 40 {
		name = name[:40]
	}
	if name == "" {
		name = "unnamed"
	}
	return "[macro: " + name + "]"
}

// linked writes words that lead somewhere.
func linked(words, fallback, target string) string {
	if words = label(words); words == "" {
		words = label(fallback)
	}
	return "[" + words + "](" + target + ")"
}

// address writes a link that is given by an address. An address of a page of the site is
// written as the document it is, and one of an issue as the issue; any other address of the
// web is kept; anything else is not an address a reader is led to, and only the words stand.
func (c converter) address(words, href string) string {
	href = strings.TrimSpace(href)
	parsed, err := url.Parse(href)
	web := err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
	if err == nil && parsed.Opaque == "" && parsed.User == nil && (web || (parsed.Scheme == "" && parsed.Host == "")) {
		here := !web || c.host == "" || strings.EqualFold(parsed.Host, c.host)
		if found := pageAddress.FindStringSubmatch(parsed.Path); found != nil && here {
			key := found[1] + "/" + found[2]
			if words == href {
				words = ""
			}
			return linked(words, key, "doc:"+key)
		}
		if found := issueAddress.FindStringSubmatch(parsed.Path); found != nil {
			if words == href {
				words = ""
			}
			return linked(words, found[1], "issue:"+found[1])
		}
	}
	safe := web && len(href) <= maxAddressBytes && strings.IndexFunc(href, func(r rune) bool {
		return unseen(r) || r == '(' || r == ')' || r == '<' || r == '>' || r == '[' || r == ']' || r == '\\'
	}) < 0
	switch {
	case !safe:
		return label(words)
	case label(words) == "" || words == href:
		return href
	}
	return linked(words, "", href)
}

// inline writes what stands within a line. A break is a line feed; no other character of what
// is written ends a line.
func (c converter) inline(n *node, out *strings.Builder) {
	inner := func() string { return c.words(n.children) }
	switch {
	case n.name == "":
		out.WriteString(spaced(n.text))
	case dropped(n):
	case n.name == "br":
		out.WriteByte('\n')
	case n.name == "a":
		out.WriteString(c.address(inner(), n.attrs["href"]))
	case n.name == "ac:link":
		words := inner()
		var resource *node
		for _, child := range n.children {
			if strings.HasPrefix(child.name, "ri:") {
				resource = child
				break
			}
		}
		switch {
		case resource == nil:
			out.WriteString(label(words))
		case resource.name == "ri:page":
			title, space := oneLine(resource.attrs["ri:content-title"]), resource.attrs["ri:space-key"]
			if space == "" {
				space = c.space
			}
			if title == "" || !spaceKey.MatchString(space) {
				out.WriteString(label(words))
				break
			}
			// A page is named by its title within its space. Which page that is, is for
			// whoever knows every page of the space.
			out.WriteString(linked(words, title, "doc:"+space+"?title="+url.QueryEscape(title)))
		case resource.name == "ri:attachment":
			if words == "" {
				words = resource.attrs["ri:filename"]
			}
			out.WriteString(label(words))
		case resource.name == "ri:url":
			out.WriteString(c.address(words, resource.attrs["ri:value"]))
		case resource.name == "ri:user":
			// Who is meant is not read: an account is a person.
			out.WriteString("@user")
		default:
			out.WriteString(label(words))
		}
	case n.name == "ac:image" || n.name == "img":
		name := n.attrs["alt"]
		if attachment := n.child("ri:attachment"); attachment != nil {
			name = attachment.attrs["ri:filename"]
		}
		if name = label(name); name != "" {
			out.WriteString("[image: " + name + "]")
		} else {
			out.WriteString("[image]")
		}
	case n.name == "ac:emoticon":
		if shown := oneLine(n.attrs["ac:emoji-fallback"]); shown != "" {
			out.WriteString(label(shown))
		} else if name := label(n.attrs["ac:name"]); name != "" {
			out.WriteString("(" + name + ")")
		}
	case n.name == "time":
		if at := n.attrs["datetime"]; datePattern.MatchString(at) {
			out.WriteString(at)
		}
	case isMacro(n):
		name := n.attrs["ac:name"]
		switch key := n.parameter("key"); {
		case name == "status":
			out.WriteString(label(n.parameter("title")))
		case name == "jira" && issueKey.MatchString(key):
			out.WriteString(key)
		default:
			out.WriteString(macroMark(name))
		}
	default:
		for _, child := range n.children {
			c.inline(child, out)
		}
	}
}

// textOf returns what a reader sees of a body, as lines that end with a line feed. The second
// result is empty when that is all of it. Otherwise it says what is missing: the body is
// nested deeper or is longer than is read (too_large), or it is not well formed (unsupported).
func textOf(storage string, c converter) (string, string) {
	root, missing := parse(storage)
	var out strings.Builder
	pending := 0
	for _, line := range c.blocks(root.children) {
		if line == "" {
			pending++
			continue
		}
		if out.Len()+pending+len(line)+1 > maxBodyBytes {
			missing = tooLarge
			break
		}
		out.WriteString(strings.Repeat("\n", pending))
		pending = 0
		out.WriteString(line + "\n")
	}
	return out.String(), missing
}
