// Package domaintracker reads the items of a tracker: issues, changes proposed for review, and
// the comments and commits that belong to them. It reads the text form every tracker source
// writes (the workitem package) and knows no tracker by name.
//
// What it records is what the tracker itself holds as structure: that an item exists, the state
// and the type the tracker gives it, the links the tracker keeps, which comments and commits
// belong to it. What an item says in its text is not asserted; it is evidence a reader can open.
package domaintracker

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const (
	extractorID = "tracker-items"
	linkerID    = "tracker-links"
	changeType  = "tracker:change"

	maxEvidencePerEdge = 5
	// A claim cites at most this many documents (core.EvidenceRules allows 100).
	maxCited = 100
	// Mentions of other items that are read from one document.
	maxMentionsPerDocument = 500
)

// Definition is the vocabulary of the tracker domain. An issue is a core type; a change is not.
func Definition() *core.DomainDefinition {
	return &core.DomainDefinition{
		ID:          "tracker",
		Version:     "0.1.0",
		Description: "Issues and proposed changes of a tracker, with the comments and commits that belong to them",
		EntityTypes: []core.EntityTypeDefinition{{
			Name: changeType, Description: "A change proposed for review, such as a pull request",
			Visualization: &core.VisualizationHint{Group: "Tracker", Shape: "round-rectangle", Color: "#54a24b"},
		}},
		RelationshipTypes: []core.RelationshipTypeDefinition{},
	}
}

// New builds the tracker domain: an extractor for items, and a linker for what needs the whole
// project (which items exist, and what belongs to which).
func New() (core.DomainAdapter, pipeline.Linker) {
	return core.DomainAdapter{Definition: Definition(), Extractors: []core.Extractor{itemExtractor{}}}, linker{}
}

// entityID is the ID of an item. `#` introduces a line range in an evidence ID, so a key that
// holds one is written with `/`.
func entityID(kind, key string) string {
	return kind + ":" + pipeline.RecordKey(strings.ReplaceAll(key, "#", "/"))
}

func isItem(kind string) bool { return kind == workitem.KindIssue || kind == workitem.KindChange }

// ---------------------------------------------------------------------------------------------
// One item
// ---------------------------------------------------------------------------------------------

type itemExtractor struct{}

func (itemExtractor) ExtractorID() string { return extractorID }

func (itemExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == workitem.ItemMediaType
}

// Extract reads one issue or change. The item becomes an entity backed by its whole document.
// That it exists is a fact; so are the state, the type and the labels its tracker records, each
// a claim that cites its own line. Nothing is read from the body.
func (itemExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	parsed, ok := workitem.Parse(content)
	if !ok || !isItem(parsed.Kind) {
		return core.ExtractionResult{}, errors.New("not an item of a tracker")
	}
	records := pipeline.NewRecordBuilder(extractorID, item, content)
	id := entityID(parsed.Kind, parsed.Key)
	entityType, what := "issue", "Issue"
	if parsed.Kind == workitem.KindChange {
		entityType, what = changeType, "Change"
	}
	name := pipeline.SafeText(parsed.Key, 200)
	records.Entity(id, entityType, name, pipeline.SafeText(parsed.Title, 500, what+" "+name+"."), "",
		pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(nil, name)}})

	recorded := func(field, part, statement string) {
		line := parsed.Line(field)
		if line == 0 {
			return
		}
		records.Claim("claim:"+id+"/"+part, []string{id}, pipeline.SafeText(statement, 1000),
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: line, End: line}, field)}})
	}
	recorded("State", "state", "Recorded state: "+pipeline.SafeText(parsed.State, 200)+".")
	recorded("Type", "type", "Recorded type: "+pipeline.SafeText(parsed.Type, 200)+".")
	recorded("Labels", "labels", "Labels: "+pipeline.SafeText(strings.Join(parsed.Labels, ", "), 800)+".")
	return records.Result(), nil
}

// ---------------------------------------------------------------------------------------------
// The whole project
// ---------------------------------------------------------------------------------------------

type linker struct{}

func (linker) LinkerID() string { return linkerID }

var (
	// A key that ends in such a number: `scope#12`.
	numberedKey = regexp.MustCompile(`^(.+)#([1-9][0-9]{0,14})$`)
	// A document beneath an item: `<item>/comments/<id>.<ext>`, also `reviews` and `commits`.
	belowItem = regexp.MustCompile(`^(.+)/(comments|reviews|commits)/[^/]+$`)
	extension = regexp.MustCompile(`\.[^./]+$`)
)

