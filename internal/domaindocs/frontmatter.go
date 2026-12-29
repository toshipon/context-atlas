package domaindocs

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// The front matter of a decision record (ADR 0186): a block of `key: value` lines between two
// lines of `---` at the very top of the file. Only the keys below are read, and only in the
// small subset of YAML they need: a scalar, a list in brackets, or a list of `- item` lines.
// Anything else in the block is left alone, and a value that cannot be read is as if it were not
// written: the record is then read as it was before front matter.

// frontValue is one value and the line it is written on.
type frontValue struct {
	value string
	line  int
}

type frontMatter struct {
	// The line of the closing `---`.
	end                                     int
	id, status, date                        frontValue
	tags, supersedes, supersededBy, relates []frontValue
	// The lines under `rules:` and `revisit:`, read by readMaps (ADR 0191, 0192).
	rules, revisit []frontValue
}

// How far down the closing line is looked for: front matter is a header, not a document. The
// rules of a record (ADR 0191) take several lines each.
const maxFrontMatterLines = 200

var (
	frontKey  = regexp.MustCompile(`^([A-Za-z][A-Za-z_-]*)\s*:\s*(.*?)\s*$`)
	frontItem = regexp.MustCompile(`^\s+-\s+(.*?)\s*$`)
	// A date as ISO 8601 writes a day.
	isoDate = regexp.MustCompile(`^\d{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\d|3[01])$`)
	// A tag is one word: letters, digits, `-`, `_` and `.`, in any script.
	tagWord = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._-]{0,39}$`)
	// The ID of a record, or a reference to one: a prefix and a number (`adr-0042`, `ADR 42`,
	// `SPEC_7`), or a number alone.
	recordNumber = regexp.MustCompile(`^(?:([A-Za-z][A-Za-z0-9]{0,15})[-_ ]?)?(\d{1,6})$`)
)

// parseFrontMatter reads the front matter of the lines of a file, if it has any.
func parseFrontMatter(lines []string) (frontMatter, bool) {
	var out frontMatter
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r") != "---" {
		return out, false
	}
	var current *[]frontValue
	var maps *[]frontValue // the list of maps whose lines these are
	for index := 1; index < len(lines) && index <= maxFrontMatterLines; index++ {
		text := strings.TrimRight(lines[index], " \t\r")
		number := index + 1
		if maps != nil && text != "---" && text != "..." && (text == "" || text[0] == ' ' || text[0] == '\t' || text[0] == '-' || text[0] == '#') {
			*maps = append(*maps, frontValue{text, number})
			continue
		}
		maps = nil
		if text == "---" || text == "..." {
			if number == 2 {
				// An empty block is a thematic break, not front matter.
				return frontMatter{}, false
			}
			out.end = number
			return out, true
		}
		if found := frontItem.FindStringSubmatch(text); found != nil && current != nil {
			*current = append(*current, frontValue{unquoted(found[1]), number})
			continue
		}
		current = nil
		found := frontKey.FindStringSubmatch(text)
		if found == nil {
			continue
		}
		key := strings.ReplaceAll(jstext.ToLower(found[1]), "-", "_")
		value := found[2]
		var list *[]frontValue
		switch key {
		case "id":
			out.id = frontValue{unquoted(value), number}
		case "status":
			out.status = frontValue{unquoted(value), number}
		case "date":
			out.date = frontValue{unquoted(value), number}
		case "tags":
			list = &out.tags
		case "supersedes":
			list = &out.supersedes
		case "superseded_by":
			list = &out.supersededBy
		case "relates", "related":
			list = &out.relates
		case "rules", "revisit":
			// A list of maps, on the lines below; anything on the line itself is not read.
			into := &out.rules
			if key == "revisit" {
				into = &out.revisit
			}
			if value == "" {
				maps = into
			} else if value != "[]" {
				*into = append(*into, frontValue{"- " + value, number})
			}
		}
		if list == nil {
			continue
		}
		if value == "" {
			current = list
			continue
		}
		inner := value
		if strings.HasPrefix(inner, "[") && strings.HasSuffix(inner, "]") {
			inner = inner[1 : len(inner)-1]
		}
		for _, part := range strings.Split(inner, ",") {
			if part = unquoted(part); part != "" {
				*list = append(*list, frontValue{part, number})
			}
		}
	}
	return frontMatter{}, false
}

func unquoted(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && (text[0] == '"' || text[0] == '\'') && text[len(text)-1] == text[0] {
		text = text[1 : len(text)-1]
	}
	return strings.TrimSpace(text)
}

// recordName reads the ID of a record, or a reference to one, as the name of its key: `adr-0042`
// for `ADR 0042`. A number alone takes the prefix given. The second result is false for
// anything else.
func recordName(text, prefix string) (string, bool) {
	found := recordNumber.FindStringSubmatch(strings.TrimSpace(text))
	if found == nil {
		return "", false
	}
	if found[1] != "" {
		prefix = jstext.ToLower(found[1])
	}
	return prefix + "-" + found[2], true
}

// tagsOf keeps the tags that are one word each, lower-cased, once each.
func tagsOf(values []frontValue) []frontValue {
	var out []frontValue
	seen := map[string]bool{}
	for _, one := range values {
		tag := jstext.ToLower(one.value)
		if !tagWord.MatchString(tag) || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, frontValue{tag, one.line})
	}
	return out
}

// frontMatterRecords adds what the front matter of a record states beyond its ID and its
// status: its date, its tags, and one claim for each record it says it supersedes, is
// superseded by or relates to. The decision-relations linker turns the last into edges once
// every record is known (ADR 0186).
func frontMatterRecords(records *pipeline.RecordBuilder, id string, front frontMatter) {
	cite := func(value frontValue, summary string) pipeline.Asserted {
		lines := core.Lines{Start: value.line, End: value.line}
		return pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, summary)}}
	}
	if isoDate.MatchString(front.date.value) {
		records.Claim("claim:"+id+"/date", []string{id}, "Recorded date: "+front.date.value+".", cite(front.date, "Date"))
	}
	if tags := tagsOf(front.tags); len(tags) > 0 {
		names := make([]string, len(tags))
		for i, tag := range tags {
			names[i] = tag.value
		}
		lines := core.Lines{Start: tags[0].line, End: tags[len(tags)-1].line}
		records.Claim("claim:"+id+"/tags", []string{id}, "Tags: "+strings.Join(names, ", ")+".",
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, "Tags")}})
	}
	key := strings.TrimPrefix(id, "decision:")
	scope := key[:strings.LastIndexByte(key, '/')+1]
	prefix := prefixOf(key)
	for _, relation := range FrontMatterRelations {
		var list []frontValue
		switch relation.Key {
		case "supersedes":
			list = front.supersedes
		case "superseded_by":
			list = front.supersededBy
		case "relates":
			list = front.relates
		}
		seen := map[string]bool{}
		for _, one := range list {
			name, ok := recordName(one.value, prefix)
			if !ok {
				continue
			}
			target := "decision:" + pipeline.RecordKey(scope+name)
			if target == id || seen[target] {
				continue
			}
			seen[target] = true
			records.Claim("claim:"+id+"/"+relation.Key+"/"+target, []string{id},
				"The record says it "+relation.Says+" "+strings.TrimPrefix(target, "decision:")+".", cite(one, relation.Key))
		}
	}
}

// FrontMatterRelation is a key of front matter that names other records.
type FrontMatterRelation struct {
	// The key, as the claims of it are named: claim:<record>/<key>/<other record>.
	Key string
	// What the claim says the record does.
	Says string
}

// FrontMatterRelations are the keys of front matter that name other records.
var FrontMatterRelations = []FrontMatterRelation{
	{Key: "supersedes", Says: "supersedes"},
	{Key: "superseded_by", Says: "is superseded by"},
	{Key: "relates", Says: "relates to"},
}
