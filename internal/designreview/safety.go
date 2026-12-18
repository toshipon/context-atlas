package designreview

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// Patterns that must not appear in a model or in the page it writes.
// A git commit name is 40 hex digits and is not one of these.
var forbidden = []*regexp.Regexp{
	regexp.MustCompile(`[0-9a-fA-F]{64}`),
	regexp.MustCompile(`(?i)sha256:[0-9a-fA-F]{8,}`),
	regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\b(?:ghp_|github_pat_|xox[baprs]-|sk-)[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`(?i)\b(?:password|passwd|api[_-]?key|secret|token)\s*[:=]\s*\S{6,}`),
}

func (m Model) scanSecrets() error {
	var issues Invalid
	scanValue(reflect.ValueOf(m), "model", &issues)
	if len(issues) > 0 {
		return issues
	}
	return nil
}

func scanText(text, path string) error {
	var issues Invalid
	noteSecrets(text, path, &issues)
	if len(issues) > 0 {
		return issues
	}
	return nil
}

func scanValue(v reflect.Value, path string, issues *Invalid) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			scanValue(v.Elem(), path, issues)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			field := v.Type().Field(i)
			if field.PkgPath != "" {
				continue
			}
			name := field.Name
			if tag := field.Tag.Get("json"); tag != "" && tag != "-" {
				name = strings.Split(tag, ",")[0]
			}
			scanValue(v.Field(i), path+"."+name, issues)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			scanValue(v.Index(i), fmt.Sprintf("%s[%d]", path, i), issues)
		}
	case reflect.String:
		noteSecrets(v.String(), path, issues)
	}
}

func noteSecrets(text, path string, issues *Invalid) {
	for _, pattern := range forbidden {
		if loc := pattern.FindStringIndex(text); loc != nil {
			*issues = append(*issues, Issue{
				Path:    path,
				Message: "looks like a secret or a content hash and cannot be put in the view",
			})
			return
		}
	}
}
