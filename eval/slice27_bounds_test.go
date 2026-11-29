package eval

import (
	"math"
	"math/big"
	"os"
	"testing"
)

// The accuracy of the discrete families of slice 27, asserted against exact
// rational arithmetic (binomial, geometric, negative binomial with an integer
// size, hypergeometric) and 320-bit exponentials (Poisson), on the plain scale,
// the log scale, and the two tails. The stated bounds are in the README.

func rat(x float64) *big.Rat { r := new(big.Rat); r.SetFloat64(x); return r }

func ratPow(b *big.Rat, n int) *big.Rat {
	out := big.NewRat(1, 1)
	for i := 0; i < n; i++ {
		out.Mul(out, b)
	}
	return out
}

func binomInt(n, k int) *big.Int { return new(big.Int).Binomial(int64(n), int64(k)) }

func ratMulInt(r *big.Rat, z *big.Int) *big.Rat { return new(big.Rat).Mul(r, new(big.Rat).SetInt(z)) }

func ratToFloat(r *big.Rat) float64 { f, _ := r.Float64(); return f }

// bigLogRat is the natural log of a positive rational, as a float64.
func bigLogRat(r *big.Rat) float64 {
	num := new(big.Float).SetPrec(expPrec).SetInt(r.Num())
	den := new(big.Float).SetPrec(expPrec).SetInt(r.Denom())
	f, _ := bLn(bQuo(num, den)).Float64()
	return f
}

// the oracle of a family: the exact mass at k and the lower tail P(X <= k).
type discOracle struct {
	name string
	pmf  func(k int) *big.Rat
	lo   int
	hi   int // last k worth testing
	row  []float64
	val  func(*distCtx, distKind, float64, []float64, bool, bool) float64
}

func (o *discOracle) lower(k int) *big.Rat {
	s := new(big.Rat)
	for i := o.lo; i <= k; i++ {
		s.Add(s, o.pmf(i))
	}
	return s
}

func oracles27() []*discOracle {
	var out []*discOracle
	for _, c := range []struct {
		n int
		p float64
	}{{20, 0.3}, {200, 0.013}, {60, 0.87}, {5, 0.5}} {
		c := c
		p, q := rat(c.p), new(big.Rat).Sub(big.NewRat(1, 1), rat(c.p))
		out = append(out, &discOracle{name: "binom", lo: 0, hi: c.n, row: []float64{float64(c.n), c.p, 0}, val: valBinom,
			pmf: func(k int) *big.Rat {
				return ratMulInt(new(big.Rat).Mul(ratPow(p, k), ratPow(q, c.n-k)), binomInt(c.n, k))
			}})
	}
	for _, p := range []float64{0.2, 0.013, 0.87} {
		p := p
		pr, q := rat(p), new(big.Rat).Sub(big.NewRat(1, 1), rat(p))
		out = append(out, &discOracle{name: "geom", lo: 0, hi: 60, row: []float64{p}, val: valGeom,
			pmf: func(k int) *big.Rat { return new(big.Rat).Mul(pr, ratPow(q, k)) }})
	}
	for _, c := range []struct {
		r int
		p float64
	}{{3, 0.4}, {10, 0.9}, {1, 0.05}} {
		c := c
		pr, q := rat(c.p), new(big.Rat).Sub(big.NewRat(1, 1), rat(c.p))
		out = append(out, &discOracle{name: "nbinom", lo: 0, hi: 80, row: []float64{float64(c.r), c.p, 0}, val: valNbinom,
			pmf: func(k int) *big.Rat {
				return ratMulInt(new(big.Rat).Mul(ratPow(pr, c.r), ratPow(q, k)), binomInt(k+c.r-1, k))
			}})
	}
	for _, c := range [][3]int{{10, 7, 6}, {300, 200, 40}, {5, 50, 20}} {
		c := c
		m, n, k := c[0], c[1], c[2]
		den := binomInt(m+n, k)
		out = append(out, &discOracle{name: "hyper", lo: 0, hi: k, row: []float64{float64(m), float64(n), float64(k)}, val: valHyper,
			pmf: func(x int) *big.Rat {
				if x > m || k-x > n {
					return new(big.Rat)
				}
				num := new(big.Int).Mul(binomInt(m, x), binomInt(n, k-x))
				return new(big.Rat).SetFrac(num, den)
			}})
	}
	return out
}

