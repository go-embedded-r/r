package eval

import (
	"math"

	optimize "github.com/go-numerics/optimize"
)

// Slice 32b (M4): the last three refusals of slice 30. optim's Nelder-Mead,
// BFGS and CG now run the library's Nash methods (their counts and codes are
// R's on the black-box vectors, docs/nash.md upstream), optim(method = "SANN")
// runs optimize.SANN on this session's Mersenne-Twister stream, nlm is
// optimize.Uncmin and nlminb is optimize.NLMinB. The R side is
// eval/baselib/slice32b.R (the argument handling written from ?nlm and
// ?nlminb); the result lists are built from the help pages only.

// startError is R's refusal of a start where the function is not finite.
func (o *optimFn) startError() {
	switch o.method {
	case "BFGS":
		o.s.errorf(o.call, "initial value in 'vmmin' is not finite")
	case "L-BFGS-B":
		o.s.errorf(o.call, "L-BFGS-B needs finite values of 'fn'")
	default:
		o.s.errorf(o.call, "function cannot be evaluated at initial parameters")
	}
}

// result builds list(par, value, counts, convergence, message) on the user's
// scale from the scaled parameters x.
func (o *optimFn) result(x []float64, fun float64, nfn, ngr, conv int, msg Value) Value {
	out := make([]float64, len(x))
	for i := range out {
		out[i] = x[i] * o.ps[i]
	}
	counts := &Integer{V: []int32{int32(nfn), int32(ngr)}}
	if o.method == "Nelder-Mead" || o.method == "SANN" {
		counts.V[1] = naInt
	}
	counts.Attr = []Attr{{Name: "names", Value: strVec([]string{"function", "gradient"})}}
	return mkNamedList([]string{"par", "value", "counts", "convergence", "message"},
		&Double{V: out}, mkDouble(fun*o.fnsc), counts, mkInt(int32(conv)), msg)
}

// nash runs Nash's Nelder-Mead, BFGS or CG. The arguments after the 15 of
// slice 30 are alpha, beta, gamma, type, tmax and temp.
func (o *optimFn) nash(c *callInfo, u []float64, maxit int, abstol, reltol float64) Value {
	s := o.s
	if !(reltol > 0) {
		s.errorf(o.call, "'reltol' must be positive")
	}
	no := &optimize.NashOptions{RelTol: reltol, MaxIter: max(maxit, 1), AbsTol: abstol, HasAbsTol: abstol > math.Inf(-1)}
	var res *optimize.Result
	var err error
	switch o.method {
	case "Nelder-Mead":
		no.Alpha, no.Beta, no.Gamma = firstNumber(c.args[15]), firstNumber(c.args[16]), firstNumber(c.args[17])
		if !(no.Alpha > 0) || !(no.Beta > 0) || !(no.Gamma > 0) || !finite(no.Alpha+no.Beta+no.Gamma) {
			s.errorf(o.call, "'alpha', 'beta' and 'gamma' must be positive")
		}
		res, err = optimize.NelderMeadNash(o.fun, u, no)
	case "BFGS":
		res, err = optimize.BFGSNash(o.fun, o.grad, u, no)
	default:
		t := firstNumber(c.args[18])
		if t != 1 && t != 2 && t != 3 {
			s.errorf(o.call, "'type' must be 1, 2 or 3")
		}
		no.Type = optimize.CGType(int(t))
		res, err = optimize.CGNash(o.fun, o.grad, u, no)
	}
	if err != nil || res == nil {
		s.errorf(o.call, "%s", "optimisation failed")
	}
	ngr := o.ngr
	if o.method != "Nelder-Mead" {
		ngr = res.Njev // Nash's own count, which R reports (it adds the last gradient on a maxit exit)
	}
	return o.result(res.X, res.Fun, o.nfn, ngr, res.Status, Null)
}

// sannStream is the session's R stream as the library's SANN wants it.
type sannStream struct{ r *rgen }

func (p sannStream) Float64() float64     { return p.r.unif() }
func (p sannStream) NormFloat64() float64 { return p.r.norm() }

