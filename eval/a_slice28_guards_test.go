package eval

import (
	"math"
	"testing"
	"time"
)

// Guards of the samplers of slice 28. The goldens hold the values and the
// stream position against R; these tests hold the same guards where a missing
// one would not fail but loop (they run before the goldens, and fail fast),
// and the algorithm tables.

// within runs f and fails the test when it does not return in d: the loop of a
// rejection sampler that is given a NaN never ends.
func within(t *testing.T, name string, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not return in %v", name, d)
	}
}

func TestSlice28InvalidArgumentsAreNaNAndDrawNothing(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	cases := []struct {
		name string
		f    func(r *rgen) float64
	}{
		{"rgamma(NaN)", func(r *rgen) float64 { return r.rgamma(nan, 1) }},
		{"rgamma scale NaN", func(r *rgen) float64 { return r.rgamma(1, nan) }},
		{"rt(NaN)", func(r *rgen) float64 { return r.rt(nan) }},
		{"rt(0)", func(r *rgen) float64 { return r.rt(0) }},
		{"rf(NaN, 1)", func(r *rgen) float64 { return r.rf(nan, 1) }},
		{"rf(1, NaN)", func(r *rgen) float64 { return r.rf(1, nan) }},
		{"rf(0, 1)", func(r *rgen) float64 { return r.rf(0, 1) }},
		{"rf(1, 0)", func(r *rgen) float64 { return r.rf(1, 0) }},
		{"rcauchy(NaN)", func(r *rgen) float64 { return r.rcauchy(nan, 1) }},
		{"rcauchy scale Inf", func(r *rgen) float64 { return r.rcauchy(0, inf) }},
		{"rcauchy scale NaN", func(r *rgen) float64 { return r.rcauchy(0, nan) }},
		{"rcauchy scale -1", func(r *rgen) float64 { return r.rcauchy(0, -1) }},
		{"rlogis(NaN)", func(r *rgen) float64 { return r.rlogis(nan, 1) }},
		{"rlogis scale Inf", func(r *rgen) float64 { return r.rlogis(0, inf) }},
		{"rlogis scale NaN", func(r *rgen) float64 { return r.rlogis(0, nan) }},
		{"rnorm(NaN)", func(r *rgen) float64 { return r.rnorm(nan, 1) }},
		{"rnorm sd Inf", func(r *rgen) float64 { return r.rnorm(0, inf) }},
		{"rnorm sd NaN", func(r *rgen) float64 { return r.rnorm(0, nan) }},
		{"rnorm sd -1", func(r *rgen) float64 { return r.rnorm(0, -1) }},
		{"rlnorm(NaN)", func(r *rgen) float64 { return r.rlnorm(nan, 1) }},
		{"rlnorm sd Inf", func(r *rgen) float64 { return r.rlnorm(0, inf) }},
		{"rlnorm sd NaN", func(r *rgen) float64 { return r.rlnorm(0, nan) }},
		{"rlnorm sd -1", func(r *rgen) float64 { return r.rlnorm(0, -1) }},
		{"rnbinom size NaN", func(r *rgen) float64 { return r.rnbinom(nan, .5) }},
		{"rnbinom prob NaN", func(r *rgen) float64 { return r.rnbinom(2, nan) }},
		{"rnbinomMu mu Inf", func(r *rgen) float64 { return r.rnbinomMu(2, inf) }},
		{"rnbinomMu mu NaN", func(r *rgen) float64 { return r.rnbinomMu(2, nan) }},
		{"rnbinomMu size NaN", func(r *rgen) float64 { return r.rnbinomMu(nan, 1) }},
		{"rnbinomMu mu -1", func(r *rgen) float64 { return r.rnbinomMu(2, -1) }},
		{"rbeta(NaN)", func(r *rgen) float64 { return r.rbeta(nan, 1) }},
		{"rbeta b NaN", func(r *rgen) float64 { return r.rbeta(1, nan) }},
		{"rbeta a -1", func(r *rgen) float64 { return r.rbeta(-1, 1) }},
		{"rbeta b -1", func(r *rgen) float64 { return r.rbeta(1, -1) }},
		{"rpois(NaN)", func(r *rgen) float64 { return r.rpois(nan) }},
		{"rpois(Inf)", func(r *rgen) float64 { return r.rpois(inf) }},
		{"rpois(-1)", func(r *rgen) float64 { return r.rpois(-1) }},
		{"rbinom n NaN", func(r *rgen) float64 { return r.rbinom(nan, .5) }},
		{"rbinom n Inf", func(r *rgen) float64 { return r.rbinom(inf, .5) }},
		{"rbinom n 2.5", func(r *rgen) float64 { return r.rbinom(2.5, .5) }},
		{"rbinom p NaN", func(r *rgen) float64 { return r.rbinom(5, nan) }},
		{"rbinom p Inf", func(r *rgen) float64 { return r.rbinom(5, inf) }},
		{"rbinom n -1", func(r *rgen) float64 { return r.rbinom(-1, .5) }},
		{"rbinom p -.1", func(r *rgen) float64 { return r.rbinom(5, -.1) }},
		{"rbinom p 1.1", func(r *rgen) float64 { return r.rbinom(5, 1.1) }},
		{"rhyper NaN", func(r *rgen) float64 { return r.rhyper(nan, 5, 3) }},
		{"rhyper n NaN", func(r *rgen) float64 { return r.rhyper(5, nan, 3) }},
		{"rhyper k NaN", func(r *rgen) float64 { return r.rhyper(5, 5, nan) }},
		{"rhyper m Inf", func(r *rgen) float64 { return r.rhyper(inf, 5, 3) }},
		{"rhyper n Inf", func(r *rgen) float64 { return r.rhyper(5, inf, 3) }},
		{"rhyper k Inf", func(r *rgen) float64 { return r.rhyper(5, 5, inf) }},
		{"rhyper k > m+n", func(r *rgen) float64 { return r.rhyper(5, 5, 11) }},
		{"rsignrank(NaN)", func(r *rgen) float64 { return r.rsignrank(nan) }},
		{"rsignrank(-1)", func(r *rgen) float64 { return r.rsignrank(-1) }},
		{"rwilcox(NaN, 3)", func(r *rgen) float64 { return r.rwilcox(nan, 3) }},
		{"rwilcox(3, NaN)", func(r *rgen) float64 { return r.rwilcox(3, nan) }},
		{"rwilcox(-1, 3)", func(r *rgen) float64 { return r.rwilcox(-1, 3) }},
		{"rwilcox(3, -1)", func(r *rgen) float64 { return r.rwilcox(3, -1) }},
		{"rnchisq df NaN", func(r *rgen) float64 { return r.rnchisq(nan, 1) }},
		{"rnchisq ncp Inf", func(r *rgen) float64 { return r.rnchisq(1, inf) }},
		{"rnchisq ncp NaN", func(r *rgen) float64 { return r.rnchisq(1, nan) }},
		{"rnchisq df -1", func(r *rgen) float64 { return r.rnchisq(-1, 1) }},
		{"rnchisq ncp -1", func(r *rgen) float64 { return r.rnchisq(1, -1) }},
	}
	for _, c := range cases {
		r, ref := twin(7)
		var got float64
		within(t, c.name, 5*time.Second, func() { got = c.f(r) })
		if !math.IsNaN(got) {
			t.Errorf("%s = %v, want NaN", c.name, got)
		}
		if a, b := r.unif(), unifRand(ref); a != b {
			t.Errorf("%s drew from the stream", c.name)
		}
	}
}

