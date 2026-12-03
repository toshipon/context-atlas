package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// features (ADR 0029)
// ---------------------------------------------------------------------------------------------

// featureMapOf is the map of features of an opened index, each component named by its key.
func featureMapOf(opened *openedIndex) []domainfeatures.MapFeature {
	keyOf := map[string]string{}
	for _, environment := range components.Of(opened.index, opened.graph, ComponentOptions()).Environments {
		for _, component := range environment.Components {
			for _, instance := range component.Instances {
				keyOf[instance.ID] = component.Key
			}
		}
	}
	return domainfeatures.Map(opened.graph, opened.index, func(id string) string { return keyOf[id] })
}

// commandNamed says whether a command is the one a name asks for: by its name (`atlas impact`),
// the end of its identifier (`atlas-impact`) or its word (`impact`) (ADR 0081).
func commandNamed(command domainfeatures.MapFeature, name string) bool {
	words := strings.Fields(command.Name)
	return name == command.Name || strings.HasSuffix(command.ID, "/"+name) || len(words) > 1 && name == words[1]
}

// commandsOf are the commands the README shows, or the one a name asks for.
func commandsOf(opened *openedIndex, name string) []domainfeatures.MapFeature {
	var out []domainfeatures.MapFeature
	for _, command := range domainfeatures.Commands(opened.graph, opened.index) {
		if name == "" || commandNamed(command, name) {
			out = append(out, command)
		}
	}
	return out
}

// featuresDocument is what `atlas features --json` prints, and the `features` tool returns.
func featuresDocument(opened *openedIndex, name string) (jsonx.Object, *core.Failure) {
	features := featureMapOf(opened)
	listed := []any{}
	for _, feature := range features {
		if name == "" || feature.Name == name {
			listed = append(listed, feature.JSON())
		}
	}
	var commands []domainfeatures.MapFeature
	if len(features) == 0 {
		// No document names a feature: the commands the README shows are listed (ADR 0062), or
		// the one asked for, with the code that implements each (ADR 0081).
		commands = commandsOf(opened, name)
	}
	if name != "" && len(listed) == 0 && len(commands) == 0 {
		return nil, fail("not_found", "No feature is named "+name)
	}
	out := jsonx.Object{{Key: "notice", Value: domainfeatures.MapNotice}, {Key: "count", Value: len(listed)}, {Key: "features", Value: listed}}
	if len(features) == 0 {
		shown := []any{}
		for _, command := range commands {
			list := func(cited []domainfeatures.Cited) []any {
				out := []any{}
				for _, one := range cited {
					out = append(out, jsonx.Object{{Key: "id", Value: one.ID}, {Key: "name", Value: one.Name}, {Key: "status", Value: one.Status}, {Key: "evidence", Value: domainfeatures.LocatorsJSON(one.Evidence)}})
				}
				return out
			}
			shown = append(shown, jsonx.Object{
				{Key: "id", Value: command.ID}, {Key: "name", Value: command.Name}, {Key: "evidence", Value: domainfeatures.LocatorsJSON(command.Evidence)},
				{Key: "code", Value: list(command.Code)}, {Key: "packages", Value: list(command.Packages)}, {Key: "tests", Value: list(command.Tests)}, {Key: "decisions", Value: list(command.Decisions)},
			})
		}
		// The commands are the features of such a project (ADR 0115).
		out[1] = jsonx.Member{Key: "count", Value: len(shown)}
		out = append(out, jsonx.Member{Key: "commands", Value: shown})
	}
	return out, nil
}

