package core

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

// CoreEntityTypes are the entity types every index may use, unprefixed.
var CoreEntityTypes = []string{
	"project",
	"requirement",
	"component",
	"resource",
	"configuration",
	"decision",
	"constraint",
	"risk",
	"issue",
	// What a project can do, as its documentation says (ADR 0021).
	"capability",
}

// CoreRelationshipTypes are the relationship types every index may use.
var CoreRelationshipTypes = []string{
	"depends_on",
	"implements",
	"satisfies",
	"constrained_by",
	"decided_by",
	"justified_by",
	"supersedes",
	"contradicts",
	"affects",
	"mitigates",
	"references",
	// Containment. Hierarchy navigation is domain-independent, so core needs one (ADR 0006).
	"part_of",
}

// Hints end up in rendered output, so they are restricted to values that are safe to render.
var visualizationHintSchema = schema.Object(
	schema.Field{Key: "group", Schema: schema.Optional(Text(50))},
	schema.Field{Key: "shape", Schema: schema.Optional(schema.Enum("ellipse", "rectangle", "round-rectangle", "diamond", "hexagon"))},
	schema.Field{Key: "color", Schema: schema.Optional(schema.String().Pattern(`^#[0-9a-f]{6}$`, "must be a lower-case hex colour such as #1f77b4"))},
)

var entityTypeDefinitionSchema = schema.Object(
	schema.Field{Key: "name", Schema: TypeNameSchema},
	// The core type this type specializes, so domain-independent views can include it.
	schema.Field{Key: "extends", Schema: schema.Optional(schema.Enum(CoreEntityTypes...))},
	schema.Field{Key: "description", Schema: Text(300)},
	schema.Field{Key: "visualization", Schema: schema.Optional(visualizationHintSchema)},
)

var relationshipTypeDefinitionSchema = schema.Object(
	schema.Field{Key: "name", Schema: TypeNameSchema},
	schema.Field{Key: "description", Schema: Text(300)},
)

// DomainDefinitionSchema is the declarative half of a domain: its vocabulary. Extractors are
// the other half.
var DomainDefinitionSchema = schema.Object(
	schema.Field{Key: "id", Schema: schema.String().Pattern(`^[a-z][a-z0-9-]{0,49}$`, "must be a lower-case identifier")},
	schema.Field{Key: "version", Schema: Text(50)},
	schema.Field{Key: "description", Schema: Text(500)},
	schema.Field{Key: "entityTypes", Schema: schema.Array(entityTypeDefinitionSchema)},
	schema.Field{Key: "relationshipTypes", Schema: schema.Array(relationshipTypeDefinitionSchema)},
).Check(func(domain jsonx.Object, report schema.Report) {
	id := text(domain, "id")
	seen := map[string]bool{}
	for _, list := range []string{"entityTypes", "relationshipTypes"} {
		for position, definition := range children(domain, list) {
			object, ok := definition.(jsonx.Object)
			if !ok {
				continue
			}
			name := text(object, "name")
			path := []any{list, position, "name"}
			if !strings.HasPrefix(name, id+":") {
				report(path, `must start with "`+id+`:"`)
			}
			if seen[list+"/"+name] {
				report(path, "is defined twice")
			}
			seen[list+"/"+name] = true
		}
	}
})

// VisualizationHint says how a type may be drawn.
type VisualizationHint struct {
	Group string
	Shape string
	Color string
}

// EntityTypeDefinition is one entity type of a domain.
type EntityTypeDefinition struct {
	Name string
	// The core type this type specializes; empty when it specializes none.
	Extends       string
	Description   string
	Visualization *VisualizationHint
}

// RelationshipTypeDefinition is one relationship type of a domain.
type RelationshipTypeDefinition struct {
	Name        string
	Description string
}

// DomainDefinition is the vocabulary of a domain.
type DomainDefinition struct {
	ID                string
	Version           string
	Description       string
	EntityTypes       []EntityTypeDefinition
	RelationshipTypes []RelationshipTypeDefinition
}

