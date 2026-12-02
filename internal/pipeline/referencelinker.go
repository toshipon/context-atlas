package pipeline

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

const referenceLinkerID = "reference-linker"

var (
	// Prose: where an identifier in the text is a mention, not syntax an extractor already read.
	documentPath = jstext.MustCompile(`\.(?:md|markdown|txt|rst|adoc)$`, "i")

	// A name that is one token and carries a mark an ordinary word does not.
	identifier     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{3,}$`)
	identifierMark = regexp.MustCompile(`[._/\d-]`)
	// A name that starts with a numbered key, such as `REQ-001 Backup retention` or `ADR 3: ...`.
	// The key must not run on into a letter or a digit.
	numbered = regexp.MustCompile(`^([A-Z]{2,10})[ -]?(\d{1,6})(?:[^A-Za-z0-9]|$)`)

	tokenRun = regexp.MustCompile(`[A-Za-z0-9_][A-Za-z0-9_./-]*`)
)

const maxEvidencePerEdge = 5

// Prefixes of one token that are looked up. A real identifier has a handful of segments.
const maxPrefixesPerToken = 16

// keysOf returns the ways an entity may be named in prose.
func keysOf(name string) []string {
	var keys []string
	add := func(key string) {
		for _, known := range keys {
			if known == key {
				return
			}
		}
		keys = append(keys, key)
	}
	if identifier.MatchString(name) && identifierMark.MatchString(name) {
		add(name)
	}
	if found := numbered.FindStringSubmatch(name); found != nil {
		word, digits := found[1], found[2]
		plain, _ := strconv.Atoi(digits)
		for _, number := range []string{digits, strconv.Itoa(plain)} {
			add(word + "-" + number)
			add(word + " " + number)
			add(word + number)
		}
	}
	return keys
}

func wordCharacter(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// spacedKeys calls found for every `WORD 123` on a line: two to ten capitals, a space, one to
// six digits, and neither running on into a word character.
func spacedKeys(line string, found func(key string)) {
	for i := 0; i < len(line); i++ {
		if line[i] < 'A' || line[i] > 'Z' || (i > 0 && wordCharacter(line[i-1])) {
			continue
		}
		letters := i
		for letters < len(line) && line[letters] >= 'A' && line[letters] <= 'Z' {
			letters++
		}
		digits := letters + 1
		for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
			digits++
		}
		ok := letters-i >= 2 && letters-i <= 10 && letters < len(line) && line[letters] == ' ' &&
			digits-letters-1 >= 1 && digits-letters-1 <= 6 && (digits == len(line) || !wordCharacter(line[digits]))
		if !ok {
			// No key starts inside this run of capitals: each is preceded by a word character.
			i = letters - 1
			continue
		}
		found(line[i:digits])
		i = digits - 1
	}
}

// What a linker keeps of one line of a document: where it is, what it hashes to, and what on
// it could name an entity. The text of a candidate is not kept, only a hash of it, so that what
// is remembered of a document says no more of it than which names it holds.
type candidateLine struct {
	line int
	hash string
	// For each token that could name something: the places at which the token or what is left
	// of it before a separator ends, longest first, with the hash of that much of it.
	tokens [][]candidate
	// The hashes of the `WORD 123` on the line.
	spaced []string
}

type candidate struct {
	end  int
	hash string
}

// No key is longer than a name may be, so nothing longer is a candidate.
const maxKeyBytes = 200

// keyHash is what stands for a key in what is kept: 64 bits of its hash.
func keyHash(key string) string { return core.ContentHashOf(key)[7:23] }

// candidatesOf returns what on a line could name an entity. `aws_db_instance.orders.arn` names
// `aws_db_instance.orders`: a token is tried whole, then what is left of it before each
// separator. A token with none of the marks a key has cannot name anything.
func candidatesOf(line string) ([][]candidate, []string) {
	var tokens [][]candidate
	for _, run := range tokenRun.FindAllString(line, -1) {
		if !identifierMark.MatchString(run) {
			continue
		}
		var ends []candidate
		for end := min(len(run), maxKeyBytes); end > 0; end-- {
			if end != len(run) && run[end] != '.' && run[end] != '/' && run[end] != '-' {
				continue
			}
			ends = append(ends, candidate{end, keyHash(run[:end])})
		}
		if len(ends) > 0 {
			tokens = append(tokens, ends)
		}
	}
	var spaced []string
	spacedKeys(line, func(key string) { spaced = append(spaced, keyHash(key)) })
	return tokens, spaced
}

// mentionsIn returns the entity IDs named on a line, in the order they are first named. A key
// is matched whole, never as part of a longer token. The work per token is bounded: at most
// maxPrefixesPerToken of its candidates no longer than the longest key are looked up.
func mentionsIn(found candidateLine, entityByKeyHash map[string]string, longestKey int) []string {
	var named []string
	add := func(id string) {
		for _, known := range named {
			if known == id {
				return
			}
		}
		named = append(named, id)
	}
	for _, ends := range found.tokens {
		tried := 0
		for _, tryout := range ends {
			if tryout.end > longestKey {
				continue
			}
			if tried >= maxPrefixesPerToken {
				break
			}
			tried++
			if id, ok := entityByKeyHash[tryout.hash]; ok {
				add(id)
				break
			}
		}
	}
	for _, hash := range found.spaced {
		if id, ok := entityByKeyHash[hash]; ok {
			add(id)
		}
	}
	return named
}

// scanned is what the reference linker keeps of one document.
type scanned struct {
	// Of the whole text.
	hash string
	// The first line that is not blank, as it is quoted.
	first string
	// The lines on which something could name an entity.
	lines []candidateLine
}

// scanMentions works a document through for what it could name. In Markdown a comment is not
// shown, and what a reader cannot see names nothing. Only of a message is the first line kept,
// because only a message is quoted; of any other document nothing readable is kept.
func scanMentions(path string, isMessage bool) func(text core.UntrustedText) any {
	return func(text core.UntrustedText) any {
		content := string(text)
		raw := strings.Split(content, "\n")
		visible := raw
		if IsMarkdown(path) {
			visible = WithoutComments(content)
		}
		first := ""
		lines := []any{}
		for position, line := range visible {
			if isMessage && first == "" && !jstext.IsBlank(line) {
				first = line
			}
			tokens, spaced := candidatesOf(line)
			if len(tokens) == 0 && len(spaced) == 0 {
				continue
			}
			tokenList := make([]any, len(tokens))
			for i, ends := range tokens {
				flat := make([]any, 0, 2*len(ends))
				for _, tryout := range ends {
					flat = append(flat, tryout.end, tryout.hash)
				}
				tokenList[i] = flat
			}
			spacedList := make([]any, len(spaced))
			for i, hash := range spaced {
				spacedList[i] = hash
			}
			// Evidence cites the line as the document holds it, whatever a reader sees of it.
			lines = append(lines, []any{position + 1, core.ContentHashOf(raw[position]), tokenList, spacedList})
		}
		quoted := ""
		if isMessage {
			quoted = SafeText(first, 120)
		}
		return jsonx.Object{
			{Key: "hash", Value: core.ContentHashOf(content)},
			{Key: "first", Value: quoted},
			{Key: "lines", Value: lines},
		}
	}
}

// scannedFrom reads what scanMentions returned, as a run hands it back. The second result is
// false for anything else.
func scannedFrom(value any) (out scanned, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = scanned{}, false
		}
	}()
	object := value.(jsonx.Object)
	hash, _ := object.Get("hash")
	first, _ := object.Get("first")
	lines, _ := object.Get("lines")
	out.hash, out.first = hash.(string), first.(string)
	for _, entry := range lines.([]any) {
		fields := entry.([]any)
		found := candidateLine{line: int(fields[0].(float64)), hash: fields[1].(string)}
		for _, token := range fields[2].([]any) {
			flat := token.([]any)
			var ends []candidate
			for i := 0; i+1 < len(flat); i += 2 {
				ends = append(ends, candidate{int(flat[i].(float64)), flat[i+1].(string)})
			}
			found.tokens = append(found.tokens, ends)
		}
		for _, hash := range fields[3].([]any) {
			found.spaced = append(found.spaced, hash.(string))
		}
		out.lines = append(out.lines, found)
	}
	return out, true
}

// ReferenceLinkerOptions configures the reference linker.
type ReferenceLinkerOptions struct {
	// Entity types that a document locates without being what the document is about: a
	// directory is backed by a file in it, and does not say what that file says. Entities of
	// these types are never the start of a reference.
	TypesWithoutText []string
	// Entity types whose names a document is not taken to mention: a heading of a section is
	// the name of a part of a document, not of what the part is about.
	TypesNotNamed []string
	// Says whether an item is a message, such as a commit message, and gives a short label for
	// it. A message backs no entity. When it names one, that is recorded as a claim about the
	// entity named, with the message as evidence. May be nil.
	Messages func(item core.SourceItem) (label string, ok bool)
}

type referenceLinker struct {
	withoutText map[string]bool
	notNamed    map[string]bool
	messages    func(item core.SourceItem) (string, bool)
}

// NewReferenceLinker returns a linker for what documents name. Where the text that backs one
// entity names another by its identifier, the first references the second, and the edge cites
// the lines of the mention.
//
// That is all it asserts. It does not say why the one is named, so it never produces
// `justified_by`, `satisfies` or any other reading of the mention: that would be an inference,
// and this linker makes none. An identifier that two entities answer to links neither.
func NewReferenceLinker(options ReferenceLinkerOptions) Linker {
	withoutText := map[string]bool{}
	for _, name := range options.TypesWithoutText {
		withoutText[name] = true
	}
	notNamed := map[string]bool{}
	for _, name := range options.TypesNotNamed {
		notNamed[name] = true
	}
	return &referenceLinker{withoutText: withoutText, notNamed: notNamed, messages: options.Messages}
}

func (l *referenceLinker) LinkerID() string { return referenceLinkerID }

type span struct {
	ownerID    string
	start, end int
}

type mention struct {
	from, to string
	evidence []core.Evidence
}

func (l *referenceLinker) Link(input LinkInput) (core.ExtractionResult, error) {
	records := input.Records

	// A key that two entities answer to names neither.
	candidates := map[string][]string{}
	var keyOrder []string
	for _, entity := range records.Entities {
		if l.notNamed[entity.Type] {
			continue
		}
	keys:
		for _, key := range keysOf(entity.Name) {
			ids, seen := candidates[key]
			if !seen {
				keyOrder = append(keyOrder, key)
			}
			for _, id := range ids {
				if id == entity.ID {
					continue keys
				}
			}
			candidates[key] = append(ids, entity.ID)
		}
	}
	// Keys are looked up by their hash, as that is what is kept of a document. Two keys with
	// one hash name neither.
	entityByKeyHash := map[string]string{}
	clashed := map[string]bool{}
	longestKey := 0
	for _, key := range keyOrder {
		if ids := candidates[key]; len(ids) == 1 {
			hash := keyHash(key)
			if _, taken := entityByKeyHash[hash]; taken || clashed[hash] {
				delete(entityByKeyHash, hash)
				clashed[hash] = true
				continue
			}
			entityByKeyHash[hash] = ids[0]
			longestKey = max(longestKey, len(key))
		}
	}
	// What a document could name is worked out once and kept by the run, so that a document
	// that did not change is not read again.
	factsOf := func(item core.SourceItem) (scanned, bool) {
		isMessage := false
		if l.messages != nil {
			_, isMessage = l.messages(item)
		}
		value, ok := input.Facts(item.Locator, scanMentions(item.Locator.Path, isMessage))
		if !ok {
			return scanned{}, false
		}
		return scannedFrom(value)
	}

	// Which entity is backed by which lines of which document.
	evidenceByID := make(map[string]*core.Evidence, len(records.Evidence))
	for i := range records.Evidence {
		evidenceByID[records.Evidence[i].ID] = &records.Evidence[i]
	}
	spans := map[string][]span{}
	for _, entity := range records.Entities {
		if l.withoutText[entity.Type] {
			continue
		}
		for _, evidenceID := range entity.EvidenceIDs {
			cited, found := evidenceByID[evidenceID]
			if !found || !documentPath.MatchString(cited.Locator.Path) {
				continue
			}
			owned := span{ownerID: entity.ID, start: 1, end: math.MaxInt}
			if lines := cited.Locator.Lines; lines != nil {
				owned.start, owned.end = lines.Start, lines.End
			}
			key := itemKey(cited.Locator.SourceID, cited.Locator.Path)
			spans[key] = append(spans[key], owned)
		}
	}

	existing := map[string]bool{}
	for _, edge := range records.Relationships {
		if edge.Type == "references" {
			existing[edge.From+"\n"+edge.To] = true
		}
	}
	mentions := map[string]*mention{}
	var mentionOrder []string
	var evidence []core.Evidence
	var lastItem *core.SourceItem

	for i := range input.Items {
		item := input.Items[i]
		owned, found := spans[itemKey(item.Locator.SourceID, item.Locator.Path)]
		if !found {
			continue
		}
		facts, ok := factsOf(item)
		if !ok {
			continue
		}
		lastItem = &input.Items[i]
		builder := NewRecordBuilder(referenceLinkerID, item, "")

		for _, line := range facts.lines {
			lineNumber := line.line
			named := mentionsIn(line, entityByKeyHash, longestKey)
			if len(named) == 0 {
				continue
			}
			for _, owner := range owned {
				if lineNumber < owner.start || lineNumber > owner.end {
					continue
				}
				for _, target := range named {
					pair := owner.ownerID + "\n" + target
					if target == owner.ownerID || existing[pair] {
						continue
					}
					found, known := mentions[pair]
					if !known {
						found = &mention{from: owner.ownerID, to: target}
						mentions[pair] = found
						mentionOrder = append(mentionOrder, pair)
					}
					if len(found.evidence) >= maxEvidencePerEdge {
						continue
					}
					cited := builder.EvidenceAt(&core.Lines{Start: lineNumber, End: lineNumber}, line.hash, "")
					already := false
					for _, record := range found.evidence {
						already = already || record.ID == cited.ID
					}
					if !already {
						found.evidence = append(found.evidence, cited)
					}
				}
			}
		}
		evidence = append(evidence, builder.Result().Evidence...)
	}

	// Messages: nothing owns their text, so a mention is a fact about what is named.
	var messageRecords core.ExtractionResult
	if l.messages != nil {
		for _, item := range input.Items {
			label, ok := l.messages(item)
			if !ok {
				continue
			}
			facts, ok := factsOf(item)
			if !ok {
				continue
			}
			var targets []string
			seen := map[string]bool{}
			for _, line := range facts.lines {
				for _, id := range mentionsIn(line, entityByKeyHash, longestKey) {
					if !seen[id] {
						seen[id] = true
						targets = append(targets, id)
					}
				}
			}
			if len(targets) == 0 {
				continue
			}
			builder := NewRecordBuilder(referenceLinkerID, item, "")
			cited := builder.EvidenceAt(nil, facts.hash, SafeText(label, 300))
			for _, target := range targets {
				builder.Claim(
					"claim:"+RecordKey(target+"/named-in/"+item.Locator.Path),
					[]string{target},
					SafeText(`Named in `+label+`: "`+facts.first+`".`, 1000),
					Asserted{Evidence: []core.Evidence{cited}},
				)
			}
			named := builder.Result()
			messageRecords.Evidence = append(messageRecords.Evidence, named.Evidence...)
			messageRecords.Claims = append(messageRecords.Claims, named.Claims...)
		}
	}

	if lastItem == nil {
		return messageRecords, nil
	}
	// Edges are not tied to one document; any builder gives them the linker's fields.
	edges := NewRecordBuilder(referenceLinkerID, *lastItem, "")
	for _, pair := range mentionOrder {
		found := mentions[pair]
		edges.Relationship("references", found.from, found.to, Asserted{Evidence: found.evidence})
	}
	return core.ExtractionResult{
		Evidence:      append(evidence, messageRecords.Evidence...),
		Relationships: edges.Result().Relationships,
		Claims:        messageRecords.Claims,
	}, nil
}
