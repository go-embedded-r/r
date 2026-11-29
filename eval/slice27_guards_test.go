package eval

import (
	"math"
	"strings"
	"testing"
	"time"
)

// Guard tests of slice 27: each case asserts the value on both sides of a
// guard of slice27.go, slice27_rank.go and slice27_tukey.go (found by mutsweep
// to be held by nothing).

type g27 struct {
	warns []string
	ctx   *distCtx
}

func newG27() *g27 {
	g := &g27{}
	g.ctx = &distCtx{warn: func(m string) { g.warns = append(g.warns, m) }}
	return g
}

func same27(a, b float64) bool {
	return a == b && math.Signbit(a) == math.Signbit(b) || math.IsNaN(a) && math.IsNaN(b)
}

func chk(t *testing.T, name string, got, want float64) {
	t.Helper()
	if !same27(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestSlice27WarnLimit(t *testing.T) {
	g := newG27()
	for i := 0; i < 80; i++ {
		g.ctx.warnf("w%d", i)
	}
	if len(g.warns) != 50 {
		t.Errorf("warnings kept: %d, want 50", len(g.warns))
	}
	var nilCtx *distCtx
	nilCtx.warnf("x")
	(&distCtx{}).warnf("x")
	nilCtx.failf("x")
	(&distCtx{}).failf("x")
}

func TestSlice27ParamValueNbinom(t *testing.T) {
	f := &families27[4]
	size, prob, mu := &Double{V: []float64{1}}, &Double{V: []float64{2}}, &Double{V: []float64{3}}
	if got := paramValue(f, []Value{size, prob, mu}, 1); got != Value(mu) {
		t.Errorf("mu given: the attributes come from mu")
	}
	if got := paramValue(f, []Value{size, prob, nil}, 1); got != Value(prob) {
		t.Errorf("no mu: the attributes come from prob")
	}
	if got := paramValue(f, []Value{size, nil, mu}, 1); got != Value(mu) {
		t.Errorf("mu only")
	}
}

func TestSlice27IntParam(t *testing.T) {
	for _, c := range []struct {
		x  float64
		n  int64
		ok bool
	}{{3, 3, true}, {0, 0, true}, {2.5, 0, false}, {-1, 0, false}, {maxInt, int64(maxInt), true}, {maxInt * 2, 0, false}, {math.NaN(), 0, false}, {3 + 1e-12, 3, true}} {
		n, ok := intParam(c.x)
		if n != c.n || ok != c.ok {
			t.Errorf("intParam(%v) = %d, %v", c.x, n, ok)
		}
	}
}

func TestSlice27BinomGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	g := newG27()
	chk(t, "pbinom n=2.5", valBinom(g.ctx, kindP, 1, []float64{2.5, .5, 0}, true, false), nan)
	if len(g.warns) != 1 || g.warns[0] != "non-integer n = 2.500000" {
		t.Errorf("pbinom n=2.5 warnings: %q", g.warns)
	}
	chk(t, "dbinom p=NaN", valBinom(nil, kindD, 1, []float64{5, nan, 0}, true, false), nan)
	chk(t, "pbinom p=NaN", valBinom(nil, kindP, 1, []float64{5, nan, 0}, true, false), nan)
	chk(t, "pbinom n=2^54", valBinom(nil, kindP, 1, []float64{maxInt * 2, .5, 0}, true, false), nan)
	chk(t, "qbinom n=2^54", valBinom(nil, kindQ, .5, []float64{maxInt * 2, .5, 0}, true, false), nan)
	chk(t, "dbinom n=Inf", valBinom(nil, kindD, 1, []float64{inf, .5, 0}, true, false), 0)
	chk(t, "dbinom n=Inf log", valBinom(nil, kindD, 1, []float64{inf, .5, 0}, true, true), math.Inf(-1))
	chk(t, "pbinom n=Inf", valBinom(nil, kindP, 1, []float64{inf, .5, 0}, true, false), nan)
	chk(t, "qbinom n=Inf", valBinom(nil, kindQ, .5, []float64{inf, .5, 0}, true, false), nan)
	// the point masses and the quantile of an atom
	chk(t, "qbinom p=1", valBinom(nil, kindQ, .5, []float64{5, 1, 0}, true, false), 5)
	chk(t, "qbinom p=1 low", valBinom(nil, kindQ, 0.01, []float64{5, 1, 0}, true, false), 5)
	chk(t, "qbinom p=0", valBinom(nil, kindQ, .5, []float64{5, 0, 0}, true, false), 0)
	chk(t, "pbinom p=1 below", valBinom(nil, kindP, 4, []float64{5, 1, 0}, true, false), 0)
	chk(t, "pbinom p=1 at", valBinom(nil, kindP, 5, []float64{5, 1, 0}, true, false), 1)
	chk(t, "dbinom p=1", valBinom(nil, kindD, 5, []float64{5, 1, 0}, true, false), 1)
	chk(t, "dbinom p=1 off", valBinom(nil, kindD, 4, []float64{5, 1, 0}, true, false), 0)
	// the support: outside it the mass is 0, in the log -Inf
	for _, x := range []float64{-1, 6, inf, -inf, 100} {
		chk(t, "dbinom outside", valBinom(nil, kindD, x, []float64{5, .5, 0}, true, false), 0)
		chk(t, "dbinom outside log", valBinom(nil, kindD, x, []float64{5, .5, 0}, true, true), math.Inf(-1))
	}
	g = newG27()
	chk(t, "dbinom 2.5", valBinom(g.ctx, kindD, 2.5, []float64{5, .5, 0}, true, false), 0)
	if len(g.warns) != 1 || !strings.HasPrefix(g.warns[0], "non-integer x") {
		t.Errorf("dbinom 2.5 warnings: %q", g.warns)
	}
	// the lower and upper end of p
	chk(t, "pbinom below", valBinom(nil, kindP, -1, []float64{5, .5, 0}, true, false), 0)
	chk(t, "pbinom below upper", valBinom(nil, kindP, -1, []float64{5, .5, 0}, false, false), 1)
	chk(t, "pbinom below log", valBinom(nil, kindP, -1, []float64{5, .5, 0}, true, true), math.Inf(-1))
	chk(t, "pbinom below upper log", valBinom(nil, kindP, -1, []float64{5, .5, 0}, false, true), 0)
	chk(t, "pbinom top", valBinom(nil, kindP, 5, []float64{5, .5, 0}, true, false), 1)
	chk(t, "pbinom top upper", valBinom(nil, kindP, 5, []float64{5, .5, 0}, false, false), 0)
	chk(t, "pbinom top log", valBinom(nil, kindP, 5, []float64{5, .5, 0}, true, true), 0)
	chk(t, "pbinom top upper log", valBinom(nil, kindP, 5, []float64{5, .5, 0}, false, true), math.Inf(-1))
}

func TestSlice27PoisGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	chk(t, "ppois mu<0", valPois(nil, kindP, 1, []float64{-1}, true, false), nan)
	chk(t, "dpois mu<0", valPois(nil, kindD, 1, []float64{-1}, true, false), nan)
	chk(t, "dpois mu=NaN", valPois(nil, kindD, 1, []float64{nan}, true, false), nan)
	chk(t, "qpois mu=NaN", valPois(nil, kindQ, .5, []float64{nan}, true, false), nan)
	chk(t, "dpois 0,0", valPois(nil, kindD, 0, []float64{0}, true, false), 1)
	chk(t, "dpois 1,0", valPois(nil, kindD, 1, []float64{0}, true, false), 0)
	chk(t, "ppois 0,0", valPois(nil, kindP, 0, []float64{0}, true, false), 1)
	chk(t, "qpois mu=0", valPois(nil, kindQ, .5, []float64{0}, true, false), 0)
	chk(t, "qpois mu=0 p=1", valPois(nil, kindQ, 1, []float64{0}, true, false), 0)
	chk(t, "qpois mu=0 p=2", valPois(nil, kindQ, 2, []float64{0}, true, false), nan)
	chk(t, "qpois mu=0 p=-1", valPois(nil, kindQ, -1, []float64{0}, true, false), nan)
	chk(t, "qpois mu=0 logp", valPois(nil, kindQ, -1, []float64{0}, true, true), 0)
	chk(t, "qpois mu=0 logp>0", valPois(nil, kindQ, 1, []float64{0}, true, true), nan)
	chk(t, "dpois mu=Inf", valPois(nil, kindD, 1, []float64{inf}, true, false), 0)
	chk(t, "dpois mu=Inf log", valPois(nil, kindD, 1, []float64{inf}, true, true), math.Inf(-1))
	chk(t, "ppois mu=Inf", valPois(nil, kindP, 1, []float64{inf}, true, false), 0)
	chk(t, "qpois mu=Inf", valPois(nil, kindQ, .5, []float64{inf}, true, false), nan)
}

