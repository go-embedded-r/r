package eval

import (
	"math"
	"math/big"
	"math/rand"
	"testing"

	"github.com/go-ndarray/ndarray/random"
)

// The transforms of slice 28 (rweibull by inversion, rlogis, rlnorm) against a
// 320-bit oracle built from slice 25's bigExp: the value drawn is within the
// stated number of ulps of the correctly rounded value of the transform at the
// uniform (or normal) the stream delivered. The oracle shares no code with the
// generators.

func bigLogB(x *big.Float) *big.Float {
	f, _ := x.Float64()
	l := new(big.Float).SetPrec(expPrec).SetFloat64(math.Log(f))
	two := new(big.Float).SetPrec(expPrec).SetInt64(2)
	for i := 0; i < 4; i++ {
		e := bigExp(l)
		num := new(big.Float).SetPrec(expPrec).Sub(x, e)
		den := new(big.Float).SetPrec(expPrec).Add(x, e)
		l.Add(l, new(big.Float).SetPrec(expPrec).Mul(two, num.Quo(num, den)))
	}
	return l
}

func bf28(x float64) *big.Float { return new(big.Float).SetPrec(expPrec).SetFloat64(x) }

func ulpOf(x float64) float64 {
	x = math.Abs(x)
	return math.Nextafter(x, math.Inf(1)) - x
}

// twin seeds a generator for the transform under test and a second one that
// delivers the same stream, to read the uniform the transform was applied to.
func twin(seed uint32) (*rgen, *random.MT19937) {
	a, b := new(random.MT19937), new(random.MT19937)
	rngSeed(a, seed)
	rngSeed(b, seed)
	return &rgen{g: a}, b
}

func TestSlice28WeibullBound(t *testing.T) {
	rng := rand.New(rand.NewSource(28))
	b := &boundCase{name: "rweibull", bound: 1}
	for i := 0; i < 400; i++ {
		shape := math.Exp(rng.Float64()*10 - 5)
		scale := math.Exp(rng.Float64()*6 - 3)
		r, g := twin(uint32(i))
		u := unifRand(g)
		got := r.rweibull(shape, scale)
		l := bigLogB(new(big.Float).Neg(bigLog(u)))
		l.Quo(l, bf28(shape))
		want, _ := new(big.Float).Mul(bf28(scale), bigExp(l)).Float64()
		b.see(t, got, want, fmtAt(u, shape, scale))
	}
	b.done(t)
}

// rlogis is loc + scale * log(u / (1 - u)): the quotient is rounded once, as in
// the definition, and the logarithm and the affine map are within 2 ulps of the
// larger of the two terms (the sum may cancel, so the unit is that of the terms).
func TestSlice28LogisticBound(t *testing.T) {
	rng := rand.New(rand.NewSource(29))
	worst := 0.0
	for i := 0; i < 400; i++ {
		loc := rng.NormFloat64() * 3
		scale := math.Exp(rng.Float64()*4 - 2)
		r, g := twin(uint32(i))
		u := unifRand(g)
		got := r.rlogis(loc, scale)
		qf := u / (1 - u)
		term := new(big.Float).Mul(bf28(scale), bigLogB(bf28(qf)))
		exact, _ := new(big.Float).Add(bf28(loc), term).Float64()
		tf, _ := term.Float64()
		if e := math.Abs(got-exact) / ulpOf(math.Max(math.Abs(loc), math.Abs(tf))); e > worst {
			worst = e
		}
	}
	t.Logf("rlogis: worst %.2f ulp of the larger term (bound 2)", worst)
	if worst > 2 {
		t.Errorf("rlogis: %.2f ulp exceeds the bound of 2", worst)
	}
}

