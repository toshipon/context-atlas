package languages

import (
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/domaincode"
)

func TestTheNamesOfTheTestsOfAFile(t *testing.T) {
	said := func(list []domaincode.Declared) string {
		var out []string
		for _, one := range list {
			out = append(out, one.Name+":"+strconv.Itoa(one.Line))
		}
		return strings.Join(out, "|")
	}
	for name, one := range map[string]struct {
		got  []domaincode.Declared
		want string
	}{
		"go": {GoTests{}.Tests("package a\n\n// TestComment is none.\nfunc TestKeep(t *testing.T) {\n\tt.Run(\"sub\", nil)\n}\n\nfunc Testify() {}\n\nvar TestData = 1\n\nfunc (s suite) TestMethod() {}\n\nfunc FuzzKeep(f *testing.F) {}\n"),
			"TestKeep:4|FuzzKeep:14"},
		"go that does not parse": {GoTests{}.Tests("package a\nfunc TestKeep( {"), ""},
		"ecmascript": {EcmascriptTests{}.Tests("// it('is a comment', 1)\ndescribe('the queue', () => {\n  it('keeps what it\\'s given', () => {});\n  test.skip(\n    \"drops the oldest\", () => {});\n  it(`is a ${template}`, () => {});\n  edit('is no test');\n  a.test('is no test');\n});\n"),
			"the queue:2|keeps what it's given:3|drops the oldest:5"},
		"python": {PythonTests{}.Tests("\"\"\"\ndef test_in_a_string():\n\"\"\"\n# def test_in_a_comment():\nclass TestQueue:\n    def test_keeps(self):\n        pass\n\nasync def test_drops():\n    pass\n\ndef helper():\n    pass\n"),
			"test_keeps:6|test_drops:9"},
	} {
		if got := said(one.got); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}