func TestSlice27GeomGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, p := range []float64{0, -.5, 1.5, nan} {
		for _, k := range []distKind{kindD, kindP, kindQ} {
			chk(t, "geom bad prob", valGeom(nil, k, .5, []float64{p}, true, false), nan)
		}
	}
	chk(t, "dgeom 0,1", valGeom(nil, kindD, 0, []float64{1}, true, false), 1)
	chk(t, "dgeom 1,1", valGeom(nil, kindD, 1, []float64{1}, true, false), 0)
	chk(t, "pgeom 0,1", valGeom(nil, kindP, 0, []float64{1}, true, false), 1)
	chk(t, "qgeom prob=1", valGeom(nil, kindQ, .5, []float64{1}, true, false), 0)
	chk(t, "qgeom prob=1 p=1", qgeom(1, 1, true, false), 0)
	chk(t, "qgeom prob=1 p=0", qgeom(0, 1, true, false), 0)
	chk(t, "qgeom p>1", qgeom(1.5, .5, true, false), nan)
	chk(t, "qgeom p<0", qgeom(-.5, .5, true, false), nan)
	chk(t, "qgeom p=0", qgeom(0, .5, true, false), 0)
	chk(t, "qgeom p=1", qgeom(1, .5, true, false), inf)
	chk(t, "qgeom upper p=1", qgeom(1, .5, false, false), 0)
	chk(t, "qgeom upper p=0", qgeom(0, .5, false, false), inf)
	chk(t, "qgeom log p=-Inf", qgeom(math.Inf(-1), .5, true, true), 0)
	chk(t, "qgeom log p=0", qgeom(0, .5, true, true), inf)
	chk(t, "qgeom upper log p=0", qgeom(0, .5, false, true), 0)
	chk(t, "qgeom upper log p=-Inf", qgeom(math.Inf(-1), .5, false, true), inf)
	// interior values on the four scales: (1/2)^(k+1) <= 1 - p
	chk(t, "qgeom .75", qgeom(.75, .5, true, false), 1)
	chk(t, "qgeom upper .25", qgeom(.25, .5, false, false), 1)
	chk(t, "qgeom log .75", qgeom(math.Log(.75), .5, true, true), 1)
	chk(t, "qgeom log 15/16", qgeom(math.Log(.9375), .5, true, true), 3)
	chk(t, "qgeom log -3", qgeom(-3, .5, true, true), 0)
	chk(t, "qgeom upper log .25", qgeom(math.Log(.25), .5, false, true), 1)
}

