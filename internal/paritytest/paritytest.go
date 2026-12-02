// Package paritytest compares this implementation with results recorded from the reference
// implementation (ADR 0010). The inputs are built from fragments by a small deterministic
// generator that both sides have, so that only a digest of each result is stored.
//
// It is imported by tests only.
package paritytest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Root is the root of the repository.
func Root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// mulberry32 is the generator the reference side used: the same sequence for the same seed.
func mulberry32(seed uint32) func() float64 {
	state := seed
	return func() float64 {
		state += 0x6d2b79f5
		t := (state ^ state>>15) * (1 | state)
		t = (t + (t^t>>7)*(61|t)) ^ t
		return float64(t^t>>14) / 4294967296
	}
}

// Group is one set of vectors: how its inputs are built, and the digest of each result.
type Group struct {
	Seed      uint32   `json:"seed"`
	Count     int      `json:"count"`
	MinParts  int      `json:"minParts"`
	MaxParts  int      `json:"maxParts"`
	Separator string   `json:"separator"`
	Fragments []string `json:"fragments"`
	Expected  []string `json:"expected"`
}

// Inputs builds the inputs of the group.
func (g Group) Inputs() []string {
	random := mulberry32(g.Seed)
	inputs := make([]string, 0, g.Count)
	for position := 0; position < g.Count; position++ {
		wanted := g.MinParts + int(math.Floor(random()*float64(g.MaxParts-g.MinParts+1)))
		parts := make([]string, 0, wanted)
		for part := 0; part < wanted; part++ {
			parts = append(parts, g.Fragments[int(math.Floor(random()*float64(len(g.Fragments))))])
		}
		inputs = append(inputs, strings.Join(parts, g.Separator))
	}
	return inputs
}

// Digest is the first 16 hex digits of the SHA-256 of a result, written as JSON.
func Digest(result any) string {
	sum := sha256.Sum256([]byte(jsonx.Stringify(result, 0)))
	return hex.EncodeToString(sum[:])[:16]
}

// Load reads one group of a vector file under testdata/parity/vectors.
func Load(t *testing.T, file, group string) Group {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(Root(), "testdata", "parity", "vectors", file))
	if err != nil {
		t.Fatal(err)
	}
	var groups map[string]Group
	if err := json.Unmarshal(data, &groups); err != nil {
		t.Fatal(err)
	}
	found, ok := groups[group]
	if !ok || found.Count == 0 || len(found.Expected) != found.Count {
		t.Fatalf("no vectors for %s in %s", group, file)
	}
	return found
}

// Check runs a function over every input of a group and compares the digest of what it returns
// with what the reference implementation returned. The first few differences are reported with
// their input and the result here; the count of all of them follows.
func Check(t *testing.T, file, group string, run func(input string) any) {
	t.Helper()
	vectors := Load(t, file, group)
	// A comparison of results that are nearly all the same would say little.
	distinct := map[string]bool{}
	for _, expected := range vectors.Expected {
		distinct[expected] = true
	}
	if len(distinct) < vectors.Count/8 {
		t.Fatalf("%s: only %d distinct results among %d", group, len(distinct), vectors.Count)
	}
	different := 0
	now := append([]string{}, vectors.Expected...)
	for position, input := range vectors.Inputs() {
		result := run(input)
		now[position] = Digest(result)
		if now[position] == vectors.Expected[position] {
			continue
		}
		different++
		if different <= 3 && !*accept {
			t.Errorf("%s #%d differs from the reference.\ninput:  %q\nresult: %s", group, position, input, jsonx.Stringify(result, 0))
		}
	}
	if different == 0 {
		return
	}
	if *accept {
		if err := record(file, group, vectors.Expected, now); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: recorded what %d of %d inputs give now", group, different, vectors.Count)
		return
	}
	t.Errorf("%s: %d of %d results differ from the reference", group, different, vectors.Count)
}

// The vectors were recorded from the reference implementation, which is gone (ADR 0010). When
// what a function returns is changed on purpose, `-accept-vectors` records the digest of what
// it returns now, for the inputs whose result differs and for no other. Every digest that
// changes in testdata/parity/vectors is a change of behaviour.
var accept = flag.Bool("accept-vectors", false, "record what the compared functions return now as the reference")

// record writes the digests of a group into its file, changing nothing else in it: the list is
// replaced where it stands.
func record(file, group string, before, now []string) error {
	path := filepath.Join(Root(), "testdata", "parity", "vectors", file)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	quoted := func(digests []string) string { return `"expected":["` + strings.Join(digests, `","`) + `"]` }
	text := string(data)
	// The list of a group is found by what it holds, which no other group holds.
	if strings.Count(text, quoted(before)) != 1 {
		return errors.New("the digests of " + group + " are not where they are expected in " + file)
	}
	return os.WriteFile(path, []byte(strings.Replace(text, quoted(before), quoted(now), 1)), 0o644)
}
