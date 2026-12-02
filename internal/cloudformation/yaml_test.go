package cloudformation

import (
	"strconv"
	"strings"
	"testing"
)

// shape writes a node as one line, so that a test can say what was read: a scalar as its text
// (in quotes when it was written in quotes), a tag before what it stands on, and the lines a
// node spans where a test asks for them.
func shape(node Node) string {
	prefix := ""
	if node.Tag != "" {
		prefix = "!" + node.Tag + " "
	}
	switch node.Kind {
	case Mapping:
		parts := make([]string, len(node.Entries))
		for i, entry := range node.Entries {
			parts[i] = entry.Key + ": " + shape(entry.Value)
		}
		return prefix + "{" + strings.Join(parts, ", ") + "}"
	case Sequence:
		parts := make([]string, len(node.Items))
		for i, item := range node.Items {
			parts[i] = shape(item)
		}
		return prefix + "[" + strings.Join(parts, ", ") + "]"
	}
	if node.Quoted {
		return prefix + strconv.Quote(node.Value)
	}
	return prefix + node.Value
}

func read(t *testing.T, text string) Node {
	t.Helper()
	node, ok := ParseYAML(text)
	if !ok {
		t.Fatalf("the document was refused:\n%s", text)
	}
	return node
}

func TestReadsBlockMappingsAndSequences(t *testing.T) {
	for name, check := range map[string][2]string{
		"a mapping":                      {"a: 1\nb: two\n", "{a: 1, b: two}"},
		"a nested mapping":               {"a:\n  b:\n    c: 1\n  d: 2\ne: 3\n", "{a: {b: {c: 1}, d: 2}, e: 3}"},
		"a sequence":                     {"a:\n  - x\n  - y\n", "{a: [x, y]}"},
		"a sequence at the key's indent": {"a:\n- x\n- y\nb: 1\n", "{a: [x, y], b: 1}"},
		"mappings in a sequence":         {"a:\n  - k: 1\n    l: 2\n  - k: 3\n", "{a: [{k: 1, l: 2}, {k: 3}]}"},
		"a sequence in a sequence":       {"- - a\n  - b\n- c\n", "[[a, b], c]"},
		"a key without a value":          {"a:\nb: 1\n", "{a: , b: 1}"},
		"a quoted key":                   {"\"a b\": 1\n'c: d': 2\n", "{a b: 1, c: d: 2}"},
		"a colon inside a value":         {"a: arn:aws:s3:::bucket\nb: http://x/y\n", "{a: arn:aws:s3:::bucket, b: http://x/y}"},
		"a document marker":              {"---\na: 1\n...\n---\nb: 2\n", "{a: 1}"},
		"a value that goes on":           {"a: one\n  two\nb: 1\n", "{a: one two, b: 1}"},
		"windows line ends":              {"a: 1\r\nb:\r\n  - x\r\n", "{a: 1, b: [x]}"},
	} {
		if got := shape(read(t, check[0])); got != check[1] {
			t.Errorf("%s: read %s, want %s", name, got, check[1])
		}
	}
}

func TestReadsScalars(t *testing.T) {
	for name, check := range map[string][2]string{
		"double quotes":              {`a: "x: y # z"` + "\n", `{a: "x: y # z"}`},
		"escapes":                    {`a: "t\tn\nq\"u\u0041\/"` + "\n", `{a: "t\tn\nq\"uA/"}`},
		"single quotes":              {"a: 'it''s # here'\n", `{a: "it's # here"}`},
		"quotes over lines":          {"a: \"one\n  two\"\nb: 1\n", `{a: "one two", b: 1}`},
		"a literal block":            {"a: |\n  one\n   two\n\n  three\nb: 1\n", `{a: "one\n two\n\nthree\n", b: 1}`},
		"a literal block, stripped":  {"a: |-\n  one\n  # not a comment\nb: 1\n", `{a: "one\n# not a comment", b: 1}`},
		"a folded block":             {"a: >\n  one\n  two\nb: 1\n", `{a: "one two\n", b: 1}`},
		"a comment behind a value":   {"a: one # two\nb: 'x' # y\n", `{a: one, b: "x"}`},
		"a hash that is no comment":  {"a: one#two\n", "{a: one#two}"},
		"an alias is kept as text":   {"a: &anchor one\nb: *anchor\n", "{a: one, b: *anchor}"},
		"an empty flow collection":   {"a: []\nb: {}\n", "{a: [], b: {}}"},
		"a block scalar at the end":  {"a: |\n  one", `{a: "one\n"}`},
		"a block in a sequence":      {"- |\n  one\n- two\n", `["one\n", two]`},
		"a tab before a comment":     {"a: 1\t# c\n", "{a: 1}"},
		"a quoted scalar with colon": {"- \"a: b\"\n", `["a: b"]`},
	} {
		got := read(t, check[0])
		// A block scalar is written like a quoted one here, so that its line ends show.
		var mark func(node *Node)
		mark = func(node *Node) {
			node.Quoted = node.Quoted || node.Block
			for i := range node.Entries {
				mark(&node.Entries[i].Value)
			}
			for i := range node.Items {
				mark(&node.Items[i])
			}
		}
		mark(&got)
		if shape(got) != check[1] {
			t.Errorf("%s: read %s, want %s", name, shape(got), check[1])
		}
	}
}

