// Command designreview writes the exploratory HTML view of a design model.
// It is not part of the atlas binary. The model file stays the source of the
// page; run the command again and the file is replaced.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/toshipon/context-atlas/internal/designreview"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("designreview", flag.ContinueOnError)
	flags.SetOutput(stderr)
	modelPath := flags.String("model", "", "path of the design model, as JSON")
	outPath := flags.String("o", "", "path of the HTML file to write")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *modelPath == "" || *outPath == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: designreview -model model.json -o view.html")
		return 2
	}
	data, err := os.ReadFile(*modelPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	model, err := designreview.Parse(data)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	page, err := model.Render()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.WriteFile(*outPath, []byte(page), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, *outPath)
	return 0
}
