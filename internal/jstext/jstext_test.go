package jstext

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

func TestLen16(t *testing.T) {
	cases := map[string]int{"": 0, "abc": 3, "é": 1, "日本": 2, "😀": 2, "a😀b": 4}
	for input, want := range cases {
		if got := Len16(input); got != want {
			t.Errorf("Len16(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestCompareIsUTF16Order(t *testing.T) {
	// As sorted by JavaScript: U+10000 (D800 DC00) comes before U+E000 and U+FFFF.
	want := []string{"", "a", "ab", "a\U00010000", "a\U0000e000", "a\U0000ffff", "b", "é", "\U00010000", "\U0001F600", "\U0000e000"}
	got := append([]string(nil), want...)
	sort.Slice(got, func(i, j int) bool { return got[len(got)-1-i] < got[len(got)-1-j] })
	sort.SliceStable(got, func(i, j int) bool { return Less(got[i], got[j]) })
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order differs at %d: got %q, want %q", i, got, want)
		}
	}
	if Compare("x", "x") != 0 || Compare("x", "xy") != -1 || Compare("xy", "x") != 1 {
		t.Error("prefix order is wrong")
	}
}

func TestTrimUsesJavaScriptWhiteSpace(t *testing.T) {
	if got := Trim("\U0000feff\U000000a0 a b\U00002028\t"); got != "a b" {
		t.Errorf("Trim = %q", got)
	}
	// U+0085 is white space to Go and not to JavaScript.
	if got := Trim("\u0085a\u0085"); got != "\u0085a\u0085" {
		t.Errorf("Trim removed U+0085: %q", got)
	}
	if !IsBlank(" \t\U00003000") || IsBlank(" x ") {
		t.Error("IsBlank is wrong")
	}
}

func TestToLower(t *testing.T) {
	cases := map[string]string{
		"ABC":        "abc",
		"Straße":     "straße",
		"İstanbul":   "i\U00000307stanbul",
		"ΟΔΟΣ":       "οδος",
		"ΟΔΟΣ ΣΟΦΟΣ": "οδος σοφος",
		"Σ":          "σ",
		"ΑΣ.":        "ας.",
		"ΑΣΑ":        "ασα",
	}
	for input, want := range cases {
		if got := ToLower(input); got != want {
			t.Errorf("ToLower(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSlice16(t *testing.T) {
	if got := Slice16("a😀b", 2); got != "a" {
		t.Errorf("a cut inside a pair keeps %q", got)
	}
	if got := Slice16("a😀b", 3); got != "a😀" {
		t.Errorf("got %q", got)
	}
	if got := Slice16("abc", 10); got != "abc" {
		t.Errorf("got %q", got)
	}
}

func TestDecodeUTF8(t *testing.T) {
	cases := []struct {
		name  string
		input []byte
		want  string
	}{
		{"plain", []byte("héllo"), "héllo"},
		{"byte order mark", []byte("\xEF\xBB\xBFa"), "a"},
		{"a mark only at the start", []byte("a\xEF\xBB\xBF"), "a\U0000feff"},
		{"lone continuation", []byte("a\x80b"), "a\U0000fffdb"},
		{"truncated three-byte sequence is one replacement", []byte("a\xE2\x82b"), "a\U0000fffdb"},
		{"truncated at the end", []byte("a\xF0\x9F\x98"), "a\U0000fffd"},
		{"overlong", []byte("\xC0\xAF"), "\U0000fffd\U0000fffd"},
		{"surrogate", []byte("\xED\xA0\x80"), "\U0000fffd\U0000fffd\U0000fffd"},
		{"invalid then valid lead", []byte("\xE2\xE2\x82\xAC"), "\U0000fffd€"},
		{"beyond U+10FFFF", []byte("\xF4\x90\x80\x80"), "\U0000fffd\U0000fffd\U0000fffd\U0000fffd"},
	}
	for _, c := range cases {
		if got := DecodeUTF8(c.input); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMustCompileTranslatesJavaScriptSyntax(t *testing.T) {
	cases := []struct {
		source, flags, input string
		want                 bool
	}{
		{`^\s+$`, "", "\U000000a0\U0000feff", true},
		{`^\S+$`, "", "a\U000000a0", false},
		{`^a.b$`, "", "a\rb", false},
		{`^a.b$`, "s", "a\nb", true},
		{`token`, "i", "TOKEN", true},
		{`token`, "i", "to\U0000212aen", false}, // KELVIN SIGN folds to k in Unicode, not in JavaScript
		{`pass`, "i", "pa\U0000017f\U0000017f", false},
		{`^[a-c]+$`, "i", "AbC", true},
		{`^[^a-c]+$`, "i", "B", false},
		{`^[\s/:@]+$`, "", "/ :\U00003000", true},
		{`^\/xA$`, "", "/xA", true},
		{`^[[\]]+$`, "", "[]", true},
		{`^x`, "m", "a\rx", true},
		{`^[\p{L}\p{N}]+$`, "u", "日本9", true},
	}
	for _, c := range cases {
		if got := MustCompile(c.source, c.flags).MatchString(c.input); got != c.want {
			t.Errorf("/%s/%s on %q = %v, want %v", c.source, c.flags, c.input, got, c.want)
		}
	}
}

func TestMustCompileRefusesWhatRE2Lacks(t *testing.T) {
	for _, source := range []string{`(?<!a)b`, `a(?=b)`, `a(?!b)`, `(a)\1`, `[\S]`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s compiled", source)
				}
			}()
			MustCompile(source, "")
		}()
	}
}

type vectors struct {
	Strings []struct {
		Text      string   `json:"text"`
		Length    int      `json:"length"`
		Lower     string   `json:"lower"`
		Trim      string   `json:"trim"`
		TrimEnd   string   `json:"trimEnd"`
		Spaces    string   `json:"spaces"`
		NonSpaces string   `json:"nonSpaces"`
		Words     []string `json:"words"`
		Unsafe    bool     `json:"unsafe"`
	} `json:"strings"`
	Sorted []string `json:"sorted"`
}

// The vectors are what Node 24 gives for each string.
func TestAgainstTheReference(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/vectors/text.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded vectors
	if err := json.Unmarshal(data, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Strings) < 500 {
		t.Fatalf("only %d vectors", len(recorded.Strings))
	}
	spaces := MustCompile(`\s+`, "g")
	nonSpaces := MustCompile(`\S+`, "g")
	words := MustCompile(`[\p{L}\p{N}]+`, "gu")
	unsafe := MustCompile(`[\p{Cc}\p{Cf}\p{Co}\p{Cs}\p{Zl}\p{Zp}]`, "u")
	texts := make([]string, 0, len(recorded.Strings))
	for _, vector := range recorded.Strings {
		text := vector.Text
		texts = append(texts, text)
		if got := Len16(text); got != vector.Length {
			t.Errorf("Len16(%q) = %d, want %d", text, got, vector.Length)
		}
		if got := ToLower(text); got != vector.Lower {
			t.Errorf("ToLower(%q) = %q, want %q", text, got, vector.Lower)
		}
		if got := Trim(text); got != vector.Trim {
			t.Errorf("Trim(%q) = %q, want %q", text, got, vector.Trim)
		}
		if got := TrimEnd(text); got != vector.TrimEnd {
			t.Errorf("TrimEnd(%q) = %q, want %q", text, got, vector.TrimEnd)
		}
		if got := spaces.ReplaceAllString(text, "_"); got != vector.Spaces {
			t.Errorf(`\s+ on %q = %q, want %q`, text, got, vector.Spaces)
		}
		if got := nonSpaces.ReplaceAllString(text, "_"); got != vector.NonSpaces {
			t.Errorf(`\S+ on %q = %q, want %q`, text, got, vector.NonSpaces)
		}
		got := words.FindAllString(ToLower(text), -1)
		if len(got) != len(vector.Words) {
			t.Errorf("words of %q = %q, want %q", text, got, vector.Words)
		} else {
			for i := range got {
				if got[i] != vector.Words[i] {
					t.Errorf("words of %q = %q, want %q", text, got, vector.Words)
					break
				}
			}
		}
		if got := unsafe.MatchString(text); got != vector.Unsafe {
			t.Errorf("unsafe(%q) = %v, want %v", text, got, vector.Unsafe)
		}
	}
	sort.SliceStable(texts, func(i, j int) bool { return Less(texts[i], texts[j]) })
	for i := range texts {
		if texts[i] != recorded.Sorted[i] {
			t.Fatalf("order differs at %d: %q, want %q", i, texts[i], recorded.Sorted[i])
		}
	}
}