type mention struct {
	number string
	line   int
	// Of the line as the document holds it.
	hash string
}

func wordCharacter(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// numbersIn finds the numbers a line names as `#12`: the way an item is named by its number
// alone, beside other items of the same scope. The mark must not end a longer token, and the
// number must not run on into one.
func numbersIn(line string, found func(number string) bool) {
	for at := 0; at < len(line); at++ {
		if line[at] != '#' || (at > 0 && (wordCharacter(line[at-1]) || line[at-1] == '/' || line[at-1] == '#' || line[at-1] == '&')) {
			continue
		}
		end := at + 1
		for end < len(line) && line[end] >= '0' && line[end] <= '9' {
			end++
		}
		digits := line[at+1 : end]
		if len(digits) == 0 || len(digits) > 15 || digits[0] == '0' || (end < len(line) && wordCharacter(line[end])) {
			continue
		}
		if !found(digits) {
			return
		}
		at = end - 1
	}
}

type keptLink struct {
	relation, key string
	line          int
	hash          string
}

// kept is what the linker keeps of one document: the header of an item or of a gap, the numbers
// the text names, and hashes. Not the text.
type kept struct {
	// Empty when the document is not one a tracker source writes with a header.
	kind                  string
	key, on, part, reason string
	links                 []keptLink
	mentions              []mention
	// Of the whole text.
	hash string
	// The first line that is not blank, as it is quoted.
	first string
}

// scan works a document through. In Markdown a comment is not shown, and what a reader cannot
// see names nothing.
func scan(path string, withHeader bool) func(text core.UntrustedText) any {
	return func(text core.UntrustedText) any {
		content := string(text)
		raw := strings.Split(content, "\n")
		visible := raw
		if pipeline.IsMarkdown(path) {
			visible = pipeline.WithoutComments(content)
		}
		hashOf := func(line int) string {
			if line >= 1 && line <= len(raw) {
				return core.ContentHashOf(raw[line-1])
			}
			return core.ContentHashOf("")
		}
		first := ""
		mentions := []any{}
		for position, line := range visible {
			// Only a message is quoted, so only of a message is a line kept.
			if !withHeader && first == "" && !jstext.IsBlank(line) {
				first = line
			}
			numbersIn(line, func(number string) bool {
				mentions = append(mentions, []any{number, position + 1, hashOf(position + 1)})
				return len(mentions) < maxMentionsPerDocument
			})
		}
		quoted := ""
		if !withHeader {
			quoted = pipeline.SafeText(first, 120)
		}
		out := jsonx.Object{
			{Key: "hash", Value: core.ContentHashOf(content)},
			{Key: "first", Value: quoted},
			{Key: "mentions", Value: mentions},
		}
		if parsed, ok := workitem.Parse(content); withHeader && ok {
			links := make([]any, len(parsed.Links))
			for position, link := range parsed.Links {
				links[position] = []any{link.Relation, link.Key, parsed.LinkLines[position], hashOf(parsed.LinkLines[position])}
			}
			out = append(out,
				jsonx.Member{Key: "kind", Value: parsed.Kind}, jsonx.Member{Key: "key", Value: parsed.Key}, jsonx.Member{Key: "on", Value: parsed.On},
				jsonx.Member{Key: "part", Value: parsed.Part}, jsonx.Member{Key: "reason", Value: parsed.Reason}, jsonx.Member{Key: "links", Value: links})
		}
		return out
	}
}

// keptFrom reads what scan returned, as a run hands it back. The second result is false for
// anything else.
func keptFrom(value any) (out kept, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = kept{}, false
		}
	}()
	object := value.(jsonx.Object)
	text := func(key string) string {
		found, _ := object.Get(key)
		value, _ := found.(string)
		return value
	}
	out.hash, out.first = text("hash"), text("first")
	out.kind, out.key, out.on, out.part, out.reason = text("kind"), text("key"), text("on"), text("part"), text("reason")
	mentions, _ := object.Get("mentions")
	for _, entry := range mentions.([]any) {
		fields := entry.([]any)
		out.mentions = append(out.mentions, mention{number: fields[0].(string), line: int(fields[1].(float64)), hash: fields[2].(string)})
	}
	if links, present := object.Get("links"); present {
		for _, entry := range links.([]any) {
			fields := entry.([]any)
			out.links = append(out.links, keptLink{relation: fields[0].(string), key: fields[1].(string), line: int(fields[2].(float64)), hash: fields[3].(string)})
		}
	}
	// The hash is there, and empty of a text with a secret.
	_, hashed := object.Get("hash")
	return out, hashed
}

