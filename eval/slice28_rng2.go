package eval

import (
	"math"
	"math/big"
)

const intMaxF = float64(math.MaxInt32)

// rwilcoxMaxN bounds m + n of rwilcox, whose generator keeps one integer per
// value (R allocates the same vector).
const rwilcoxMaxN = 1 << 26

// tick lets the time limit and the context stop a long loop of one draw: a
// single rsignrank(2^31) is 2^31 uniforms.
func (r *rgen) tick(i int) {
	if i&0xffff == 0 && r.ctx != nil && r.ctx.interrupt != nil {
		r.ctx.interrupt()
	}
}

// rbinom: inversion when n*min(p, 1-p) < 30, algorithm BTPE of
// Kachitvichyanukul & Schmeiser (1988) beyond; from INT_MAX on, the quantile
// of a uniform draw.
func (r *rgen) rbinom(nin, pp float64) float64 {
	if math.IsInf(nin, 0) || math.IsNaN(nin) {
		return math.NaN()
	}
	rn := math.Round(nin)
	if rn != nin {
		return math.NaN()
	}
	if math.IsInf(pp, 0) || math.IsNaN(pp) || rn < 0 || pp < 0 || pp > 1 {
		return math.NaN()
	}
	if rn == 0 || pp == 0 {
		return 0
	}
	if pp == 1 {
		return rn
	}
	if rn >= intMaxF {
		return valBinom(nil, kindQ, r.unif(), []float64{rn, pp}, false, false)
	}
	n := int(rn)
	p := math.Min(pp, 1-pp)
	q := 1 - p
	np := float64(n) * p
	rr := p / q
	g := rr * float64(n+1)
	var ix int
	if np < 30.0 {
		qn := math.Pow(q, float64(n))
	outer:
		for {
			ix = 0
			f := qn
			u := r.unif()
			for {
				if u < f {
					break outer
				}
				if ix > 110 {
					break
				}
				u -= f
				ix++
				f *= g/float64(ix) - rr
			}
		}
	} else {
		ffm := np + p
		m := int(ffm)
		npq := np * q
		p1 := float64(int(2.195*math.Sqrt(npq)-4.6*q)) + 0.5
		xm := float64(m) + 0.5
		xl := xm - p1
		xr := xm + p1
		c := 0.134 + 20.5/(15.3+float64(m))
		al := (ffm - xl) / (ffm - xl*p)
		xll := al * (1.0 + 0.5*al)
		al = (xr - ffm) / (xr * q)
		xlr := al * (1.0 + 0.5*al)
		p2 := p1 * (1.0 + c + c)
		p3 := p2 + c/xll
		p4 := p3 + c/xlr
		for {
			u := r.unif() * p4
			v := r.unif()
			if u <= p1 {
				ix = int(xm - p1*v + u)
				break
			}
			if u <= p2 {
				x := xl + (u-p1)/c
				v = v*c + 1.0 - math.Abs(xm-x)/p1
				if v > 1.0 || v <= 0 {
					continue
				}
				ix = int(x)
			} else if u > p3 {
				ix = int(xr - math.Log(v)/xlr)
				if ix > n {
					continue
				}
				v = v * (u - p3) * xlr
			} else {
				ix = int(xl + math.Log(v)/xll)
				if ix < 0 {
					continue
				}
				v = v * (u - p2) * xll
			}
			k := ix - m
			if k < 0 {
				k = -k
			}
			if k <= 20 || float64(k) >= npq/2-1 {
				f := 1.0
				if m < ix {
					for i := m + 1; i <= ix; i++ {
						f *= g/float64(i) - rr
					}
				} else if m > ix {
					for i := ix + 1; i <= m; i++ {
						f /= g/float64(i) - rr
					}
				}
				if v <= f {
					break
				}
			} else {
				fk := float64(k)
				amaxp := (fk / npq) * ((fk*(fk/3.0+0.625)+0.1666666666666)/npq + 0.5)
				ynorm := -fk * fk / (2.0 * npq)
				alv := math.Log(v)
				if alv < ynorm-amaxp {
					break
				}
				if alv <= ynorm+amaxp {
					x1 := float64(ix + 1)
					f1 := ffm + 1.0
					z := float64(n) + 1.0 - ffm
					w := float64(n-ix) + 1.0
					z2, x2, f2, w2 := z*z, x1*x1, f1*f1, w*w
					st := func(a, a2 float64) float64 {
						return (13860.0 - (462.0-(132.0-(99.0-140.0/a2)/a2)/a2)/a2) / a / 166320.0
					}
					if alv <= xm*math.Log(f1/x1)+(float64(n-m)+0.5)*math.Log(z/w)+float64(ix-m)*math.Log(w*p/(x1*q))+st(f1, f2)+st(z, z2)+st(x1, x2)+st(w, w2) {
						break
					}
				}
			}
		}
	}
	if pp > 0.5 {
		ix = n - ix
	}
	return float64(ix)
}

