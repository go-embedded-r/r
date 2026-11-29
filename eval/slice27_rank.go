package eval

import "math"

// Slice 27 (M4): the exact distributions of the Wilcoxon rank sum statistic and
// of the Wilcoxon signed rank statistic, written here because go-statistics/stats
// (v0.1.1) exports neither (it has the two tests, not the distributions).
//
// Method (clean room: the definitions in ?Wilcoxon and ?SignRank, and the
// generating functions of the two statistics):
//
//   - the signed rank statistic V of n observations has the generating function
//     prod_{i=1..n} (1 + q^i) / 2^n, a polynomial of degree n(n+1)/2;
//   - the rank sum statistic W of m and n observations is the number of
//     inversions of a random arrangement of m ones and n zeros, with the
//     generating function of the Gaussian binomial [m+n choose m]_q, the product
//     over i = 1..m of (1 - q^(n+i)) / (1 - q^i).
//
// Both are symmetric about half their degree, so only the lower half of the
// coefficients is kept; multiplying by a binomial and dividing by (1 - q^i) are
// causal in the exponent, so the truncation is exact. The coefficients are
// carried in double-double (about 106 bits), so that the subtractions of the
// Gaussian binomial lose nothing visible and every probability is correctly
// rounded to within 1 ulp of the true value (the tests assert the bound against
// math/big).
//
// Resources: the memory is 4 float64 per kept coefficient, the time is the
// number of steps times the number of kept coefficients. wilcox is refused above
// rankMaxMN = m*n, signrank above rankMaxN = n (below), before any allocation.
const (
	// rankMaxMN bounds m*n of the rank sum distribution: 2^17 coefficients of
	// the lower half are 1 MiB of memory and about 0.7 s of work, and
	// C(m+n, m) stays below 2^1024 (the largest, m = n = 362, is about 2^720).
	rankMaxMN = 1 << 17
	// rankMaxN bounds n of the signed rank distribution: 2^n must be a float64.
	rankMaxN = 1000
)

// dd (stats18.go) is a double-double: hi + lo with |lo| <= ulp(hi)/2.

func twoSum(a, b float64) (s, e float64) {
	s = a + b
	bb := s - a
	e = (a - (s - bb)) + (b - bb)
	return
}

func fastTwoSum(a, b float64) (s, e float64) {
	s = a + b
	e = b - (s - a)
	return
}

func ddAdd(a, b dd) dd {
	s, e := twoSum(a.hi, b.hi)
	t, f := twoSum(a.lo, b.lo)
	e += t
	s, e = fastTwoSum(s, e)
	e += f
	s, e = fastTwoSum(s, e)
	return dd{s, e}
}

func ddNeg(a dd) dd { return dd{-a.hi, -a.lo} }

// ddDiv is a / b to about 104 bits (the long division of two double-doubles).
func ddDiv(a, b dd) dd {
	q1 := a.hi / b.hi
	r := ddAdd(a, ddNeg(ddMulF(b, q1)))
	q2 := r.hi / b.hi
	r = ddAdd(r, ddNeg(ddMulF(b, q2)))
	q3 := r.hi / b.hi
	q, e := fastTwoSum(q1, q2)
	return ddAdd(dd{q, e}, dd{q3, 0})
}

// ddMulF is a * f for a float64 f.
func ddMulF(a dd, f float64) dd {
	p := float64(f * a.hi)
	e := math.FMA(f, a.hi, -p)
	e += float64(f * a.lo)
	s, t := fastTwoSum(p, e)
	return dd{s, t}
}

// rankDist is the lower half of a symmetric distribution on 0..deg.
type rankDist struct {
	deg int
	// pmf[k] and cum[k] are P(X = k) and P(X <= k) for k = 0..half
	pmf, cum []float64
}

func (r *rankDist) half() int { return len(r.pmf) - 1 }

func (r *rankDist) Support() (float64, float64) { return 0, float64(r.deg) }

func (r *rankDist) mass(k float64) float64 {
	if k < 0 || k > float64(r.deg) || k != math.Floor(k) {
		return 0
	}
	i := int(k)
	if i > r.deg-i {
		i = r.deg - i
	}
	return r.pmf[i]
}

func (r *rankDist) PMF(k float64) float64    { return r.mass(k) }
func (r *rankDist) LogPMF(k float64) float64 { return math.Log(r.mass(k)) }

// cdf is P(X <= k) for an integer-valued k, as (value, complement-of-it): the
// side that is small is exact, the other is 1 minus it.
func (r *rankDist) CDF(k float64) float64 {
	k = math.Floor(k)
	switch {
	case k < 0:
		return 0
	case k >= float64(r.deg):
		return 1
	}
	i := int(k)
	if i <= r.half() {
		return r.cum[i]
	}
	return 1 - r.cum[r.deg-i-1]
}

