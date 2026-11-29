package eval

import (
	"math"

	"github.com/go-statistics/stats"
)

// Slice 27 (M4): d, p and q of the discrete families binom, pois, geom, hyper
// and nbinom (size and prob, or size and mu), and of the exact distributions of
// the Wilcoxon rank sum (wilcox) and signed rank (signrank) statistics.
//
// The numerics of the first five are go-statistics/stats (Loader's saddle-point
// masses, incomplete beta and gamma tails; the ulp budget of each method is in
// the README). wilcox and signrank are written here (slice27_rank.go) because
// stats has neither. This file is the R glue, which differs from slice 26's: the
// integrality rules (a non-integer x is a warning and a density of 0, but
// p answers at floor(x + 1e-7) and q at the integer inside the search), the
// per-function treatment of non-integer size parameters, the degenerate laws
// (prob 0 or 1, size 0, mu 0, lambda 0) and the quantile search.
//
// The behaviour was read off R 4.6.2 runs (clean room: never its sources).

// discDist is what the discrete families provide.
type discDist interface {
	PMF(float64) float64
	LogPMF(float64) float64
	CDF(float64) float64
	LogCDF(float64) float64
	SF(float64) float64
	LogSF(float64) float64
	PPF(float64) float64
	ISF(float64) float64
	Support() (float64, float64)
}

// atomDist is the law concentrated on the integer m.
type atomDist struct{ m float64 }

func (a atomDist) PMF(k float64) float64 {
	if k == a.m {
		return 1
	}
	return 0
}
func (a atomDist) LogPMF(k float64) float64 { return math.Log(a.PMF(k)) }
func (a atomDist) CDF(k float64) float64 {
	if k >= a.m {
		return 1
	}
	return 0
}
func (a atomDist) LogCDF(k float64) float64 { return math.Log(a.CDF(k)) }
func (a atomDist) SF(k float64) float64     { return 1 - a.CDF(k) }
func (a atomDist) LogSF(k float64) float64  { return math.Log(a.SF(k)) }
func (a atomDist) PPF(float64) float64      { return a.m }
func (a atomDist) ISF(float64) float64      { return a.m }
func (a atomDist) Support() (float64, float64) {
	return a.m, a.m
}

// nonint is R's test for a value that is not an integer: its distance to the
// nearest integer exceeds 1e-9 of its size (at least 1).
func nonint(x float64) bool {
	return math.Abs(x-math.RoundToEven(x)) > 1e-9*math.Max(1, math.Abs(x))
}

func d0(logp bool) float64 {
	if logp {
		return math.Inf(-1)
	}
	return 0
}

// maxInt is the largest integer parameter handed to go-statistics (its sizes
// are int64): 2^53, beyond which the sizes are not exact in a double anyway.
const maxInt = 0x1p53

// discD is the mass at x: a non-integer x is a warning and 0.
func discD(ctx *distCtx, x float64, d discDist, logp bool) float64 {
	if nonint(x) {
		ctx.warnf("non-integer x = %f", x)
		return d0(logp)
	}
	x = math.RoundToEven(x)
	if logp {
		return d.LogPMF(x)
	}
	return d.PMF(x)
}

// discP is the distribution function at floor(x + 1e-7).
func discP(x float64, d discDist, lower, logp bool) float64 {
	x = math.Floor(x + 1e-7)
	lo, hi := d.Support()
	zero, one := 0.0, 1.0
	if logp {
		zero, one = math.Inf(-1), 0
	}
	switch {
	case x < lo:
		if lower {
			return zero
		}
		return one
	case x >= hi:
		if lower {
			return one
		}
		return zero
	}
	switch {
	case lower && logp:
		return d.LogCDF(x)
	case lower:
		return d.CDF(x)
	case logp:
		return d.LogSF(x)
	}
	return d.SF(x)
}

// quantile fuzz of the discrete quantiles: the answer is the smallest k whose
// distribution function reaches p(1 - fz) (the upper tail: whose survival
// function is at most p(1 + fz)), as R does, so that q(p(k)) is k in spite of
// the rounding of p(k).
const (
	fuzzBin = 8 * 0x1p-52
	fuzzHyp = 1024 * 0x1p-52
)