func TestReadsFlowCollectionsAndJSON(t *testing.T) {
	for name, check := range map[string][2]string{
		"a flow sequence":            {"a: [x, y, 3]\n", "{a: [x, y, 3]}"},
		"a flow mapping":             {"a: {k: v, l: [1, 2]}\n", "{a: {k: v, l: [1, 2]}}"},
		"flow over lines":            {"a: [\n  x,\n  y\n]\nb: 1\n", "{a: [x, y], b: 1}"},
		"a comment in a flow":        {"a: [x, # one\n  y]\n", "{a: [x, y]}"},
		"JSON":                       {"{\n\t\"a\": {\"b\": [1, \"two\", true, null]},\n\t\"c\":\"d\"\n}\n", `{a: {b: [1, "two", true, null]}, c: "d"}`},
		"JSON on one line":           {`{"a":1,"b":{"c":[]}}`, "{a: 1, b: {c: []}}"},
		"a list as the document":     {`[{"k": "v"}, {"k": "w"}]`, `[{k: "v"}, {k: "w"}]`},
		"a trailing comma":           {"a: [x, y,]\n", "{a: [x, y]}"},
		"a flow that is never ended": {"a: [x, y\nb: 1\n", "{a: [x, y b: 1]}"},
	} {
		if got := shape(read(t, check[0])); got != check[1] {
			t.Errorf("%s: read %s, want %s", name, got, check[1])
		}
	}
}

func TestReadsTags(t *testing.T) {
	for name, check := range map[string][2]string{
		"a tag on a scalar":           {"a: !Ref Thing\n", "{a: !Ref Thing}"},
		"a tag on a flow sequence":    {"a: !Join [\"-\", [x, !Ref Y]]\n", `{a: !Join ["-", [x, !Ref Y]]}`},
		"a tag on a block sequence":   {"a: !If\n  - Cond\n  - x\n  - !Ref AWS::NoValue\nb: 1\n", "{a: !If [Cond, x, !Ref AWS::NoValue], b: 1}"},
		"a tag on a block mapping":    {"a: !Transform\n  Name: N\n", "{a: !Transform {Name: N}}"},
		"a tag on a block scalar":     {"a: !Sub |\n  one ${Two}\nb: 1\n", "{a: !Sub one ${Two}\n, b: 1}"},
		"a tag on a quoted scalar":    {"a: !Sub \"${A}-x\"\n", `{a: !Sub "${A}-x"}`},
		"a tag in a sequence":         {"- !GetAtt A.B\n- !Ref C\n", "[!GetAtt A.B, !Ref C]"},
		"a tag on a sequence item":    {"- !Equals\n  - !Ref Env\n  - prod\n", "[!Equals [!Ref Env, prod]]"},
		"a tag of the language":       {"a: !!str 1\n", "{a: 1}"},
		"a tag in a flow mapping":     {"a: {k: !Ref X, l: !GetAtt [Y, Z]}\n", "{a: {k: !Ref X, l: !GetAtt [Y, Z]}}"},
		"a sequence at the tag's key": {"a: !And\n- !Condition X\n- !Condition Y\n", "{a: !And [!Condition X, !Condition Y]}"},
	} {
		if got := shape(read(t, check[0])); got != check[1] {
			t.Errorf("%s: read %s, want %s", name, got, check[1])
		}
	}
}

func TestSaysWhereThingsAre(t *testing.T) {
	root := read(t, strings.Join([]string{
		"Resources:",          // 1
		"  Db:",               // 2
		"    Type: AWS::X::Y", // 3
		"    Properties:",     // 4
		"      Script: |",     // 5
		"        one",         // 6
		"        two",         // 7
		"",                    // 8
		"      List:",         // 9
		"        - a",         // 10
		"        - k: v",      // 11
		"          l: w",      // 12
		"      Flow: [",       // 13
		"        x, y",        // 14
		"      ]",             // 15
		"Outputs: {}",         // 16
	}, "\n"))
	lines := map[string][2]int{}
	var walk func(path string, node Node)
	walk = func(path string, node Node) {
		for _, entry := range node.Entries {
			lines[path+entry.Key] = [2]int{entry.Line, entry.Value.EndLine}
			walk(path+entry.Key+".", entry.Value)
		}
		for i, item := range node.Items {
			lines[path+strconv.Itoa(i+1)] = [2]int{item.Line, item.EndLine}
			walk(path+strconv.Itoa(i+1)+".", item)
		}
	}
	walk("", root)
	for path, want := range map[string][2]int{
		"Resources":                        {1, 15},
		"Resources.Db":                     {2, 15},
		"Resources.Db.Type":                {3, 3},
		"Resources.Db.Properties.Script":   {5, 7},
		"Resources.Db.Properties.List":     {9, 12},
		"Resources.Db.Properties.List.1":   {10, 10},
		"Resources.Db.Properties.List.2":   {11, 12},
		"Resources.Db.Properties.List.2.l": {12, 12},
		"Resources.Db.Properties.Flow":     {13, 15},
		"Outputs":                          {16, 16},
	} {
		if lines[path] != want {
			t.Errorf("%s spans %v, want %v", path, lines[path], want)
		}
	}
}