// JSON returns the definition as a JSON object.
func (d *DomainDefinition) JSON() any {
	entityTypes := make([]any, len(d.EntityTypes))
	for i, definition := range d.EntityTypes {
		object := jsonx.Object{{Key: "name", Value: definition.Name}}
		if definition.Extends != "" {
			object = append(object, jsonx.Member{Key: "extends", Value: definition.Extends})
		}
		object = append(object, jsonx.Member{Key: "description", Value: definition.Description})
		if hint := definition.Visualization; hint != nil {
			visualization := jsonx.Object{}
			if hint.Group != "" {
				visualization = append(visualization, jsonx.Member{Key: "group", Value: hint.Group})
			}
			if hint.Shape != "" {
				visualization = append(visualization, jsonx.Member{Key: "shape", Value: hint.Shape})
			}
			if hint.Color != "" {
				visualization = append(visualization, jsonx.Member{Key: "color", Value: hint.Color})
			}
			object = append(object, jsonx.Member{Key: "visualization", Value: visualization})
		}
		entityTypes[i] = object
	}
	relationshipTypes := make([]any, len(d.RelationshipTypes))
	for i, definition := range d.RelationshipTypes {
		relationshipTypes[i] = jsonx.Object{
			{Key: "name", Value: definition.Name},
			{Key: "description", Value: definition.Description},
		}
	}
	return jsonx.Object{
		{Key: "id", Value: d.ID},
		{Key: "version", Value: d.Version},
		{Key: "description", Value: d.Description},
		{Key: "entityTypes", Value: entityTypes},
		{Key: "relationshipTypes", Value: relationshipTypes},
	}
}

// ParseDomainDefinition validates a JSON value as a domain definition.
func ParseDomainDefinition(value any) (*DomainDefinition, *Failure) {
	valid, issues := schema.Parse(DomainDefinitionSchema, value)
	if len(issues) > 0 {
		return nil, &Failure{Code: "invalid_domain", Message: schema.Prettify(issues)}
	}
	object := valid.(jsonx.Object)
	domain := &DomainDefinition{
		ID:          text(object, "id"),
		Version:     text(object, "version"),
		Description: text(object, "description"),
	}
	for _, value := range children(object, "entityTypes") {
		definition := value.(jsonx.Object)
		entityType := EntityTypeDefinition{
			Name:        text(definition, "name"),
			Extends:     text(definition, "extends"),
			Description: text(definition, "description"),
		}
		if definition.Has("visualization") {
			hint := child(definition, "visualization")
			entityType.Visualization = &VisualizationHint{
				Group: text(hint, "group"),
				Shape: text(hint, "shape"),
				Color: text(hint, "color"),
			}
		}
		domain.EntityTypes = append(domain.EntityTypes, entityType)
	}
	for _, value := range children(object, "relationshipTypes") {
		definition := value.(jsonx.Object)
		domain.RelationshipTypes = append(domain.RelationshipTypes, RelationshipTypeDefinition{
			Name:        text(definition, "name"),
			Description: text(definition, "description"),
		})
	}
	return domain, nil
}

// TypeRegistry is the gate every type name in an index must pass. Core never branches on a
// domain type.
type TypeRegistry struct {
	// Entity type to the core type it is or extends; empty when it extends none.
	coreTypeByEntityType map[string]string
	relationshipTypes    map[string]bool
}

// NewTypeRegistry builds the registry of the core types and those of the given domains.
func NewTypeRegistry(domains []*DomainDefinition) (*TypeRegistry, *Failure) {
	registry := &TypeRegistry{
		coreTypeByEntityType: map[string]string{},
		relationshipTypes:    map[string]bool{},
	}
	for _, name := range CoreEntityTypes {
		registry.coreTypeByEntityType[name] = name
	}
	for _, name := range CoreRelationshipTypes {
		registry.relationshipTypes[name] = true
	}
	seen := map[string]bool{}
	for _, domain := range domains {
		if seen[domain.ID] {
			return nil, &Failure{Code: "invalid_request", Message: `Domain "` + domain.ID + `" is registered twice`}
		}
		seen[domain.ID] = true
		for _, definition := range domain.EntityTypes {
			registry.coreTypeByEntityType[definition.Name] = definition.Extends
		}
		for _, definition := range domain.RelationshipTypes {
			registry.relationshipTypes[definition.Name] = true
		}
	}
	return registry, nil
}

// HasEntityType reports whether the type is a core type or defined by a registered domain.
func (r *TypeRegistry) HasEntityType(name string) bool {
	_, ok := r.coreTypeByEntityType[name]
	return ok
}

// HasRelationshipType reports whether the type is a core type or defined by a registered domain.
func (r *TypeRegistry) HasRelationshipType(name string) bool { return r.relationshipTypes[name] }

// CoreTypeOf returns the core type that a type is or extends; empty when there is none.
func (r *TypeRegistry) CoreTypeOf(name string) string { return r.coreTypeByEntityType[name] }