func TestSlice28LognormalBound(t *testing.T) {
	rng := rand.New(rand.NewSource(30))
	b := &boundCase{name: "rlnorm", bound: 1}
	for i := 0; i < 400; i++ {
		ml := rng.NormFloat64()
		sl := math.Exp(rng.Float64()*3 - 2)
		r, g := twin(uint32(i))
		z := normRand(g)
		got := r.rlnorm(ml, sl)
		arg := ml + sl*z
		want, _ := bigExp(bf28(arg)).Float64()
		b.see(t, got, want, fmtAt(z, ml, sl))
	}
	b.done(t)
}

// bigTan28 is tan x for 0 < x < pi from the Taylor series of sin and cos at 320
// bits (x is a float64, so the argument is exact).
func bigTan28(x float64) *big.Float {
	bx := bf28(x)
	x2 := new(big.Float).SetPrec(expPrec).Mul(bx, bx)
	sin, cos := bf28(0).Set(bx), bf28(1)
	ts, tc := bf28(0).Set(bx), bf28(1)
	for n := 1; n < 140; n++ {
		// tc_n = -tc_{n-1} x^2 / ((2n-1)(2n)); ts_n = -ts_{n-1} x^2 / ((2n)(2n+1))
		tc.Mul(tc, x2).Quo(tc, bf28(float64((2*n-1)*(2*n)))).Neg(tc)
		ts.Mul(ts, x2).Quo(ts, bf28(float64((2*n)*(2*n+1)))).Neg(ts)
		cos.Add(cos, tc)
		sin.Add(sin, ts)
	}
	return new(big.Float).SetPrec(expPrec).Quo(sin, cos)
}

// rcauchy is tan(pi u) with the product rounded once, as in the definition,
// and Go's tangent: the bound is that of math.Tan at the rounded argument.
func TestSlice28CauchyBound(t *testing.T) {
	b := &boundCase{name: "rcauchy", bound: 2}
	for i := 0; i < 600; i++ {
		r, g := twin(uint32(i))
		u := unifRand(g)
		got := r.rcauchy(0, 1)
		want, _ := bigTan28(math.Pi * u).Float64()
		b.see(t, got, want, fmtAt(u, 0, 1))
	}
	b.done(t)
}

// The generators of the exponential family are positive, the beta is in [0, 1],
// the discrete ones are integers in their support: properties the stream equality
// does not state by itself.
func TestSlice28Supports(t *testing.T) {
	r, _ := twin(1)
	for i := 0; i < 3000; i++ {
		a := math.Exp(float64(i%13) - 6)
		if v := r.rgamma(a, 1); !(v >= 0) || math.IsInf(v, 0) {
			t.Fatalf("rgamma(%v) = %v", a, v)
		}
		if v := r.rbeta(a, 2*a+0.3); !(v >= 0 && v <= 1) {
			t.Fatalf("rbeta(%v) = %v", a, v)
		}
		if v := r.rexp(1); !(v >= 0) {
			t.Fatalf("rexp = %v", v)
		}
		n := float64(i%200) + 1
		if v := r.rbinom(n, float64(i%7)/7); v < 0 || v > n || v != math.Trunc(v) {
			t.Fatalf("rbinom(%v) = %v", n, v)
		}
		k := math.Floor(n / 4)
		if v := r.rhyper(30, 40, k); v < math.Max(0, k-40) || v > math.Min(30, k) || v != math.Trunc(v) {
			t.Fatalf("rhyper = %v", v)
		}
	}
}

// The table of the exponential algorithm SA: q[k] is the partial sum of
// ln(2)^i / i!, whose limit is 1.
func TestSlice28ExpTable(t *testing.T) {
	if expQ[0] != math.Ln2 {
		t.Errorf("q[0] = %v, want ln 2", expQ[0])
	}
	for k := 1; k < 16; k++ {
		if !(expQ[k] > expQ[k-1]) || expQ[k] > 1 {
			t.Errorf("q[%d] = %v not increasing to 1", k, expQ[k])
		}
	}
	if 1-expQ[15] > 1e-15 {
		t.Errorf("q[15] = %v is not 1 to 1e-15", expQ[15])
	}
}
