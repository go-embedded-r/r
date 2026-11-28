package eval

import "math"

// Slice 27 (M4): the distribution of the studentized range, ptukey and qtukey.
// go-statistics/stats (v0.1.1) has no such distribution, so it is computed here
// from its definition (?Tukey; Copenhaver and Holland 1988, the same integral):
// with k means (nmeans), nu degrees of freedom (df) and m ranges (nranges),
//
//	P(Q <= q) = Int_0^inf f_nu(s) W(q s)^m ds,
//	W(w)      = k Int phi(z) [Phi(z) - Phi(z - w)]^(k-1) dz,
//
// where s = sqrt(chi^2_nu / nu) has the density
// f_nu(s) = 2 (nu/2)^(nu/2) / Gamma(nu/2) s^(nu-1) exp(-nu s^2 / 2), and for an
// infinite df the answer is W(q)^m. Both integrals are composite Gauss-Legendre
// (16 points per panel) over ranges that hold all but 1e-17 of the mass.
//
// Bound (README), measured in slice27_tukey_test.go against closed forms (two
// means: a normal or Student t, 320-bit oracle): absolute error 5.2e-15 for
// nu in 2..Inf and q in 0.1..6, asserted below 1e-11. For k > 2 there is no
// closed form, the same quadrature applies and the round trip qtukey/ptukey
// is asserted to 1e-10; the upper tail is 1 - P, so its relative error grows
// as it shrinks (the same absolute error). The quantile solves
// P(q) = p to a relative 1e-12 in q, where R's secant iteration stops at 1e-4:
// the two agree to about four digits.

// glNodes and glWeights are the 16-point Gauss-Legendre rule on [-1, 1].
var glNodes, glWeights = gaussLegendre(16)

// gaussLegendre computes the n-point rule by Newton's method on the Legendre
// polynomial.
func gaussLegendre(n int) (x, w []float64) {
	x = make([]float64, n)
	w = make([]float64, n)
	for i := 0; i < (n+1)/2; i++ {
		z := math.Cos(math.Pi * (float64(i) + 0.75) / (float64(n) + 0.5))
		var pp float64
		for it := 0; it < 100; it++ {
			p1, p2 := 1.0, 0.0
			for j := 0; j < n; j++ {
				p3 := p2
				p2 = p1
				p1 = (float64(2*j+1)*z*p2 - float64(j)*p3) / float64(j+1)
			}
			pp = float64(n) * (z*p1 - p2) / (z*z - 1)
			dz := p1 / pp
			z -= dz
			if math.Abs(dz) < 1e-16 {
				break
			}
		}
		x[i], x[n-1-i] = -z, z
		w[i] = 2 / ((1 - z*z) * pp * pp)
		w[n-1-i] = w[i]
	}
	return
}

// gl integrates f over [a, b] with panels panels of the 16-point rule.
func gl(f func(float64) float64, a, b float64, panels int) float64 {
	h := (b - a) / float64(panels)
	sum := 0.0
	for p := 0; p < panels; p++ {
		lo := a + float64(p)*h
		mid, half := lo+h/2, h/2
		s := 0.0
		for i, xi := range glNodes {
			s += glWeights[i] * f(mid+half*xi)
		}
		sum += s * half
	}
	return sum
}

func stdNormCDF(z float64) float64 { return 0.5 * math.Erfc(-z/math.Sqrt2) }

// tukeyW is the distribution function of the range of k standard normals at w.
func tukeyW(w float64, k float64) float64 {
	if w <= 0 {
		return 0
	}
	// the integrand is concentrated where Phi(z) is not tiny and phi(z) is not
	// negligible: z from -9 to 9 + w covers it (phi(-9) = 1e-18, and the bracket
	// is at most 1 and decays once z - w is above 9)
	hi := 9.0
	lo := -9.0
	panels := 18
	f := func(z float64) float64 {
		// d is >= 0 for w > 0, and log 0 = -Inf makes the term 0
		d := stdNormCDF(z) - stdNormCDF(z-w)
		return math.Exp(-0.5*z*z - 0.5*math.Log(2*math.Pi) + (k-1)*math.Log(d))
	}
	return math.Min(1, k*gl(f, lo, hi, panels))
}