// sann is optim(method = "SANN"). The candidate is x + N(0, 1) times the
// ratio of the current to the starting temperature, and gr, when given,
// generates the candidate instead, both as in ?optim; the draws come from the
// session's generator, which is read at the start and written back at the end,
// so .Random.seed moves as R's does.
func (o *optimFn) sann(c *callInfo, u []float64, maxit int) Value {
	s := o.s
	tmax, temp := firstNumber(c.args[19]), firstNumber(c.args[20])
	if !finite(tmax) || tmax < 1 {
		s.errorf(o.call, "'tmax' must be a positive integer")
	}
	if !finite(temp) || temp <= 0 {
		s.errorf(o.call, "'temp' must be a positive number")
	}
	g := s.rngBegin()
	if nk, _ := s.rngKinds(); nk != 4 {
		s.errorf(o.call, "normal.kind '%s' is not implemented: only Inversion is available", rngNormalNames[nk])
	}
	so := &optimize.SANNOptions{MaxIter: max(maxit, 1), TMax: int(math.Min(tmax, 1<<30)), Temp: temp, Scale: 1 / temp,
		Rand: sannStream{&rgen{g: g, s: s, call: o.call, normOK: true}}}
	if o.gr != nil {
		n := len(u)
		so.Candidate = func(x, cand []float64, _ float64, _ optimize.SANNRand) {
			s.checkInterrupt()
			p := make([]float64, n)
			for i := range x {
				p[i] = x[i] * o.ps[i]
			}
			d := asDoubles(s.callFunction(o.gr, []Value{&Double{V: p}}))
			if len(d) != n {
				s.errorf(o.call, "candidate point in 'optim' evaluated to length %d not %d", len(d), n)
			}
			for i := range cand {
				cand[i] = d[i] / o.ps[i]
			}
		}
	}
	res, err := optimize.SANN(o.fun, u, so)
	if err != nil || res == nil {
		s.errorf(o.call, "%s", "optimisation failed")
	}
	s.rngEnd(g)
	return o.result(res.X, res.Fun, o.nfn, 0, 0, Null)
}

// maxNlmPar bounds the parameters of nlm and nlminb, as optim's are.
const maxNlmPar = maxOptimPar

// scalarOf reads the objective value of ?nlm and ?nlminb: one number.
func scalarOf(s *Session, call *Lang, v Value, who string) float64 {
	switch v.(type) {
	case *Double, *Integer, *Logical:
		if d := asDoubles(v); len(d) == 1 {
			return d[0]
		}
	}
	s.errorf(call, "invalid function value in %s", who)
	return 0
}

func matrixOf(n int, rowMajor []float64) Value {
	out := make([]float64, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			out[j*n+i] = 0.5 * (rowMajor[i*n+j] + rowMajor[j*n+i])
		}
	}
	m := &Double{V: out}
	m.Attr = []Attr{{Name: "dim", Value: &Integer{V: []int32{int32(n), int32(n)}}}}
	return m
}