// discQ is the quantile: lo and hi are the ends of the nominal support (the
// answers at the probabilities 0 and 1).
func discQ(d discDist, lo, hi, p float64, lower, logp bool, fz float64, cf [3]float64) float64 {
	if v, done := qEndsOf(lo, hi, p, lower, logp); done {
		return v
	}
	k := discQInterior(d, lo, hi, p, lower, logp, fz)
	if k == 0 && cf[1] > 0 {
		// R starts from a Cornish-Fisher guess round(mu + sigma (z + gamma
		// (z^2 - 1) / 6)) and returns it unchanged when it is right: a guess in
		// [-0.5, 0) rounds to -0, which is then the answer (observed on R 4.6.2:
		// qpois(0.1, 0.5) is -0)
		z := normQuantile(p, lower, logp)
		g := math.RoundToEven(cf[0] + cf[1]*(z+cf[2]*(z*z-1)/6))
		if g == 0 && math.Signbit(g) {
			return math.Copysign(0, -1)
		}
	}
	return k
}

// normQuantile is the standard normal quantile of p under the flags.
func normQuantile(p float64, lower, logp bool) float64 {
	if logp {
		p = math.Exp(p)
	}
	z := math.Sqrt2 * math.Erfinv(2*p-1)
	if !lower {
		z = -z
	}
	return z
}

// qEndsOf answers the quantile at the probabilities 0 and 1 (and NaN for an
// invalid probability): done is true when it did.
func qEndsOf(lo, hi, p float64, lower, logp bool) (float64, bool) {
	if !validProb(p, logp) {
		return math.NaN(), true
	}
	var zero, one bool
	if logp {
		zero, one = math.IsInf(p, -1), p == 0
	} else {
		zero, one = p == 0, p == 1
	}
	if lower && zero || !lower && one {
		return lo, true
	}
	if lower && one || !lower && zero {
		return hi, true
	}
	return 0, false
}

func discQInterior(d discDist, lo, hi, p float64, lower, logp bool, fz float64) float64 {
	var ok func(k float64) bool
	guess := math.NaN()
	switch {
	case !logp && lower:
		pp := p * (1 - fz)
		ok = func(k float64) bool { return d.CDF(k) >= pp }
		guess = d.PPF(pp)
	case !logp:
		pp := p * (1 + fz)
		ok = func(k float64) bool { return d.SF(k) <= pp }
		guess = d.ISF(math.Min(pp, 1))
	case lower:
		t := p + math.Log1p(-fz)
		ok = func(k float64) bool { return d.LogCDF(k) >= t }
		if e := math.Exp(p); e >= 1e-300 && e < 1 {
			guess = d.PPF(e)
		}
	default:
		t := p + math.Log1p(fz)
		ok = func(k float64) bool { return d.LogSF(k) <= t }
		if e := math.Exp(p); e >= 1e-300 && e < 1 {
			guess = d.ISF(e)
		}
	}
	return searchSmallest(ok, guess, lo, hi)
}

// searchSmallest is the smallest integer in [lo, hi] satisfying the monotone
// ok, searched outward from guess (an exponential walk, then a bisection), so
// that a good guess costs a few evaluations.
func searchSmallest(ok func(float64) bool, guess, lo, hi float64) float64 {
	hiF := math.Min(hi, maxInt)
	g := guess
	if math.IsNaN(g) || g < lo {
		g = lo
	}
	if g > hiF {
		g = hiF
	}
	if ok(g) {
		b, step := g, 1.0
		for b > lo {
			c := math.Max(lo, b-step)
			if !ok(c) {
				return smallestInt(c+1, b, ok)
			}
			b = c
			step *= 2
		}
		return lo
	}
	a, step := g, 1.0
	for a < hiF {
		c := math.Min(hiF, a+step)
		if ok(c) {
			return smallestInt(a+1, c, ok)
		}
		a = c
		step *= 2
	}
	return hi
}

// memoDist builds the distribution of a parameter row once per call.
func memoDist(ctx *distCtx, row []float64, build func() (discDist, bool)) (discDist, bool) {
	var key [3]float64
	copy(key[:], row)
	if ctx != nil {
		if d, ok := ctx.memo[key]; ok {
			dd, _ := d.(discDist)
			return dd, dd != nil
		}
	}
	d, ok := build()
	if ctx != nil {
		if ctx.memo == nil {
			ctx.memo = map[[3]float64]any{}
		}
		if ok {
			ctx.memo[key] = d
		} else {
			ctx.memo[key] = nil
		}
	}
	return d, ok
}

