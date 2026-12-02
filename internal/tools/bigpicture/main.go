// Command bigpicture scores the explanations of a project against a rubric of the big picture
// (ADR 0029): for each kind the rubric holds, which of its facts the kept sentences say, and
// what could not be explained. It reads `.atlas/atlas-explanations.json` of the project and the
// rubric, and calls no model.
//
//	go run ./internal/tools/bigpicture <project directory> <rubric.json> [ja|en]
//
// It is not part of the atlas binary.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

func main() {
	if len(os.Args) < 3 || len(os.Args) > 4 {
		fmt.Fprintln(os.Stderr, "usage: bigpicture <project directory> <rubric.json> [ja|en]")
		os.Exit(2)
	}
	language := "ja"
	if len(os.Args) == 4 {
		language = os.Args[3]
	}
	rubricText, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: the rubric cannot be read")
		os.Exit(1)
	}
	rubric, err := evaluation.ParseRubric(string(rubricText))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	file, err := os.ReadFile(filepath.Join(os.Args[1], ".atlas", "atlas-explanations.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, `error: the project has no explanations; run "atlas summarize" first`)
		os.Exit(1)
	}
	said := map[string][]string{}
	sentences := map[string]int{}
	for _, explanation := range agent.ParseExplanations(string(file)) {
		if explanation.Language != language {
			continue
		}
		for _, sentence := range explanation.Sentences {
			said[explanation.Kind] = append(said[explanation.Kind], sentence.Text)
			sentences[explanation.Kind]++
		}
	}
	kinds := []any{}
	for _, kind := range agent.ExplanationKinds {
		if len(rubric.Facts(kind)) == 0 {
			continue
		}
		coverage := rubric.Cover(kind, strings.Join(said[kind], "\n"))
		kinds = append(kinds, jsonx.Object{
			{Key: "kind", Value: kind}, {Key: "sentences", Value: sentences[kind]},
			{Key: "facts", Value: coverage.Facts}, {Key: "held", Value: len(coverage.Held)},
			{Key: "missing", Value: strings.Join(coverage.Missing, " ")},
		})
	}
	gaps := []any{}
	for _, gap := range agent.ParseGaps(string(file)) {
		if gap.Language == language {
			gaps = append(gaps, gap.Kind+" "+gap.Subject+": "+gap.Reason+" "+gap.Detail)
		}
	}
	fmt.Println(jsonx.Stringify(jsonx.Object{{Key: "language", Value: language}, {Key: "kinds", Value: kinds}, {Key: "notExplained", Value: gaps}}, 2))
}