var afcTab = [8]float64{0, 0, 0.69314718055994530941723212145817, 1.79175946922805500081247735838070, 3.17805383034794561964694160129705, 4.78749174278204599424770093452324, 6.57925121201010099506017829290394, 8.52516136106541430016553103634712}

// afc is the log factorial of the hypergeometric generator.
func afc(i int) float64 {
	if i <= 7 {
		return afcTab[i]
	}
	di := float64(i)
	return (di+0.5)*math.Log(di) - di + 0.918938533204672741780329736406 + (0.0833333333333333-0.00277777777777778/di/di)/di
}

// rhyper: HIN (inversion) and H2PE of Kachitvichyanukul & Schmeiser (1985).
func (r *rgen) rhyper(nn1in, nn2in, kkin float64) float64 {
	if math.IsInf(nn1in, 0) || math.IsInf(nn2in, 0) || math.IsInf(kkin, 0) || math.IsNaN(nn1in) || math.IsNaN(nn2in) || math.IsNaN(kkin) {
		return math.NaN()
	}
	nn1f, nn2f, kkf := math.Round(nn1in), math.Round(nn2in), math.Round(kkin)
	if nn1f < 0 || nn2f < 0 || kkf < 0 || kkf > nn1f+nn2f {
		return math.NaN()
	}
	if nn1f >= intMaxF || nn2f >= intMaxF || kkf >= intMaxF {
		return valHyper(r.ctx, kindQ, r.unif(), []float64{nn1f, nn2f, kkf}, false, false)
	}
	nn1, nn2, kk := int(nn1f), int(nn2f), int(kkf)
	tn := float64(nn1) + float64(nn2)
	var n1, n2 int
	if nn1 <= nn2 {
		n1, n2 = nn1, nn2
	} else {
		n1, n2 = nn2, nn1
	}
	var k int
	if float64(kk)+float64(kk) >= tn {
		k = int(tn - float64(kk))
	} else {
		k = kk
	}
	fn1, fn2, fk := float64(n1), float64(n2), float64(k)
	m := int((fk + 1.0) * (fn1 + 1.0) / (tn + 2.0))
	minjx := k - n2
	if minjx < 0 {
		minjx = 0
	}
	maxjx := n1
	if k < maxjx {
		maxjx = k
	}
	var ix int
	switch {
	case minjx == maxjx:
		ix = maxjx
	case m-minjx < 10:
		const scale = 1e25
		const con = 57.5646273248511421
		var lw float64
		if k < n2 {
			lw = afc(n2) + afc(n1+n2-k) - afc(n2-k) - afc(n1+n2)
		} else {
			lw = afc(n1) + afc(k) - afc(k-n2) - afc(n1+n2)
		}
		w := math.Exp(lw + con)
	l10:
		for {
			ix = minjx
			u := r.unif() * scale
			p := w
			for u > p {
				u -= p
				p *= (fn1 - float64(ix)) * float64(k-ix)
				ix++
				p = p / float64(ix) / float64(n2-k+ix)
				if ix > maxjx {
					continue l10
				}
			}
			break
		}
	default:
		fm := float64(m)
		s := math.Sqrt((tn - fk) * fk * fn1 * fn2 / (tn - 1) / tn / tn)
		d := float64(int(1.5*s)) + .5
		xl := fm - d + .5
		xr := fm + d + .5
		a := afc(m) + afc(n1-m) + afc(k-m) + afc(n2-k+m)
		kl := math.Exp(a - afc(int(xl)) - afc(int(fn1-xl)) - afc(int(fk-xl)) - afc(int(fn2-fk+xl)))
		kr := math.Exp(a - afc(int(xr-1)) - afc(int(fn1-xr+1)) - afc(int(fk-xr+1)) - afc(int(fn2-fk+xr-1)))
		lamdl := -math.Log(xl * (fn2 - fk + xl) / (fn1 - xl + 1) / (fk - xl + 1))
		lamdr := -math.Log((fn1 - xr + 1) * (fk - xr + 1) / xr / (fn2 - fk + xr))
		p1 := d + d
		p2 := p1 + kl/lamdl
		p3 := p2 + kr/lamdr
		for {
			u := r.unif() * p3
			v := r.unif()
			switch {
			case u < p1:
				ix = int(xl + u)
			case u <= p2:
				ix = int(xl + math.Log(v)/lamdl)
				if ix < minjx {
					continue
				}
				v = v * (u - p1) * lamdl
			default:
				ix = int(xr - math.Log(v)/lamdr)
				if ix > maxjx {
					continue
				}
				v = v * (u - p2) * lamdr
			}
			reject := true
			if m < 100 || ix <= 50 {
				f := 1.0
				if m < ix {
					for i := m + 1; i <= ix; i++ {
						f = f * float64(n1-i+1) * float64(k-i+1) / float64(n2-k+i) / float64(i)
					}
				} else if m > ix {
					for i := ix + 1; i <= m; i++ {
						f = f * float64(i) * float64(n2-k+i) / float64(n1-i+1) / float64(k-i+1)
					}
				}
				if v <= f {
					reject = false
				}
			} else {
				const deltal, deltau = 0.0078, 0.0034
				y := float64(ix)
				y1 := y + 1.0
				ym := y - fm
				yn := fn1 - y + 1.0
				yk := fk - y + 1.0
				nk := fn2 - fk + y1
				rr := -ym / y1
				ss := ym / yn
				t := ym / yk
				e := -ym / nk
				g := yn*yk/(y1*nk) - 1.0
				dg := 1.0
				if g < 0 {
					dg = 1.0 + g
				}
				gu := g * (1.0 + g*(-0.5+g/3.0))
				gl := gu - .25*(g*g*g*g)/dg
				xm := fm + 0.5
				xn := fn1 - fm + 0.5
				xk := fk - fm + 0.5
				nm := fn2 - fk + xm
				ser := func(x float64) float64 { return 1. + x*(-0.5+x/3.0) }
				ub := y*gu - fm*gl + deltau + xm*rr*ser(rr) + xn*ss*ser(ss) + xk*t*ser(t) + nm*e*ser(e)
				alv := math.Log(v)
				if alv > ub {
					reject = true
				} else {
					q4 := func(w, x float64) float64 {
						d := x * (w * w * w * w)
						if w < 0 {
							d /= 1.0 + w
						}
						return d
					}
					dr, ds, dt, de := q4(rr, xm), q4(ss, xn), q4(t, xk), q4(e, nm)
					if alv < ub-0.25*(dr+ds+dt+de)+(y+fm)*(gl-gu)-deltal {
						reject = false
					} else {
						reject = !(alv <= (afc(m) + afc(n1-m) + afc(k-m) + afc(n2-k+m) - afc(ix) - afc(n1-ix) - afc(k-ix) - afc(n2-k+ix)))
					}
				}
			}
			if !reject {
				break
			}
		}
	}
	if float64(kk)+float64(kk) >= tn {
		if nn1 > nn2 {
			ix = kk - nn2 + ix
		} else {
			ix = nn1 - ix
		}
	} else if nn1 > nn2 {
		ix = kk - ix
	}
	return float64(ix)
}