func TestSlice27HyperGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, k := range []distKind{kindD, kindP, kindQ} {
		chk(t, "hyper k>m+n", valHyper(nil, k, 1, []float64{2, 2, 5}, true, false), nan)
		chk(t, "hyper m+n>2^53", valHyper(nil, k, 1, []float64{maxInt, maxInt, 3}, true, false), nan)
		chk(t, "hyper NaN", valHyper(nil, k, .5, []float64{nan, 2, 2}, true, false), nan)
		chk(t, "hyper Inf", valHyper(nil, k, .5, []float64{inf, 2, 2}, true, false), nan)
		chk(t, "hyper neg", valHyper(nil, k, .5, []float64{-1, 2, 2}, true, false), nan)
	}
	chk(t, "dhyper nonint m", valHyper(nil, kindD, 1, []float64{2.5, 2, 2}, true, false), nan)
	if v := valHyper(nil, kindP, 1, []float64{2.5, 2, 2}, true, false); math.IsNaN(v) {
		t.Errorf("phyper rounds a non-integer m: %v", v)
	}
}

func TestSlice27NbinomGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	nb := func(k distKind, x float64, row []float64, lower, logp bool) float64 {
		return valNbinom(nil, k, x, row, lower, logp)
	}
	// q of an atom at 0, whatever the probability
	chk(t, "q size=0 p=2", nb(kindQ, 2, []float64{0, .5, 0}, true, false), 0)
	chk(t, "q size=0 prob=2", nb(kindQ, .5, []float64{0, 2, 0}, true, false), nan)
	chk(t, "q size=0 prob=0", nb(kindQ, .5, []float64{0, 0, 0}, true, false), nan)
	chk(t, "q size=0 mu=-1", nb(kindQ, .5, []float64{0, -1, 1}, true, false), 0)
	chk(t, "q mu=0", nb(kindQ, 5, []float64{3, 0, 1}, true, false), 0)
	chk(t, "q prob=1", nb(kindQ, 5, []float64{3, 1, 0}, true, false), 0)
	chk(t, "q prob=1 size<0", nb(kindQ, .5, []float64{-1, 1, 0}, true, false), nan)
	chk(t, "q x=NaN", nb(kindQ, nan, []float64{0, .5, 0}, true, false), nan)
	// prob, mu and size out of range
	for _, k := range []distKind{kindD, kindP, kindQ} {
		chk(t, "prob=0", nb(k, .5, []float64{3, 0, 0}, true, false), nan)
		chk(t, "prob>1", nb(k, .5, []float64{3, 1.5, 0}, true, false), nan)
		chk(t, "prob=NaN", nb(k, .5, []float64{3, nan, 0}, true, false), nan)
		chk(t, "size<0", nb(k, .5, []float64{-1, .5, 0}, true, false), nan)
		chk(t, "mu<0", nb(k, .5, []float64{3, -1, 1}, true, false), nan)
		chk(t, "mu size<0", nb(k, .5, []float64{-1, 1, 1}, true, false), nan)
		chk(t, "size=NaN", nb(k, .5, []float64{nan, .5, 0}, true, false), nan)
	}
	// an infinite size with a mean is Poisson
	chk(t, "dnbinom Inf mu", nb(kindD, 2, []float64{inf, 3, 1}, true, false), valPois(nil, kindD, 2, []float64{3}, true, false))
	chk(t, "pnbinom Inf mu", nb(kindP, 2, []float64{inf, 3, 1}, true, false), valPois(nil, kindP, 2, []float64{3}, true, false))
	chk(t, "qnbinom Inf mu", nb(kindQ, .5, []float64{inf, 3, 1}, true, false), valPois(nil, kindQ, .5, []float64{3}, true, false))
	// the atom with an infinite size
	chk(t, "q Inf size prob=1", nb(kindQ, .5, []float64{inf, 1, 0}, true, false), 0)
	chk(t, "q Inf size prob=1 p=2", nb(kindQ, 2, []float64{inf, 1, 0}, true, false), nan)
	chk(t, "q Inf size prob=1 log", nb(kindQ, -1, []float64{inf, 1, 0}, true, true), 0)
	chk(t, "q Inf size prob=1 log>0", nb(kindQ, 1, []float64{inf, 1, 0}, true, true), nan)
	// dnbinom(2, 0, mu = 0) is NaN in R, dnbinom(0, 0, mu = 0) is 1
	chk(t, "d 2,0,mu=0", nb(kindD, 2, []float64{0, 0, 1}, true, false), nan)
	chk(t, "d 0,0,mu=0", nb(kindD, 0, []float64{0, 0, 1}, true, false), 1)
	chk(t, "d 2,0,prob", nb(kindD, 2, []float64{0, .5, 0}, true, false), 0)
	chk(t, "d 2,3,mu=0", nb(kindD, 2, []float64{3, 0, 1}, true, false), 0)
	chk(t, "d 0,3,mu=0", nb(kindD, 0, []float64{3, 0, 1}, true, false), 1)
	// an infinite size or mean
	chk(t, "d Inf size", nb(kindD, 2, []float64{inf, .5, 0}, true, false), 0)
	chk(t, "p Inf size", nb(kindP, 2, []float64{inf, .5, 0}, true, false), nan)
	chk(t, "q Inf size high", nb(kindQ, .999, []float64{inf, .5, 0}, true, false), inf)
	chk(t, "q Inf size low", nb(kindQ, .001, []float64{inf, .5, 0}, true, false), nan)
	chk(t, "q Inf size upper low", nb(kindQ, .001, []float64{inf, .5, 0}, false, false), inf)
	chk(t, "q Inf size upper high", nb(kindQ, .999, []float64{inf, .5, 0}, false, false), nan)
	chk(t, "q Inf size log high", nb(kindQ, math.Log(.999), []float64{inf, .5, 0}, true, true), inf)
	chk(t, "q Inf size upper log", nb(kindQ, math.Log(.001), []float64{inf, .5, 0}, false, true), inf)
	chk(t, "q Inf size 0", nb(kindQ, 0, []float64{inf, .5, 0}, true, false), 0)
	chk(t, "q Inf size 1", nb(kindQ, 1, []float64{inf, .5, 0}, true, false), inf)
	chk(t, "q Inf mu", nb(kindQ, .999, []float64{3, inf, 1}, true, false), nan)
	chk(t, "q Inf mu 0", nb(kindQ, 0, []float64{3, inf, 1}, true, false), 0)
	chk(t, "p Inf mu", nb(kindP, 2, []float64{3, inf, 1}, true, false), nan)
	g := newG27()
	chk(t, "d Inf size 2.5", valNbinom(g.ctx, kindD, 2.5, []float64{inf, .5, 0}, true, false), 0)
	if len(g.warns) != 1 {
		t.Errorf("dnbinom Inf size warnings: %q", g.warns)
	}
	// a quantile and a distribution on the ordinary path
	chk(t, "q ordinary", nb(kindQ, .5, []float64{3, .5, 0}, true, false), 2)
	chk(t, "q mu form", nb(kindQ, .5, []float64{3, 3, 1}, true, false), 2)
	chk(t, "d mu form", nb(kindD, 0, []float64{3, 3, 1}, true, false), 0.125)
}