// A missing rwilcox guard does not return a wrong value, it crashes in make:
// the crash is turned into a failed assertion here.
func TestSlice28WilcoxGuardsDoNotCrash(t *testing.T) {
	nan := math.NaN()
	for _, c := range [][2]float64{{nan, 3}, {3, nan}, {-1, 3}, {3, -1}} {
		func() {
			defer func() {
				if e := recover(); e != nil {
					t.Errorf("rwilcox(%v, %v) panicked: %v", c[0], c[1], e)
				}
			}()
			r, _ := twin(11)
			if v := r.rwilcox(c[0], c[1]); !math.IsNaN(v) {
				t.Errorf("rwilcox(%v, %v) = %v, want NaN", c[0], c[1], v)
			}
		}()
	}
}

func TestSlice28EdgesDrawNothing(t *testing.T) {
	inf := math.Inf(1)
	cases := []struct {
		name string
		f    func(r *rgen) float64
		want float64
	}{
		{"rgamma(Inf)", func(r *rgen) float64 { return r.rgamma(inf, 1) }, inf},
		{"rgamma scale Inf", func(r *rgen) float64 { return r.rgamma(1, inf) }, inf},
		{"rnorm mean Inf", func(r *rgen) float64 { return r.rnorm(inf, 1) }, inf},
		{"rnorm sd 0", func(r *rgen) float64 { return r.rnorm(2, 0) }, 2},
		{"rbinom n 0", func(r *rgen) float64 { return r.rbinom(0, .5) }, 0},
		{"rbinom p 0", func(r *rgen) float64 { return r.rbinom(5, 0) }, 0},
		{"rbinom p 1", func(r *rgen) float64 { return r.rbinom(5, 1) }, 5},
		{"rnbinom prob 1", func(r *rgen) float64 { return r.rnbinom(2, 1) }, 0},
		{"rnbinomMu mu 0", func(r *rgen) float64 { return r.rnbinomMu(2, 0) }, 0},
		{"rbeta Inf Inf", func(r *rgen) float64 { return r.rbeta(inf, inf) }, .5},
		{"rbeta Inf 1", func(r *rgen) float64 { return r.rbeta(inf, 1) }, 1},
		{"rbeta 1 0", func(r *rgen) float64 { return r.rbeta(1, 0) }, 1},
		{"rbeta 1 Inf", func(r *rgen) float64 { return r.rbeta(1, inf) }, 0},
		{"rbeta 0 1", func(r *rgen) float64 { return r.rbeta(0, 1) }, 0},
		{"rsignrank(0)", func(r *rgen) float64 { return r.rsignrank(0) }, 0},
		{"rwilcox m 0", func(r *rgen) float64 { return r.rwilcox(0, 3) }, 0},
		{"rwilcox n 0", func(r *rgen) float64 { return r.rwilcox(3, 0) }, 0},
		{"rnchisq df Inf", func(r *rgen) float64 { return r.rnchisq(inf, 0) }, inf},
		{"rnchisq df 0 ncp 0", func(r *rgen) float64 { return r.rnchisq(0, 0) }, 0},
	}
	for _, c := range cases {
		r, ref := twin(8)
		var got float64
		within(t, c.name, 5*time.Second, func() { got = c.f(r) })
		if got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
		if a, b := r.unif(), unifRand(ref); a != b {
			t.Errorf("%s drew from the stream", c.name)
		}
	}
	// two shape parameters of 0: one uniform decides between 0 and 1
	r, ref := twin(9)
	u := unifRand(ref)
	want := 1.0
	if u < 0.5 {
		want = 0
	}
	if got := r.rbeta(0, 0); got != want {
		t.Errorf("rbeta(0, 0) = %v at u = %v", got, u)
	}
	if a, b := r.unif(), unifRand(ref); a != b {
		t.Errorf("rbeta(0, 0) did not draw exactly one uniform")
	}
}