type foundItem struct {
	item core.SourceItem
	kept kept
	id   string
	// The evidence of each line cited so far, so a line is one record.
	builder *pipeline.RecordBuilder
}

type edge struct {
	from, to string
	evidence []core.Evidence
}

func countOf(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// Link adds what one document cannot know.
//
//   - A link the tracker keeps, and a number that names another item of the same scope, become
//     a `references` edge that cites the line. A link to an item that is not in the index
//     becomes an `unknown` claim: the item is known to exist and nothing else about it is.
//   - The comments and the commits of an item become one claim each, which cites them. A
//     comment or a commit that names another item is recorded as a claim about that item.
//   - A part of an item that its source could not read becomes an `unknown` claim.
//
// What it needs of a document it works out once and lets the run keep, so that a document
// that did not change is not read again.
func (linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	entities := map[string]bool{}
	for _, entity := range input.Records.Entities {
		entities[entity.ID] = true
	}
	factsOf := func(item core.SourceItem) (kept, bool) {
		withHeader := item.MediaType == workitem.ItemMediaType || item.MediaType == workitem.GapMediaType
		value, ok := input.Facts(item.Locator, scan(item.Locator.Path, withHeader))
		if !ok {
			return kept{}, false
		}
		return keptFrom(value)
	}

	var builders []*pipeline.RecordBuilder
	builderFor := func(item core.SourceItem) *pipeline.RecordBuilder {
		builder := pipeline.NewRecordBuilder(linkerID, item, "")
		builders = append(builders, builder)
		return builder
	}

	// The items that were indexed, by key and by where their documents are.
	var items []*foundItem
	byKey := map[string]*foundItem{}
	byPath := map[string]*foundItem{}
	for _, item := range input.Items {
		if item.MediaType != workitem.ItemMediaType {
			continue
		}
		facts, ok := factsOf(item)
		if !ok || !isItem(facts.kind) || !entities[entityID(facts.kind, facts.key)] {
			continue
		}
		found := &foundItem{item: item, kept: facts, id: entityID(facts.kind, facts.key)}
		found.builder = builderFor(item)
		// A key two documents claim names neither.
		if _, twice := byKey[facts.key]; twice {
			byKey[facts.key] = nil
			continue
		}
		byKey[facts.key] = found
		byPath[itemKey(item.Locator.SourceID, extension.ReplaceAllString(item.Locator.Path, ""))] = found
		items = append(items, found)
	}
	if len(items) == 0 {
		return core.ExtractionResult{}, nil
	}
	// sibling returns the item a number names beside another: the one whose key has the same
	// scope and that number.
	sibling := func(of *foundItem, number string) *foundItem {
		scope := numberedKey.FindStringSubmatch(of.kept.key)
		if scope == nil || scope[2] == number {
			return nil
		}
		return byKey[scope[1]+"#"+number]
	}

	edges := map[string]*edge{}
	var edgeOrder []string
	cite := func(from, to *foundItem, line int, hash, summary string) {
		pair := from.id + "\n" + to.id
		found, known := edges[pair]
		if !known {
			found = &edge{from: from.id, to: to.id}
			edges[pair] = found
			edgeOrder = append(edgeOrder, pair)
		}
		if len(found.evidence) >= maxEvidencePerEdge {
			return
		}
		cited := from.builder.EvidenceAt(&core.Lines{Start: line, End: line}, hash, summary)
		for _, known := range found.evidence {
			if known.ID == cited.ID {
				return
			}
		}
		found.evidence = append(found.evidence, cited)
	}

	for _, found := range items {
		if byKey[found.kept.key] != found {
			continue
		}
		name := pipeline.SafeText(found.kept.key, 200)
		missing := map[string]bool{}
		for _, link := range found.kept.links {
			target := byKey[link.key]
			switch {
			case link.key == found.kept.key:
			case target != nil:
				cite(found, target, link.line, link.hash, pipeline.SafeText(link.relation, 300))
			case !missing[link.key]:
				missing[link.key] = true
				found.builder.Claim("claim:"+found.id+"/link/"+pipeline.RecordKey(link.key), []string{found.id},
					pipeline.SafeText(name+" is linked to "+link.key+" ("+pipeline.SafeText(link.relation, 200)+"), which is not in this index. What it says is not recorded.", 1000),
					pipeline.Asserted{Status: core.Unknown})
			}
		}
		for _, named := range found.kept.mentions {
			if target := sibling(found, named.number); target != nil {
				cite(found, target, named.line, named.hash, "")
			}
		}
	}

	// What belongs to an item: comments and commits, and the parts that could not be read.
	type belonging struct {
		evidence []core.Evidence
		count    int
	}
	belongings := map[string]*belonging{}
	var belongingOrder []string
	for _, item := range input.Items {
		switch item.MediaType {
		case workitem.CommentMediaType, workitem.CommitMediaType:
			below := belowItem.FindStringSubmatch(item.Locator.Path)
			if below == nil {
				continue
			}
			parent := byPath[itemKey(item.Locator.SourceID, below[1])]
			label, labelled := workitem.MessageLabel(item)
			if parent == nil || !labelled {
				continue
			}
			facts, ok := factsOf(item)
			if !ok {
				continue
			}
			builder := builderFor(item)
			whole := builder.EvidenceAt(nil, facts.hash, pipeline.SafeText(label, 300))
			part := "comments"
			if item.MediaType == workitem.CommitMediaType {
				part = "commits"
			}
			group := parent.id + "\n" + part
			held, known := belongings[group]
			if !known {
				held = &belonging{}
				belongings[group] = held
				belongingOrder = append(belongingOrder, group)
			}
			held.count++
			if len(held.evidence) < maxCited {
				held.evidence = append(held.evidence, whole)
			}
			// A message that names another item says something about that item.
			named := map[string]bool{}
			for _, found := range facts.mentions {
				target := sibling(parent, found.number)
				if target == nil || named[target.id] {
					continue
				}
				named[target.id] = true
				builder.Claim("claim:"+pipeline.RecordKey(target.id+"/named-in/"+item.Locator.Path), []string{target.id},
					pipeline.SafeText(`Named in `+label+`: "`+facts.first+`".`, 1000),
					pipeline.Asserted{Evidence: []core.Evidence{whole}})
			}
		case workitem.GapMediaType:
			facts, ok := factsOf(item)
			if !ok || facts.kind != workitem.KindGap {
				continue
			}
			parent := byKey[facts.on]
			if parent == nil {
				continue
			}
			builderFor(item).Claim("claim:"+parent.id+"/unread/"+pipeline.RecordKey(strings.ReplaceAll(facts.part, " ", "-")), []string{parent.id},
				pipeline.SafeText("The "+facts.part+" of "+parent.kept.key+" could not be read when this was indexed ("+facts.reason+"). What they say is not recorded.", 1000),
				pipeline.Asserted{Status: core.Unknown})
		}
	}

	structure := builderFor(items[0].item)
	for _, pair := range edgeOrder {
		found := edges[pair]
		structure.Relationship("references", found.from, found.to, pipeline.Asserted{Evidence: found.evidence})
	}
	sort.Strings(belongingOrder)
	for _, group := range belongingOrder {
		held := belongings[group]
		id, part, _ := strings.Cut(group, "\n")
		var parent *foundItem
		for _, found := range items {
			if found.id == id {
				parent = found
			}
		}
		statement := pipeline.SafeText(parent.kept.key, 200) + " has " + countOf(held.count, part[:len(part)-1], part) + "."
		if held.count > len(held.evidence) {
			statement += " The first " + strconv.Itoa(len(held.evidence)) + " are cited."
		}
		structure.Claim("claim:"+id+"/"+part, []string{id}, statement, pipeline.Asserted{Evidence: held.evidence})
	}

	var merged core.ExtractionResult
	for _, builder := range builders {
		result := builder.Result()
		merged.Evidence = append(merged.Evidence, result.Evidence...)
		merged.Relationships = append(merged.Relationships, result.Relationships...)
		merged.Claims = append(merged.Claims, result.Claims...)
	}
	return merged, nil
}

func itemKey(sourceID, path string) string { return sourceID + "\n" + path }