func init() {
	for i := range families27 {
		f := &families27[i]
		regDist("d"+f.name, f, kindD)
		regDist("p"+f.name, f, kindP)
		regDist("q"+f.name, f, kindQ)
	}
}

var families27 = []family{
	{name: "binom", ncp: -1, val: valBinom,
		params: []famParam{{"size", 0, true}, {"prob", 0, true}}},
	{name: "pois", ncp: -1, val: valPois,
		params: []famParam{{"lambda", 0, true}}},
	{name: "geom", ncp: -1, val: valGeom,
		params: []famParam{{"prob", 0, true}}},
	{name: "hyper", ncp: -1, val: valHyper,
		params: []famParam{{"m", 0, true}, {"n", 0, true}, {"k", 0, true}}},
	{name: "nbinom", ncp: -1, val: valNbinom, fix: fixNbinom,
		params: []famParam{{"size", 0, true}, {"prob", 0, false}, {"mu", 0, false}}},
	{name: "wilcox", ncp: -1, val: valWilcox,
		params: []famParam{{"m", 0, true}, {"n", 0, true}}},
	{name: "signrank", ncp: -1, val: valSignrank,
		params: []famParam{{"n", 0, true}}},
}

// fixNbinom resolves prob and mu: the columns become size, the second
// parameter and a mode column (0: prob, 1: mu).
func fixNbinom(s *Session, c *callInfo, a []Value, cols [][]float64) [][]float64 {
	switch {
	case a[2] != nil && a[1] != nil:
		s.errorf(c.call, "'prob' and 'mu' both specified")
	case a[2] != nil:
		return [][]float64{cols[0], cols[2], {1}}
	case a[1] == nil:
		s.errorf(c.call, "argument \"prob\" is missing, with no default")
	}
	return [][]float64{cols[0], cols[1], {0}}
}

// intParam is a size parameter that must be an integer: ok false when it is
// not (or is too large for go-statistics).
func intParam(x float64) (int64, bool) {
	if math.IsNaN(x) || nonint(x) || x < 0 || x > maxInt {
		return 0, false
	}
	return int64(math.RoundToEven(x)), true
}

func valBinom(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	n, p := row[0], row[1]
	switch kind {
	case kindP:
		if nonint(n) {
			ctx.warnf("non-integer n = %f", n)
			return math.NaN()
		}
	case kindQ:
		n = math.RoundToEven(n)
	}
	if math.IsNaN(n) || n < 0 || p < 0 || p > 1 || kind != kindQ && nonint(n) {
		return math.NaN()
	}
	if math.IsInf(n, 1) {
		// an infinite size: the density is 0, p and q are NaN
		if kind == kindD {
			return d0(logp)
		}
		return math.NaN()
	}
	if n > maxInt {
		return math.NaN()
	}
	// n and p are checked above, so the constructor cannot refuse them (a NaN p
	// gives a distribution whose values are NaN)
	d, _ := memoDist(ctx, row, func() (discDist, bool) {
		switch {
		case n == 0 || p == 0:
			return atomDist{0}, true
		case p == 1:
			return atomDist{n}, true
		}
		b, err := stats.NewBinomial(int64(n), p, 0)
		return b, err == nil
	})
	switch kind {
	case kindD:
		return discD(ctx, x, d, logp)
	case kindP:
		return discP(x, d, lower, logp)
	}
	sd := math.Sqrt(n * p * (1 - p))
	return discQ(d, 0, n, x, lower, logp, fuzzBin,
		[3]float64{n * p, sd, (1 - 2*p) / sd})
}

func valPois(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	mu := row[0]
	if math.IsInf(mu, 1) {
		switch kind {
		case kindD:
			return d0(logp)
		case kindP:
			return discP(x, atomDist{math.Inf(1)}, lower, logp)
		}
		return math.NaN()
	}
	d, ok := memoDist(ctx, row, func() (discDist, bool) {
		pd, err := stats.NewPoisson(mu, 0)
		return pd, err == nil
	})
	if !ok {
		return math.NaN()
	}
	switch kind {
	case kindD:
		return discD(ctx, x, d, logp)
	case kindP:
		return discP(x, d, lower, logp)
	}
	if mu == 0 {
		if !validProb(x, logp) {
			return math.NaN()
		}
		return 0
	}
	return discQ(d, 0, math.Inf(1), x, lower, logp, fuzzBin,
		[3]float64{mu, math.Sqrt(mu), 1 / math.Sqrt(mu)})
}

