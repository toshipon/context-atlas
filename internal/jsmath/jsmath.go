// Package jsmath has the two functions of JavaScript's Math that search scores are computed
// with. A score is printed, so it has to be the number the reference implementation printed
// (ADR 0010).
package jsmath

import "math"

const (
	ln2Hi = 6.93147180369123816490e-01 // 3fe62e42 fee00000
	ln2Lo = 1.90821492927058770002e-10 // 3dea39ef 35793c76
	two54 = 1.80143985094819840000e+16 // 43500000 00000000
	lg1   = 6.666666666666735130e-01   // 3FE55555 55555593
	lg2   = 3.999999999940941908e-01   // 3FD99999 9997FA04
	lg3   = 2.857142874366239149e-01   // 3FD24924 94229359
	lg4   = 2.222219843214978396e-01   // 3FCC71C5 1D8E78AF
	lg5   = 1.818357216161805012e-01   // 3FC74664 96CB03DE
	lg6   = 1.531383769920937332e-01   // 3FC39A09 D078C69F
	lg7   = 1.479819860511658591e-01   // 3FC2F112 DF3E5244
)

// Log is Math.log as the reference implementation computed it: the algorithm of fdlibm's
// e_log.c, which V8 uses, with each multiplication that feeds an addition fused into one
// operation, which is what the compiler made of that code on arm64, where the reference
// outputs were recorded. math.FMA gives the fused result on every architecture, so a score is
// the same number wherever this runs.
//
// It is not math.Log: Go's version reduces its argument differently and always takes one of
// the two final branches, and whether its products are fused depends on the architecture.
// Either can change the last bit. Node itself differs in that bit between architectures.
func Log(x float64) float64 {
	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)

	k := int32(0)
	if hx < 0x00100000 { // x < 2**-1022
		if (hx&0x7fffffff)|int32(lx) == 0 {
			return math.Inf(-1)
		}
		if hx < 0 {
			return math.NaN()
		}
		k -= 54
		x *= two54 // subnormal: scale up
		bits = math.Float64bits(x)
		hx = int32(bits >> 32)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000fffff
	i := (hx + 0x95f64) & 0x100000
	// Normalize x or x/2.
	x = math.Float64frombits(uint64(uint32(hx|(i^0x3ff00000)))<<32 | (bits & 0xffffffff))
	k += i >> 20
	f := x - 1.0
	dk := float64(k)
	if (0x000fffff & (2 + hx)) < 3 { // |f| < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			return math.FMA(dk, ln2Hi, float64(dk*ln2Lo))
		}
		r := float64(float64(f*f) * math.FMA(-0.33333333333333333, f, 0.5))
		if k == 0 {
			return f - r
		}
		return math.FMA(dk, ln2Hi, -(math.FMA(-dk, ln2Lo, r) - f))
	}
	s := f / (2.0 + f)
	z := float64(s * s)
	i = hx - 0x6147a
	w := float64(z * z)
	j := 0x6b851 - hx
	t1 := float64(w * math.FMA(w, math.FMA(w, lg6, lg4), lg2))
	t2 := float64(z * math.FMA(w, math.FMA(w, math.FMA(w, lg7, lg5), lg3), lg1))
	i |= j
	r := t2 + t1
	if i > 0 {
		hfsq := float64(float64(0.5*f) * f)
		if k == 0 {
			return f - math.FMA(-s, hfsq+r, hfsq)
		}
		return math.FMA(dk, ln2Hi, -((hfsq - math.FMA(s, hfsq+r, float64(dk*ln2Lo))) - f))
	}
	if k == 0 {
		return math.FMA(-s, f-r, f)
	}
	return math.FMA(dk, ln2Hi, -(math.FMA(s, f-r, -float64(dk*ln2Lo)) - f))
}

// Round is Math.round: the nearest integer, and the larger one when two are equally near.
func Round(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	floor := math.Floor(x)
	if x-floor >= 0.5 {
		return floor + 1
	}
	return floor
}
