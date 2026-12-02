package core

import (
	"flag"
	"os"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

var update = flag.Bool("update", false, "rewrite the published JSON Schema files")

// The files under schema/ are what this implementation enforces: they are generated from the
// schemas the validation runs on. Run `go test ./internal/core -run Published -update` after
// changing a schema, and tell whoever reads the index.
func TestPublishedSchemaFilesAreTheSchemasInForce(t *testing.T) {
	for file, want := range map[string]string{
		"../../schema/atlas-index.schema.json":       IndexJSONSchema(),
		"../../schema/domain-definition.schema.json": DomainJSONSchema(),
	} {
		if *update {
			if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s is not what the schema generates; run with -update", file)
		}
	}
}

// The reference implementation's schemas, as its validation library wrote them as JSON Schema
// before it was removed. The schemas here must describe the same documents.
func TestSchemasEqualThoseOfTheReference(t *testing.T) {
	for file, s := range map[string]schema.Schema{
		"../../testdata/parity/schema/atlas-index.zod.json":       IndexSchema,
		"../../testdata/parity/schema/domain-definition.zod.json": DomainDefinitionSchema,
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		reference, err := jsonx.Parse(string(data))
		if err != nil {
			t.Fatal(err)
		}
		want := jsonx.Stringify(jsonx.Sorted(reference), 2)
		got := jsonx.Stringify(jsonx.Sorted(schema.JSONSchema(s)), 2)
		if got != want {
			t.Errorf("%s differs from the schema here.\n got:\n%s\nwant:\n%s", file, got, want)
		}
	}
}