func TestSlice27AtomAndSearch(t *testing.T) {
	a := atomDist{4}
	chk(t, "atom CDF below", a.CDF(3), 0)
	chk(t, "atom CDF at", a.CDF(4), 1)
	chk(t, "atom CDF above", a.CDF(5), 1)
	chk(t, "atom PMF", a.PMF(4), 1)
	chk(t, "atom PMF off", a.PMF(3), 0)
	chk(t, "atom SF at", a.SF(4), 0)
	chk(t, "atom SF below", a.SF(3), 1)
	// searchSmallest: the memo of a failed build is remembered
	ctx := &distCtx{}
	built := 0
	for i := 0; i < 3; i++ {
		_, ok := memoDist(ctx, []float64{1, 2, 3}, func() (discDist, bool) { built++; return nil, false })
		if ok {
			t.Errorf("a failed build must stay failed")
		}
	}
	if built != 1 {
		t.Errorf("a failed build was repeated: %d", built)
	}
	built = 0
	for i := 0; i < 3; i++ {
		d, ok := memoDist(ctx, []float64{4, 5, 6}, func() (discDist, bool) { built++; return atomDist{1}, true })
		if !ok || d == nil {
			t.Errorf("a good build must be remembered")
		}
	}
	if built != 1 {
		t.Errorf("a good build was repeated: %d", built)
	}
	for i := 0; i < 2; i++ {
		memoDist(nil, []float64{1}, func() (discDist, bool) { built++; return atomDist{1}, true })
	}
}