func (r *rankDist) SF(k float64) float64 {
	k = math.Floor(k)
	switch {
	case k < 0:
		return 1
	case k >= float64(r.deg):
		return 0
	}
	i := int(k)
	if j := r.deg - i - 1; j <= r.half() {
		return r.cum[j]
	}
	return 1 - r.cum[i]
}

func (r *rankDist) LogCDF(k float64) float64 {
	k = math.Floor(k)
	if k >= 0 && k < float64(r.deg) {
		if i := int(k); i > r.half() {
			return math.Log1p(-r.cum[r.deg-i-1])
		}
	}
	return math.Log(r.CDF(k))
}

func (r *rankDist) LogSF(k float64) float64 {
	k = math.Floor(k)
	if k >= 0 && k < float64(r.deg) {
		if i := int(k); r.deg-i-1 > r.half() {
			return math.Log1p(-r.cum[i])
		}
	}
	return math.Log(r.SF(k))
}

// PPF is the smallest k with CDF(k) >= p, ISF the smallest with SF(k) <= q.
func (r *rankDist) PPF(p float64) float64 {
	return smallestInt(0, float64(r.deg), func(k float64) bool { return r.CDF(k) >= p })
}

func (r *rankDist) ISF(q float64) float64 {
	return smallestInt(0, float64(r.deg), func(k float64) bool { return r.SF(k) <= q })
}

// smallestInt is the smallest integer in [lo, hi] satisfying the monotone ok
// (hi if none does).
func smallestInt(lo, hi float64, ok func(float64) bool) float64 {
	a, b := lo, hi
	for a < b {
		m := math.Floor(a + (b-a)/2)
		if ok(m) {
			b = m
		} else {
			a = m + 1
		}
	}
	return a
}

// finishRank turns the double-double counts of the lower half (indices
// 0..half), whose full sum is total, into the probabilities.
func finishRank(deg int, hi, lo []float64, total dd) *rankDist {
	n := len(hi)
	r := &rankDist{deg: deg, pmf: make([]float64, n), cum: make([]float64, n)}
	var run dd
	for k := 0; k < n; k++ {
		c := dd{hi[k], lo[k]}
		run = ddAdd(run, c)
		p := ddDiv(c, total)
		r.pmf[k] = p.hi + p.lo
		q := ddDiv(run, total)
		r.cum[k] = q.hi + q.lo
	}
	return r
}

// signrankDist builds the distribution of V for n observations (1 <= n <=
// rankMaxN): the coefficients of prod (1 + q^i), divided by 2^n.
func signrankDist(n int, interrupt func()) *rankDist {
	deg := n * (n + 1) / 2
	h := deg / 2
	hi := make([]float64, h+1)
	lo := make([]float64, h+1)
	hi[0] = 1
	top := 0
	for i := 1; i <= n; i++ {
		if i&15 == 0 && interrupt != nil {
			interrupt()
		}
		top = min(h, top+i)
		for k := top; k >= i; k-- {
			s := ddAdd(dd{hi[k], lo[k]}, dd{hi[k-i], lo[k-i]})
			hi[k], lo[k] = s.hi, s.lo
		}
	}
	// the full sum is 2^n, exactly
	total := dd{math.Ldexp(1, n), 0}
	return finishRank(deg, hi, lo, total)
}

// wilcoxDist builds the distribution of W for m and n observations
// (m*n <= rankMaxMN): the Gaussian binomial coefficients divided by C(m+n, m).
func wilcoxDist(m, n int, interrupt func()) *rankDist {
	if m > n {
		m, n = n, m
	}
	deg := m * n
	h := deg / 2
	hi := make([]float64, h+1)
	lo := make([]float64, h+1)
	hi[0] = 1
	for j := 1; j <= m; j++ {
		if j&7 == 0 && interrupt != nil {
			interrupt()
		}
		a := n + j
		top := min(h, j*n)
		// multiply by 1 - q^a
		for k := top; k >= a; k-- {
			s := ddAdd(dd{hi[k], lo[k]}, dd{-hi[k-a], -lo[k-a]})
			hi[k], lo[k] = s.hi, s.lo
		}
		// divide by 1 - q^j
		for k := j; k <= top; k++ {
			s := ddAdd(dd{hi[k], lo[k]}, dd{hi[k-j], lo[k-j]})
			hi[k], lo[k] = s.hi, s.lo
		}
	}
	// the full sum of the counts is C(m+n, m): twice the lower half, the middle
	// coefficient once when the degree is even
	var sum dd
	for k := 0; k <= h; k++ {
		sum = ddAdd(sum, dd{hi[k], lo[k]})
	}
	total := ddAdd(sum, sum)
	if deg%2 == 0 {
		total = ddAdd(total, dd{-hi[h], -lo[h]})
	}
	return finishRank(deg, hi, lo, total)
}
