// Package schema validates JSON values against declarative schemas. It follows the rules of
// the validation library the reference implementation used (Zod 4): which checks still run
// after a failure, the order of the issues, and their wording. Those messages are what `atlas`
// prints for an invalid configuration, index or request, so they are part of its output
// (ADR 0010).
//
// Values are those of package jsonx. A key that is not there is the value Absent.
package schema

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

type absent struct{}

// Absent stands for a key that is not in its object: `undefined` in the reference.
var Absent any = absent{}

// How an issue affects the checks that come after it.
const (
	// flowAbort: the value is not of the type the checks are written for. Nothing else runs.
	flowAbort = iota
	// flowExplicitAbort: as flowAbort, and it also stops checks that would otherwise look.
	flowExplicitAbort
	// flowContinue: the value is of the right type and breaks a rule. Other checks still run.
	flowContinue
)

// Issue is one way a value breaks its schema.
type Issue struct {
	// Keys (string) and positions (int) from the root to the value.
	Path    []any
	Message string
	flow    int
}

// Where is the path of the value an issue is about, as Prettify writes it; empty for the root.
func (i Issue) Where() string { return dotPath(i.Path) }

// Schema is a description of valid values.
type Schema interface {
	// run returns the value with defaults filled in, and what is wrong with it.
	run(value any) (any, []Issue)
	// optional reports whether an absent key is acceptable (in) and stays absent (out).
	optional() (in, out bool)
	jsonSchema() jsonx.Object
}

// Parse validates a value. On success it returns the value with defaults filled in and with
// the keys of every object in the order of its schema.
func Parse(s Schema, value any) (any, []Issue) {
	out, issues := s.run(value)
	if len(issues) > 0 {
		return nil, issues
	}
	return out, nil
}

// Prettify writes issues as the reference did: one line per issue and one for its path, those
// nearest the root first.
func Prettify(issues []Issue) string {
	sorted := make([]Issue, len(issues))
	copy(sorted, issues)
	// Stable, by the length of the path.
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && len(sorted[j].Path) < len(sorted[j-1].Path); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	var lines []string
	for _, issue := range sorted {
		lines = append(lines, "✖ "+issue.Message)
		if len(issue.Path) > 0 {
			lines = append(lines, "  → at "+dotPath(issue.Path))
		}
	}
	return strings.Join(lines, "\n")
}

var plainSegment = regexp.MustCompile(`^[A-Za-z0-9_$]*$`)

func dotPath(path []any) string {
	var out strings.Builder
	for _, segment := range path {
		switch s := segment.(type) {
		case int:
			out.WriteString("[" + strconv.Itoa(s) + "]")
		case string:
			if !plainSegment.MatchString(s) {
				out.WriteString("[" + jsonx.Stringify(s, 0) + "]")
				continue
			}
			if out.Len() > 0 {
				out.WriteByte('.')
			}
			out.WriteString(s)
		}
	}
	return out.String()
}

func typeName(value any) string {
	switch value.(type) {
	case absent:
		return "undefined"
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	default:
		return "object"
	}
}

func invalidType(expected string, value any) []Issue {
	return []Issue{{Message: "Invalid input: expected " + expected + ", received " + typeName(value), flow: flowAbort}}
}

func aborted(issues []Issue) bool {
	for _, issue := range issues {
		if issue.flow != flowContinue {
			return true
		}
	}
	return false
}

func explicitlyAborted(issues []Issue) bool {
	for _, issue := range issues {
		if issue.flow == flowExplicitAbort {
			return true
		}
	}
	return false
}

func prefixed(key any, issues []Issue) []Issue {
	for i := range issues {
		issues[i].Path = append([]any{key}, issues[i].Path...)
	}
	return issues
}

func broken(message string) Issue { return Issue{Message: message, flow: flowContinue} }

// ---------------------------------------------------------------------------------------------
// Strings
// ---------------------------------------------------------------------------------------------

type stringCheck struct {
	// Runs although an earlier issue aborted, unless that abort was explicit.
	always bool
	apply  func(value *string) (Issue, bool)
}

// StringSchema is a string with checks, applied in the order they were added.
type StringSchema struct {
	checks []stringCheck
	keys   jsonx.Object
}