func TestSlice27RankGuards(t *testing.T) {
	nan := math.NaN()
	sess := func(src string) (string, error) {
		s := newSessionFor27()
		res, err := s.Eval(src)
		if err != nil {
			return "", err
		}
		return res.Output, nil
	}
	if _, err := sess(`dwilcox(1, 3e9, 3)`); err == nil || !strings.Contains(err.Error(), "INT_MAX") {
		t.Errorf("m above INT_MAX: %v", err)
	}
	if _, err := sess(`dsignrank(1, 3e9)`); err == nil || !strings.Contains(err.Error(), "INT_MAX") {
		t.Errorf("n above INT_MAX: %v", err)
	}
	if _, err := sess(`dwilcox(1, 2147483647, 1)`); err == nil || strings.Contains(err.Error(), "INT_MAX") {
		t.Errorf("m = INT_MAX is not above it: %v", err)
	}
	if out, err := sess(`is.nan(suppressWarnings(pwilcox(1, Inf, 3)))`); err != nil || out != "[1] TRUE\n" {
		t.Errorf("pwilcox(Inf): %q %v", out, err)
	}
	d := signrankDist(6, nil)
	for _, x := range []float64{-1, 22, 100, math.Inf(1), math.Inf(-1), 2.5} {
		chk(t, "rank D outside", rankValue(kindD, x, d, 21, true, false), 0)
		chk(t, "rank D outside log", rankValue(kindD, x, d, 21, true, true), math.Inf(-1))
	}
	chk(t, "rank D deg", rankValue(kindD, 21, d, 21, true, false), 1.0/64)
	chk(t, "rank D 0", rankValue(kindD, 0, d, 21, true, false), 1.0/64)
	chk(t, "rank D 0 log", rankValue(kindD, 0, d, 21, true, true), math.Log(1.0/64))
	chk(t, "rank D 3 log", rankValue(kindD, 3, d, 21, true, true), math.Log(2.0/64))
	chk(t, "rank Q log -Inf", rankValue(kindQ, math.Inf(-1), d, 21, true, true), nan)
	chk(t, "rank Q log -Inf upper", rankValue(kindQ, math.Inf(-1), d, 21, false, true), nan)
	// mass: the edges of the support and the non-integers
	chk(t, "mass -1", d.mass(-1), 0)
	chk(t, "mass deg+1", d.mass(22), 0)
	chk(t, "mass 2.5", d.mass(2.5), 0)
	chk(t, "mass deg", d.mass(21), d.mass(0))
	// log tails keep the digits that 1 - p would lose
	big := signrankDist(60, nil)
	for _, k := range []float64{1, 2, 5, 10} {
		want := math.Log1p(-big.CDF(k))
		if got := big.LogSF(k); math.Abs(got-want) > 1e-14*math.Abs(want) {
			t.Errorf("LogSF(%g) = %v, want %v", k, got, want)
		}
		hk := float64(big.deg) - k - 1
		want = math.Log1p(-big.SF(hk))
		if got := big.LogCDF(hk); math.Abs(got-want) > 1e-14*math.Abs(want) {
			t.Errorf("LogCDF(%g) = %v, want %v", hk, got, want)
		}
	}
	// the middle of the support, both halves
	for k := 0.0; k <= 21; k++ {
		if got, want := d.LogCDF(k), math.Log(d.CDF(k)); math.Abs(got-want) > 1e-14*math.Max(1, math.Abs(want)) {
			t.Errorf("LogCDF(%g) = %v, want %v", k, got, want)
		}
		if got, want := d.LogSF(k), math.Log(d.SF(k)); k < 21 && math.Abs(got-want) > 1e-14*math.Max(1, math.Abs(want)) {
			t.Errorf("LogSF(%g) = %v, want %v", k, got, want)
		}
	}
}

