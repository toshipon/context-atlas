package jsonx

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestNumberEqualsJSONStringifyOfTheReference(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/vectors/numbers.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors [][2]string
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) < 1000 {
		t.Fatalf("only %d vectors", len(vectors))
	}
	for _, vector := range vectors {
		bits, _ := strconv.ParseUint(vector[0], 16, 64)
		value := math.Float64frombits(bits)
		if got := Number(value); got != vector[1] {
			t.Errorf("Number(%s) = %s, want %s", vector[0], got, vector[1])
		}
		// And what was written reads back as the same number.
		parsed, err := Parse(vector[1])
		if err != nil || math.Float64bits(parsed.(float64)) != math.Float64bits(value) && value != 0 {
			t.Errorf("Parse(%s) = %v, %v", vector[1], parsed, err)
		}
	}
	if Number(math.NaN()) != "null" || Number(math.Inf(1)) != "null" {
		t.Error("a number JSON does not have is not null")
	}
}

type textVectors struct {
	Strings []struct {
		Text string `json:"text"`
		JSON string `json:"json"`
	} `json:"strings"`
}

func TestQuoteEqualsJSONStringifyOfTheReference(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/vectors/text.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors textVectors
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Strings) < 500 {
		t.Fatalf("only %d vectors", len(vectors.Strings))
	}
	for _, vector := range vectors.Strings {
		if got := Stringify(vector.Text, 0); got != vector.JSON {
			t.Errorf("Stringify(%q) = %s, want %s", vector.Text, got, vector.JSON)
		}
		parsed, err := Parse(vector.JSON)
		if err != nil || parsed != vector.Text {
			t.Errorf("Parse(%s) = %q, %v", vector.JSON, parsed, err)
		}
	}
}

func TestStringifyLayout(t *testing.T) {
	value := Object{
		{"b", 1},
		{"a", []any{true, nil, "x", Object{}, []any{}}},
		{"nested", Object{{"k", 0.5}}},
	}
	if got, want := Stringify(value, 0), `{"b":1,"a":[true,null,"x",{},[]],"nested":{"k":0.5}}`; got != want {
		t.Errorf("compact: %s", got)
	}
	want := "{\n  \"b\": 1,\n  \"a\": [\n    true,\n    null,\n    \"x\",\n    {},\n    []\n  ],\n  \"nested\": {\n    \"k\": 0.5\n  }\n}"
	if got := Stringify(value, 2); got != want {
		t.Errorf("indented:\n%s", got)
	}
}

func TestParseKeepsKeyOrderAsJavaScriptDoes(t *testing.T) {
	cases := []struct{ input, want string }{
		{`{"b":1,"a":2}`, `{"b":1,"a":2}`},
		// Array indexes first, ascending; the rest as written.
		{`{"b":1,"10":2,"a":3,"2":4,"01":5,"-1":6}`, `{"2":4,"10":2,"b":1,"a":3,"01":5,"-1":6}`},
		// Written twice: the first position, the last value.
		{`{"a":1,"b":2,"a":3}`, `{"a":3,"b":2}`},
		{` [ 1 , 2.50 , -0 , 1e2 , "é😀\n" ] `, `[1,2.5,0,100,"é😀\n"]`},
		{`"\ud800"`, "\"\U0000fffd\""},
		{`4294967294`, `4294967294`},
	}
	for _, c := range cases {
		value, err := Parse(c.input)
		if err != nil {
			t.Errorf("Parse(%s): %v", c.input, err)
			continue
		}
		if got := Stringify(value, 0); got != c.want {
			t.Errorf("Parse(%s) writes %s, want %s", c.input, got, c.want)
		}
	}
}

func TestParseRefusesWhatJSONParseRefuses(t *testing.T) {
	for _, input := range []string{
		"", " ", "{", "[1,]", `{"a":1,}`, `{a:1}`, "'a'", "01", "1.", ".5", "+1", "1e", "0x10", "NaN", "Infinity",
		"tru", "nul", `"a`, "\"a\nb\"", `"\x"`, `"\u12"`, "[1 2]", `{"a" 1}`, "1 2", "// c\n1", "\"\t\"", "\x00",
		"\"\xff\"", strings.Repeat("[", MaxDepth+2) + strings.Repeat("]", MaxDepth+2),
	} {
		if _, err := Parse(input); err == nil {
			t.Errorf("Parse(%q) succeeded", input)
		}
	}
	if _, err := Parse(strings.Repeat("[", 100) + strings.Repeat("]", 100)); err != nil {
		t.Error("ordinary nesting is refused")
	}
}

func TestSortedOrdersKeysByCodeUnit(t *testing.T) {
	value, _ := Parse("{\"b\":{\"z\":1,\"a\":2},\"a\":[{\"y\":1,\"x\":2}],\"\U0001f600\":1,\"\U0000e000\":2}")
	want := "{\"a\":[{\"x\":2,\"y\":1}],\"b\":{\"a\":2,\"z\":1},\"\U0001f600\":1,\"\U0000e000\":2}"
	if got := Stringify(Sorted(value), 0); got != want {
		t.Errorf("got %s", got)
	}
}