func TestSlice27DiscreteBounds(t *testing.T) {
	// bounds in ulps of the answer, measured and written in the README
	const (
		boundPlain = 4 // measured: 1
		boundLog   = 4 // measured: 1
		boundQ     = 0 // the quantile is an integer: it must be exact
	)
	worst := map[string][3]float64{}
	note := func(fam string, i int, e float64) {
		w := worst[fam]
		if e > w[i] {
			w[i] = e
		}
		worst[fam] = w
	}
	for _, o := range oracles27() {
		var cum *big.Rat = new(big.Rat)
		one := big.NewRat(1, 1)
		for k := o.lo; k <= o.hi; k++ {
			m := o.pmf(k)
			cum = new(big.Rat).Add(cum, m)
			up := new(big.Rat).Sub(one, cum)
			x := float64(k)
			// plain scale: the mass and both tails
			for _, c := range []struct {
				kind  distKind
				lower bool
				want  *big.Rat
			}{{kindD, true, m}, {kindP, true, cum}, {kindP, false, up}} {
				if c.want.Sign() == 0 {
					continue
				}
				w := ratToFloat(c.want)
				if w < 1e-290 || !c.lower && c.kind == kindP && w < 1e-30 {
					continue
				}
				got := o.val(nil, c.kind, x, o.row, c.lower, false)
				e := ulpErr(got, w)
				note(o.name, 0, e)
				if e > boundPlain {
					t.Errorf("%s %v k=%d lower=%v kind=%d: %g, want %g (%.1f ulp)", o.name, o.row, k, c.lower, c.kind, got, w, e)
				}
				// log scale of the same quantity
				lw := bigLogRat(c.want)
				lg := o.val(nil, c.kind, x, o.row, c.lower, true)
				if c.kind == kindD {
					lg = o.val(nil, kindD, x, o.row, true, true)
				}
				// an absolute bound where the log is near 0 (its ulp is tiny there)
				abs := math.Abs(lg - lw)
				le := ulpErr(lg, lw)
				if abs > 4e-16 {
					note(o.name, 1, le)
					if le > boundLog {
						t.Errorf("%s %v k=%d lower=%v kind=%d log: %g, want %g (%.1f ulp)", o.name, o.row, k, c.lower, c.kind, lg, lw, le)
					}
				}
			}
			// quantile at the exact probability of k: the smallest k' with P(X <= k') >= p is k
			// when the mass at k is not zero (and p is not within the fuzz of the previous k)
			if m.Sign() == 0 || k == o.lo {
				continue
			}
			p := ratToFloat(cum)
			// beyond 1 - 1e-3 the closed form of the geometric quantile, with R's
			// slack of 1e-12 on the index, is coarser than the rounding of p
			if p >= 1-1e-3 || p <= 0 {
				continue
			}
			got := o.val(nil, kindQ, p, o.row, true, false)
			wantK := float64(k)
			// ties: the cumulative of the previous k is within the fuzz of p
			prev := ratToFloat(new(big.Rat).Sub(cum, m))
			if math.Abs(prev-p) <= 16*0x1p-52*p {
				continue
			}
			if e := math.Abs(got - wantK); e > boundQ {
				t.Errorf("%s %v: quantile of P(X<=%d)=%g is %g", o.name, o.row, k, p, got)
			}
			note(o.name, 2, math.Abs(got-wantK))
		}
	}
	for f, w := range worst {
		t.Logf("%-8s worst ulp: plain %.2f log %.2f quantile %.0f", f, w[0], w[1], w[2])
	}
	if os.Getenv("RGO_PRINT_BOUNDS") != "" {
		for f, w := range worst {
			t.Logf("BOUND %s %v", f, w)
		}
	}
}

// Poisson against 320-bit exponentials.
func TestSlice27PoissonBounds(t *testing.T) {
	worst := 0.0
	for _, lam := range []float64{0.5, 4.5, 30, 700} {
		l := bFlt(lam)
		e := bigExp(bNeg(l))
		term := nb().Set(e)
		cum := nb().Set(e)
		for k := 0; k <= int(lam*2)+40; k++ {
			if k > 0 {
				term = bQuo(bMul(term, l), bInt(k))
				cum = bAdd(cum, term)
			}
			tf, _ := term.Float64()
			cf, _ := cum.Float64()
			uf, _ := bSub(bOne(), cum).Float64()
			x := float64(k)
			for _, c := range []struct {
				got, want float64
			}{
				{valPois(nil, kindD, x, []float64{lam}, true, false), tf},
				{valPois(nil, kindP, x, []float64{lam}, true, false), cf},
				{valPois(nil, kindP, x, []float64{lam}, false, false), uf},
			} {
				// the upper tail is 1 - cum at 320 bits (96 digits): below 1e-40 the
				// oracle itself has lost its digits
				if c.want < 1e-290 || c.want == 1 || c.want < 1e-40 && c.want != tf {
					continue
				}
				e := ulpErr(c.got, c.want)
				worst = math.Max(worst, e)
				if e > 4 {
					t.Errorf("pois lambda=%g k=%d: %g want %g (%.1f ulp)", lam, k, c.got, c.want, e)
				}
			}
			lw, _ := bLn(term).Float64()
			if e := ulpErr(valPois(nil, kindD, x, []float64{lam}, true, true), lw); e > 4 && math.Abs(lw) > 1e-3 {
				t.Errorf("pois log lambda=%g k=%d: %.1f ulp", lam, k, e)
			}
		}
	}
	t.Logf("pois worst plain ulp %.2f", worst)
}
