package eval

import (
	"math"
	"math/big"

	"github.com/go-ndarray/ndarray/random"
	ddp "github.com/go-numerics/special/dd"
)

// Slice 28 (M4): the random variate generators of R's distributions. They are
// driven by slice 24's uniform source (unifRand, normRand), consume it in the
// order the published algorithms prescribe, and so leave .Random.seed where R
// leaves it. The algorithms are the published ones the help pages cite:
//
//	exponential        Ahrens & Dieter (1972), algorithm SA
//	gamma              Ahrens & Dieter (1974) GS (shape < 1), (1982) GD (shape >= 1)
//	beta               Cheng (1978), algorithms BB and BC
//	binomial           Kachitvichyanukul & Schmeiser (1988), BINV and BTPE
//	Poisson            Ahrens & Dieter (1982), algorithm PD
//	hypergeometric     Kachitvichyanukul & Schmeiser (1985), HIN and H2PE
//
// The rest are transforms: rchisq, rt, rf, rgeom, rnbinom, rlnorm, rweibull,
// rlogis, rcauchy, and the sequential rmultinom, rsignrank and rwilcox. A
// stream is a definition, not an approximation, so state equality with the
// oracle is exact (README, slice 28).

// rgen is the generator and the context of one call.
type rgen struct {
	g      *random.MT19937
	ctx    *distCtx
	s      *Session
	call   *Lang
	normOK bool
	// taken counts the draws that left through a squeeze or a polynomial
	// shortcut: they save a logarithm and never change a value, so the only
	// way to hold them is to count them (slice28_squeeze_test.go).
	taken [3]uint64
}

const (
	takenGammaSqueeze = iota
	takenGammaPoly
	takenPoisSqueeze
)

func (r *rgen) unif() float64 { return unifRand(r.g) }

// norm draws a standard normal; like rnorm it refuses a normal.kind other
// than Inversion, when the first deviate is wanted.
func (r *rgen) norm() float64 {
	if !r.normOK && r.s != nil {
		if nk, _ := r.s.rngKinds(); nk != 4 {
			r.s.errorf(r.call, "normal.kind '%s' is not implemented: only Inversion is available", rngNormalNames[nk])
		}
		r.normOK = true
	}
	return normRand(r.g)
}

// expQ[k] is the sum of ln(2)^i / i! for i = 1..k+1 (Ahrens & Dieter 1972).
var expQ = func() (q [16]float64) {
	const prec = 256
	ln2 := new(big.Float).SetPrec(prec)
	// ln 2 = sum 1/(k 2^k)
	for k := 1; k < 300; k++ {
		t := new(big.Float).SetPrec(prec).SetInt(new(big.Int).Lsh(big.NewInt(int64(k)), uint(k)))
		ln2.Add(ln2, new(big.Float).SetPrec(prec).Quo(big.NewFloat(1).SetPrec(prec), t))
	}
	term := new(big.Float).SetPrec(prec).SetInt64(1)
	sum := new(big.Float).SetPrec(prec)
	for i := 1; i <= 16; i++ {
		term.Mul(term, ln2)
		term.Quo(term, new(big.Float).SetPrec(prec).SetInt64(int64(i)))
		sum.Add(sum, term)
		q[i-1], _ = sum.Float64()
	}
	return q
}()

// expRand is a standard exponential deviate (algorithm SA).
func (r *rgen) expRand() float64 {
	a := 0.0
	u := r.unif()
	for u <= 0 || u >= 1 {
		u = r.unif()
	}
	for {
		u += u
		if u > 1 {
			break
		}
		a += expQ[0]
	}
	u--
	if u <= expQ[0] {
		return a + u
	}
	i := 0
	umin := r.unif()
	for {
		ustar := r.unif()
		if umin > ustar {
			umin = ustar
		}
		i++
		if u <= expQ[i] {
			break
		}
	}
	return a + umin*expQ[0]
}

func (r *rgen) rexp(scale float64) float64 {
	if math.IsInf(scale, 0) || math.IsNaN(scale) || scale <= 0 {
		if scale == 0 {
			return 0
		}
		return math.NaN()
	}
	return scale * r.expRand()
}

const (
	gq1 = 0.04166669
	gq2 = 0.02083148
	gq3 = 0.00801191
	gq4 = 0.00144121
	gq5 = -7.388e-5
	gq6 = 2.4511e-4
	gq7 = 2.424e-4
	ga1 = 0.3333333
	ga2 = -0.250003
	ga3 = 0.2000062
	ga4 = -0.1662921
	ga5 = 0.1423657
	ga6 = -0.1367177
	ga7 = 0.1233795
)

