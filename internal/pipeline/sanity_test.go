package pipeline

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/paritytest"
)

// The comparison must be able to fail: a function that is nearly right is caught.
func TestTheComparisonCatchesADifference(t *testing.T) {
	vectors := paritytest.Load(t, "pipeline.json", "safeText")
	different := 0
	for position, input := range vectors.Inputs() {
		nearly := []any{SafeText(input, 5), SafeText(input, 41), SafeText(input, 300, "fallback")}
		if paritytest.Digest(nearly) != vectors.Expected[position] {
			different++
		}
	}
	if different == 0 || different == vectors.Count {
		t.Errorf("%d of %d differ for a function that is wrong for long inputs only", different, vectors.Count)
	}
	t.Logf("%d of %d differ", different, vectors.Count)
}