func valGeom(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	p := row[0]
	d, ok := memoDist(ctx, row, func() (discDist, bool) {
		g, err := stats.NewGeometric(p, -1)
		return g, err == nil
	})
	if !ok {
		return math.NaN()
	}
	switch kind {
	case kindD:
		return discD(ctx, x, d, logp)
	case kindP:
		return discP(x, d, lower, logp)
	}
	return qgeom(x, p, lower, logp)
}

// qgeom is the quantile of the geometric law in closed form: the smallest k
// with (1-prob)^(k+1) <= 1 - p, with a relative slack of 1e-12 on k.
func qgeom(p, prob float64, lower, logp bool) float64 {
	if !validProb(p, logp) {
		return math.NaN()
	}
	if prob == 1 {
		return 0
	}
	// the end points need no case of their own: log 0 and log1p(-1) are -Inf, and
	// the division and the clamp below turn them into 0 and Inf
	var lc float64 // log of the upper tail probability 1 - p
	switch {
	case lower && !logp:
		lc = math.Log1p(-p)
	case lower:
		if p > -math.Ln2 {
			lc = math.Log(-math.Expm1(p))
		} else {
			lc = math.Log1p(-math.Exp(p))
		}
	case !logp:
		lc = math.Log(p)
	default:
		lc = p
	}
	return math.Max(0, math.Ceil(lc/math.Log1p(-prob)-1-1e-12))
}

func valHyper(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	m, n, k := row[0], row[1], row[2]
	if kind != kindD {
		m, n, k = math.RoundToEven(m), math.RoundToEven(n), math.RoundToEven(k)
	}
	if math.IsInf(m, 0) || math.IsInf(n, 0) || math.IsInf(k, 0) || m < 0 || n < 0 || k < 0 ||
		kind == kindD && (nonint(m) || nonint(n) || nonint(k)) {
		return math.NaN()
	}
	m, n, k = math.RoundToEven(m), math.RoundToEven(n), math.RoundToEven(k)
	if k > m+n || m+n > maxInt {
		return math.NaN()
	}
	d, ok := memoDist(ctx, row, func() (discDist, bool) {
		h, err := stats.NewHypergeometric(int64(m+n), int64(m), int64(k), 0)
		return h, err == nil
	})
	if !ok {
		return math.NaN()
	}
	switch kind {
	case kindD:
		return discD(ctx, x, d, logp)
	case kindP:
		return discP(x, d, lower, logp)
	}
	lo, hi := d.Support()
	if m+n > hyperStepN {
		// one distribution function costs O(sd) terms, so the search is bounded in
		// the number of evaluations (hyperQuantile) and refused past a limit on sd
		if sd := hyperSD(m, n, k); sd > hyperMaxSD {
			ctx.failf("cannot compute qhyper(m = %s, n = %s, k = %s): its standard deviation %s exceeds the limit %s of this build",
				cG(m), cG(n), cG(k), cG(sd), cG(hyperMaxSD))
			return math.NaN()
		}
		return hyperQuantile(d, m, n, k, lo, hi, x, lower, logp)
	}
	return discQ(d, lo, hi, x, lower, logp, fuzzHyp, [3]float64{})
}

// The quantile of a large hypergeometric law. A distribution function sums
// O(sd) terms of the mass, 40 ms at sd = 2.5e5 (N = 1e12) and 1.7 s at sd = 1e7
// (N = 2e15), and on 32-bit targets it is much slower still: the walk from a
// Cornish-Fisher guess therefore evaluates it once and moves by single masses
// (a few hundred at most) before it falls back to a search that evaluates it
// O(log distance) times, and a law with sd above hyperMaxSD (N about 4e12 at
// k = N / 2) is refused with an error, a divergence from R recorded in the
// README.
const (
	hyperStepN  = 1e9
	hyperMaxSD  = 1 << 19
	hyperBudget = 256
)

// hyperSD is the standard deviation of the hypergeometric law (m white, n black,
// k drawn).
func hyperSD(m, n, k float64) float64 {
	nn := m + n
	if nn < 2 {
		return 0
	}
	return math.Sqrt(k * (m / nn) * (n / nn) * (nn - k) / (nn - 1))
}

