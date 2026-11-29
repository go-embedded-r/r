package eval

import (
	"math"
	"testing"
)

// The studentized range with two means is |t| * sqrt 2 for a Student t (and
// |z| * sqrt 2 for a normal), so ptukey(q, 2, nu) has a closed form in the
// incomplete beta function: P(|T| <= t) = 1 - I_{nu/(nu+t^2)}(nu/2, 1/2).

func tukeyOracle2(q, nu float64) float64 {
	t := q / math.Sqrt2
	if math.IsInf(nu, 1) {
		p := bSub(bMul(bInt(2), bPhi(bFlt(t))), bOne())
		f, _ := p.Float64()
		return f
	}
	x := bQuo(bFlt(nu), bAdd(bFlt(nu), bMul(bFlt(t), bFlt(t))))
	_, up := bBetaI(x, bQuo(bFlt(nu), bInt(2)), bQuo(bOne(), bInt(2)))
	// P(|T| <= t) = 1 - I_x(nu/2, 1/2): the upper regularised value
	f, _ := up.Float64()
	return f
}

func TestSlice27TukeyTwoMeans(t *testing.T) {
	worst := 0.0
	for _, nu := range []float64{2, 3, 5, 10, 30, 100, math.Inf(1)} {
		for _, q := range []float64{0.1, 0.5, 1, 2, 3, 4.5, 6} {
			want := tukeyOracle2(q, nu)
			got := tukeyP(q, 2, nu, 1)
			e := math.Abs(got - want)
			worst = math.Max(worst, e)
			if e > 1e-11 {
				t.Errorf("ptukey(%g, 2, %g) = %.15g, want %.15g (abs %.2g)", q, nu, got, want, e)
			}
			// m ranges, infinite df: the answer is the m-th power (for a finite df
			// the m ranges share one chi, so there is no closed form to compare)
			if !math.IsInf(nu, 1) {
				continue
			}
			if g3 := tukeyP(q, 2, nu, 3); math.Abs(g3-math.Pow(want, 3)) > 1e-11 {
				t.Errorf("ptukey(%g, 2, %g, nranges=3) = %.15g, want %.15g", q, nu, g3, math.Pow(want, 3))
			}
		}
	}
	t.Logf("ptukey two means: worst absolute error %.2g", worst)
}

func TestSlice27TukeyLawsAndRoundTrip(t *testing.T) {
	// monotone in q, antitone in k and nu-sensitive in the right direction
	for _, k := range []float64{2, 5, 100} {
		for _, nu := range []float64{2, 40, math.Inf(1)} {
			prev := 0.0
			for _, q := range []float64{0.5, 1, 2, 3, 5, 8, 14} {
				p := tukeyP(q, k, nu, 1)
				if p < prev || p < 0 || p > 1 {
					t.Errorf("ptukey(%g, %g, %g) = %g after %g", q, k, nu, p, prev)
				}
				prev = p
			}
			// the quantile inverts the distribution function
			for _, p := range []float64{0.01, 0.5, 0.999} {
				q := tukeyQ(p, k, nu, 1)
				if back := tukeyP(q, k, nu, 1); math.Abs(back-p) > 1e-10 {
					t.Errorf("tukeyP(tukeyQ(%g, %g, %g)) = %g", p, k, nu, back)
				}
			}
		}
	}
	// more means widen the range
	if !(tukeyP(3, 3, 20, 1) > tukeyP(3, 6, 20, 1)) {
		t.Errorf("ptukey must fall as the number of means grows")
	}
	// a huge df is the infinite-df answer
	if a, b := tukeyP(3, 4, 30000, 1), tukeyP(3, 4, math.Inf(1), 1); a != b {
		t.Errorf("df above 25000 must equal infinite df: %g %g", a, b)
	}
	// a documented table value: qtukey(0.95, 3, Inf) = 3.314 (Pearson and Hartley)
	if q := tukeyQ(0.95, 3, math.Inf(1), 1); math.Abs(q-3.3145) > 1e-3 {
		t.Errorf("qtukey(.95, 3, Inf) = %g, table 3.314", q)
	}
	if q := tukeyQ(0.95, 3, 10, 1); math.Abs(q-3.877) > 1e-3 {
		t.Errorf("qtukey(.95, 3, 10) = %g, table 3.877", q)
	}
}

func TestSlice27TukeyEdges(t *testing.T) {
	nan := math.NaN()
	inf := math.Inf(1)
	for _, row := range [][]float64{{1, 10, 1}, {nan, 10, 1}, {3, 1.5, 1}, {3, nan, 1}, {3, 10, 0.5}, {3, 10, nan}, {inf, 10, 1}} {
		for _, kind := range []distKind{kindP, kindQ} {
			if v := valTukey(nil, kind, 0.5, row, true, false); !math.IsNaN(v) {
				t.Errorf("tukey kind=%d row=%v: %g, want NaN", kind, row, v)
			}
		}
	}
	row := []float64{3, 10, 1}
	if v := valTukey(nil, kindP, -1, row, true, false); v != 0 {
		t.Errorf("ptukey(-1) = %g", v)
	}
	if v := valTukey(nil, kindP, inf, row, true, false); v != 1 {
		t.Errorf("ptukey(Inf) = %g", v)
	}
	if v := valTukey(nil, kindP, inf, row, false, false); v != 0 {
		t.Errorf("upper ptukey(Inf) = %g", v)
	}
	if v := valTukey(nil, kindP, nan, row, true, false); !math.IsNaN(v) {
		t.Errorf("ptukey(NaN) = %g", v)
	}
	if v := valTukey(nil, kindP, 3, row, true, true); math.Abs(v-math.Log(tukeyP(3, 3, 10, 1))) > 1e-15 {
		t.Errorf("log ptukey = %g", v)
	}
	p := tukeyP(3, 3, 10, 1)
	if v := valTukey(nil, kindP, 3, row, false, false); math.Abs(v-(1-p)) > 1e-15 {
		t.Errorf("upper ptukey = %g, want %g", v, 1-p)
	}
	if v := valTukey(nil, kindP, 3, row, false, true); math.Abs(v-math.Log1p(-p)) > 1e-15 {
		t.Errorf("log upper ptukey = %g", v)
	}
	// the quantile ends and the scales of p
	if v := valTukey(nil, kindQ, 0, row, true, false); v != 0 {
		t.Errorf("qtukey(0) = %g", v)
	}
	if v := valTukey(nil, kindQ, 1, row, true, false); !math.IsInf(v, 1) {
		t.Errorf("qtukey(1) = %g", v)
	}
	if v := valTukey(nil, kindQ, 1.5, row, true, false); !math.IsNaN(v) {
		t.Errorf("qtukey(1.5) = %g", v)
	}
	q := valTukey(nil, kindQ, 0.9, row, true, false)
	for _, c := range []struct {
		x     float64
		lower bool
		logp  bool
	}{{0.1, false, false}, {math.Log(0.9), true, true}, {math.Log(0.1), false, true}} {
		if v := valTukey(nil, kindQ, c.x, row, c.lower, c.logp); math.Abs(v-q) > 1e-9*q {
			t.Errorf("qtukey scale %+v = %g, want %g", c, v, q)
		}
	}
}
