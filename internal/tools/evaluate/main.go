// Command evaluate runs the evaluation harness on a fixture and prints its report: for each
// curated question, what reading the project, an agent without an index and Context Atlas put
// before whoever answers, and how much of the evidence a right answer rests on is in it.
//
//	go run ./internal/tools/evaluate examples/synthetic-aws-project
//	go run ./internal/tools/evaluate --ground-truth examples/synthetic-aws-project
//
// The index measured is the one `atlas init` and `atlas index` build from the fixture's
// `source/`, as a reader gets it; the questions and the evidence they rest on are those written
// against the ground truth (ADR 0056). With --ground-truth it measures the hand-written index
// instead, which is what the pipeline is compared with, not what anyone gets.
//
// It calls no model: this repository has no provider but a fake, so the report holds what was
// measured of the material and says that no answer was written. It is not part of the atlas
// binary.
package main

import (
	"fmt"
	"os"

	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/evaluation/fixtures"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

func main() {
	arguments, load := os.Args[1:], fixtures.LoadBuilt
	if len(arguments) == 2 && arguments[0] == "--ground-truth" {
		arguments, load = arguments[1:], fixtures.Load
	}
	if len(arguments) != 1 {
		fmt.Fprintln(os.Stderr, "usage: evaluate [--ground-truth] <fixture directory>")
		os.Exit(2)
	}
	project, tasks, err := load(arguments[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	report, failure := evaluation.Run(project, tasks, evaluation.Options{})
	if failure != nil {
		fmt.Fprintln(os.Stderr, "error:", failure.Message)
		os.Exit(1)
	}
	fmt.Println(jsonx.Stringify(report, 2))
}
