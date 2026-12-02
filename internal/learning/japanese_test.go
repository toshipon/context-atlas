package learning

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every sentence questions.go writes into a question in its own voice has a Japanese sentence:
// read from the source, so that a sentence added there without one fails here. Every sentence
// is written whole, never put together from parts, so that each has a Japanese sentence of its
// own.
func TestEverySentenceOfAQuestionIsInJapanese(t *testing.T) {
	var text string
	for _, file := range []string{"questions.go", "map.go", "reasons.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text += string(source) + "\n"
	}
	owned := regexp.MustCompile(`(?:Objective|Prompt|Explanation|Matters|objective|prompt|explanation|matters)\s*(?::|:?=)\s*(".*")\s*,?$|Label:\s*("[^"]*")|givenEntity\(("[^"]*")|Text:\s*("(?:True|False)")`)
	var sentences []string
	for _, line := range strings.Split(text, "\n") {
		for _, found := range owned.FindAllStringSubmatch(strings.TrimSpace(line), -1) {
			if strings.Contains(found[0], "\" +") || strings.Contains(found[0], "+ \"") {
				t.Errorf("a sentence is put together from parts: %s", found[0])
			}
			sentences = append(sentences, sentencesOf(found[1:])...)
		}
	}
	// A count that moves says the reading above missed a form.
	distinct := map[string]bool{}
	for _, sentence := range sentences {
		distinct[sentence] = true
		if _, ok := Japanese[sentence]; !ok {
			t.Errorf("no Japanese for %q", sentence)
		}
	}
	if len(distinct) != len(Japanese) {
		t.Errorf("questions.go and map.go write %d sentences, and %d are in Japanese", len(distinct), len(Japanese))
	}
	if InJapanese("Part") != "部品" || InJapanese("part") != "part" {
		t.Error("InJapanese looks up only what the table holds")
	}
}

// sentencesOf reads the literals of what a line sets: one sentence each.
func sentencesOf(groups []string) []string {
	literal := regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	var sentences []string
	for _, group := range groups {
		if group == "" {
			continue
		}
		for _, part := range literal.FindAllStringSubmatch(group, -1) {
			sentences = append(sentences, part[1])
		}
	}
	return sentences
}