func TestSlice28PoissonTerminates(t *testing.T) {
	r, _ := twin(10)
	within(t, "rpois", 20*time.Second, func() {
		for _, mu := range []float64{0.1, 1, 5, 9.99, 10, 11, 25, 100, 1000, 1e5, 1e8} {
			for i := 0; i < 200; i++ {
				v := r.rpois(mu)
				if v < 0 || v != math.Trunc(v) {
					t.Errorf("rpois(%v) = %v", mu, v)
				}
			}
		}
	})
}

// afc is log(i!): the table below 8, Stirling's series above.
func TestSlice28Afc(t *testing.T) {
	for i := 0; i < 40; i++ {
		want, _ := math.Lgamma(float64(i) + 1)
		tol := 1e-13 // the table
		if i > 7 {
			tol = 1e-7 // Stirling's series, as R's own
		}
		if got := afc(i); math.Abs(got-want) > tol*math.Max(1, want) {
			t.Errorf("afc(%d) = %v, want %v", i, got, want)
		}
	}
}

// rweibull's exponent can leave the range of a double: the answer is the limit.
func TestSlice28WeibullRange(t *testing.T) {
	if v := weibullInv(0.9, 0.001, 1); v != 0 {
		t.Errorf("weibullInv(0.9, 0.001, 1) = %v, want 0", v)
	}
	if v := weibullInv(0.01, 0.001, 1); !math.IsInf(v, 1) {
		t.Errorf("weibullInv(0.01, 0.001, 1) = %v, want +Inf", v)
	}
	if v := weibullInv(1-1e-16, 1, 2); !(v > 0 && v < 1e-15) {
		t.Errorf("weibullInv near 1 = %v", v)
	}
}