func (r *rgen) rsignrank(nin float64) float64 {
	if math.IsNaN(nin) {
		return nin
	}
	n := math.Round(nin)
	if n < 0 {
		return math.NaN()
	}
	k := int(n)
	sum := 0.0
	for i := 0; i < k; i++ {
		r.tick(i)
		sum += float64(i+1) * math.Floor(r.unif()+0.5)
	}
	return sum
}

func (r *rgen) rwilcox(m, n float64) float64 {
	if math.IsNaN(m) || math.IsNaN(n) {
		return m + n
	}
	m, n = math.Round(m), math.Round(n)
	if m < 0 || n < 0 {
		return math.NaN()
	}
	if m == 0 || n == 0 {
		return 0
	}
	if m+n > rwilcoxMaxN {
		r.ctx.failf("cannot allocate vector of length %.0f: rwilcox draws without replacement from m + n values, at most %d in this build", m+n, rwilcoxMaxN)
		return math.NaN()
	}
	k := int(m + n)
	x := make([]int, k)
	for i := range x {
		x[i] = i
	}
	sum := 0.0
	for i := 0; i < int(n); i++ {
		r.tick(i)
		j := int(unifIndex(r.g, float64(k), false))
		sum += float64(x[j])
		k--
		x[j] = x[k]
	}
	return sum - n*(n-1)/2
}