// hyperQuantile answers for the law d, whose parameters m, n and k also give the
// guess (a test passes others to push the guess away).
func hyperQuantile(d discDist, m, n, k, lo, hi, p float64, lower, logp bool) float64 {
	pl := p
	if logp {
		pl = math.Exp(p)
	}
	if !(pl > 0 && pl < 1) {
		// the ends, an invalid probability, and a log probability below -745 that
		// has no linear form (the far tail sums a few terms): the general search
		return discQ(d, lo, hi, p, lower, logp, fuzzHyp, [3]float64{})
	}
	nn := m + n
	mean := k * m / nn
	sd := hyperSD(m, n, k)
	skew := 0.0
	if nn > 2 && sd > 0 {
		skew = (nn - 2*m) * math.Sqrt(nn-1) * (nn - 2*k) / (math.Sqrt(k*m*n*(nn-k)) * (nn - 2))
	}
	z := math.Max(-40, math.Min(40, normQuantile(p, lower, logp)))
	guess := math.RoundToEven(mean + sd*(z+skew*(z*z-1)/6))
	guess = math.Min(math.Max(guess, lo), hi)
	pp := pl * (1 - fuzzHyp)
	if !lower {
		pp = pl * (1 + fuzzHyp)
	}
	reach := func(v float64) bool { return v >= pp }
	val := d.CDF
	down := func(v, j float64) float64 { return v - d.PMF(j) } // value at j - 1
	up := func(v, j float64) float64 { return v + d.PMF(j+1) } // value at j + 1
	if !lower {
		reach = func(v float64) bool { return v <= pp }
		val = d.SF
		down, up = func(v, j float64) float64 { return v + d.PMF(j) }, func(v, j float64) float64 { return v - d.PMF(j+1) }
	}
	ok := func(j float64) bool { return reach(val(j)) }
	j := guess
	v := val(j)
	if reach(v) {
		for i := 0; i < hyperBudget; i++ {
			if j <= lo {
				return lo
			}
			nv := down(v, j)
			if !reach(nv) {
				return j
			}
			v, j = nv, j-1
		}
	} else {
		// no guard at hi: the distribution function there is 1 and the survival
		// function 0, which reach every threshold in (0, 1)
		for i := 0; i < hyperBudget; i++ {
			j, v = j+1, up(v, j)
			if reach(v) {
				return j
			}
		}
	}
	return searchSmallest(ok, j, lo, hi)
}

func valNbinom(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	size, par, mode := row[0], row[1], row[2]
	var prob, mu float64
	// observed: the quantile of a point mass at 0 (size 0, or mean 0) is 0 for
	// every probability, before the other parameters and the probability are
	// checked (except that an infinite size or mean still needs a probability)
	if kind == kindQ && !math.IsNaN(x) && (size == 0 && (mode == 1 || par > 0 && par <= 1) ||
		mode == 1 && par == 0 && !math.IsInf(size, 1) ||
		mode == 0 && par == 1 && size >= 0 && !math.IsInf(size, 1)) {
		return 0
	}
	if mode == 0 {
		prob = par
		if !(prob > 0 && prob <= 1) || size < 0 {
			return math.NaN()
		}
	} else {
		mu = par
		if mu < 0 || size < 0 {
			return math.NaN()
		}
	}
	if mode == 1 && math.IsInf(size, 1) {
		return valPois(ctx, kind, x, []float64{mu}, lower, logp)
	}
	atom := size == 0 || mode == 0 && prob == 1 || mode == 1 && mu == 0
	inf := math.IsInf(size, 1) || mode == 1 && math.IsInf(mu, 1)
	if atom && !(inf && kind == kindP) {
		if kind == kindQ {
			if !validProb(x, logp) {
				return math.NaN()
			}
			return 0
		}
		if kind == kindD && x != 0 && size == 0 && mode == 1 && mu == 0 {
			return math.NaN() // observed: dnbinom(2, 0, mu = 0)
		}
		return discOn(ctx, kind, x, atomDist{0}, lower, logp)
	}
	if inf {
		// an infinite size or mean: the density is 0 (with the warning for a
		// non-integer x), the distribution function is NaN, and the quantile is
		// NaN except at the probabilities 0 and 1
		switch kind {
		case kindD:
			if nonint(x) {
				ctx.warnf("non-integer x = %f", x)
			}
			return d0(logp)
		case kindQ:
			if v, done := qEndsOf(0, math.Inf(1), x, lower, logp); done {
				return v
			}
			// observed: for an infinite size R answers Inf above the median (the
			// lower probability above 1/2) and NaN otherwise
			if math.IsInf(size, 1) && validProb(x, logp) {
				pl := x
				switch {
				case lower && logp:
					pl = math.Exp(x)
				case !lower && !logp:
					pl = 1 - x
				case !lower:
					pl = -math.Expm1(x)
				}
				if pl > 0.5 {
					return math.Inf(1)
				}
			}
		}
		return math.NaN()
	}
	pr := prob
	if mode == 1 {
		pr = size / (size + mu)
	}
	d, ok := memoDist(ctx, row, func() (discDist, bool) {
		nb, err := stats.NewNegativeBinomial(size, pr, 0)
		return nb, err == nil
	})
	if !ok {
		return math.NaN()
	}
	if kind == kindQ {
		q := size * (1 - pr)
		return discQ(d, 0, math.Inf(1), x, lower, logp, fuzzBin,
			[3]float64{q / pr, math.Sqrt(q) / pr, (2 - pr) / math.Sqrt(q)})
	}
	return discOn(ctx, kind, x, d, lower, logp)
}

