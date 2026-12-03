// Package explorerpage carries the explorer: one HTML page, built from the TypeScript sources in
// packages/explorer, with one place for the data of a project (docs/explorer-contract.md).
//
// The page is a build product that is kept in Git, so that this module builds with nothing but
// the Go toolchain. `pnpm explorer:build` writes it, and a test of the explorer fails when the
// file here is not what its sources build.
package explorerpage

import (
	_ "embed"
	"errors"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Template is the explorer page without data.
//
//go:embed explorer.template.html
var Template string

// DataPlaceholder is where the data document goes in the page. The page is built once; whoever
// has a data document puts it here, and that is all there is to writing an explorer file.
const DataPlaceholder = `"__CONTEXT_ATLAS_DATA__"`

var htmlEscapes = strings.NewReplacer(
	"<", `\u003c`,
	">", `\u003e`,
	"&", `\u0026`,
	"\U00002028", `\u2028`,
	"\U00002029", `\u2029`,
)

// JSONForHTML is JSON that can stand inside a `script` element: `<`, `>`, `&` and the two
// Unicode line separators are written as `\u` escapes, so the text can neither end the element
// nor start a comment in it. A JSON reader turns the escapes back into the same characters.
func JSONForHTML(value any) string {
	return htmlEscapes.Replace(jsonx.Stringify(value, 0))
}

// Inject puts a data document into a page. The page must hold the placeholder exactly once.
func Inject(template string, data jsonx.Object) (string, error) {
	parts := strings.Split(template, DataPlaceholder)
	if len(parts) != 2 {
		return "", errors.New("the explorer page does not hold the data placeholder once")
	}
	return parts[0] + JSONForHTML(data) + parts[1], nil
}

// policyStart is how the policy of the page begins.
const policyStart = `content="default-src 'none'; `

// Served is the page as `atlas serve` serves it (ADR 0048): its policy also allows a connection
// to the origin it was served from, where questions are asked, and it is said to be in the
// language the server was started with, when it was. The page must hold its policy once.
func Served(page, language string) (string, error) {
	if strings.Count(page, policyStart) != 1 {
		return "", errors.New("the explorer page does not hold its policy once")
	}
	page = strings.Replace(page, policyStart, policyStart+"connect-src 'self'; ", 1)
	if language != "" {
		page = strings.Replace(page, `<html lang="en">`, `<html lang="`+language+`">`, 1)
	}
	return page, nil
}

// dataElement is how the element that holds the data begins, in the page of every version.
const dataElement = `<script type="application/json" id="atlas-data">`

// Data is the data document a page holds, as text: what Inject put into it. False when the page
// holds no such element.
func Data(page string) (string, bool) {
	start := strings.Index(page, dataElement)
	if start < 0 {
		return "", false
	}
	rest := page[start+len(dataElement):]
	end := strings.Index(rest, "</script>")
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}