func init() {
	// ..nlm(fn, p, hessian, typsize, fscale, ndigit, gradtol, stepmax, steptol,
	// iterlim): ?nlm. fn gives the value, with an optional "gradient"
	// attribute that is then the analytic gradient.
	regBuiltin("..nlm", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		p := numArg(c, 1)
		n := len(p)
		if n == 0 || n > maxNlmPar {
			s.errorf(call, "invalid parameter length (%d) in 'nlm': the limit is %d", n, maxNlmPar)
		}
		for _, v := range p {
			if !finite(v) {
				s.errorf(call, "missing value in parameter")
			}
		}
		typ := numArg(c, 3)
		if len(typ) != n {
			s.errorf(call, "'typsize' must have the length of 'p'")
		}
		fscale, ndigit, gradtol, stepmax, steptol := firstNumber(c.args[4]), firstNumber(c.args[5]), firstNumber(c.args[6]), firstNumber(c.args[7]), firstNumber(c.args[8])
		iterlim := firstNumber(c.args[9])
		for _, v := range typ {
			if !finite(v) || v == 0 {
				s.errorf(call, "invalid 'typsize' value")
			}
		}
		if !finite(fscale) || fscale == 0 || !finite(ndigit) || ndigit < 1 || !(gradtol > 0) || !(steptol > 0) || !(stepmax > 0) || !(iterlim >= 1) {
			s.errorf(call, "invalid parameter value in 'nlm'")
		}
		fn := c.args[0]
		warned := false
		var analytic bool
		eval := func(x []float64) (float64, Value) {
			s.checkInterrupt()
			r := s.callFunction(fn, []Value{&Double{V: append([]float64(nil), x...)}})
			v := scalarOf(s, call, r, "'nlm' optimizer")
			if !finite(v) {
				if !warned {
					warned = true
					s.warningf(call, "NA/Inf replaced by maximum positive value")
				}
				v = math.MaxFloat64
			}
			return v, r
		}
		f := func(x []float64) float64 { v, _ := eval(x); return v }
		// a first call at the start decides whether f carries a gradient
		_, r0 := eval(p)
		var grad func(x, g []float64)
		if gv := getAttr(r0, "gradient"); gv != nil {
			analytic = true
			grad = func(x, g []float64) {
				_, r := eval(x)
				d := asDoubles(getAttr(r, "gradient"))
				if len(d) != n {
					s.errorf(call, "function value caused NA or has a 'gradient' of the wrong length")
				}
				copy(g, d)
			}
			if len(asDoubles(gv)) != n {
				s.errorf(call, "function value caused NA or has a 'gradient' of the wrong length")
			}
		}
		opts := &optimize.UncminOptions{TypSize: typ, FScale: fscale, NDigit: int(math.Min(ndigit, 15)), GradTol: gradtol,
			StepMax: stepmax, StepTol: steptol, IterLim: int(math.Min(iterlim, 1<<30))}
		res, err := optimize.Uncmin(f, grad, p, opts)
		if err != nil || res == nil {
			s.errorf(call, "%s", "nlm failed: non-finite value at the start")
		}
		names := []string{"minimum", "estimate", "gradient"}
		g := res.Jac
		if len(g) != n {
			g = make([]float64, n)
		}
		vals := []Value{mkDouble(res.Fun), &Double{V: append([]float64(nil), res.X...)}, &Double{V: append([]float64(nil), g...)}}
		if asLogicalFlag(c.args[2]) {
			names = append(names, "hessian")
			vals = append(vals, matrixOf(n, nlmHessian(f, grad, analytic, res.X, typ, ndigit)))
		}
		names = append(names, "code", "iterations")
		vals = append(vals, mkInt(int32(res.Status)), mkInt(int32(res.Nit)))
		return mkNamedList(names, vals...)
	})

	// ..nlminb(start, objective, gradient, lower, upper, eval.max, iter.max,
	// rel.tol): ?nlminb on optimize.NLMinB.
	regBuiltin("..nlminb", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		x0 := numArg(c, 0)
		n := len(x0)
		if n == 0 || n > maxNlmPar {
			s.errorf(call, "invalid parameter length (%d) in 'nlminb': the limit is %d", n, maxNlmPar)
		}
		for _, v := range x0 {
			if !finite(v) {
				s.errorf(call, "non-finite start value in 'nlminb'")
			}
		}
		lo, hi := numArg(c, 3), numArg(c, 4)
		if len(lo) != n || len(hi) != n {
			s.errorf(call, "'lower' and 'upper' must have the length of 'start'")
		}
		evalMax, iterMax, relTol := firstNumber(c.args[5]), firstNumber(c.args[6]), firstNumber(c.args[7])
		if !(evalMax >= 1) || !(iterMax >= 1) || !(relTol > 0) {
			s.errorf(call, "invalid control value in 'nlminb'")
		}
		fn := c.args[1]
		f := func(x []float64) float64 {
			s.checkInterrupt()
			r := s.callFunction(fn, []Value{&Double{V: append([]float64(nil), x...)}})
			return scalarOf(s, call, r, "'nlminb'")
		}
		ngr := 0
		var grad func(x, g []float64)
		if _, null := c.args[2].(nullT); !null {
			gfn := c.args[2]
			grad = func(x, g []float64) {
				s.checkInterrupt()
				ngr++
				d := asDoubles(s.callFunction(gfn, []Value{&Double{V: append([]float64(nil), x...)}}))
				if len(d) != n {
					s.errorf(call, "gradient function must return a numeric vector of length %d", n)
				}
				copy(g, d)
			}
		}
		res, err := optimize.NLMinB(f, grad, x0, lo, hi, &optimize.NLMinBOptions{
			EvalMax: int(math.Min(evalMax, 1<<30)), IterMax: int(math.Min(iterMax, 1<<30)), RelTol: relTol})
		if err != nil || res == nil {
			s.errorf(call, "'nlminb' failed: %v", err)
		}
		conv := int32(1)
		if res.Success {
			conv = 0
		}
		ev := &Integer{V: []int32{int32(min(res.Nfev, 1<<31-1)), int32(ngr)}}
		ev.Attr = []Attr{{Name: "names", Value: strVec([]string{"function", "gradient"})}}
		return mkNamedList([]string{"par", "objective", "convergence", "iterations", "evaluations", "message"},
			&Double{V: append([]float64(nil), res.X...)}, mkDouble(res.Fun), mkInt(conv), mkInt(int32(res.Nit)), ev, mkString(res.Message))
	})
}