func (r *rgen) rgamma(a, scale float64) float64 {
	const sqrt32 = 5.656854
	const expM1 = 0.36787944117144233
	if math.IsNaN(a) || math.IsNaN(scale) {
		return math.NaN()
	}
	if a <= 0 || scale <= 0 {
		if scale == 0 || a == 0 {
			return 0
		}
		return math.NaN()
	}
	if math.IsInf(a, 0) || math.IsInf(scale, 0) {
		return math.Inf(1)
	}
	if a < 1 {
		e := 1.0 + expM1*a
		var x float64
		for {
			p := e * r.unif()
			if p >= 1.0 {
				x = -math.Log((e - p) / a)
				if r.expRand() >= (1.0-a)*math.Log(x) {
					break
				}
			} else {
				x = math.Exp(math.Log(p) / a)
				if r.expRand() >= x {
					break
				}
			}
		}
		return scale * x
	}
	s2 := a - 0.5
	s := math.Sqrt(s2)
	d := sqrt32 - s*12
	t := r.norm()
	x := s + 0.5*t
	ret := x * x
	if t >= 0 {
		return scale * ret
	}
	u := r.unif()
	if d*u <= t*t*t {
		r.taken[takenGammaSqueeze]++
		return scale * ret
	}
	rr := 1 / a
	q0 := ((((((gq7*rr+gq6)*rr+gq5)*rr+gq4)*rr+gq3)*rr+gq2)*rr + gq1) * rr
	var b, si, c float64
	switch {
	case a <= 3.686:
		b = 0.463 + s + 0.178*s2
		si = 1.235
		c = 0.195/s - 0.079 + 0.16*s
	case a <= 13.022:
		b = 1.654 + 0.0076*s2
		si = 1.68/s + 0.275
		c = 0.062/s + 0.024
	default:
		b = 1.77
		si = 0.75
		c = 0.1515 / s
	}
	quot := func(t float64) float64 {
		v := t / (s + s)
		if math.Abs(v) <= 0.25 {
			r.taken[takenGammaPoly]++
			return q0 + 0.5*t*t*((((((ga7*v+ga6)*v+ga5)*v+ga4)*v+ga3)*v+ga2)*v+ga1)*v
		}
		return q0 - s*t + 0.25*t*t + (s2+s2)*math.Log(1.0+v)
	}
	if x > 0 {
		if math.Log(1.0-u) <= quot(t) {
			return scale * ret
		}
	}
	for {
		e := r.expRand()
		u = r.unif()
		u = u + u - 1.0
		if u < 0 {
			t = b - si*e
		} else {
			t = b + si*e
		}
		if t >= -0.71874483771719 {
			q := quot(t)
			if q > 0 {
				w := math.Expm1(q)
				if c*math.Abs(u) <= w*math.Exp(e-0.5*t*t) {
					break
				}
			}
		}
	}
	x = s + 0.5*t
	return scale * x * x
}

func (r *rgen) rchisq(df float64) float64 {
	if math.IsInf(df, 0) || math.IsNaN(df) || df < 0 {
		return math.NaN()
	}
	return r.rgamma(df/2, 2)
}

func (r *rgen) rt(df float64) float64 {
	if math.IsNaN(df) || df <= 0 {
		return math.NaN()
	}
	if math.IsInf(df, 0) {
		return r.norm()
	}
	num := r.norm()
	return num / math.Sqrt(r.rchisq(df)/df)
}

func (r *rgen) rf(n1, n2 float64) float64 {
	if math.IsNaN(n1) || math.IsNaN(n2) || n1 <= 0 || n2 <= 0 {
		return math.NaN()
	}
	x, y := 1.0, 1.0
	if !math.IsInf(n1, 0) {
		x = r.rchisq(n1) / n1
	}
	if !math.IsInf(n2, 0) {
		y = r.rchisq(n2) / n2
	}
	return x / y
}

func (r *rgen) rcauchy(loc, scale float64) float64 {
	if math.IsNaN(loc) || math.IsInf(scale, 0) || math.IsNaN(scale) || scale < 0 {
		return math.NaN()
	}
	if scale == 0 || math.IsInf(loc, 0) {
		return loc
	}
	return loc + scale*math.Tan(math.Pi*r.unif())
}

func (r *rgen) rlogis(loc, scale float64) float64 {
	if math.IsNaN(loc) || math.IsInf(scale, 0) || math.IsNaN(scale) {
		return math.NaN()
	}
	if scale == 0 || math.IsInf(loc, 0) {
		return loc
	}
	u := r.unif()
	return loc + scale*math.Log(u/(1-u))
}

