package eval

import (
	"math"
	"math/big"
	"testing"
)

// The rank distributions against exact integer counts: the signed rank
// statistic counts the subsets of {1..n} by their sum (the polynomial
// prod (1 + q^i)), the rank sum statistic the Gaussian binomial coefficient
// [m+n choose m]_q, both built here with big integers.

func exactSignrank(n int) []*big.Int {
	deg := n * (n + 1) / 2
	c := make([]*big.Int, deg+1)
	for i := range c {
		c[i] = new(big.Int)
	}
	c[0].SetInt64(1)
	for i := 1; i <= n; i++ {
		for k := deg; k >= i; k-- {
			c[k].Add(c[k], c[k-i])
		}
	}
	return c
}

func exactWilcox(m, n int) []*big.Int {
	deg := m * n
	c := make([]*big.Int, deg+1)
	for i := range c {
		c[i] = new(big.Int)
	}
	c[0].SetInt64(1)
	for j := 1; j <= m; j++ {
		a := n + j
		for k := deg; k >= a; k-- {
			c[k].Sub(c[k], c[k-a])
		}
		for k := j; k <= deg; k++ {
			c[k].Add(c[k], c[k-j])
		}
	}
	return c
}

func countsTotal(c []*big.Int) *big.Int {
	t := new(big.Int)
	for _, v := range c {
		t.Add(t, v)
	}
	return t
}

func ratFloat(num, den *big.Int) float64 {
	f, _ := new(big.Rat).SetFrac(num, den).Float64()
	return f
}

func TestSlice27RankKnownCounts(t *testing.T) {
	// hand-checked: the subset sums of {1,2,3}, and the rank sums of 2 and 3
	for i, want := range []int64{1, 1, 1, 2, 1, 1, 1} {
		if got := exactSignrank(3)[i].Int64(); got != want {
			t.Fatalf("signrank counts of n=3 at %d: %d, want %d", i, got, want)
		}
	}
	for i, want := range []int64{1, 1, 2, 2, 2, 1, 1} {
		if got := exactWilcox(2, 3)[i].Int64(); got != want {
			t.Fatalf("wilcox counts of (2,3) at %d: %d, want %d", i, got, want)
		}
	}
	d := signrankDist(3, nil)
	if ulpErr(d.PMF(3), 0.25) > 2 || d.PMF(0) != 0.125 || ulpErr(d.CDF(3), 0.625) > 2 || ulpErr(d.SF(3), 0.375) > 2 {
		t.Errorf("signrank n=3: %g %g %g %g", d.PMF(3), d.PMF(0), d.CDF(3), d.SF(3))
	}
	w := wilcoxDist(2, 3, nil)
	if ulpErr(w.PMF(2), 0.2) > 2 || ulpErr(w.CDF(2), 0.4) > 2 || ulpErr(w.SF(2), 0.6) > 2 || w.PMF(7) != 0 || w.PMF(2.5) != 0 || w.PMF(-1) != 0 {
		t.Errorf("wilcox (2,3): %g %g %g", w.PMF(2), w.CDF(2), w.SF(2))
	}
	if wilcoxDist(3, 2, nil).deg != 6 {
		t.Errorf("wilcox is symmetric in m and n")
	}
}

func TestSlice27RankExact(t *testing.T) {
	type tc struct {
		name   string
		d      *rankDist
		counts []*big.Int
	}
	var cases []tc
	for _, n := range []int{1, 2, 5, 10, 25, 60, 200} {
		cases = append(cases, tc{"signrank", signrankDist(n, nil), exactSignrank(n)})
	}
	for _, mn := range [][2]int{{1, 1}, {2, 3}, {5, 8}, {12, 12}, {30, 25}, {3, 300}, {60, 60}, {1, 1000}} {
		cases = append(cases, tc{"wilcox", wilcoxDist(mn[0], mn[1], nil), exactWilcox(mn[0], mn[1])})
	}
	worst := 0.0
	for _, c := range cases {
		total := countsTotal(c.counts)
		if c.d.deg != len(c.counts)-1 {
			t.Fatalf("%s: degree %d, want %d", c.name, c.d.deg, len(c.counts)-1)
		}
		cum := new(big.Int)
		for k, v := range c.counts {
			cum.Add(cum, v)
			up := new(big.Int).Sub(total, cum)
			x := float64(k)
			for _, p := range []struct {
				got  float64
				want float64
			}{
				{c.d.PMF(x), ratFloat(v, total)},
				{c.d.CDF(x), ratFloat(cum, total)},
				{c.d.SF(x), ratFloat(up, total)},
			} {
				if p.want < 1e-300 {
					continue
				}
				e := ulpErr(p.got, p.want)
				worst = math.Max(worst, e)
				if e > 4 {
					t.Errorf("%s deg %d k=%d: %g, want %g (%.1f ulp)", c.name, c.d.deg, k, p.got, p.want, e)
				}
			}
			if cumF := ratFloat(cum, total); cumF > 0 && cumF < 1 {
				if lg := c.d.LogCDF(x); math.Abs(lg-math.Log(cumF)) > 1e-14*math.Max(1, math.Abs(math.Log(cumF))) {
					t.Errorf("%s deg %d k=%d: LogCDF %g, want %g", c.name, c.d.deg, k, lg, math.Log(cumF))
				}
			}
			if upF := ratFloat(up, total); upF > 1e-300 && upF < 1 {
				if lg := c.d.LogSF(x); math.Abs(lg-math.Log(upF)) > 1e-14*math.Max(1, math.Abs(math.Log(upF))) {
					t.Errorf("%s deg %d k=%d: LogSF %g, want %g", c.name, c.d.deg, k, lg, math.Log(upF))
				}
			}
		}
	}
	t.Logf("rank distributions: worst ulp %.2f", worst)
}