// String accepts any string.
func String() *StringSchema { return &StringSchema{} }

func (s *StringSchema) with(check stringCheck, keys ...jsonx.Member) *StringSchema {
	return &StringSchema{
		checks: append(append([]stringCheck(nil), s.checks...), check),
		keys:   append(append(jsonx.Object(nil), s.keys...), keys...),
	}
}

// Min requires at least n characters. Characters are code points.
func (s *StringSchema) Min(n int) *StringSchema {
	return s.with(stringCheck{always: true, apply: func(value *string) (Issue, bool) {
		if utf8.RuneCountInString(*value) >= n {
			return Issue{}, true
		}
		return broken("Too small: expected string to have >=" + strconv.Itoa(n) + " characters"), false
	}}, jsonx.Member{Key: "minLength", Value: n})
}

// Max allows at most n characters. Characters are code points.
func (s *StringSchema) Max(n int) *StringSchema {
	return s.with(stringCheck{always: true, apply: func(value *string) (Issue, bool) {
		if len(*value) <= n || utf8.RuneCountInString(*value) <= n {
			return Issue{}, true
		}
		return broken("Too big: expected string to have <=" + strconv.Itoa(n) + " characters"), false
	}}, jsonx.Member{Key: "maxLength", Value: n})
}

// Pattern requires a match. source is the pattern as JavaScript writes it; it is what the JSON
// Schema states and what is compiled.
func (s *StringSchema) Pattern(source, message string) *StringSchema {
	expression := jstext.MustCompile(source, "")
	return s.with(stringCheck{apply: func(value *string) (Issue, bool) {
		if expression.MatchString(*value) {
			return Issue{}, true
		}
		return broken(message), false
	}}, jsonx.Member{Key: "pattern", Value: source})
}

// Refine requires ok to hold. It leaves no trace in the JSON Schema.
func (s *StringSchema) Refine(ok func(string) bool, message string) *StringSchema {
	return s.with(stringCheck{apply: func(value *string) (Issue, bool) {
		if ok(*value) {
			return Issue{}, true
		}
		return broken(message), false
	}})
}

// Trim removes white space from both ends before the checks that follow.
func (s *StringSchema) Trim() *StringSchema {
	return s.with(stringCheck{apply: func(value *string) (Issue, bool) {
		*value = jstext.Trim(*value)
		return Issue{}, true
	}})
}

// DateTimePattern is an ISO 8601 date and time in UTC, with seconds, as JavaScript writes the
// pattern. The date is a real one: no 30 February.
const DateTimePattern = `^(?:(?:\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-(?:(?:0[13578]|1[02])-(?:0[1-9]|[12]\d|3[01])|(?:0[469]|11)-(?:0[1-9]|[12]\d|30)|(?:02)-(?:0[1-9]|1\d|2[0-8])))T(?:(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z))$`

var dateTime = jstext.MustCompile(DateTimePattern, "")

// IsDateTime reports whether text is a timestamp the index accepts.
func IsDateTime(text string) bool { return dateTime.MatchString(text) }

// DateTime requires an ISO 8601 timestamp in UTC.
func (s *StringSchema) DateTime() *StringSchema {
	return s.with(stringCheck{apply: func(value *string) (Issue, bool) {
		if IsDateTime(*value) {
			return Issue{}, true
		}
		return broken("Invalid ISO datetime"), false
	}}, jsonx.Member{Key: "format", Value: "date-time"}, jsonx.Member{Key: "pattern", Value: DateTimePattern})
}

func (s *StringSchema) run(value any) (any, []Issue) {
	text, ok := value.(string)
	if !ok {
		return nil, invalidType("string", value)
	}
	var issues []Issue
	for _, check := range s.checks {
		if explicitlyAborted(issues) || (!check.always && aborted(issues)) {
			continue
		}
		if issue, ok := check.apply(&text); !ok {
			issues = append(issues, issue)
		}
	}
	return text, issues
}

func (s *StringSchema) optional() (bool, bool) { return false, false }

func (s *StringSchema) jsonSchema() jsonx.Object {
	return append(jsonx.Object{{Key: "type", Value: "string"}}, s.keys...)
}