var featuresCommand = command{
	name:    "features",
	summary: "List the features the documents name: their documents, parts, entry points, the components they name, and what is not known",
	usage:   "atlas features [<name>]",
	options: map[string]option{},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) > 1 {
			return nil, fail(usage, "features takes at most one name")
		}
		name := ""
		if len(in.positionals) == 1 {
			name = in.positionals[0]
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		data, failure := featuresDocument(opened, name)
		if failure != nil {
			return nil, failure
		}
		features := featureMapOf(opened)
		if len(features) == 0 {
			if !in.project.anyFeatures() {
				return &output{data: data, text: []string{`No feature is recorded. Set "features": true on the sources of the documents, in ` + configFile + `, and run "atlas index".`}}, nil
			}
			commands := commandsOf(opened, name)
			if len(commands) == 0 {
				return &output{data: data, text: []string{`No document is named for a feature, and the README shows no commands. A document of a feature is named <category>requirements_<feature> or <category>design_<feature> (ADR 0029).`}}, nil
			}
			// The commands are the features: each with where it is implemented, tested and
			// decided (ADR 0081, 0115).
			var text []string
			if name == "" {
				text = append(text, `No document is named for a feature: the commands the README shows are the features (`+strconv.Itoa(len(commands))+`).`)
			}
			for _, command := range commands {
				text = append(text, commandLines(command)...)
			}
			return &output{data: data, text: text}, nil
		}
		var text []string
		for _, feature := range features {
			if name != "" && feature.Name != name {
				continue
			}
			kind := feature.Kind()
			if feature.PartOf != "" {
				kind += " of " + feature.PartOf
			}
			text = append(text, feature.Name+"  ["+kind+", "+strings.Join(feature.Categories, " · ")+"]  "+feature.ID)
			line := func(label string, list []domainfeatures.Cited, withKind bool) {
				if len(list) == 0 {
					text = append(text, "  "+label+": not recorded")
					return
				}
				text = append(text, "  "+label+":")
				for _, cited := range list {
					shown := cited.Name
					if withKind {
						shown = cited.Kind + " " + shown
					}
					where := ""
					if len(cited.Evidence) > 0 {
						where = "  " + domainfeatures.LocatorText(cited.Evidence[0])
					}
					text = append(text, "    "+shown+where)
				}
			}
			line("Entry points", feature.Entries, true)
			line("Parts", feature.SubFeatures, false)
			line("Documents", feature.Documents, true)
			line("Components its documents name (inferred)", feature.Components, false)
			if len(feature.Caveats) > 0 {
				line("Not known", feature.Caveats, false)
			}
		}
		text = append(text, domainfeatures.MapNotice)
		return &output{data: data, text: text}, nil
	},
}

// commandLines are the lines of a command of the README: where the README shows it, and the
// package, the files, the tests and the decision records of it, each an inference.
func commandLines(command domainfeatures.MapFeature) []string {
	text := []string{command.Name + "  [command]  " + command.ID}
	if len(command.Evidence) > 0 {
		text = append(text, "  README: "+domainfeatures.LocatorText(command.Evidence[0]))
	}
	names := func(list []domainfeatures.Cited) string {
		out := make([]string, len(list))
		for i, cited := range list {
			out[i] = cited.Name
		}
		return strings.Join(out, ", ")
	}
	word := command.Name
	if words := strings.Fields(command.Name); len(words) > 1 {
		word = words[1]
	}
	if len(command.Packages) == 0 {
		text = append(text, "  Package (inferred): not recorded: no file or directory of code is named for "+word+".")
	} else {
		text = append(text, "  Package (inferred): "+names(command.Packages))
	}
	var files []domainfeatures.Cited
	for _, cited := range command.Code {
		if cited.Kind != "code:directory" {
			files = append(files, cited)
		}
	}
	for _, row := range []struct {
		label string
		list  []domainfeatures.Cited
	}{{"Main files", files}, {"Tests", command.Tests}, {"Decision records", command.Decisions}} {
		if len(row.list) == 0 {
			text = append(text, "  "+row.label+" (inferred): not recorded")
		} else {
			text = append(text, "  "+row.label+" (inferred): "+names(row.list))
		}
	}
	return text
}

// featuresTool is the `features` tool of `atlas mcp`.
var featuresTool = agentTool{
	name:     "features",
	document: "the document `atlas features --json` prints for this request.",
	title:    "The features of the system",
	description: "The features the documents of the project name, and the foundations of the system: for each, its category, the documents that specify and design it, its parts, where a user reaches it (screens, API endpoints, menus, commands), the components its documents name, and what is not known. " +
		"Every item is an inference read from names and headings, with the lines it rests on. Argument: `name` (one feature; all when absent). It reads no source and uses no model.",
	arguments: schema.Object(schema.Field{Key: "name", Schema: schema.Optional(core.Text(200))}),
	run: func(_ *project, opened *openedIndex, arguments jsonx.Object) (jsonx.Object, []string, *core.Failure) {
		data, failure := featuresDocument(opened, textOf(arguments, "name"))
		if failure != nil {
			return nil, nil, failure
		}
		return data, []string{
			"Each feature lists its `entries` (where a user reaches it), `subFeatures`, `documents` (role requirements or design), `components` (named by its documents: an inference, not a dependency that was checked) and `notKnown` (claims: status unknown says it is not recorded).",
			"An empty list means nothing is recorded, not that the system has none.",
		}, nil
	},
}