func newSessionFor27() *Session {
	return NewSession(Options{MaxVector: 1 << 17, MaxAlloc: 1 << 28, Timeout: 30 * time.Second, MaxDepth: 200})
}

func TestSlice27TukeyGuards(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	chk(t, "W(0)", tukeyW(0, 3), 0)
	chk(t, "W(-1)", tukeyW(-1, 3), 0)
	chk(t, "P(0)", tukeyP(0, 3, 10, 1), 0)
	chk(t, "P(-2)", tukeyP(-2, 3, 10, 1), 0)
	chk(t, "P(-2) inf df", tukeyP(-2, 3, inf, 1), 0)
	chk(t, "P(NaN)", valTukey(nil, kindP, nan, []float64{3, 10, 1}, true, false), nan)
	chk(t, "P(Inf)", tukeyP(inf, 3, 10, 1), 1)
	chk(t, "P(Inf) k=100", tukeyP(inf, 100, 2, 1), 1)
	chk(t, "P(Inf) inf df", tukeyP(inf, 100, inf, 1), 1)
	var failed []string
	ctx := &distCtx{fail: func(m string) { failed = append(failed, m) }}
	valTukey(ctx, kindP, 3, []float64{10001, 10, 1}, true, false)
	if len(failed) != 1 || !strings.Contains(failed[0], "nmeans = 10001 exceeds the limit") {
		t.Errorf("nmeans above the limit: %q", failed)
	}
	failed = nil
	valTukey(ctx, kindP, 0.5, []float64{10000, 10, 1}, true, false)
	if len(failed) != 0 {
		t.Errorf("nmeans at the limit: %q", failed)
	}
	// a quantile out of reach is Inf
	chk(t, "qtukey far", solveMono(func(q float64) float64 { return 0.5 }, 0.9), inf)
	chk(t, "qtukey near", solveMono(func(q float64) float64 { return math.Min(1, q/1e5) }, 0.9), 9e4)
	// an exact hit returns the point itself
	exact := 0
	for _, q := range []float64{2, 1, 3, 4, 0.5} {
		for _, k := range []float64{2, 3} {
			if got := tukeyQ(tukeyP(q, k, inf, 1), k, inf, 1); got == q {
				exact++
			}
		}
	}
	if exact == 0 {
		t.Errorf("qtukey never returned an exact root")
	}
}