// ---------------------------------------------------------------------------------------------
// Numbers and booleans
// ---------------------------------------------------------------------------------------------

const maxSafeInteger = 9007199254740991

// NumberSchema is a number within bounds.
type NumberSchema struct {
	integer  bool
	min, max *float64
}

// Number accepts any number.
func Number() *NumberSchema { return &NumberSchema{} }

// Int accepts whole numbers that a float64 holds exactly.
func Int() *NumberSchema { return &NumberSchema{integer: true} }

// Min requires at least n.
func (s *NumberSchema) Min(n float64) *NumberSchema {
	return &NumberSchema{integer: s.integer, min: &n, max: s.max}
}

// Max allows at most n.
func (s *NumberSchema) Max(n float64) *NumberSchema {
	return &NumberSchema{integer: s.integer, min: s.min, max: &n}
}

func (s *NumberSchema) run(value any) (any, []Issue) {
	number, ok := value.(float64)
	if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, invalidType("number", value)
	}
	var issues []Issue
	if s.integer {
		if number != math.Trunc(number) {
			return nil, []Issue{{Message: "Invalid input: expected int, received number", flow: flowExplicitAbort}}
		}
		if number > maxSafeInteger {
			issues = append(issues, broken("Too big: expected int to be <="+strconv.Itoa(maxSafeInteger)))
		} else if number < -maxSafeInteger {
			issues = append(issues, broken("Too small: expected int to be >=-"+strconv.Itoa(maxSafeInteger)))
		}
	}
	if s.min != nil && number < *s.min {
		issues = append(issues, broken("Too small: expected number to be >="+jsonx.Number(*s.min)))
	}
	if s.max != nil && number > *s.max {
		issues = append(issues, broken("Too big: expected number to be <="+jsonx.Number(*s.max)))
	}
	return number, issues
}

func (s *NumberSchema) optional() (bool, bool) { return false, false }

func (s *NumberSchema) jsonSchema() jsonx.Object {
	out := jsonx.Object{{Key: "type", Value: "number"}}
	low, high := s.min, s.max
	if s.integer {
		out[0].Value = "integer"
		safeLow, safeHigh := float64(-maxSafeInteger), float64(maxSafeInteger)
		if low == nil {
			low = &safeLow
		}
		if high == nil {
			high = &safeHigh
		}
	}
	if low != nil {
		out = append(out, jsonx.Member{Key: "minimum", Value: *low})
	}
	if high != nil {
		out = append(out, jsonx.Member{Key: "maximum", Value: *high})
	}
	return out
}

type boolSchema struct{}

// Bool accepts true and false.
func Bool() Schema { return boolSchema{} }

func (boolSchema) run(value any) (any, []Issue) {
	if _, ok := value.(bool); !ok {
		return nil, invalidType("boolean", value)
	}
	return value, nil
}
func (boolSchema) optional() (bool, bool) { return false, false }
func (boolSchema) jsonSchema() jsonx.Object {
	return jsonx.Object{{Key: "type", Value: "boolean"}}
}

type literalSchema struct{ value float64 }

// Literal accepts one number and nothing else.
func Literal(value float64) Schema { return literalSchema{value} }

func (s literalSchema) run(value any) (any, []Issue) {
	if number, ok := value.(float64); ok && number == s.value {
		return value, nil
	}
	return nil, []Issue{{Message: "Invalid input: expected " + jsonx.Number(s.value)}}
}
func (literalSchema) optional() (bool, bool) { return false, false }
func (s literalSchema) jsonSchema() jsonx.Object {
	return jsonx.Object{{Key: "type", Value: "number"}, {Key: "const", Value: s.value}}
}

type enumSchema struct{ values []string }

// Enum accepts one of the given strings.
func Enum(values ...string) Schema { return enumSchema{values} }

func (s enumSchema) run(value any) (any, []Issue) {
	if text, ok := value.(string); ok {
		for _, candidate := range s.values {
			if candidate == text {
				return value, nil
			}
		}
	}
	if len(s.values) == 1 {
		return nil, []Issue{{Message: `Invalid input: expected "` + s.values[0] + `"`}}
	}
	return nil, []Issue{{Message: `Invalid option: expected one of "` + strings.Join(s.values, `"|"`) + `"`}}
}
func (enumSchema) optional() (bool, bool) { return false, false }
func (s enumSchema) jsonSchema() jsonx.Object {
	return jsonx.Object{{Key: "type", Value: "string"}, {Key: "enum", Value: s.values}}
}