// tukeyP is P(Q <= q) for k means, nu degrees of freedom (nu = Inf allowed),
// m ranges.
func tukeyP(q, k, nu, m float64) float64 {
	if math.IsInf(q, 1) {
		return 1
	}
	if nu > 25000 {
		// R's convention (observed: ptukey(3, 3, 25001) equals the answer for an
		// infinite df, 25000 does not): the error of it is about 1/nu
		return math.Pow(tukeyW(q, k), m)
	}
	// the density of s, in logs: log f = log 2 + (nu/2) log(nu/2) - lgamma(nu/2)
	// + (nu-1) log s - nu s^2 / 2
	lg, _ := math.Lgamma(nu / 2)
	c := math.Ln2 + nu/2*math.Log(nu/2) - lg
	sd := math.Sqrt(2 * nu)
	cLo := math.Max(0, nu-10*sd)
	cHi := nu + 10*sd + 60
	sLo, sHi := math.Sqrt(cLo/nu), math.Sqrt(cHi/nu)
	panels := 24
	if nu >= 50 {
		panels = 10
	}
	g := func(s float64) float64 {
		lf := c + (nu-1)*math.Log(s) - nu*s*s/2
		return math.Exp(lf) * math.Pow(tukeyW(q*s, k), m)
	}
	return math.Min(1, gl(g, sLo, sHi, panels))
}

// tukeyQ solves tukeyP(q) = p for 0 < p < 1.
func tukeyQ(p, k, nu, m float64) float64 {
	return solveMono(func(q float64) float64 { return tukeyP(q, k, nu, m) }, p)
}

// solveMono solves P(q) = p for an increasing P from 0 to at most 1 (Inf when
// P stays below p up to 1e6).
func solveMono(P func(float64) float64, p float64) float64 {
	tukeyP := func(q, _, _, _ float64) float64 { return P(q) }
	const k, nu, m = 0.0, 0.0, 0.0
	lo, hi := 0.0, 4.0
	for i := 0; i < 18 && tukeyP(hi, k, nu, m) < p; i++ {
		lo, hi = hi, hi*2
	}
	if tukeyP(hi, k, nu, m) < p {
		return math.Inf(1)
	}
	// bisection with a secant step (Illinois) on the monotone P
	flo, fhi := tukeyP(lo, k, nu, m)-p, tukeyP(hi, k, nu, m)-p
	for it := 0; it < 100 && hi-lo > 1e-13*hi; it++ {
		var x float64
		if it%3 == 2 || fhi == flo {
			x = (lo + hi) / 2
		} else {
			x = hi - fhi*(hi-lo)/(fhi-flo)
			if !(x > lo && x < hi) {
				x = (lo + hi) / 2
			}
		}
		fx := tukeyP(x, k, nu, m) - p
		if fx == 0 {
			return x
		}
		if fx < 0 {
			lo, flo = x, fx
		} else {
			hi, fhi = x, fx
		}
	}
	return (lo + hi) / 2
}

func valTukey(ctx *distCtx, kind distKind, x float64, row []float64, lower, logp bool) float64 {
	k, nu, m := row[0], row[1], row[2]
	if math.IsNaN(k) || math.IsNaN(nu) || math.IsNaN(m) || k < 2 || nu < 2 || m < 1 || math.IsInf(k, 0) {
		return math.NaN()
	}
	if k > 1e4 {
		ctx.failf("nmeans = %s exceeds the limit 10000 of this build", cG(k))
		return math.NaN()
	}
	if kind == kindQ && math.IsInf(m, 1) {
		ctx.warnf("convergence failed in 'qtukey'")
		return math.NaN()
	}
	if ctx != nil && ctx.interrupt != nil {
		ctx.interrupt()
	}
	if kind == kindP {
		p := tukeyP(x, k, nu, m)
		switch {
		case lower && !logp:
			return p
		case lower:
			return math.Log(p)
		case !logp:
			return 0.5 + (0.5 - p)
		}
		return math.Log1p(-p)
	}
	if !validProb(x, logp) {
		return math.NaN()
	}
	var p float64
	switch {
	case lower && !logp:
		p = x
	case lower:
		p = math.Exp(x)
	case !logp:
		p = 0.5 + (0.5 - x)
	default:
		p = -math.Expm1(x)
	}
	switch {
	case p <= 0:
		return 0
	case p >= 1:
		return math.Inf(1)
	}
	return tukeyQ(p, k, nu, m)
}

func init() {
	f := &family{name: "tukey", ncp: -1, val: valTukey,
		params: []famParam{{"nmeans", 0, true}, {"df", 0, true}, {"nranges", 1, false}}}
	regDist("ptukey", f, kindP)
	regDist("qtukey", f, kindQ)
}