// ---------------------------------------------------------------------------------------------
// export --format feature-map
// ---------------------------------------------------------------------------------------------

// What a person writes in a file of the map is kept: only what lies between these is written
// again.
const (
	mapBegin = "<!-- atlas:begin: written by atlas export --format feature-map; what lies outside is kept -->"
	mapEnd   = "<!-- atlas:end -->"
)

var unsafeInName = regexp.MustCompile(`[\x00-\x1f/\\:*?"<>|#%]+`)

// mapFileName is the file of a feature: its position and its name, without what a path may not
// hold.
func mapFileName(position int, name string) string {
	safe := strings.Trim(unsafeInName.ReplaceAllString(name, "-"), "-. ")
	if runes := []rune(safe); len(runes) > 60 {
		safe = string(runes[:60])
	}
	return strconv.Itoa(position+1) + "-" + safe + ".md"
}

// mapWords are the words of the map, in each language.
var mapWords = map[string]map[string]string{
	"en": {
		"index": "Features", "notice": domainfeatures.MapNotice, "foundations": "Foundations of the system", "feature": "Feature", "category": "Category",
		"entries": "Where a user reaches it", "parts": "Parts", "documents": "Documents", "components": "Components its documents name",
		"notKnown": "Not known", "notRecorded": "not recorded", "inferred": "inference: named by a document", "requirements": "requirements",
		"design": "design", "description": "What it is", "generated": "generated by %s, an inference; check the lines it cites",
		"stale": "stale: what it was written from changed", "noDescription": "No generated description. Run `atlas summarize` to have one written.",
		"notes": "Notes", "notesMeaning": "Written by people; kept when the map is exported again.",
	},
	"ja": {
		"index": "機能の一覧", "notice": mapNoticeJa, "foundations": "システムの基盤", "feature": "機能", "category": "分類",
		"entries": "入口（利用者がたどり着く場所）", "parts": "機能の部分", "documents": "文書", "components": "文書が名前を挙げる部品",
		"notKnown": "分からないこと", "notRecorded": "記録なし", "inferred": "推測: 文書が名前を挙げる", "requirements": "要件",
		"design": "設計", "description": "どんな機能か", "generated": "%s が生成。推測なので、引いた行を確かめてください",
		"stale": "古い: 書いたときの根拠が変わった", "noDescription": "生成された説明はありません。`atlas summarize` で生成できます。",
		"notes": "メモ", "notesMeaning": "人が書く欄です。もう一度書き出しても残ります。",
	},
}

// withKeptNotes is the text of a file of the map: what was generated, and what a person wrote
// outside it in the file as it is, kept.
func withKeptNotes(existing, generated, notes string) string {
	if begin, end := strings.Index(existing, mapBegin), strings.Index(existing, mapEnd); begin >= 0 && end > begin {
		return existing[:begin] + generated + existing[end+len(mapEnd):]
	}
	return generated + "\n" + notes
}

