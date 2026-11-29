package eval

import (
	"math"
	"math/cmplx"
	"sort"

	optimize "github.com/go-numerics/optimize"
)

// Slice 29 (M4): optimize, uniroot and polyroot.
//
// optimize and uniroot bind go-numerics/optimize (Fminbound and Brentq, both
// Brent 1973, the method ?optimize and ?uniroot cite) and add R's conventions
// around them in eval/baselib/slice29a.R: the argument checks, the result
// lists, extendInt. polyroot has no library to bind (docs/m4-plan.md section
// 4), so the roots come from the Ehrlich-Aberth iteration started on the
// circles of the Newton polygon (Bini 1996); ?polyroot cites Jenkins and
// Traub (1972), whose iterates differ, so only the roots are compared, never
// their order or the rounding noise in their imaginary parts (README).

const (
	// maxPolyDegree bounds the work of polyroot: a sweep of the iteration
	// costs the square of the degree.
	maxPolyDegree = 2000
	// maxRootIter bounds the sweeps of the iteration of polyroot.
	maxRootIter = 500
)

// scalarObjective calls the R function fn at x and reads its value as
// ?optimize and ?uniroot read it: one number, with a non-finite value
// replaced (and a warning) by the largest finite one of the same sign.
func (s *Session) scalarObjective(fn Value, x float64, who string, call *Lang) float64 {
	var y float64
	switch t := s.callFunction(fn, []Value{mkDouble(x)}).(type) {
	case *Double:
		if len(t.V) != 1 {
			s.errorf(call, "invalid function value in '%s'", who)
		}
		y = t.V[0]
	case *Integer:
		if len(t.V) != 1 {
			s.errorf(call, "invalid function value in '%s'", who)
		}
		y = math.NaN()
		if t.V[0] != naInt {
			y = float64(t.V[0])
		}
	default:
		s.errorf(call, "invalid function value in '%s'", who)
	}
	switch {
	case math.IsNaN(y):
		s.warningf(call, "NA/NaN replaced by maximum positive value")
		return math.MaxFloat64
	case math.IsInf(y, 1):
		s.warningf(call, "Inf replaced by maximum positive value")
		return math.MaxFloat64
	case math.IsInf(y, -1):
		s.warningf(call, "-Inf replaced by maximally negative value")
		return -math.MaxFloat64
	}
	return y
}

// firstNumber is the first element of a numeric argument, NaN when there is
// none or the argument is not numeric.
func firstNumber(v Value) float64 {
	switch v.(type) {
	case *Double, *Integer, *Logical:
		if d := asDoubles(v); len(d) > 0 {
			return d[0]
		}
	}
	return math.NaN()
}

// bracketTrack follows the tightest bracket the evaluations of f have found:
// two points whose values have opposite signs (a zero value counts for the
// nearer end), the final one being what uniroot reports as its precision.
type bracketTrack struct {
	xa, xb float64
	fa, fb float64
}

func (b *bracketTrack) see(x, fx float64) {
	lo, hi := math.Min(b.xa, b.xb), math.Max(b.xa, b.xb)
	if x <= lo || x >= hi {
		return
	}
	if fx == 0 {
		// a root hit exactly: the other end is the one where |f| is larger,
		// which is the end R reports the distance to
		far, ff := b.xa, b.fa
		if math.Abs(b.fb) > math.Abs(b.fa) {
			far, ff = b.xb, b.fb
		}
		b.xa, b.fa, b.xb, b.fb = x, 0, far, ff
		return
	}
	if (fx > 0) == (b.fa > 0) && b.fa != 0 {
		b.xa, b.fa = x, fx
	} else {
		b.xb, b.fb = x, fx
	}
}

func (b *bracketTrack) width() float64 { return math.Abs(b.xb - b.xa) }

