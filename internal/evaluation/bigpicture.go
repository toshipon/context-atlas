package evaluation

import (
	"errors"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// ---------------------------------------------------------------------------------------------
// The big picture (ADR 0029)
//
// A rubric says, by hand, which facts an explanation of a kind must hold to give the big
// picture of a project: what the system is, who uses it, its main features and flows, and how
// it is built from end to end. Each fact is stated by terms; a text holds it when one of its
// terms is in it. It measures what a model was given (a summary cannot say what its excerpts do
// not hold) and what a model wrote.
// ---------------------------------------------------------------------------------------------

// Fact is one thing a big picture must say.
type Fact struct {
	ID, About string
	// The terms that state it: one of them is enough.
	Any []string
}

// Rubric holds the facts of each kind of explanation.
type Rubric struct {
	kinds map[string][]Fact
}

// Coverage is which facts of a kind a text holds.
type Coverage struct {
	Kind  string
	Facts int
	// The IDs of the facts held and missing, in the order of the rubric.
	Held, Missing []string
}

var factSchema = schema.Object(
	schema.Field{Key: "id", Schema: core.Text(60)},
	schema.Field{Key: "about", Schema: core.Text(300)},
	schema.Field{Key: "any", Schema: schema.Array(core.Text(100)).Min(1).Max(10)},
	schema.Field{Key: "where", Schema: core.Text(500)},
)

var rubricSchema = func() schema.Schema {
	kinds := make([]schema.Field, len(agent.ExplanationKinds))
	for i, kind := range agent.ExplanationKinds {
		kinds[i] = schema.Field{Key: kind, Schema: schema.Optional(schema.Array(factSchema).Max(100))}
	}
	return schema.Object(
		schema.Field{Key: "notice", Schema: schema.String().Max(1000)},
		schema.Field{Key: "kinds", Schema: schema.Object(kinds...)},
	)
}()

// ParseRubric reads a rubric, as `ground-truth/big-picture.json` holds it.
func ParseRubric(text string) (Rubric, error) {
	parsed, err := jsonx.Parse(text)
	if err != nil {
		return Rubric{}, errors.New("the rubric is not JSON")
	}
	valid, issues := schema.Parse(rubricSchema, parsed)
	if len(issues) > 0 {
		return Rubric{}, errors.New("the rubric is not of the right shape: " + issues[0].Message)
	}
	rubric := Rubric{kinds: map[string][]Fact{}}
	kinds, _ := valid.(jsonx.Object).Get("kinds")
	for _, kind := range kinds.(jsonx.Object) {
		for _, item := range kind.Value.([]any) {
			fact := item.(jsonx.Object)
			id, _ := fact.Get("id")
			about, _ := fact.Get("about")
			terms, _ := fact.Get("any")
			out := Fact{ID: id.(string), About: about.(string)}
			for _, term := range terms.([]any) {
				out.Any = append(out.Any, term.(string))
			}
			rubric.kinds[kind.Key] = append(rubric.kinds[kind.Key], out)
		}
	}
	return rubric, nil
}

// Facts are the facts of a kind.
func (r Rubric) Facts(kind string) []Fact { return r.kinds[kind] }

// bigPictureNormal is text as search compares it: width folded, lower case.
func bigPictureNormal(text string) string { return jstext.ToLower(jstext.FoldWidth(text)) }

// Cover says which facts of a kind a text holds.
func (r Rubric) Cover(kind, text string) Coverage {
	facts := r.kinds[kind]
	out := Coverage{Kind: kind, Facts: len(facts), Held: []string{}, Missing: []string{}}
	normal := bigPictureNormal(text)
	for _, fact := range facts {
		held := false
		for _, term := range fact.Any {
			if strings.Contains(normal, bigPictureNormal(term)) {
				held = true
				break
			}
		}
		if held {
			out.Held = append(out.Held, fact.ID)
		} else {
			out.Missing = append(out.Missing, fact.ID)
		}
	}
	return out
}
