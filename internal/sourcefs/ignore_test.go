package sourcefs

import (
	"encoding/json"
	"os"
	"testing"
)

// What the reference implementation's matcher decided, for 63 pattern lists and 167 paths.
func TestIgnoreMatcherDecidesAsTheReferenceDid(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/vectors/ignore.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Paths   []string `json:"paths"`
		Vectors []struct {
			Patterns    []string `json:"patterns"`
			Files       string   `json:"files"`
			Directories string   `json:"directories"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Vectors) < 60 || len(recorded.Paths) < 150 {
		t.Fatalf("%d pattern lists and %d paths", len(recorded.Vectors), len(recorded.Paths))
	}
	decisions, ignored := 0, 0
	for _, vector := range recorded.Vectors {
		isIgnored := NewIgnoreMatcher(vector.Patterns)
		for i, path := range recorded.Paths {
			for _, kind := range []struct {
				isDirectory bool
				want        byte
			}{{false, vector.Files[i]}, {true, vector.Directories[i]}} {
				got := isIgnored(path, kind.isDirectory)
				decisions++
				if got {
					ignored++
				}
				if got != (kind.want == '1') {
					t.Errorf("patterns %q, path %q, directory %v: ignored = %v", vector.Patterns, path, kind.isDirectory, got)
				}
			}
		}
	}
	// Both answers must be well represented, or the comparison says little.
	if ignored < decisions/20 || ignored > decisions*19/20 {
		t.Errorf("%d of %d decisions are 'ignored'", ignored, decisions)
	}
}

func TestIgnoreMatcherRules(t *testing.T) {
	isIgnored := NewIgnoreMatcher(append(append([]string{}, DefaultIgnore...), "dist/", "/build", "*.snap", "docs/**/api", "tmp/"))
	cases := []struct {
		path        string
		isDirectory bool
		want        bool
	}{
		{".env", false, true},
		{"config/.ENV", false, true},
		{".env.local", false, true},
		{"environment", false, false},
		{".git", true, true},
		{".git/config", false, true},
		{".gitignore", false, false},
		{"src/dist/a.js", false, true},
		{"dist", false, false}, // a file named like the directory
		{"build", true, true},
		{"src/build", true, false},
		{"a/b/c.snap", false, true},
		{"docs/api", true, true},
		{"docs/v1/v2/api/index.md", false, true},
		{"other/docs/api", true, false},
		{"keys/id_ed25519.pub", false, true},
		{"terraform.tfstate.backup", false, true},
		{"prod.tfvars.json", false, true},
		{"main.tf", false, false},
	}
	for _, c := range cases {
		if got := isIgnored(c.path, c.isDirectory); got != c.want {
			t.Errorf("%q (directory %v): ignored = %v, want %v", c.path, c.isDirectory, got, c.want)
		}
	}
}