func init() {
	// ..fmin(f, lower, upper, tol): the abscissa of the minimum of f on
	// [lower, upper] by Brent's golden-section and parabolic search.
	regBuiltin("..fmin", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		lo, hi, tol := firstNumber(c.args[1]), firstNumber(c.args[2]), firstNumber(c.args[3])
		if !finite(lo) {
			s.errorf(call, "invalid 'xmin' value")
		}
		if !finite(hi) {
			s.errorf(call, "invalid 'xmax' value")
		}
		if lo >= hi {
			s.errorf(call, "'xmin' not less than 'xmax'")
		}
		if !finite(tol) || tol <= 0 {
			s.errorf(call, "invalid 'tol' value")
		}
		fn := c.args[0]
		res, err := optimize.Fminbound(func(x float64) float64 {
			s.checkInterrupt()
			return s.scalarObjective(fn, x, "optimize", call)
		}, lo, hi, tol, 1<<20)
		if err != nil || res == nil {
			s.errorf(call, "invalid function value in 'optimize'")
		}
		return mkDouble(res.X)
	})

	// ..zeroin(f, lower, upper, f.lower, f.upper, tol, maxiter): a root of f
	// in [lower, upper], where f.lower and f.upper are the values at the ends
	// (known to the caller, so f is not called there again). Answers
	// c(root, iter, estim.prec, converged).
	regBuiltin("..zeroin", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		lo, hi := firstNumber(c.args[1]), firstNumber(c.args[2])
		fl, fu := firstNumber(c.args[3]), firstNumber(c.args[4])
		tol, mi := firstNumber(c.args[5]), firstNumber(c.args[6])
		if !finite(lo) {
			s.errorf(call, "invalid 'xmin' value")
		}
		if !finite(hi) {
			s.errorf(call, "invalid 'xmax' value")
		}
		if lo >= hi {
			s.errorf(call, "'xmin' not less than 'xmax'")
		}
		if !finite(tol) || tol <= 0 {
			s.errorf(call, "invalid 'tol' value")
		}
		if math.IsNaN(mi) || mi <= 0 {
			s.errorf(call, "'maxiter' must be positive")
		}
		maxiter := int(math.Min(mi, 1<<30))
		if math.IsNaN(fl) || math.IsNaN(fu) {
			s.errorf(call, "invalid function value in 'zeroin'")
		}
		switch {
		case fl == 0:
			return &Double{V: []float64{lo, 0, 0, 1}}
		case fu == 0:
			return &Double{V: []float64{hi, 0, 0, 1}}
		case (fl > 0) == (fu > 0):
			s.errorf(call, "f() values at end points not of opposite sign")
		}
		fn := c.args[0]
		track := &bracketTrack{xa: lo, fa: fl, xb: hi, fb: fu}
		seen := 0
		res, err := optimize.Brentq(func(x float64) float64 {
			seen++
			if seen <= 2 { // Brentq asks for the two ends first: they are known
				if x == lo {
					return fl
				}
				if x == hi {
					return fu
				}
			}
			s.checkInterrupt()
			v := s.scalarObjective(fn, x, "zeroin", call)
			track.see(x, v)
			return v
		}, lo, hi, &optimize.BracketOptions{Xtol: tol, MaxIter: maxiter + 1})
		if err != nil || res == nil {
			s.errorf(call, "f() values at end points not of opposite sign")
		}
		// iter counts the evaluations of f the search made, as R reports it
		iter, conv := float64(seen-2), 1.0
		if !res.Converged {
			iter, conv = float64(maxiter), 0
		}
		return &Double{V: []float64{res.Root, iter, track.width(), conv}}
	})

	regBuiltin("..polyroot", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		var z []complex128
		switch t := c.args[0].(type) {
		case *Complex:
			z = t.V
		case *Double, *Integer, *Logical:
			d := asDoubles(t)
			z = make([]complex128, len(d))
			for i, v := range d {
				z[i] = complex(v, 0)
			}
		default:
			s.errorf(call, "unimplemented type '%s' in 'polyroot'\n", typeName(c.args[0]))
		}
		for _, v := range z {
			if !finite(real(v)) || !finite(imag(v)) {
				s.errorf(call, "invalid polynomial coefficient")
			}
		}
		roots, err := polyRoots(z, s.checkInterrupt)
		if err != "" {
			s.errorf(call, "%s", err)
		}
		return &Complex{V: roots}
	})
}

