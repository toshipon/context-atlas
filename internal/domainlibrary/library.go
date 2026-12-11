// Package domainlibrary reads the documents of a library: the pages of a wiki, the files of a
// drive, and the spaces and folders they lie in. It reads the text form every such source
// writes (the workitem package) and knows no source by name.
//
// What it records is what the library itself holds as structure: that a document exists, what
// it lies in, the type and the labels the library gives it, what is attached to it, the
// comments that belong to it, and the links it makes to other documents of the same library.
// What a document says is not asserted here; whether it is a decision record is read by the
// documentation domain.
package domainlibrary

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const (
	extractorID    = "library-documents"
	linkerID       = "library-links"
	documentType   = "library:document"
	collectionType = "library:collection"

	maxEvidencePerEdge = 5
	// A claim cites at most this many documents (core.EvidenceRules allows 100).
	maxCited = 100
	// Links that are read from one document.
	maxLinksPerDocument = 500
)

// Definition is the vocabulary of the library domain.
func Definition() *core.DomainDefinition {
	return &core.DomainDefinition{
		ID:          "library",
		Version:     "0.1.0",
		Description: "Documents kept outside a tree of files, such as pages of a wiki and files of a drive, and what they lie in",
		EntityTypes: []core.EntityTypeDefinition{
			{
				Name: documentType, Description: "A document of a library, such as a page or a file of a drive",
				Visualization: &core.VisualizationHint{Group: "Library", Shape: "rectangle", Color: "#4c78a8"},
			},
			{
				Name: collectionType, Description: "What documents of a library lie in, such as a space or a folder",
				Visualization: &core.VisualizationHint{Group: "Library", Shape: "round-rectangle", Color: "#8c8c8c"},
			},
		},
		RelationshipTypes: []core.RelationshipTypeDefinition{},
	}
}

// New builds the library domain: an extractor for documents and collections, and a linker for
// what needs the whole project (what exists, what lies in what, what belongs to which).
func New() (core.DomainAdapter, pipeline.Linker) {
	return core.DomainAdapter{Definition: Definition(), Extractors: []core.Extractor{documentExtractor{}}}, linker{}
}

// entityID is the ID of a document or a collection. `#` introduces a line range in an evidence
// ID, so a key that holds one is written with `/`.
func entityID(kind, key string) string {
	return kind + ":" + pipeline.RecordKey(strings.ReplaceAll(key, "#", "/"))
}

// ---------------------------------------------------------------------------------------------
// One document
// ---------------------------------------------------------------------------------------------

type documentExtractor struct{}

func (documentExtractor) ExtractorID() string { return extractorID }

func (documentExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == workitem.DocumentMediaType || item.MediaType == workitem.CollectionMediaType
}

// Extract reads one document or collection. It becomes an entity backed by its body, named by
// its key and described by its title. The type, the labels and the attachments its library
// records are claims that cite their own lines. Nothing is read from the body.
func (documentExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	parsed, ok := workitem.Parse(content)
	kind, entityType, what := workitem.KindDocument, documentType, "Document"
	if item.MediaType == workitem.CollectionMediaType {
		kind, entityType, what = workitem.KindCollection, collectionType, "Collection"
	}
	if !ok || parsed.Kind != kind {
		return core.ExtractionResult{}, errors.New("not a " + kind + " of a library")
	}
	records := pipeline.NewRecordBuilder(extractorID, item, content)
	id := entityID(parsed.Kind, parsed.Key)
	name := pipeline.SafeText(parsed.Key, 200)
	// What backs it is what it says, its body; what its header names is recorded by the claims
	// and the edges that cite those lines. So the header is never read as the document naming
	// what it lies in. Without a body, its key line.
	backing := core.Lines{Start: 1, End: 1}
	if parsed.BodyLine > 0 {
		backing = core.Lines{Start: parsed.BodyLine, End: lineCount(content)}
	}
	records.Entity(id, entityType, name, pipeline.SafeText(parsed.Title, 500, what+" "+name+"."), "",
		pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&backing, name)}})

	recorded := func(field, part, statement string) {
		line := parsed.Line(field)
		if line == 0 {
			return
		}
		records.Claim("claim:"+id+"/"+part, []string{id}, pipeline.SafeText(statement, 1000),
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: line, End: line}, field)}})
	}
	recorded("Type", "type", "Recorded type: "+pipeline.SafeText(parsed.Type, 200)+".")
	recorded("Labels", "labels", "Labels: "+pipeline.SafeText(strings.Join(parsed.Labels, ", "), 800)+".")
	if count := len(parsed.Attachments); count > 0 {
		// The lines of the attachments follow one another.
		lines := core.Lines{Start: parsed.AttachmentLines[0], End: parsed.AttachmentLines[count-1]}
		records.Claim("claim:"+id+"/attachments", []string{id},
			pipeline.SafeText(name+" has "+countOf(count, "attachment", "attachments")+": "+strings.Join(parsed.Attachments, "; ")+".", 1000),
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, "Attachments")}})
	}
	return records.Result(), nil
}

