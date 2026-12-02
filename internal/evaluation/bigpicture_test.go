package evaluation

import (
	"reflect"
	"testing"
)

const rubricForTest = `{
  "notice": "made up",
  "kinds": {
    "project": [
      { "id": "what", "about": "what it is", "any": ["資産管理サービス"], "where": "README.md:3" },
      { "id": "edge", "about": "the entry point", "any": ["Front Door", "frontdoor"], "where": "a.md:1" },
      { "id": "users", "about": "who uses it", "any": ["個人投資家"], "where": "a.md:2" }
    ]
  }
}`

func TestARubricSaysWhichFactsATextHolds(t *testing.T) {
	rubric, err := ParseRubric(rubricForTest)
	if err != nil {
		t.Fatal(err)
	}
	// Letters are compared as search compares them: case and width folded.
	got := rubric.Cover("project", "ミライは個人投資家向けの資産管理サービス。入口は ＦＲＯＮＴ door。")
	want := Coverage{Kind: "project", Facts: 3, Held: []string{"what", "edge", "users"}, Missing: []string{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	got = rubric.Cover("project", "The `azurerm_cdn_frontdoor_profile` is declared.")
	want = Coverage{Kind: "project", Facts: 3, Held: []string{"edge"}, Missing: []string{"what", "users"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if got := rubric.Cover("architecture", "anything"); got.Facts != 0 {
		t.Errorf("a kind the rubric does not hold: %+v", got)
	}
}

func TestARubricThatIsNotOfTheRightShapeIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"not JSON":         "{",
		"no terms":         `{"notice":"","kinds":{"project":[{"id":"a","about":"b","any":[],"where":"c"}]}}`,
		"an unknown field": `{"notice":"","kinds":{"project":[{"id":"a","about":"b","any":["x"],"where":"c","weight":2}]}}`,
		"a blank term":     `{"notice":"","kinds":{"project":[{"id":"a","about":"b","any":["  "],"where":"c"}]}}`,
	} {
		if _, err := ParseRubric(text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
