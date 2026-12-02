package cli

import (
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

// secretPlaces says where the index and the explorer file of a project hold text that reads as a
// secret (ADR 0099, decision 6): `.atlas/atlas-index.json: entity config:… (description)`,
// `.atlas/explorer.html: config:… (description)`. Empty when neither holds any; the text is never
// said.
func secretPlaces(index *core.Index, directory string) []string {
	var inIndex []string
	for _, finding := range pipeline.ScanForSecrets(index) {
		inIndex = append(inIndex, finding.Kind+" "+finding.RecordID+" ("+finding.Field+")")
	}
	var places []string
	if len(inIndex) > 0 {
		places = append(places, atlasDirectory+"/"+storage.IndexFileName+": "+namedPlaces(inIndex))
	}
	if page, err := os.ReadFile(filepath.Join(directory, "explorer.html")); err == nil {
		if found := pageSecretPlaces(string(page)); len(found) > 0 {
			places = append(places, explorerFile+": "+namedPlaces(found))
		}
	}
	return places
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