// lineCount is the number of the last line of a text.
func lineCount(text string) int { return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1 }

func countOf(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// ---------------------------------------------------------------------------------------------
// The whole project
// ---------------------------------------------------------------------------------------------

type linker struct{}

func (linker) LinkerID() string { return linkerID }

var (
	// A link a source writes to another of its documents, by key or by title within a scope:
	// `[text](doc:ENG/120)`, `[text](doc:ENG?title=Backup+policy)`.
	docLink = regexp.MustCompile(`\]\(doc:([A-Za-z0-9][A-Za-z0-9._/@#-]{0,199})(?:\?title=([^)\s]{1,1000}))?\)`)
	// A message beneath a document: `<document>/comments/<id>.<ext>`, also `inline-comments`.
	belowDocument = regexp.MustCompile(`^(.+)/(?:comments|inline-comments)/[^/]+$`)
	extension     = regexp.MustCompile(`\.[^./]+$`)
)

// unescape reads a title as a link writes it: `+` for a space and `%XX` for a byte. False for
// text that is not written so.
func unescape(text string) (string, bool) {
	var out strings.Builder
	for at := 0; at < len(text); at++ {
		switch c := text[at]; {
		case c == '+':
			out.WriteByte(' ')
		case c == '%':
			if at+2 >= len(text) {
				return "", false
			}
			value, err := strconv.ParseUint(text[at+1:at+3], 16, 8)
			if err != nil {
				return "", false
			}
			out.WriteByte(byte(value))
			at += 2
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), true
}

type keptLink struct {
	// The key it names, or the scope and the title.
	key, scope, title string
	line              int
	hash              string
}

// kept is what the linker keeps of one document: its header, the links of its body, and
// hashes. Not the text.
type kept struct {
	// Empty when the text is not one with a header.
	kind, key, in, container, title, on, part, reason string
	inLine                                            int
	inHash                                            string
	links                                             []keptLink
	// Of the whole text.
	hash string
}

func scan(text core.UntrustedText) any {
	content := string(text)
	raw := strings.Split(content, "\n")
	hashOf := func(line int) string {
		if line >= 1 && line <= len(raw) {
			return core.ContentHashOf(raw[line-1])
		}
		return core.ContentHashOf("")
	}
	out := jsonx.Object{{Key: "hash", Value: core.ContentHashOf(content)}}
	parsed, ok := workitem.Parse(content)
	if !ok {
		return out
	}
	links := []any{}
	if parsed.BodyLine > 0 {
	lines:
		for position := parsed.BodyLine; position <= len(raw); position++ {
			for _, found := range docLink.FindAllStringSubmatch(raw[position-1], -1) {
				if len(links) >= maxLinksPerDocument {
					break lines
				}
				link := []any{found[1], "", "", position, hashOf(position)}
				if found[2] != "" {
					title, ok := unescape(found[2])
					if !ok {
						continue
					}
					link = []any{"", found[1], title, position, hashOf(position)}
				}
				links = append(links, link)
			}
		}
	}
	inLine := parsed.Line("In")
	return append(out,
		jsonx.Member{Key: "kind", Value: parsed.Kind}, jsonx.Member{Key: "key", Value: parsed.Key},
		jsonx.Member{Key: "in", Value: parsed.In}, jsonx.Member{Key: "container", Value: parsed.Container}, jsonx.Member{Key: "title", Value: parsed.Title},
		jsonx.Member{Key: "inLine", Value: float64(inLine)}, jsonx.Member{Key: "inHash", Value: hashOf(inLine)},
		jsonx.Member{Key: "on", Value: parsed.On}, jsonx.Member{Key: "part", Value: parsed.Part}, jsonx.Member{Key: "reason", Value: parsed.Reason},
		jsonx.Member{Key: "links", Value: links})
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
	out.hash = text("hash")
	out.kind, out.key, out.in, out.container, out.title = text("kind"), text("key"), text("in"), text("container"), text("title")
	out.on, out.part, out.reason, out.inHash = text("on"), text("part"), text("reason"), text("inHash")
	if line, present := object.Get("inLine"); present {
		out.inLine = int(line.(float64))
	}
	if links, present := object.Get("links"); present {
		for _, entry := range links.([]any) {
			fields := entry.([]any)
			out.links = append(out.links, keptLink{
				key: fields[0].(string), scope: fields[1].(string), title: fields[2].(string), line: int(fields[3].(float64)), hash: fields[4].(string),
			})
		}
	}
	// The hash is there, and empty of a text with a secret.
	_, hashed := object.Get("hash")
	return out, hashed
}

// placeOf is how what a document lies in is named: the title the source gives it, or its key.
func (k kept) placeOf() string {
	if k.container != "" {
		return k.container
	}
	return k.in
}

type found struct {
	item    core.SourceItem
	kept    kept
	id      string
	builder *pipeline.RecordBuilder
}

type edge struct {
	from, to string
	evidence []core.Evidence
}

// within is the key of something in one source: keys are unique within a source only.
func within(sourceID, key string) string { return sourceID + "\n" + key }

// scopeOf is what a document's title is unique within: its key up to the last `/`. Empty for a
// key that has none.
func scopeOf(key string) string {
	if at := strings.LastIndexByte(key, '/'); at > 0 {
		return key[:at]
	}
	return ""
}

// Link adds what one document cannot know.
//
//   - A document or a collection that names what it lies in is part of it, and the edge cites
//     the line. What it lies in that is not in the index is an `unknown` claim.
//   - A link of a body to another document of the same source, by key or by its title, becomes
//     a `references` edge that cites the line. A link that names nothing indexed names nothing.
//   - The comments of a document become one claim, which cites them.
//   - A part that its source could not read becomes an `unknown` claim.
//
// What it needs of a document it works out once and lets the run keep, so that a document
// that did not change is not read again.
func (linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	entities := map[string]bool{}
	for _, entity := range input.Records.Entities {
		entities[entity.ID] = true
	}
	factsOf := func(item core.SourceItem) (kept, bool) {
		value, ok := input.Facts(item.Locator, scan)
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

	// What was indexed, by key and by title within a source, and by where its documents are.
	var all []*found
	byKey, byTitle, byPath := map[string]*found{}, map[string]*found{}, map[string]*found{}
	claim := func(index map[string]*found, key string, entry *found) {
		if _, twice := index[key]; twice {
			index[key] = nil
			return
		}
		index[key] = entry
	}
	for _, item := range input.Items {
		if item.MediaType != workitem.DocumentMediaType && item.MediaType != workitem.CollectionMediaType {
			continue
		}
		facts, ok := factsOf(item)
		if !ok || (facts.kind != workitem.KindDocument && facts.kind != workitem.KindCollection) || !entities[entityID(facts.kind, facts.key)] {
			continue
		}
		entry := &found{item: item, kept: facts, id: entityID(facts.kind, facts.key)}
		entry.builder = builderFor(item)
		source := item.Locator.SourceID
		claim(byKey, within(source, facts.key), entry)
		if facts.kind == workitem.KindDocument && facts.title != "" {
			claim(byTitle, within(source, scopeOf(facts.key)+"\n"+facts.title), entry)
		}
		byPath[within(source, extension.ReplaceAllString(item.Locator.Path, ""))] = entry
		all = append(all, entry)
	}
	if len(all) == 0 {
		return core.ExtractionResult{}, nil
	}

	type relation struct{ kind, pair string }
	edges := map[relation]*edge{}
	var edgeOrder []relation
	cite := func(kind string, from, to *found, line int, hash, summary string) {
		key := relation{kind, from.id + "\n" + to.id}
		held, known := edges[key]
		if !known {
			held = &edge{from: from.id, to: to.id}
			edges[key] = held
			edgeOrder = append(edgeOrder, key)
		}
		if len(held.evidence) >= maxEvidencePerEdge {
			return
		}
		cited := from.builder.EvidenceAt(&core.Lines{Start: line, End: line}, hash, summary)
		for _, known := range held.evidence {
			if known.ID == cited.ID {
				return
			}
		}
		held.evidence = append(held.evidence, cited)
	}

	for _, entry := range all {
		source := entry.item.Locator.SourceID
		if byKey[within(source, entry.kept.key)] != entry {
			continue
		}
		name := pipeline.SafeText(entry.kept.key, 200)
		if in := entry.kept.in; in != "" {
			if parent := byKey[within(source, in)]; parent != nil && parent != entry {
				cite("part_of", entry, parent, entry.kept.inLine, entry.kept.inHash, "In")
			} else {
				entry.builder.Claim("claim:"+entry.id+"/in", []string{entry.id},
					pipeline.SafeText(name+" lies in "+in+" ("+pipeline.SafeText(entry.kept.placeOf(), 200)+"), which is not in this index. What it holds is not recorded.", 1000),
					pipeline.Asserted{Status: core.Unknown})
			}
		}
		for _, link := range entry.kept.links {
			var target *found
			if link.key != "" {
				target = byKey[within(source, link.key)]
			} else {
				target = byTitle[within(source, link.scope+"\n"+link.title)]
			}
			if target != nil && target != entry {
				cite("references", entry, target, link.line, link.hash, "")
			}
		}
	}

	// What belongs to a document: comments, and the parts that could not be read.
	type belonging struct {
		evidence []core.Evidence
		count    int
	}
	belongings := map[string]*belonging{}
	var belongingOrder []string
	parentOf := map[string]*found{}
	for _, item := range input.Items {
		source := item.Locator.SourceID
		switch item.MediaType {
		case workitem.CommentMediaType:
			below := belowDocument.FindStringSubmatch(item.Locator.Path)
			if below == nil {
				continue
			}
			parent := byPath[within(source, below[1])]
			label, labelled := workitem.MessageLabel(item)
			if parent == nil || parent.kept.kind != workitem.KindDocument || !labelled {
				continue
			}
			facts, ok := factsOf(item)
			if !ok {
				continue
			}
			whole := builderFor(item).EvidenceAt(nil, facts.hash, pipeline.SafeText(label, 300))
			held, known := belongings[parent.id]
			if !known {
				held = &belonging{}
				belongings[parent.id] = held
				belongingOrder = append(belongingOrder, parent.id)
				parentOf[parent.id] = parent
			}
			held.count++
			if len(held.evidence) < maxCited {
				held.evidence = append(held.evidence, whole)
			}
		case workitem.GapMediaType:
			facts, ok := factsOf(item)
			if !ok || facts.kind != workitem.KindGap {
				continue
			}
			parent := byKey[within(source, facts.on)]
			if parent == nil {
				continue
			}
			builderFor(item).Claim("claim:"+parent.id+"/unread/"+pipeline.RecordKey(strings.ReplaceAll(facts.part, " ", "-")), []string{parent.id},
				pipeline.SafeText("The "+facts.part+" of "+parent.kept.key+" could not be read when this was indexed ("+facts.reason+"). None of it is recorded.", 1000),
				pipeline.Asserted{Status: core.Unknown})
		}
	}

	structure := builderFor(all[0].item)
	for _, key := range edgeOrder {
		held := edges[key]
		structure.Relationship(key.kind, held.from, held.to, pipeline.Asserted{Evidence: held.evidence})
	}
	sort.Strings(belongingOrder)
	for _, id := range belongingOrder {
		held := belongings[id]
		statement := pipeline.SafeText(parentOf[id].kept.key, 200) + " has " + countOf(held.count, "comment", "comments") + "."
		if held.count > len(held.evidence) {
			statement += " The first " + strconv.Itoa(len(held.evidence)) + " are cited."
		}
		structure.Claim("claim:"+id+"/comments", []string{id}, statement, pipeline.Asserted{Evidence: held.evidence})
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