func TestKeepsTheCommentsThatStandWithAnEntry(t *testing.T) {
	root := read(t, strings.Join([]string{
		"# The network of the shop.",  // 1
		"# See WI-4203.",              // 2
		"Resources:",                  // 3
		"",                            // 4
		"  # Not with anything.",      // 5
		"",                            // 6
		"  # Kept on deletion (#77).", // 7
		"  Db: # the database",        // 8
		"    Type: T # why",           // 9
		"    Script: |",               // 10
		"      # part of the script",  // 11
		"      run",                   // 12
		"    List:",                   // 13
		"      # the first",           // 14
		"      - a",                   // 15
		"      - b # the second",      // 16
		"    Text: \"a # b\"",         // 17
	}, "\n"))
	said := map[string]string{}
	var walk func(path string, node Node)
	collect := func(path string, comments []Comment) {
		var parts []string
		for _, comment := range comments {
			parts = append(parts, strconv.Itoa(comment.Line)+"-"+strconv.Itoa(comment.EndLine)+" "+comment.Text)
		}
		if len(parts) > 0 {
			said[path] = strings.Join(parts, " | ")
		}
	}
	walk = func(path string, node Node) {
		for _, entry := range node.Entries {
			collect(path+entry.Key, entry.Comments)
			walk(path+entry.Key+".", entry.Value)
		}
		for i, item := range node.Items {
			collect(path+strconv.Itoa(i+1), item.Comments)
			walk(path+strconv.Itoa(i+1)+".", item)
		}
	}
	walk("", root)
	want := map[string]string{
		"Resources":           "1-2 The network of the shop. See WI-4203.",
		"Resources.Db":        "7-7 Kept on deletion (#77). | 8-8 the database",
		"Resources.Db.Type":   "9-9 why",
		"Resources.Db.List.1": "14-14 the first",
		"Resources.Db.List.2": "16-16 the second",
	}
	for path, text := range want {
		if said[path] != text {
			t.Errorf("%s bears %q, want %q", path, said[path], text)
		}
	}
	for path, text := range said {
		if _, expected := want[path]; !expected {
			t.Errorf("%s bears %q and should bear nothing", path, text)
		}
	}
}

func TestRefusesWhatNestsTooDeeply(t *testing.T) {
	if _, ok := ParseYAML(strings.Repeat("[", 10_000)); ok {
		t.Error("ten thousand open brackets were read")
	}
	deep := ""
	for i := 0; i < 500; i++ {
		deep += strings.Repeat(" ", i) + "k:\n"
	}
	if _, ok := ParseYAML(deep); ok {
		t.Error("five hundred nested mappings were read")
	}
	if _, ok := ParseYAML(strings.Repeat("- ", 500) + "x"); ok {
		t.Error("five hundred nested sequences were read")
	}
}

// Whatever the text is, the reader comes back: with what it found, or with a refusal.
func TestNeverFailsOnAnyInput(t *testing.T) {
	sample := "a: !Sub |\n  x ${Y}\nb: [1, {c: \"d\\u00e9\", 'e': !Ref F}]\n? odd\n: thing\n- - g\n  - h: i\n# j\nk: \"l\n  m\" # n\no: &p q\n<<: *p\n{\"r\": [1, 2]}\n\t\ttab: 1\n"
	for start := 0; start < len(sample); start++ {
		for _, end := range []int{start, start + 1, start + 7, len(sample)} {
			if end > len(sample) || end < start {
				continue
			}
			ParseYAML(sample[start:end])
			ParseYAML(sample[:start] + "\x00\xff" + sample[end:])
			ParseYAML(sample[end:] + sample[:start])
		}
	}
	for _, text := range []string{"", "\n\n", "#", ":", "- ", "-", "!", "!T", "a: !", "\"", "'", "[", "{", "{a", "{a:", "a: |", "a: >\n", "- !X\n", "? x", "*", "&", "&a", "a:\n\tb: 1", "]", "}", ",", "a: [}]", "a: {]}", "\ufeffa: 1"} {
		ParseYAML(text)
	}
}
