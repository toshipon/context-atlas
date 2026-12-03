package explorerpage

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

func TestThePageHoldsOnePlaceForTheData(t *testing.T) {
	if !strings.HasPrefix(Template, "<!doctype html>") {
		t.Error("the page does not start as an HTML document")
	}
	if count := strings.Count(Template, DataPlaceholder); count != 1 {
		t.Errorf("the placeholder stands %d times in the page", count)
	}
	if !strings.Contains(Template, `<script type="application/json" id="atlas-data">`+DataPlaceholder+`</script>`) {
		t.Error("the placeholder is not the content of the data block")
	}
}

func TestJSONForHTMLCannotEndItsElement(t *testing.T) {
	value := jsonx.Object{{Key: "a<b", Value: "</script><!-- & \U00002028\U00002029 \"quoted\" é"}}
	got := JSONForHTML(value)
	want := `{"a\u003cb":"\u003c/script\u003e\u003c!-- \u0026 \u2028\u2029 \"quoted\" é"}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := jsonx.Parse(got)
	if err != nil || jsonx.Stringify(back, 0) != jsonx.Stringify(value, 0) {
		t.Errorf("a JSON reader does not get the same value back: %v", err)
	}
}

func TestInject(t *testing.T) {
	page, err := Inject("<a>"+DataPlaceholder+"</a>", jsonx.Object{{Key: "text", Value: "$& $1 " + DataPlaceholder}})
	if err != nil {
		t.Fatal(err)
	}
	// The data is put in as it is: nothing in it is read as a pattern or as a second place.
	if want := `<a>{"text":"$\u0026 $1 \"__CONTEXT_ATLAS_DATA__\""}</a>`; page != want {
		t.Errorf("got  %s\nwant %s", page, want)
	}
	for _, template := range []string{"<a></a>", DataPlaceholder + DataPlaceholder} {
		if _, err := Inject(template, jsonx.Object{}); err == nil {
			t.Errorf("a page that does not hold the placeholder once was filled: %q", template)
		}
	}
	whole, err := Inject(Template, jsonx.Object{{Key: "format", Value: 1}})
	if err != nil || !strings.Contains(whole, `id="atlas-data">{"format":1}</script>`) {
		t.Errorf("the built page was not filled: %v", err)
	}
}

// A page served by `atlas serve` may connect to its own origin, and to nothing else; the page of
// a file never connects (ADR 0048).
func TestAServedPageConnectsToItsOwnOriginOnly(t *testing.T) {
	if strings.Contains(Template, "connect-src") {
		t.Error("the page of a file may connect")
	}
	served, err := Served(Template, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(served, "connect-src 'self'") != 1 || !strings.Contains(served, `content="default-src 'none'; connect-src 'self'; script-src`) {
		t.Errorf("the policy of the served page: %s", served[:min(len(served), 400)])
	}
	if _, err := Served("<!doctype html><p>no policy</p>", ""); err == nil {
		t.Error("a page with no policy was served")
	}
}