// discOn is the d or p of a built distribution.
func discOn(ctx *distCtx, kind distKind, x float64, d discDist, lower, logp bool) float64 {
	if kind == kindD {
		return discD(ctx, x, d, logp)
	}
	return discP(x, d, lower, logp)
}

const intMax = 1<<31 - 1

// rankSizes reads the size parameters of wilcox or signrank: rounded to the
// nearest integer, they must be positive (NaN otherwise). An infinite size is
// NaN for p and q and an error for d, and one beyond the 32-bit integers is an
// error, as in R ("m(inf) > INT_MAX").
func rankSizes(ctx *distCtx, kind distKind, names string, vals ...float64) ([]int, bool) {
	out := make([]int, len(vals))
	for i, v := range vals {
		v = math.RoundToEven(v)
		if !(v > 0) {
			return nil, false
		}
		if math.IsInf(v, 1) && kind != kindD {
			return nil, false
		}
		if v > intMax {
			ctx.failf("%c(%s) > INT_MAX", names[i], cG(v))
			return nil, false
		}
		out[i] = int(v)
	}
	return out, true
}

func valWilcox(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	mn, ok := rankSizes(ctx, kind, "mn", row[0], row[1])
	if !ok {
		return math.NaN()
	}
	m, n := mn[0], mn[1]
	if float64(m)*float64(n) > rankMaxMN {
		ctx.failf("cannot allocate the exact distribution of wilcox(m = %d, n = %d): m * n = %.0f exceeds the limit %d of this build", m, n, float64(m)*float64(n), rankMaxMN)
		return math.NaN()
	}
	d, _ := memoDist(ctx, row, func() (discDist, bool) {
		return wilcoxDist(m, n, ctx.interrupt), true
	})
	return rankValue(kind, x, d, m*n, lower, logp)
}

func valSignrank(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	ns, ok := rankSizes(ctx, kind, "n", row[0])
	if !ok {
		return math.NaN()
	}
	n := ns[0]
	if n > rankMaxN {
		ctx.failf("cannot allocate the exact distribution of signrank(n = %d): n exceeds the limit %d of this build", n, rankMaxN)
		return math.NaN()
	}
	d, _ := memoDist(ctx, row, func() (discDist, bool) {
		return signrankDist(n, ctx.interrupt), true
	})
	return rankValue(kind, x, d, n*(n+1)/2, lower, logp)
}

// rankValue is d, p or q of a wilcox or signrank table: d of a non-integer x
// is 0 without a warning, p answers at floor(x + 1e-7).
func rankValue(kind distKind, x float64, d discDist, deg int, lower, logp bool) float64 {
	switch kind {
	case kindD:
		if nonint(x) {
			return d0(logp)
		}
		x = math.RoundToEven(x)
		if logp {
			return d.LogPMF(x)
		}
		return d.PMF(x)
	case kindP:
		return discP(x, d, lower, logp)
	}
	if logp && math.IsInf(x, -1) {
		return math.NaN() // observed: R answers NaN at log p = -Inf, in either tail
	}
	return discQ(d, 0, float64(deg), x, lower, logp, fuzzRank, [3]float64{})
}

// fuzzRank is the slack of the rank quantiles (README).
const fuzzRank = 8 * 0x1p-52