// ---------------------------------------------------------------------------------------------
// Arrays
// ---------------------------------------------------------------------------------------------

// ArraySchema is a list of values of one schema.
type ArraySchema struct {
	element  Schema
	min, max *int
	refine   func([]any) bool
	message  string
}

// Array accepts a list whose every element fits element.
func Array(element Schema) *ArraySchema { return &ArraySchema{element: element} }

// Min requires at least n elements.
func (s *ArraySchema) Min(n int) *ArraySchema {
	out := *s
	out.min = &n
	return &out
}

// Max allows at most n elements.
func (s *ArraySchema) Max(n int) *ArraySchema {
	out := *s
	out.max = &n
	return &out
}

// Refine requires ok to hold for the whole list.
func (s *ArraySchema) Refine(ok func([]any) bool, message string) *ArraySchema {
	out := *s
	out.refine, out.message = ok, message
	return &out
}

func (s *ArraySchema) run(value any) (any, []Issue) {
	list, ok := value.([]any)
	if !ok {
		return nil, invalidType("array", value)
	}
	out := make([]any, len(list))
	var issues []Issue
	for i, element := range list {
		parsed, found := s.element.run(element)
		out[i] = parsed
		issues = append(issues, prefixed(i, found)...)
	}
	if !explicitlyAborted(issues) {
		if s.min != nil && len(list) < *s.min {
			issues = append(issues, broken("Too small: expected array to have >="+strconv.Itoa(*s.min)+" items"))
		}
		if s.max != nil && len(list) > *s.max {
			issues = append(issues, broken("Too big: expected array to have <="+strconv.Itoa(*s.max)+" items"))
		}
	}
	if s.refine != nil && !aborted(issues) && !s.refine(out) {
		issues = append(issues, broken(s.message))
	}
	return out, issues
}

func (s *ArraySchema) optional() (bool, bool) { return false, false }

func (s *ArraySchema) jsonSchema() jsonx.Object {
	out := jsonx.Object{}
	if s.min != nil {
		out = append(out, jsonx.Member{Key: "minItems", Value: *s.min})
	}
	if s.max != nil {
		out = append(out, jsonx.Member{Key: "maxItems", Value: *s.max})
	}
	return append(out, jsonx.Member{Key: "type", Value: "array"}, jsonx.Member{Key: "items", Value: s.element.jsonSchema()})
}

// ---------------------------------------------------------------------------------------------
// Objects
// ---------------------------------------------------------------------------------------------

// Field is one key of an object schema.
type Field struct {
	Key    string
	Schema Schema
}

// Report adds an issue from a check on a whole object, at a path below the object.
type Report func(path []any, message string)

// ObjectSchema is an object with exactly the given keys.
type ObjectSchema struct {
	fields []Field
	checks []func(jsonx.Object, Report)
}

// Object accepts an object that has the given keys and no other. Its output has them in this
// order.
func Object(fields ...Field) *ObjectSchema { return &ObjectSchema{fields: fields} }

// Fields returns the keys of the schema, in order.
func (s *ObjectSchema) Fields() []Field { return s.fields }

// Check adds a rule about the object as a whole. It runs only when every key is of its type.
func (s *ObjectSchema) Check(check func(jsonx.Object, Report)) *ObjectSchema {
	return &ObjectSchema{
		fields: s.fields,
		checks: append(s.checks[:len(s.checks):len(s.checks)], check),
	}
}