func (r *rgen) rnorm(mu, sigma float64) float64 {
	if math.IsNaN(mu) || math.IsInf(sigma, 0) || math.IsNaN(sigma) || sigma < 0 {
		return math.NaN()
	}
	if sigma == 0 || math.IsInf(mu, 0) {
		return mu
	}
	return mu + sigma*r.norm()
}

func (r *rgen) rlnorm(ml, sl float64) float64 {
	return math.Exp(r.rnorm(ml, sl))
}

func (r *rgen) rweibull(shape, scale float64) float64 {
	if math.IsInf(shape, 0) || math.IsInf(scale, 0) || math.IsNaN(shape) || math.IsNaN(scale) || shape <= 0 || scale <= 0 {
		if scale == 0 {
			return 0
		}
		return math.NaN()
	}
	return weibullInv(r.unif(), shape, scale)
}

// weibullInv is scale * (-ln u)^(1/shape) by inversion, carried in
// double-double: a small shape multiplies the error of the logarithm by
// 1/shape, which float64 steps cannot absorb. The exponent
// ln(-ln u)/shape is good to about 2^-70 absolute, so the result is within a
// fraction of an ulp except where the exponent is huge.
func weibullInv(u, shape, scale float64) float64 {
	// u is in (0, 1): ln u < 0, as a double-double. An exponent beyond the
	// range of a double makes Exp answer 0 or +Inf, which is the true result.
	nl := ddp.Neg(ddp.Log(u))
	// ln(Hi + Lo) = ln Hi + Lo/Hi to second order.
	ln := ddp.AddF(ddp.Log(nl.Hi), nl.Lo/nl.Hi)
	e := ddp.Add(ddp.DivF(ln, shape), ddp.Log(scale))
	return ddp.Exp(e)
}

func (r *rgen) rgeom(p float64) float64 {
	if math.IsInf(p, 0) || math.IsNaN(p) || p <= 0 || p > 1 {
		return math.NaN()
	}
	return r.rpois(r.expRand() * ((1 - p) / p))
}

func (r *rgen) rnbinom(size, prob float64) float64 {
	if math.IsInf(prob, 0) || math.IsNaN(prob) || math.IsNaN(size) || size <= 0 || prob <= 0 || prob > 1 {
		return math.NaN()
	}
	if math.IsInf(size, 0) {
		size = math.MaxFloat64 / 2
	}
	// prob == 1 gives a gamma of scale 0, which is 0 and draws nothing.
	return r.rpois(r.rgamma(size, (1-prob)/prob))
}

func (r *rgen) rnbinomMu(size, mu float64) float64 {
	if math.IsInf(mu, 0) || math.IsNaN(mu) || math.IsNaN(size) || size <= 0 || mu < 0 {
		return math.NaN()
	}
	if math.IsInf(size, 0) {
		size = math.MaxFloat64 / 2
	}
	// mu == 0 gives a gamma of scale 0, which is 0 and draws nothing.
	return r.rpois(r.rgamma(size, mu/size))
}

// Cheng's algorithms BB and BC.
func (r *rgen) rbeta(aa, bb float64) float64 {
	const expmax = 1024 * math.Ln2
	if math.IsNaN(aa) || math.IsNaN(bb) || aa < 0 || bb < 0 {
		return math.NaN()
	}
	inf := func(x float64) bool { return math.IsInf(x, 0) }
	if inf(aa) && inf(bb) {
		return 0.5
	}
	if aa == 0 && bb == 0 {
		if r.unif() < 0.5 {
			return 0
		}
		return 1
	}
	if inf(aa) || bb == 0 {
		return 1
	}
	if inf(bb) || aa == 0 {
		return 0
	}
	a, b := math.Min(aa, bb), math.Max(aa, bb)
	alpha := a + b
	var v, w float64
	vw := func(u1, beta, A float64) {
		v = beta * math.Log(u1/(1.0-u1))
		if v <= expmax {
			w = A * math.Exp(v)
			if math.IsInf(w, 0) {
				w = math.MaxFloat64
			}
		} else {
			w = math.MaxFloat64
		}
	}
	if a <= 1 {
		beta := 1.0 / a
		delta := 1.0 + b - a
		k1 := delta * (0.0138889 + 0.0416667*a) / (b*beta - 0.777778)
		k2 := 0.25 + (0.5+0.25/delta)*a
		for {
			u1 := r.unif()
			u2 := r.unif()
			var z float64
			if u1 < 0.5 {
				y := u1 * u2
				z = u1 * y
				if 0.25*u2+z-y >= k1 {
					continue
				}
			} else {
				z = u1 * u1 * u2
				if z <= 0.25 {
					vw(u1, beta, b)
					break
				}
				if z >= k2 {
					continue
				}
			}
			vw(u1, beta, b)
			if alpha*(math.Log(alpha/(a+w))+v)-1.3862944 >= math.Log(z) {
				break
			}
		}
		if aa == a {
			return a / (a + w)
		}
		return w / (a + w)
	}
	beta := math.Sqrt((alpha - 2.0) / (2.0*a*b - alpha))
	gamma := a + 1.0/beta
	for {
		u1 := r.unif()
		u2 := r.unif()
		vw(u1, beta, a)
		z := u1 * u1 * u2
		rr := gamma*v - 1.3862944
		s := a + rr - w
		if s+2.609438 >= 5.0*z {
			break
		}
		t := math.Log(z)
		if s > t {
			break
		}
		if !(rr+alpha*math.Log(alpha/(b+w)) < t) {
			break
		}
	}
	if aa != a {
		return b / (b + w)
	}
	return w / (b + w)
}

