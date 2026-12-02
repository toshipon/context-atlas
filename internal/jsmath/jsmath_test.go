package jsmath

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"
)

func bits(t *testing.T, text string) float64 {
	t.Helper()
	value, err := strconv.ParseUint(text, 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	return math.Float64frombits(value)
}

// The vectors are Math.log of Node 24, recorded bit for bit.
func TestLogEqualsMathLogOfTheReferenceBitForBit(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/vectors/log.json")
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
	different := 0
	for _, vector := range vectors {
		input, want := bits(t, vector[0]), bits(t, vector[1])
		if got := Log(input); math.Float64bits(got) != math.Float64bits(want) {
			different++
			if different <= 5 {
				t.Errorf("Log(%v) = %v (%x), want %v (%x)", input, got, math.Float64bits(got), want, math.Float64bits(want))
			}
		}
	}
	if different > 0 {
		t.Errorf("%d of %d differ", different, len(vectors))
	}
}

func TestLogSpecialValues(t *testing.T) {
	if !math.IsInf(Log(0), -1) || !math.IsNaN(Log(-1)) || !math.IsInf(Log(math.Inf(1)), 1) || !math.IsNaN(Log(math.NaN())) {
		t.Error("special values are wrong")
	}
	if Log(1) != 0 {
		t.Error("Log(1) is not 0")
	}
}

func TestRound(t *testing.T) {
	cases := map[float64]float64{0.5: 1, 1.5: 2, 2.5: 3, -0.5: 0, -1.5: -1, 0.49999999999999994: 0, 2.4: 2, -2.6: -3, 1234.5: 1235}
	for input, want := range cases {
		if got := Round(input); got != want {
			t.Errorf("Round(%v) = %v, want %v", input, got, want)
		}
	}
}