// rmultinom draws one column: sequential binomials on the normalised
// probabilities.
func (r *rgen) rmultinom(size int, prob []float64, out []int32) {
	k := len(prob)
	for i := range out {
		out[i] = 0
	}
	// R keeps the running total in a long double (x86-64: a 64-bit mantissa)
	ptot := new(big.Float).SetPrec(64)
	for _, p := range prob {
		ptot.Add(ptot, new(big.Float).SetPrec(64).SetFloat64(p))
	}
	n := size
	for i := 0; i < k-1; i++ {
		if prob[i] != 0 {
			pi := new(big.Float).SetPrec(64).SetFloat64(prob[i])
			pp, _ := new(big.Float).SetPrec(64).Quo(pi, ptot).Float64()
			if pp < 1 {
				out[i] = int32(r.rbinom(float64(n), pp))
			} else {
				out[i] = int32(n)
			}
			n -= int(out[i])
		}
		ptot.Sub(ptot, new(big.Float).SetPrec(64).SetFloat64(prob[i]))
	}
	out[k-1] = int32(n)
}

type rdistSpec struct {
	nparam   int
	discrete bool
	f        func(r *rgen, p []float64) float64
}

var rdists = map[string]rdistSpec{
	"rbinom":    {2, true, func(r *rgen, p []float64) float64 { return r.rbinom(p[0], p[1]) }},
	"rpois":     {1, true, func(r *rgen, p []float64) float64 { return r.rpois(p[0]) }},
	"rgeom":     {1, true, func(r *rgen, p []float64) float64 { return r.rgeom(p[0]) }},
	"rnbinom":   {2, true, func(r *rgen, p []float64) float64 { return r.rnbinom(p[0], p[1]) }},
	"rnbinomMu": {2, false, func(r *rgen, p []float64) float64 { return r.rnbinomMu(p[0], p[1]) }},
	"rhyper":    {3, true, func(r *rgen, p []float64) float64 { return r.rhyper(p[0], p[1], p[2]) }},
	"rsignrank": {1, true, func(r *rgen, p []float64) float64 { return r.rsignrank(p[0]) }},
	"rwilcox":   {2, true, func(r *rgen, p []float64) float64 { return r.rwilcox(p[0], p[1]) }},
	"rexp":      {1, false, func(r *rgen, p []float64) float64 { return r.rexp(p[0]) }},
	"rgamma":    {2, false, func(r *rgen, p []float64) float64 { return r.rgamma(p[0], p[1]) }},
	"rbeta":     {2, false, func(r *rgen, p []float64) float64 { return r.rbeta(p[0], p[1]) }},
	"rchisq":    {1, false, func(r *rgen, p []float64) float64 { return r.rchisq(p[0]) }},
	"rt":        {1, false, func(r *rgen, p []float64) float64 { return r.rt(p[0]) }},
	"rf":        {2, false, func(r *rgen, p []float64) float64 { return r.rf(p[0], p[1]) }},
	"rnchisq":   {2, false, func(r *rgen, p []float64) float64 { return r.rnchisq(p[0], p[1]) }},
	"rcauchy":   {2, false, func(r *rgen, p []float64) float64 { return r.rcauchy(p[0], p[1]) }},
	"rlogis":    {2, false, func(r *rgen, p []float64) float64 { return r.rlogis(p[0], p[1]) }},
	"rlnorm":    {2, false, func(r *rgen, p []float64) float64 { return r.rlnorm(p[0], p[1]) }},
	"rweibull":  {2, false, func(r *rgen, p []float64) float64 { return r.rweibull(p[0], p[1]) }},
}