func TestSlice27RankQuantileAndSearch(t *testing.T) {
	d := signrankDist(10, nil)
	for k := 0.0; k <= 55; k++ {
		if k > 0 && k < 55 {
			if q := d.PPF(d.CDF(k)); q != k {
				t.Errorf("PPF(CDF(%g)) = %g", k, q)
			}
			if q := d.ISF(d.SF(k)); q != k {
				t.Errorf("ISF(SF(%g)) = %g", k, q)
			}
		}
	}
	if d.PPF(0) != 0 || d.PPF(1) != 55 || d.ISF(0) != 55 {
		t.Errorf("ends: %g %g %g", d.PPF(0), d.PPF(1), d.ISF(0))
	}
	// smallestInt: the first integer where the predicate holds, hi if none
	for _, c := range []struct{ lo, hi, from, want float64 }{
		{0, 10, 4, 4}, {0, 10, 0, 0}, {0, 10, 10, 10}, {3, 3, 3, 3}, {0, 10, 11, 10}, {5, 9, 1, 5}, {0, 1e15, 123456789012345, 123456789012345},
	} {
		if got := smallestInt(c.lo, c.hi, func(k float64) bool { return k >= c.from }); got != c.want {
			t.Errorf("smallestInt(%g, %g, >= %g) = %g, want %g", c.lo, c.hi, c.from, got, c.want)
		}
	}
	// searchSmallest from a good, low and high guess, with a NaN guess
	for _, guess := range []float64{math.NaN(), 0, 3, 7, 100, -5, 1e9} {
		if got := searchSmallest(func(k float64) bool { return k >= 7 }, guess, 0, 50); got != 7 {
			t.Errorf("searchSmallest from %g = %g, want 7", guess, got)
		}
	}
	if got := searchSmallest(func(k float64) bool { return false }, 3, 0, 50); got != 50 {
		t.Errorf("searchSmallest with no answer = %g, want hi", got)
	}
	if got := searchSmallest(func(k float64) bool { return true }, 30, 4, 50); got != 4 {
		t.Errorf("searchSmallest always true = %g, want lo", got)
	}
}

func TestSlice27RankInterrupt(t *testing.T) {
	n := 0
	signrankDist(160, func() { n++ })
	if n != 10 {
		t.Errorf("signrank interrupt calls: %d, want 10", n)
	}
	n = 0
	wilcoxDist(40, 50, func() { n++ })
	if n != 5 {
		t.Errorf("wilcox interrupt calls: %d, want 5", n)
	}
}

func TestSlice27DoubleDouble(t *testing.T) {
	// error-free transformations and the operations of the rank kernels
	if s, e := twoSum(1, 1e-30); s != 1 || e != 1e-30 {
		t.Errorf("twoSum: %g %g", s, e)
	}
	if s, e := fastTwoSum(1, 1e-30); s != 1 || e != 1e-30 {
		t.Errorf("fastTwoSum: %g %g", s, e)
	}
	a := ddAdd(dd{1, 1e-20}, dd{2, -3e-20})
	if a.hi != 3 || math.Abs(a.lo+2e-20) > 1e-34 {
		t.Errorf("ddAdd: %v", a)
	}
	if n := ddNeg(dd{1, 2e-20}); n.hi != -1 || n.lo != -2e-20 {
		t.Errorf("ddNeg: %v", n)
	}
	q := ddDiv(dd{1, 0}, dd{3, 0})
	three := bMul(bInt(3), ddBig(q.hi, q.lo))
	if d, _ := bSub(three, bOne()).Float64(); math.Abs(d) > 1e-30 {
		t.Errorf("ddDiv(1, 3): %v, 3q - 1 = %g", q, d)
	}
	if m := ddMulF(dd{3, 1e-20}, 2); m.hi != 6 || math.Abs(m.lo-2e-20) > 1e-34 {
		t.Errorf("ddMulF: %v", m)
	}
}
