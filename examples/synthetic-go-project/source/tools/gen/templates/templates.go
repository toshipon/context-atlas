// Package templates holds the templates gen writes from.
package templates

import (
	"io"
	"text/template"
)

var page = template.Must(template.New("page").Parse("{{.}}\n"))

// Write writes one page.
func Write(w io.Writer, value any) error { return page.Execute(w, value) }