func init() {
	regBuiltin("..rdist", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		name := ""
		if sv, ok := c.args[0].(*String); ok && len(sv.V) == 1 {
			name = sv.V[0].S
		}
		spec, ok := rdists[name]
		if !ok {
			s.errorf(call, "unknown generator")
		}
		n := s.rngCount(c.args[1], call)
		params := make([][]float64, spec.nparam)
		for i := range params {
			params[i] = s.rngNumArg(c.args[2+i], call)
		}
		out := make([]float64, n)
		empty := false
		for _, p := range params {
			if len(p) == 0 {
				empty = true
			}
		}
		if n == 0 {
			return rdistResult(out, spec.discrete)
		}
		if empty {
			for i := range out {
				out[i] = naReal
			}
			s.warningf(call, "NAs produced")
			return rdistResult(out, spec.discrete)
		}
		ctx := &distCtx{
			warn:      func(msg string) { s.warningf(call, "%s", msg) },
			fail:      func(msg string) { s.errorf(call, "%s", msg) },
			interrupt: s.checkInterrupt,
		}
		g := s.rngBegin()
		rg := &rgen{g: g, ctx: ctx, s: s, call: call}
		bad := false
		row := make([]float64, spec.nparam)
		for i := range out {
			if i&255 == 0 {
				s.checkInterrupt()
			}
			for j, p := range params {
				row[j] = p[i%len(p)]
			}
			v := spec.f(rg, row)
			if math.IsNaN(v) {
				bad = true
			}
			out[i] = v
		}
		s.rngEnd(g)
		if bad {
			s.warningf(call, "NAs produced")
		}
		return rdistResult(out, spec.discrete)
	})
	regBuiltin("..rmultinom", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		nv, sv := s.rngNumArg(c.args[0], call), s.rngNumArg(c.args[1], call)
		if len(nv) < 1 || math.IsNaN(nv[0]) || nv[0] < 0 || nv[0] > intMaxF {
			s.errorf(call, "invalid first argument 'n'")
		}
		if len(sv) < 1 || math.IsNaN(sv[0]) || sv[0] < 0 || sv[0] > intMaxF {
			s.errorf(call, "invalid second argument 'size'")
		}
		n, size := int(nv[0]), int(sv[0])
		prob := append([]float64(nil), s.rngNumArg(c.args[2], call)...)
		sum := 0.0
		npos := 0
		for _, p := range prob {
			if math.IsNaN(p) || math.IsInf(p, 0) {
				s.errorf(call, "NA in probability vector")
			}
			if p < 0 {
				s.errorf(call, "negative probability")
			}
			if p > 0 {
				npos++
				sum += p
			}
		}
		if npos == 0 {
			s.errorf(call, "no positive probabilities")
		}
		for i := range prob {
			prob[i] /= sum
		}
		k := len(prob)
		s.checkLen(call, k*n)
		out := make([]int32, k*n)
		g := s.rngBegin()
		rg := &rgen{g: g, s: s, call: call}
		for i := 0; i < n; i++ {
			if i&255 == 0 {
				s.checkInterrupt()
			}
			rg.rmultinom(size, prob, out[i*k:(i+1)*k])
		}
		s.rngEnd(g)
		return &Integer{V: out}
	})
}

// rdistResult wraps the draws: a discrete generator answers integers unless a
// value passes INT_MAX, then doubles; NaN is NA either way.
func rdistResult(out []float64, discrete bool) Value {
	if discrete {
		fits := true
		for _, v := range out {
			if v > intMaxF {
				fits = false
				break
			}
		}
		if fits {
			iv := make([]int32, len(out))
			for i, v := range out {
				if math.IsNaN(v) {
					iv[i] = naInt
				} else {
					iv[i] = int32(v)
				}
			}
			return &Integer{V: iv}
		}
		for i, v := range out {
			if math.IsNaN(v) {
				out[i] = naReal
			}
		}
	}
	return &Double{V: out}
}

// rnchisq draws a non-central chi-squared on df degrees of freedom with
// non-centrality lambda, as the help page of Chisquare defines it: a Poisson
// mixture of central chi-squares, J ~ Poisson(lambda / 2), then a chi-squared
// on 2 J degrees of freedom plus one on df. A chi-squared on k degrees of
// freedom is a gamma of shape k / 2 and scale 2.
func (r *rgen) rnchisq(df, lambda float64) float64 {
	if math.IsNaN(df) || math.IsNaN(lambda) || math.IsInf(lambda, 0) || df < 0 || lambda < 0 {
		return math.NaN()
	}
	var j float64
	if lambda > 0 {
		j = r.rpois(lambda / 2)
	}
	var x float64
	if j > 0 {
		x = r.rgamma(j, 2)
	}
	if df > 0 { // an infinite df makes rgamma answer +Inf without a draw
		x += r.rgamma(df/2, 2)
	}
	return x
}
