package core

import (
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

func published(id, title, description string, s schema.Schema) string {
	generated := schema.JSONSchema(s)
	document := jsonx.Object{
		generated[0],
		{Key: "$id", Value: id},
		{Key: "title", Value: title},
		{Key: "description", Value: description},
	}
	return jsonx.Stringify(append(document, generated[1:]...), 2) + "\n"
}

// IndexJSONSchema is the JSON Schema of the index file, as published in
// schema/atlas-index.schema.json. It is the contract between this implementation and anything
// else that reads an index (ADR 0010).
func IndexJSONSchema() string {
	return published(
		"urn:context-atlas:schema:atlas-index:1",
		"Context Atlas index",
		"The knowledge index that `atlas index` writes. Four rules are enforced by the implementation and cannot be stated here. "+
			"(1) Evidence per status: confirmed_fact and confirmed_decision cite 1 to 100 evidence IDs, conflict 2 to 100, unknown none, proposal and inference 0 to 100; a record asserted by an agent cannot be confirmed_fact or confirmed_decision. "+
			"(2) evidenceIds and subjectIds hold no ID twice, and a relationship connects two different entities. "+
			"(3) Text (description, revision, summary, name, configPath, statement) is not blank and holds no control, format, private-use, surrogate, line-separator or paragraph-separator character other than tab and newline; maxLength counts code points. "+
			"(4) A locator path is relative to its source: no leading slash, drive letter, backslash, empty segment, `.` or `..`, and none of the characters of rule 3; lines.end is not before lines.start. "+
			"The file is canonical: collections sorted by id in UTF-16 code-unit order, keys sorted, two-space indent, one final newline.",
		IndexSchema,
	)
}

// DomainJSONSchema is the JSON Schema of a domain definition, as published in
// schema/domain-definition.schema.json.
func DomainJSONSchema() string {
	return published(
		"urn:context-atlas:schema:domain-definition:1",
		"Context Atlas domain definition",
		"The vocabulary of a domain. Two rules cannot be stated here: every type name starts with the domain's id and a colon, and no name is defined twice in its list. Text is as in the index schema.",
		DomainDefinitionSchema,
	)
}
