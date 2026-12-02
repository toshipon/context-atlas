package domainfeatures

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// ---------------------------------------------------------------------------------------------
// The commands of a README and the code that implements them (ADR 0055, 0062, 0081)
// ---------------------------------------------------------------------------------------------

// A command is a capability named by a program and a word, the program the name of two of them
// at least: shown is one, located by the first line it is shown on.
type shownCommand struct {
	entity  *core.Entity
	locator core.Locator
	line    int
}

// word is what the command does, as its name says it: the word after the program.
func (c shownCommand) word() string { return strings.Fields(c.entity.Name)[1] }

// commandsAmong are the commands of the capabilities, each name once, in the order the README
// shows them. locate gives where an evidence is.
func commandsAmong(entities []*core.Entity, locate func(evidenceID string) (core.Locator, bool)) []shownCommand {
	programs := map[string]int{}
	var all []shownCommand
	for _, entity := range entities {
		if entity.Type != "capability" {
			continue
		}
		words := strings.Fields(entity.Name)
		if len(words) < 2 || len(words) > 3 {
			continue
		}
		programs[words[0]]++
		one := shownCommand{entity: entity}
		if len(entity.EvidenceIDs) > 0 {
			if locator, found := locate(entity.EvidenceIDs[0]); found {
				one.locator = locator
				if locator.Lines != nil {
					one.line = locator.Lines.Start
				}
			}
		}
		all = append(all, one)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].locator.Path != all[j].locator.Path {
			return jstext.Less(all[i].locator.Path, all[j].locator.Path)
		}
		return all[i].line < all[j].line
	})
	seen := map[string]bool{}
	var out []shownCommand
	for _, one := range all {
		if programs[strings.Fields(one.entity.Name)[0]] < 2 || seen[one.entity.Name] {
			continue
		}
		seen[one.entity.Name] = true
		out = append(out, one)
	}
	return out
}

// The extensions of a file of code that may implement a command, and the names every package
// has, which implement none by their name.
var (
	codeExtensions = []string{".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py", ".rb", ".rs", ".java", ".kt", ".swift", ".cs", ".php"}
	commonNames    = map[string]bool{"index": true, "main": true, "mod": true, "__init__": true, "lib": true}
	testMarks      = []string{"_test.", ".test.", ".spec.", ".e2e."}
	testDirs       = map[string]bool{"test": true, "tests": true, "__tests__": true}
)

// codeName is the name of a file of code without its extension, and false for a file that is
// not code or is a test.
func codeName(path string) (string, bool) {
	segments := strings.Split(path, "/")
	for _, directory := range segments[:len(segments)-1] {
		if testDirs[directory] {
			return "", false
		}
	}
	base := segments[len(segments)-1]
	for _, mark := range testMarks {
		if strings.Contains(base, mark) {
			return "", false
		}
	}
	if strings.HasPrefix(base, "test_") {
		return "", false
	}
	for _, extension := range codeExtensions {
		if name, found := strings.CutSuffix(base, extension); found && name != "" {
			return name, true
		}
	}
	return "", false
}

// That the code named for the word of a command implements it: read from the names alone.
const confidenceImplements = 0.6