func (s *ObjectSchema) run(value any) (any, []Issue) {
	object, ok := value.(jsonx.Object)
	if !ok {
		return nil, invalidType("object", value)
	}
	out := make(jsonx.Object, 0, len(s.fields))
	var issues []Issue
	for _, field := range s.fields {
		input, present := object.Get(field.Key)
		if !present {
			input = Absent
		}
		in, optionalOut := field.Schema.optional()
		if !present && in && optionalOut {
			continue
		}
		parsed, found := field.Schema.run(input)
		wrongType := aborted(found)
		issues = append(issues, prefixed(field.Key, found)...)
		// A value of the right type that breaks a rule is kept, for the checks on the whole
		// object. Those do not run at all when a value is of the wrong type.
		if wrongType || parsed == Absent {
			continue
		}
		out = append(out, jsonx.Member{Key: field.Key, Value: parsed})
	}
	var unrecognized []string
	for _, member := range object {
		if !s.has(member.Key) {
			unrecognized = append(unrecognized, `"`+member.Key+`"`)
		}
	}
	if len(unrecognized) > 0 {
		label := "Unrecognized key: "
		if len(unrecognized) > 1 {
			label = "Unrecognized keys: "
		}
		issues = append(issues, broken(label+strings.Join(unrecognized, ", ")))
	}
	for _, check := range s.checks {
		if aborted(issues) {
			break
		}
		check(out, func(path []any, message string) {
			issues = append(issues, Issue{Path: path, Message: message, flow: flowContinue})
		})
	}
	return out, issues
}

func (s *ObjectSchema) has(key string) bool {
	for _, field := range s.fields {
		if field.Key == key {
			return true
		}
	}
	return false
}

func (s *ObjectSchema) optional() (bool, bool) { return false, false }

func (s *ObjectSchema) jsonSchema() jsonx.Object {
	properties := jsonx.Object{}
	var required []string
	for _, field := range s.fields {
		properties = append(properties, jsonx.Member{Key: field.Key, Value: field.Schema.jsonSchema()})
		if _, optionalOut := field.Schema.optional(); !optionalOut {
			required = append(required, field.Key)
		}
	}
	out := jsonx.Object{{Key: "type", Value: "object"}, {Key: "properties", Value: properties}}
	if len(required) > 0 {
		out = append(out, jsonx.Member{Key: "required", Value: required})
	}
	return append(out, jsonx.Member{Key: "additionalProperties", Value: false})
}

// ---------------------------------------------------------------------------------------------
// Optional keys and defaults
// ---------------------------------------------------------------------------------------------

type optionalSchema struct{ inner Schema }

// Optional accepts an absent key and leaves it absent.
func Optional(inner Schema) Schema { return optionalSchema{inner} }

func (s optionalSchema) run(value any) (any, []Issue) {
	if value == Absent {
		return Absent, nil
	}
	return s.inner.run(value)
}
func (optionalSchema) optional() (bool, bool)     { return true, true }
func (s optionalSchema) jsonSchema() jsonx.Object { return s.inner.jsonSchema() }

type defaultSchema struct {
	inner Schema
	value any
	// Whether the default is itself run through the schema, which fills its own defaults.
	checked bool
}

// Default gives an absent key the value, as it is.
func Default(inner Schema, value any) Schema { return defaultSchema{inner, value, false} }

// Prefault gives an absent key the value and then validates it, so that an empty object picks
// up the defaults of its own keys.
func Prefault(inner Schema, value any) Schema { return defaultSchema{inner, value, true} }

func (s defaultSchema) run(value any) (any, []Issue) {
	if value == Absent {
		if !s.checked {
			return s.value, nil
		}
		value = s.value
	}
	return s.inner.run(value)
}
func (defaultSchema) optional() (bool, bool) { return true, false }
func (s defaultSchema) jsonSchema() jsonx.Object {
	return append(s.inner.jsonSchema(), jsonx.Member{Key: "default", Value: s.value})
}

// JSONSchema is the JSON Schema (2020-12) of what a schema accepts. Rules that are code (Refine,
// Check) are not in it.
func JSONSchema(s Schema) jsonx.Object {
	return append(jsonx.Object{{Key: "$schema", Value: "https://json-schema.org/draft/2020-12/schema"}}, s.jsonSchema()...)
}

type anySchema struct{}

// Any accepts every value that is there. It is for a list whose elements are not JSON.
func Any() Schema { return anySchema{} }

func (anySchema) run(value any) (any, []Issue) { return value, nil }
func (anySchema) optional() (bool, bool)       { return false, false }
func (anySchema) jsonSchema() jsonx.Object     { return jsonx.Object{} }