func writeFeatureMap(in input, directory, shown string) (*output, *core.Failure) {
	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	features := featureMapOf(opened)
	if len(features) == 0 {
		return nil, fail("no_features", `No feature is recorded. Set "features": true on the sources of the documents, in `+configFile+`, and run "atlas index".`)
	}
	language := languageNamed(in.io.Locale, "en")
	if lang, given := in.arguments.value("lang"); given {
		language = languageNamed(lang, "en")
	}
	words := mapWords[language]
	described := map[string]*agent.Explanation{}
	if text, found := storage.LoadExplanations(in.project.atlasDirectory); found {
		for _, explanation := range shownExplanations(text, opened.graph) {
			if explanation.Kind == agent.ExplainFeature && (explanation.Language == language || described[explanation.Subject] == nil) {
				described[explanation.Subject] = agent.ForReaders(explanation)
			}
		}
	}
	// The map is written only into a directory of its own: not through a link, and each file
	// replaced whole (writeWhole), never written through a link either.
	if info, err := os.Lstat(directory); err == nil && !info.IsDir() {
		return nil, fail("write_failed", "Could not write "+shown+": it is not a directory")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fail("write_failed", "Could not write "+shown)
	}
	keptText := func(file string) string {
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			return ""
		}
		data, _ := os.ReadFile(file)
		return string(data)
	}
	where := func(list []core.Locator) string {
		if len(list) == 0 {
			return ""
		}
		parts := make([]string, len(list))
		for i, locator := range list {
			parts[i] = "`" + domainfeatures.LocatorText(locator) + "`"
		}
		return " — " + strings.Join(parts, ", ")
	}
	list := func(lines []string, label string, cited []domainfeatures.Cited, kind func(domainfeatures.Cited) string) []string {
		lines = append(lines, "", "## "+label, "")
		if len(cited) == 0 {
			return append(lines, "- "+words["notRecorded"])
		}
		for _, item := range cited {
			prefix := ""
			if kind != nil {
				prefix = kind(item) + ": "
			}
			lines = append(lines, "- "+prefix+item.Name+where(item.Evidence))
		}
		return lines
	}
	index := []string{mapBegin, "", "# " + words["index"], "", "> " + words["notice"], ""}
	foundationsListed := false
	written := 0
	for position, feature := range features {
		file := mapFileName(position, feature.Name)
		if feature.Foundation() && !foundationsListed {
			index = append(index, "", "## "+words["foundations"], "")
			foundationsListed = true
		}
		if !feature.Foundation() && position == 0 {
			index = append(index, "| "+words["feature"]+" | "+words["category"]+" | "+words["entries"]+" | "+words["components"]+" |", "| --- | --- | --- | --- |")
		}
		if feature.Foundation() {
			index = append(index, "- ["+feature.Name+"](./"+file+") ("+strings.Join(feature.Categories, " · ")+")")
		} else {
			keys := make([]string, len(feature.Components))
			for i, component := range feature.Components {
				keys[i] = component.Name
			}
			index = append(index, "| ["+feature.Name+"](./"+file+") | "+strings.Join(feature.Categories, " · ")+" | "+strconv.Itoa(len(feature.Entries))+" | "+strings.Join(keys, ", ")+" |")
		}
		lines := []string{mapBegin, "", "# " + feature.Name, "", "- " + words["category"] + ": " + strings.Join(feature.Categories, " · ") + where(feature.Evidence), "- " + feature.ID, "", "## " + words["description"], ""}
		if explanation := described[feature.Name]; explanation != nil && len(explanation.Sentences) > 0 {
			lines = append(lines, "_"+strings.Replace(words["generated"], "%s", explanation.Provider, 1)+"_", "")
			if agent.Staleness(explanation, opened.graph) != "" {
				lines = append(lines, "_"+words["stale"]+"_", "")
			}
			for _, sentence := range explanation.Sentences {
				var cites []core.Locator
				for _, citation := range sentence.Citations {
					cites = append(cites, core.Locator{SourceID: citation.SourceID, Path: citation.Path, Lines: &core.Lines{Start: citation.Start, End: citation.End}})
				}
				lines = append(lines, "- "+sentence.Text+where(cites))
			}
		} else {
			lines = append(lines, words["noDescription"])
		}
		lines = list(lines, words["entries"], feature.Entries, func(item domainfeatures.Cited) string { return item.Kind })
		lines = list(lines, words["parts"], feature.SubFeatures, nil)
		lines = list(lines, words["documents"], feature.Documents, func(item domainfeatures.Cited) string {
			return words[map[string]string{domainfeatures.RoleRequirements: "requirements", domainfeatures.RoleDesign: "design"}[item.Kind]]
		})
		lines = list(lines, words["components"]+" ("+words["inferred"]+")", feature.Components, nil)
		lines = list(lines, words["notKnown"], feature.Caveats, func(item domainfeatures.Cited) string { return item.Status })
		lines = append(lines, "", mapEnd)
		target := filepath.Join(directory, file)
		text := withKeptNotes(keptText(target), strings.Join(lines, "\n"), "## "+words["notes"]+"\n\n"+words["notesMeaning"]+"\n")
		if err := writeWhole(target, text); err != nil {
			return nil, fail("write_failed", "Could not write "+shown+"/"+file)
		}
		written++
	}
	index = append(index, "", mapEnd)
	readme := filepath.Join(directory, "README.md")
	if err := writeWhole(readme, withKeptNotes(keptText(readme), strings.Join(index, "\n"), "")); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+"/README.md")
	}
	return &output{
		data: jsonx.Object{{Key: "ok", Value: true}, {Key: "directory", Value: shown}, {Key: "features", Value: written}, {Key: "language", Value: language}},
		text: []string{"Wrote " + shown + "/README.md and " + strconv.Itoa(written) + " files, one for each feature", domainfeatures.MapNotice},
	}, nil
}