var poisFact = [10]float64{1, 1, 2, 6, 24, 120, 720, 5040, 40320, 362880}

const m1Sqrt2Pi = 0.398942280401432677939946059934

// rpois: table inversion below 10, algorithm PD from 10 on.
func (r *rgen) rpois(mu float64) float64 {
	const (
		a0 = -0.5
		a1 = 0.3333333
		a2 = -0.2500068
		a3 = 0.2000118
		a4 = -0.1661269
		a5 = 0.1421878
		a6 = -0.1384794
		a7 = 0.1250060
	)
	if math.IsInf(mu, 0) || math.IsNaN(mu) || mu < 0 {
		return math.NaN()
	}
	if mu <= 0 {
		return 0
	}
	if mu < 10 {
		// R keeps the cumulative table across calls and starts the lookup at
		// min(l, m) for a large u: the same first k with u <= P(k), so the
		// table is rebuilt for each draw here, with the same recurrence.
		p0 := math.Exp(-mu)
		for {
			u := r.unif()
			if u <= p0 {
				return 0
			}
			p, q := p0, p0
			for k := 1; k <= 35; k++ {
				p *= mu / float64(k)
				q += p
				if u <= q {
					return float64(k)
				}
			}
		}
	}
	s := math.Sqrt(mu)
	d := 6 * mu * mu
	bigL := math.Floor(mu - 1.1484)
	var pois, fk, difmuk, u float64
	g := mu + s*r.norm()
	if g >= 0 {
		pois = math.Floor(g)
		if pois >= bigL {
			return pois
		}
		fk = pois
		difmuk = mu - fk
		u = r.unif()
		if d*u >= difmuk*difmuk*difmuk {
			r.taken[takenPoisSqueeze]++
			return pois
		}
	}
	omega := m1Sqrt2Pi / s
	b1 := 1 / (24 * mu)
	b2 := 0.3 * b1 * b1
	c3 := (1.0 / 7.0) * b1 * b2
	c2 := b2 - 15*c3
	c1 := b1 - 6*b2 + 45*c3
	c0 := 1 - b1 + 3*b2 - 15*c3
	c := 0.1069 / mu
	var kflag int
	var e, t float64
	stepF := func() bool {
		var px, py float64
		if pois < 10 {
			px = -mu
			py = math.Pow(mu, pois) / poisFact[int(pois)]
		} else {
			del := 0.083333333333 / fk
			del = del - 4.8*del*del*del
			v := difmuk / fk
			if math.Abs(v) <= 0.25 {
				px = fk*v*v*(((((((a7*v+a6)*v+a5)*v+a4)*v+a3)*v+a2)*v+a1)*v+a0) - del
			} else {
				px = fk*math.Log(1+v) - difmuk - del
			}
			py = m1Sqrt2Pi / math.Sqrt(fk)
		}
		x := (0.5 - difmuk) / s
		x *= x
		fx := -0.5 * x
		fy := omega * (((c3*x+c2)*x+c1)*x + c0)
		if kflag > 0 {
			return c*math.Abs(u) <= py*math.Exp(px+e)-fy*math.Exp(fx+e)
		}
		return fy-u*fy <= py*math.Exp(px-fx)
	}
	if g >= 0 {
		kflag = 0
		if stepF() {
			return pois
		}
	}
	for {
		e = r.expRand()
		u = 2*r.unif() - 1
		t = 1.8 + math.Copysign(e, u)
		if t > -0.6744 {
			pois = math.Floor(mu + s*t)
			fk = pois
			difmuk = mu - fk
			kflag = 1
			if stepF() {
				return pois
			}
		}
	}
}
