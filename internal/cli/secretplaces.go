package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/explorerpage"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
)

// placesShown is how many places of text that reads as a secret a message names.
const placesShown = 5

// secretPlaces says where the files of .atlas/ that an earlier run wrote hold text that reads as a
// secret (ADR 0099, decisions 6 and 7): the index, what the run remembers, the explorer file and the
// explanations kept. `.atlas/atlas-index.json: entity config:… (description)`, `.atlas/explorer.html:
// config:… (description)`, `.atlas/atlas-state.jsonl: line 4`; the text is never said. It returns
// the places by file, how many there are in all, and the files it read. The words kept for search
// (atlas-words.json) and the sync file are not looked at: they hold hashes, revisions and the paths of
// items and no text of a source, so nothing in them could read as a secret. That they hold no hash of
// one is for the run that writes them (ADR 0189), and secret-rules says which rules that run had.
func secretPlaces(index *core.Index, directory string) (places []string, count int, read []string) {
	var inIndex []string
	for _, finding := range pipeline.ScanForSecrets(index) {
		inIndex = append(inIndex, finding.Kind+" "+finding.RecordID+" ("+finding.Field+")")
	}
	read = append(read, indexFile)
	if len(inIndex) > 0 {
		places = append(places, indexFile+": "+namedPlaces(inIndex))
		count += len(inIndex)
	}
	for _, file := range []struct{ name, shown string }{
		{storage.StateFileName, atlasDirectory + "/" + storage.StateFileName},
		{"explorer.html", explorerFile},
		{storage.ExplanationsFileName, atlasDirectory + "/" + storage.ExplanationsFileName},
	} {
		data, err := os.ReadFile(filepath.Join(directory, file.name))
		if err != nil {
			continue
		}
		read = append(read, file.shown)
		if found := fileSecretPlaces(file.name, string(data)); len(found) > 0 {
			places = append(places, file.shown+": "+namedPlaces(found))
			count += len(found)
		}
	}
	return places, count, read
}

// fileSecretPlaces says where a file that atlas wrote holds text that reads as a secret, by what
// the file is: the data of a page, the strings of a JSON document or of each line of JSON lines,
// the labels of a drawing, and the lines of any other file.
func fileSecretPlaces(file, text string) []string {
	switch {
	case filepath.Base(file) == "doctor.json":
		// What doctor says: its own words, the names of rules and the IDs of records, never the text
		// of a source. Only a known form is looked for, as in an identifier.
		if document, err := jsonx.Parse(text); err == nil {
			return pipeline.FormsInDocument(document)
		}
	case strings.HasSuffix(file, ".html"):
		return pageSecretPlaces(text)
	case strings.HasSuffix(file, ".jsonl"):
		var places []string
		for i, line := range strings.Split(text, "\n") {
			document, err := jsonx.Parse(line)
			if err == nil && len(pipeline.SecretsInDocument(document)) > 0 || err != nil && pipeline.ReadsAsSecret(line) {
				places = append(places, "line "+number(i+1))
			}
		}
		return places
	case strings.HasSuffix(file, ".json"):
		if document, err := jsonx.Parse(text); err == nil {
			return pipeline.SecretsInDocument(document)
		}
	case strings.HasSuffix(file, ".drawio"):
		return drawingSecretPlaces(text)
	}
	return textSecretPlaces(text)
}

// scanSecretPlaces says where a file or the files of a directory that an export wrote hold text
// that reads as a secret, each place under the path it was given as.
func scanSecretPlaces(target, shown string) ([]string, int, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, 0, err
	}
	files := []string{""}
	if info.IsDir() {
		listed, failure := filesOf(target, shown)
		if failure != nil {
			return nil, 0, errors.New(failure.Message)
		}
		files = listed
	}
	var places []string
	count := 0
	for _, file := range files {
		path, name := target, shown
		if file != "" {
			path, name = filepath.Join(target, filepath.FromSlash(file)), shown+"/"+file
		}
		data, err := os.ReadFile(path)
		if err != nil {
			places = append(places, name+": not read")
			count++
			continue
		}
		if found := fileSecretPlaces(path, string(data)); len(found) > 0 {
			places = append(places, name+": "+namedPlaces(found))
			count += len(found)
		}
	}
	return places, count, nil
}

// nothingFound says that nothing was found in what was read, within how many rules and which, and
// names by example what the rules do not look for (ADR 0099, decision 8): "ok" alone would read as
// "no secret", which no rule can say.
func nothingFound(read string) string {
	names := pipeline.SecretRuleNames()
	return "Nothing found within the " + number(len(names)) + " rules in " + read + ": " + strings.Join(names, ", ") + ". " + outsideTheRules
}

// outsideTheRules names by example what no rule looks for. It holds no word a rule goes by, so that
// a file that repeats it (doctor.json) is not taken for one that gives a secret.
const outsideTheRules = `Outside them, for example: a value of words alone with no label before it ("correct horse battery"), a random string shorter than 24 characters with no label near it ("Xk9pQ2Lm"), a value split over two lines, and a value in a file atlas did not write.`

// secretRulesJSON is every rule the scan looks with, what it looks for and an invented example.
func secretRulesJSON() []any {
	var out []any
	for _, name := range pipeline.SecretRuleNames() {
		note := pipeline.SecretRuleNotes[name]
		out = append(out, jsonx.Object{{Key: "id", Value: name}, {Key: "description", Value: note.Description},
			{Key: "descriptionJa", Value: note.DescriptionJa}, {Key: "example", Value: note.Example}})
	}
	return out
}

// rulesCounted says how many rules a failure was looked for by.
func rulesCounted() string {
	return "Looked for by " + number(len(pipeline.SecretRuleNames())) + " rules."
}

// pageSecretPlaces says where the data document of an explorer page holds text that reads as a
// secret. A page whose data cannot be read is looked at as text, line by line.
func pageSecretPlaces(page string) []string {
	if data, ok := explorerpage.Data(page); ok {
		if document, err := jsonx.Parse(data); err == nil {
			return pipeline.SecretsInDocument(document)
		}
	}
	return textSecretPlaces(page)
}

// textSecretPlaces says which lines of a text read as a secret, by their numbers.
func textSecretPlaces(text string) []string {
	var places []string
	for i, line := range strings.Split(text, "\n") {
		if pipeline.ReadsAsSecret(line) {
			places = append(places, "line "+number(i+1))
		}
	}
	return places
}

// namedPlaces names the first places and how many more there are, in no language: `(+3)`.
func namedPlaces(places []string) string {
	if len(places) <= placesShown {
		return strings.Join(places, ", ")
	}
	return strings.Join(places[:placesShown], ", ") + " (+" + number(len(places)-placesShown) + ")"
}