// polyRoots answers the roots of the polynomial with coefficients a in
// increasing order (a[0] + a[1] x + ...), the degree being the position of
// the last non-zero one. The second result is an error message, or empty.
func polyRoots(a []complex128, tick func()) ([]complex128, string) {
	n := len(a)
	for n > 0 && a[n-1] == 0 {
		n--
	}
	a = a[:n]
	if n <= 1 {
		return []complex128{}, ""
	}
	if n-1 > maxPolyDegree {
		return nil, "polynomial degree is too large"
	}
	zeros := 0
	for a[zeros] == 0 {
		zeros++
	}
	a = a[zeros:]
	deg := len(a) - 1
	roots := make([]complex128, 0, deg+zeros)
	for i := 0; i < zeros; i++ {
		roots = append(roots, 0)
	}
	switch deg {
	case 0:
		return roots, ""
	case 1:
		return append(roots, -a[0]/a[1]), ""
	}
	z := startingPoints(a)
	conv := make([]bool, deg)
	ok := false
	for it := 0; it < maxRootIter && !ok; it++ {
		tick()
		ok = true
		for i := range z {
			if conv[i] {
				continue
			}
			p, dp, ap := hornerBoth(a, z[i])
			if math.IsNaN(real(p)) || math.IsInf(ap, 0) {
				return nil, "root finding code failed"
			}
			if cmplx.Abs(p) <= 2.220446049250313e-16*ap {
				conv[i] = true
				continue
			}
			ok = false
			var sum complex128
			for j := range z {
				if j != i {
					if d := z[i] - z[j]; d != 0 {
						sum += 1 / d
					}
				}
			}
			if dp == 0 {
				z[i] += complex(1e-3*(1+cmplx.Abs(z[i])), 1e-3)
				continue
			}
			r := p / dp
			step := r / (1 - r*sum)
			z[i] -= step
			// a step below the rounding of z itself cannot improve it, even
			// when p(z) stays above the rounding of its own evaluation
			if cmplx.Abs(step) <= 4*2.220446049250313e-16*cmplx.Abs(z[i]) {
				conv[i] = true
			}
		}
	}
	if !ok {
		return nil, "root finding code failed"
	}
	for _, v := range z {
		if !finite(real(v)) || !finite(imag(v)) {
			return nil, "root finding code failed"
		}
	}
	key := func(v complex128) float64 {
		m := cmplx.Abs(v)
		if m == 0 {
			return math.Inf(-1)
		}
		return math.Round(math.Log(m) * 1e9)
	}
	sort.SliceStable(z, func(i, j int) bool {
		ki, kj := key(z[i]), key(z[j])
		if ki != kj {
			return ki < kj
		}
		return imag(z[i]) > imag(z[j])
	})
	return append(roots, z...), ""
}

// hornerBoth answers p(x), p'(x) and the sum of |a_k| |x|^k (the scale of the
// rounding error of p(x)).
func hornerBoth(a []complex128, x complex128) (p, dp complex128, ap float64) {
	n := len(a) - 1
	p = a[n]
	ax := cmplx.Abs(x)
	ap = cmplx.Abs(a[n])
	for k := n - 1; k >= 0; k-- {
		dp = dp*x + p
		p = p*x + a[k]
		ap = ap*ax + cmplx.Abs(a[k])
	}
	return p, dp, ap
}

// startingPoints places one root estimate per degree on the circles of the
// upper convex hull of (k, log |a_k|), the radii of the Newton polygon (Bini
// 1996), at angles that do not repeat from one circle to the next.
func startingPoints(a []complex128) []complex128 {
	n := len(a) - 1
	type pt struct {
		k int
		l float64
	}
	var hull []pt
	for k := 0; k <= n; k++ {
		if a[k] == 0 {
			continue
		}
		p := pt{k, math.Log(cmplx.Abs(a[k]))}
		for len(hull) >= 2 {
			h1, h2 := hull[len(hull)-2], hull[len(hull)-1]
			if (h2.l-h1.l)*float64(p.k-h1.k) <= (p.l-h1.l)*float64(h2.k-h1.k) {
				hull = hull[:len(hull)-1]
			} else {
				break
			}
		}
		hull = append(hull, p)
	}
	z := make([]complex128, 0, n)
	const sigma = 0.7
	for i := 0; i+1 < len(hull); i++ {
		m := hull[i+1].k - hull[i].k
		r := math.Exp((hull[i].l - hull[i+1].l) / float64(m))
		for j := 0; j < m; j++ {
			ang := 2*math.Pi*float64(j)/float64(m) + 2*math.Pi*float64(i)/float64(n) + sigma
			z = append(z, cmplx.Rect(r, ang))
		}
	}
	return z
}
