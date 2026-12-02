package svgicon

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

func parsed(t *testing.T, text string) string {
	t.Helper()
	icon, err := Parse(text, "i1-")
	if err != nil {
		t.Fatal(err)
	}
	return jsonx.Stringify(icon.JSON(), 0)
}

func TestAnIconIsItsShapesAndNothingElse(t *testing.T) {
	got := parsed(t, `<?xml version="1.0"?>
<!DOCTYPE svg>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 18 18" width="18" height="18">
  <title>Made-up icon</title>
  <defs>
    <linearGradient id="g" x1="0" y1="0" x2="0" y2="18" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#5ea0ef"/>
      <stop offset="1" style="stop-color:#0078d4;stop-opacity:0.9"/>
    </linearGradient>
  </defs>
  <g transform="translate(1 1)">
    <path d="M0 0h16v16H0z" fill="url(#g)" onclick="alert(1)"/>
    <circle cx="8" cy="8" r="3" style="fill:#fff;position:fixed"/>
  </g>
</svg>`)
	want := `{"viewBox":"0 0 18 18","elements":[` +
		`{"tag":"defs","attrs":{},"children":[{"tag":"linearGradient","attrs":{"id":"i1-g","x1":"0","y1":"0","x2":"0","y2":"18","gradientUnits":"userSpaceOnUse"},"children":[` +
		`{"tag":"stop","attrs":{"offset":"0","stop-color":"#5ea0ef"},"children":[]},` +
		`{"tag":"stop","attrs":{"offset":"1","stop-color":"#0078d4","stop-opacity":"0.9"},"children":[]}]}]},` +
		`{"tag":"g","attrs":{"transform":"translate(1 1)"},"children":[` +
		`{"tag":"path","attrs":{"d":"M0 0h16v16H0z","fill":"url(#i1-g)"},"children":[]},` +
		`{"tag":"circle","attrs":{"cx":"8","cy":"8","r":"3","fill":"#fff"},"children":[]}]}]}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// What could run, load, link or style the page is left out, with everything inside it.
func TestWhatCouldActIsLeftOut(t *testing.T) {
	got := parsed(t, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10">
  <script>alert(1)</script>
  <style>.a{fill:red}</style>
  <foreignObject><div xmlns="http://www.w3.org/1999/xhtml">x</div></foreignObject>
  <image href="https://example.invalid/x.png"/>
  <use xlink:href="#a"/>
  <a href="javascript:alert(1)"><rect width="1" height="1"/></a>
  <rect width="10" height="10" fill="url(https://example.invalid/x#y)" stroke="url(#missing) red" class="a" style="background:url(x)"/>
  <path d="M0 0" transform="expression(alert(1))" filter="url(#f)" mask="url(#m)"/>
  <animate attributeName="fill" to="red"/>
  <set attributeName="onload" to="alert(1)"/>
</svg>`)
	want := `{"viewBox":"0 0 10 10","elements":[` +
		`{"tag":"rect","attrs":{"width":"10","height":"10"},"children":[]},` +
		`{"tag":"path","attrs":{"d":"M0 0"},"children":[]}]}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWhatIsNoIconIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"not XML":           "<svg",
		"not SVG":           `<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`,
		"no shape":          `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><script>x</script></svg>`,
		"an entity":         `<!DOCTYPE svg [<!ENTITY a "x">]><svg xmlns="http://www.w3.org/2000/svg"><path d="&a;"/></svg>`,
		"too many elements": `<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat(`<path d="M0 0"/>`, MaxElements+1) + `</svg>`,
		"nested too deeply": `<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat("<g>", MaxDepth+1) + `<path d="M0 0"/>` + strings.Repeat("</g>", MaxDepth+1) + `</svg>`,
	} {
		if _, err := Parse(text, "i1-"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// Without a viewBox, the width and the height say what it is.
func TestTheViewBoxComesFromTheSize(t *testing.T) {
	got := parsed(t, `<svg xmlns="http://www.w3.org/2000/svg" width="48px" height="48"><rect width="48" height="48"/></svg>`)
	if !strings.HasPrefix(got, `{"viewBox":"0 0 48 48",`) {
		t.Errorf("got %s", got)
	}
}