// linkCommands records that the code named for the word of each command implements it: a file
// of code of that name, and a directory of that name that holds code.
func linkCommands(input pipeline.LinkInput, evidenceByID map[string]core.Evidence) core.ExtractionResult {
	var entities []*core.Entity
	for i := range input.Records.Entities {
		entities = append(entities, &input.Records.Entities[i])
	}
	locate := func(id string) (core.Locator, bool) {
		evidence, found := evidenceByID[id]
		return evidence.Locator, found
	}
	commands := commandsAmong(entities, locate)
	if len(commands) == 0 {
		return core.ExtractionResult{}
	}
	type code struct {
		id, path string
		evidence core.Evidence
	}
	files := map[string][]code{}
	directories := map[string][]code{}
	holdsCode := map[string]bool{}
	for _, entity := range entities {
		if entity.Type != "code:file" || len(entity.EvidenceIDs) == 0 {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		name, isCode := codeName(evidence.Locator.Path)
		if !found || !isCode {
			continue
		}
		holdsCode[evidence.Locator.SourceID+"\n"+parentPath(evidence.Locator.Path)] = true
		if !commonNames[name] {
			files[name] = append(files[name], code{entity.ID, evidence.Locator.Path, evidence})
		}
	}
	for _, entity := range entities {
		if entity.Type != "code:directory" || len(entity.EvidenceIDs) == 0 || entity.Name == "." {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		if !found || !holdsCode[evidence.Locator.SourceID+"\n"+entity.Name] {
			continue
		}
		name := entity.Name[strings.LastIndexByte(entity.Name, '/')+1:]
		directories[name] = append(directories[name], code{entity.ID, entity.Name, evidence})
	}
	itemOf := map[string]core.SourceItem{}
	for _, item := range input.Items {
		itemOf[item.Locator.SourceID+"\n"+item.Locator.Path] = item
	}
	// The files of code that say the usage of a command, "<program> <word> …", where it is
	// defined: worked out of each file once and kept by the run.
	usages := map[string][]usageAt{}
	for _, entity := range entities {
		if entity.Type != "code:file" || len(entity.EvidenceIDs) == 0 {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		if _, isCode := codeName(evidence.Locator.Path); !found || !isCode {
			continue
		}
		item, listed := itemOf[evidence.Locator.SourceID+"\n"+evidence.Locator.Path]
		if !listed {
			continue
		}
		value, readable := input.Facts(item.Locator, scanUsages)
		if !readable {
			continue
		}
		for _, said := range usagesFrom(value) {
			said.id, said.item = entity.ID, item
			key := said.program + " " + said.word
			usages[key] = append(usages[key], said)
		}
	}
	var out core.ExtractionResult
	for _, command := range commands {
		shown, found := evidenceByID[command.entity.EvidenceIDs[0]]
		item, listed := itemOf[command.locator.SourceID+"\n"+command.locator.Path]
		if !found || !listed {
			continue
		}
		builder := pipeline.NewRecordBuilder(linkerID, item, "")
		linked := map[string]bool{}
		for _, list := range [][]code{directories[command.word()], files[command.word()]} {
			sort.SliceStable(list, func(i, j int) bool { return jstext.Less(list[i].path, list[j].path) })
			for _, implementing := range list {
				if implementing.evidence.Locator.SourceID != shown.Locator.SourceID {
					continue
				}
				linked[implementing.id] = true
				builder.Relationship("implements", implementing.id, command.entity.ID, inferred(confidenceImplements, shown, implementing.evidence))
			}
		}
		words := strings.Fields(command.entity.Name)
		for _, said := range usages[words[0]+" "+words[1]] {
			if linked[said.id] || said.item.Locator.SourceID != shown.Locator.SourceID {
				continue
			}
			linked[said.id] = true
			defined := pipeline.NewRecordBuilder(linkerID, said.item, "")
			usage := defined.EvidenceAt(&core.Lines{Start: said.line, End: said.line}, said.hash, pipeline.SafeText("usage of "+command.entity.Name, 300))
			out.Evidence = append(out.Evidence, defined.Result().Evidence...)
			builder.Relationship("implements", said.id, command.entity.ID, inferred(confidenceImplements, shown, usage))
		}
		result := builder.Result()
		out.Relationships = append(out.Relationships, result.Relationships...)
		out.Evidence = append(out.Evidence, result.Evidence...)
	}
	return out
}

// A line of code that says the usage of a command where the command is defined, as
// `usage: "atlas init [--adapter <name>]"`: its program and its word.
var usageLine = regexp.MustCompile(`\busage\s*[:=]\s*["'\x60]([A-Za-z][\w.-]*) ([a-z][\w-]*)`)

// usageAt is a usage a file of code says, at a line whose hash is kept.
type usageAt struct {
	program, word, hash string
	line                int
	id                  string
	item                core.SourceItem
}

// scanUsages works a file of code through for the usages of commands it says: the program,
// the word, the line and the hash of the line. Nothing else of the file is kept.
func scanUsages(text core.UntrustedText) any {
	usages := []any{}
	for position, line := range strings.Split(string(text), "\n") {
		// A comment that shows a usage defines nothing.
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") {
			continue
		}
		if found := usageLine.FindStringSubmatch(line); found != nil && len(usages) < maxUsagesPerFile {
			usages = append(usages, []any{found[1], found[2], position + 1, core.ContentHashOf(line)})
		}
	}
	return jsonx.Object{{Key: "usages", Value: usages}}
}

// How many usages of one file are kept.
const maxUsagesPerFile = 200

// usagesFrom reads what scanUsages returned, as a run hands it back; what has another shape
// says none.
func usagesFrom(value any) []usageAt {
	object, isObject := value.(jsonx.Object)
	if !isObject {
		return nil
	}
	list, _ := object.Get("usages")
	items, _ := list.([]any)
	var out []usageAt
	for _, item := range items {
		fields, isList := item.([]any)
		if !isList || len(fields) != 4 {
			continue
		}
		program, okProgram := fields[0].(string)
		word, okWord := fields[1].(string)
		line, okLine := fields[2].(float64)
		hash, okHash := fields[3].(string)
		if okProgram && okWord && okLine && okHash && line >= 1 {
			out = append(out, usageAt{program: program, word: word, line: int(line), hash: hash})
		}
	}
	return out
}

func parentPath(path string) string {
	if at := strings.LastIndexByte(path, '/'); at >= 0 {
		return path[:at]
	}
	return "."
}

// What a command is, past the code named for it (ADR 0115): read from the records, at most so
// many of each.
const (
	testsShown     = 8
	decisionsShown = 5
)

// packagesOf are the directories of the code that implements a command: a directory itself,
// and the directory a file is part of, each once, in the order of their names.
func packagesOf(graph *core.Graph, code []Cited, cite func(*core.Entity, string) Cited) []Cited {
	seen := map[string]bool{}
	var out []Cited
	add := func(entity *core.Entity) {
		if entity != nil && entity.Type == "code:directory" && !seen[entity.ID] {
			seen[entity.ID] = true
			out = append(out, cite(entity, core.Inference))
		}
	}
	for _, implementing := range code {
		if implementing.Kind == "code:directory" {
			add(graph.Entity(implementing.ID))
			continue
		}
		for _, edge := range graph.RelationshipsOf(implementing.ID) {
			if edge.Type == "part_of" && edge.From == implementing.ID {
				add(graph.Entity(edge.To))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(out[i].Name, out[j].Name) })
	return out
}

// testsNamed are the files of tests whose name holds the word of a command as a word of its
// own (serve_test.go, cli_serve_test.go, serve.e2e.ts), in the order of their paths.
func testsNamed(entities []*core.Entity, word string, cite func(*core.Entity, string) Cited) []Cited {
	var out []Cited
	for _, entity := range entities {
		if entity.Type != "code:file" {
			continue
		}
		if _, isCode := codeName(entity.Name); isCode || !isTest(entity.Name) {
			continue
		}
		base := entity.Name[strings.LastIndexByte(entity.Name, '/')+1:]
		words := strings.FieldsFunc(jstext.ToLower(base), func(r rune) bool { return !('a' <= r && r <= 'z' || '0' <= r && r <= '9') })
		for _, one := range words {
			if one == jstext.ToLower(word) {
				out = append(out, cite(entity, core.Inference))
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(out[i].Name, out[j].Name) })
	return out[:min(len(out), testsShown)]
}

// isTest says whether a path is of a file of tests of code.
func isTest(path string) bool {
	segments := strings.Split(path, "/")
	base := segments[len(segments)-1]
	code := false
	for _, extension := range codeExtensions {
		code = code || strings.HasSuffix(base, extension)
	}
	if !code {
		return false
	}
	for _, directory := range segments[:len(segments)-1] {
		if testDirs[directory] {
			return true
		}
	}
	for _, mark := range testMarks {
		if strings.Contains(base, mark) {
			return true
		}
	}
	return strings.HasPrefix(base, "test_")
}

// decisionsAbout are the decision records about a command: those with a relationship to it or
// to the code that implements it, and those whose title names it, the most related first.
func decisionsAbout(graph *core.Graph, entities []*core.Entity, command *core.Entity, code []Cited, cite func(*core.Entity, string) Cited) []Cited {
	links := map[string]int{}
	for _, id := range append([]string{command.ID}, idsOf(code)...) {
		for _, edge := range graph.RelationshipsOf(id) {
			other := edge.From
			if other == id {
				other = edge.To
			}
			if entity := graph.Entity(other); entity != nil && entity.Type == "decision" {
				links[other]++
			}
		}
	}
	name := jstext.ToLower(command.Name)
	for _, entity := range entities {
		if entity.Type == "decision" && strings.Contains(jstext.ToLower(entity.Name), name) {
			links[entity.ID] += 2
		}
	}
	var out []Cited
	for id := range links {
		out = append(out, cite(graph.Entity(id), core.Inference))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if links[out[i].ID] != links[out[j].ID] {
			return links[out[i].ID] > links[out[j].ID]
		}
		if out[i].Name != out[j].Name {
			return jstext.Less(out[i].Name, out[j].Name)
		}
		return jstext.Less(out[i].ID, out[j].ID)
	})
	return out[:min(len(out), decisionsShown)]
}

func idsOf(list []Cited) []string {
	out := make([]string, len(list))
	for i, cited := range list {
		out[i] = cited.ID
	}
	return out
}