func asLogicalFlag(v Value) bool {
	if l, ok := v.(*Logical); ok && len(l.V) == 1 {
		return l.V[0] == 1
	}
	return false
}

// nlmHessian is the Hessian of ?nlm at the solution: central differences of
// the analytic gradient with steps of eta^(1/3) typsize, or second central
// differences of f with steps of eta^(1/4) typsize, eta = 10^-ndigit; row
// major, not yet symmetrised.
func nlmHessian(f func([]float64) float64, grad func(x, g []float64), analytic bool, x, typ []float64, ndigit float64) []float64 {
	n := len(x)
	eta := math.Pow(10, -ndigit)
	h := make([]float64, n*n)
	v := append([]float64(nil), x...)
	if analytic {
		g1, g2 := make([]float64, n), make([]float64, n)
		for i := 0; i < n; i++ {
			e := math.Cbrt(eta) * math.Max(math.Abs(x[i]), typ[i])
			v[i] = x[i] + e
			grad(v, g1)
			v[i] = x[i] - e
			grad(v, g2)
			v[i] = x[i]
			for j := 0; j < n; j++ {
				h[i*n+j] = (g1[j] - g2[j]) / (2 * e)
			}
		}
		return h
	}
	f0 := f(x)
	st := make([]float64, n)
	for i := range st {
		st[i] = math.Sqrt(math.Sqrt(eta)) * math.Max(math.Abs(x[i]), typ[i])
	}
	for i := 0; i < n; i++ {
		v[i] = x[i] + st[i]
		fp := f(v)
		v[i] = x[i] - st[i]
		fm := f(v)
		v[i] = x[i]
		h[i*n+i] = (fp - 2*f0 + fm) / (st[i] * st[i])
		for j := 0; j < i; j++ {
			v[i], v[j] = x[i]+st[i], x[j]+st[j]
			fpp := f(v)
			v[i], v[j] = x[i]+st[i], x[j]-st[j]
			fpm := f(v)
			v[i], v[j] = x[i]-st[i], x[j]+st[j]
			fmp := f(v)
			v[i], v[j] = x[i]-st[i], x[j]-st[j]
			fmm := f(v)
			v[i], v[j] = x[i], x[j]
			h[i*n+j] = (fpp - fpm - fmp + fmm) / (4 * st[i] * st[j])
			h[j*n+i] = h[i*n+j]
		}
	}
	return h
}
