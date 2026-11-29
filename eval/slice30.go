package eval

import (
	"math"
	"strings"

	optimize "github.com/go-numerics/optimize"
)

// Slice 30 (M4): optim and optimHess, bound to go-numerics/optimize v0.9.0
// (Minimize with NelderMead, BFGS, CG and LBFGSB). constrOptim and the
// argument handling are R code in eval/baselib/slice30a.R. SANN, nlm and
// nlminb have no implementation upstream: they are refused (docs/m4-plan.md
// section 4).
//
// The library's methods follow SciPy, not R's own code, so the iterates, the
// stopping rules and the counts differ; what is kept is the contract of the
// plan: the minimiser and its value within a stated bound (README). The
// scaling is R's, written from ?optim: the function is called at
// par * parscale and divided by fnscale, a finite-difference gradient takes
// central steps of ndeps on the scale of par / parscale.

// optimFn is the objective and gradient of one optim call, on the scaled
// parameters.
type optimFn struct {
	s      *Session
	call   *Lang
	fn, gr Value
	fnsc   float64
	ps     []float64
	eps    []float64
	lo, hi []float64 // bounds on the scaled parameters, nil when absent
	method string
	nfn    int
	ngr    int
	err    bool
}

// value is the R function at the scaled point u, divided by fnscale. It
// reads the value as ?optim does: one number.
func (o *optimFn) value(u []float64) float64 {
	o.s.checkInterrupt()
	x := make([]float64, len(u))
	for i := range u {
		x[i] = u[i] * o.ps[i]
	}
	r := o.s.callFunction(o.fn, []Value{&Double{V: x}})
	var d []float64
	switch t := r.(type) {
	case *Double, *Integer, *Logical:
		d = asDoubles(t)
	case *String:
		o.s.warningf(o.call, "NAs introduced by coercion")
		d = []float64{math.NaN()}
		if len(t.V) != 1 {
			d = make([]float64, len(t.V))
		}
	default:
		o.s.errorf(o.call, "invalid function value in 'optim'")
	}
	if len(d) != 1 {
		o.s.errorf(o.call, "objective function in optim evaluates to length %d not 1", len(d))
	}
	return d[0] / o.fnsc
}

func (o *optimFn) fun(u []float64) float64 {
	o.nfn++
	v := o.value(u)
	if math.IsNaN(v) {
		// a point where f is not defined is a point to step back from, as R's
		// line searches treat it
		return math.Inf(1)
	}
	return v
}

// grad writes the gradient on the scaled parameters.
func (o *optimFn) grad(u, g []float64) {
	o.ngr++
	n := len(u)
	if o.gr != nil {
		x := make([]float64, n)
		for i := range u {
			x[i] = u[i] * o.ps[i]
		}
		r := o.s.callFunction(o.gr, []Value{&Double{V: x}})
		d := asDoubles(r)
		if len(d) != n {
			o.s.errorf(o.call, "gradient in optim evaluated to length %d not %d", len(d), n)
		}
		for i := range g {
			g[i] = d[i] * o.ps[i] / o.fnsc
		}
		return
	}
	v := append([]float64(nil), u...)
	for i := 0; i < n; i++ {
		e1, e2 := o.eps[i], o.eps[i]
		v[i] = u[i] + e1
		if o.hi != nil && v[i] > o.hi[i] {
			v[i] = o.hi[i]
			e1 = v[i] - u[i]
		}
		f1 := o.value(v)
		v[i] = u[i] - e2
		if o.lo != nil && v[i] < o.lo[i] {
			v[i] = o.lo[i]
			e2 = u[i] - v[i]
		}
		f2 := o.value(v)
		v[i] = u[i]
		g[i] = (f1 - f2) / (e1 + e2)
		if !finite(g[i]) {
			o.s.errorf(o.call, "non-finite finite-difference value [%d]", i+1)
		}
	}
}

func numArg(c *callInfo, i int) []float64 { return asDoubles(c.args[i]) }

// maxOptimPar bounds the number of parameters: the simplex and the inverse
// Hessian are square in it.
const maxOptimPar = 2000

// checkScales refuses the scales that would divide by zero or poison the
// scaled problem.
func (o *optimFn) checkScales(n int) {
	if n > maxOptimPar {
		o.s.errorf(o.call, "too many parameters (%d) for optim: the limit is %d", n, maxOptimPar)
	}
	if !finite(o.fnsc) || o.fnsc == 0 {
		o.s.errorf(o.call, "invalid 'fnscale' value")
	}
	for i := 0; i < n; i++ {
		if !finite(o.ps[i]) || o.ps[i] == 0 {
			o.s.errorf(o.call, "invalid 'parscale' value")
		}
		if !finite(o.eps[i]) || o.eps[i] <= 0 {
			o.s.errorf(o.call, "invalid 'ndeps' value")
		}
	}
}

func init() {
	// ..optim(fn, gr, par, method, lower, upper, fnscale, parscale, ndeps,
	// maxit, abstol, reltol, factr, pgtol, lmm): the minimisation of ?optim for
	// Nelder-Mead, BFGS, CG and L-BFGS-B. Answers list(par, value, counts,
	// convergence, message), the value and the parameters on the user's scale.
	regBuiltin("..optim", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		o := &optimFn{s: s, call: call, fn: c.args[0], fnsc: firstNumber(c.args[6]), method: asStrings(c.args[3])[0].S}
		if _, null := c.args[1].(nullT); !null {
			o.gr = c.args[1]
		}
		par := numArg(c, 2)
		n := len(par)
		o.ps = numArg(c, 7)
		o.eps = numArg(c, 8)
		if len(o.ps) != n || len(o.eps) != n {
			s.errorf(call, "'parscale' and 'ndeps' must have the length of 'par'")
		}
		o.checkScales(n)
		maxit := int(math.Min(math.Max(firstNumber(c.args[9]), 0), 1<<30))
		abstol, reltol := firstNumber(c.args[10]), firstNumber(c.args[11])
		factr, pgtol, lmm := firstNumber(c.args[12]), firstNumber(c.args[13]), int(firstNumber(c.args[14]))
		u := make([]float64, n)
		for i := range par {
			if !finite(par[i]) {
				s.errorf(call, "non-finite value supplied by optim")
			}
			u[i] = par[i] / o.ps[i]
		}
		opts := &optimize.Options{}
		var method optimize.Method
		switch o.method {
		case "Nelder-Mead":
			method = optimize.NelderMead
		case "BFGS":
			method = optimize.BFGS
		case "CG":
			method = optimize.CG
		default:
			method = optimize.LBFGSB
			lo, hi := numArg(c, 4), numArg(c, 5)
			o.lo, o.hi = make([]float64, n), make([]float64, n)
			opts.Bounds = make([]optimize.Bound, n)
			for i := 0; i < n; i++ {
				l, h := lo[i%len(lo)], hi[i%len(hi)]
				o.lo[i], o.hi[i] = l/o.ps[i], h/o.ps[i]
				if o.ps[i] < 0 {
					o.lo[i], o.hi[i] = o.hi[i], o.lo[i]
				}
				opts.Bounds[i] = optimize.Bound{Lo: o.lo[i], Hi: o.hi[i]}
			}
		}
		// the starting value must be usable, with R's refusals
		f0 := o.value(u)
		if !finite(f0) {
			switch o.method {
			case "BFGS":
				s.errorf(call, "initial value in 'vmmin' is not finite")
			case "L-BFGS-B":
				s.errorf(call, "L-BFGS-B needs finite values of 'fn'")
			default:
				s.errorf(call, "function cannot be evaluated at initial parameters")
			}
		}
		stopped := false
		opts.Callback = func(_ []float64, f float64) bool {
			if f <= abstol {
				stopped = true
				return true
			}
			return false
		}
		switch method {
		case optimize.NelderMead:
			// R stops when the spread of f is within reltol of |f|; the library
			// wants both an f and an x tolerance
			opts.Fatol = reltol * (math.Abs(f0) + reltol)
			opts.Xatol = reltol
			opts.MaxFev = maxit
		case optimize.LBFGSB:
			opts.Ftol = factr * 2.220446049250313e-16
			opts.Gtol = pgtol
			if pgtol <= 0 {
				opts.Gtol = math.SmallestNonzeroFloat64
			}
			opts.MaxIter = maxit
			opts.M = lmm
		default:
			opts.Gtol = reltol
			opts.MaxIter = maxit
		}
		if reltol <= 0 && method != optimize.LBFGSB {
			s.errorf(call, "'reltol' must be positive")
		}
		prob := optimize.Problem{Func: o.fun}
		if method != optimize.NelderMead {
			prob.Grad = o.grad
		}
		res, err := optimize.Minimize(prob, u, method, opts)
		if err != nil || res == nil {
			s.errorf(call, "%s", "optimisation failed")
		}
		conv, msg := 0, Value(Null)
		switch {
		case stopped:
		case res.Success:
		case method == optimize.LBFGSB:
			conv, msg = 1, mkString("NEW_X")
			if res.Status != 1 {
				conv, msg = 52, mkString("ERROR: ABNORMAL_TERMINATION_IN_LNSRCH")
			}
		case res.Status == 1 || res.Status == 2 && method == optimize.NelderMead:
			conv = 1
		case res.Status == 2:
			// precision loss: the line search can gain nothing more
		default:
			s.errorf(call, "non-finite value supplied by optim")
		}
		if method == optimize.LBFGSB && conv == 0 {
			if strings.Contains(strings.ToUpper(res.Message), "GRADIENT") {
				msg = mkString("CONVERGENCE: NORM OF PROJECTED GRADIENT <= PGTOL")
			} else {
				msg = mkString("CONVERGENCE: REL_REDUCTION_OF_F <= FACTR*EPSMCH")
			}
		}
		outPar := make([]float64, n)
		for i := range outPar {
			outPar[i] = res.X[i] * o.ps[i]
		}
		counts := &Integer{V: []int32{int32(o.nfn), int32(o.ngr)}}
		if method == optimize.NelderMead {
			counts.V[1] = naInt
		}
		counts.Attr = []Attr{{Name: "names", Value: strVec([]string{"function", "gradient"})}}
		return mkNamedList([]string{"par", "value", "counts", "convergence", "message"},
			&Double{V: outPar}, mkDouble(res.Fun*o.fnsc), counts, mkInt(int32(conv)), msg)
	})

	// ..optimhess(fn, gr, par, fnscale, parscale, ndeps): the Hessian of ?optimHess,
	// differences of the gradient with steps of ndeps on the scale of
	// par / parscale, made symmetric, on the user's scale.
	regBuiltin("..optimhess", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		o := &optimFn{s: s, call: call, fn: c.args[0], fnsc: firstNumber(c.args[3])}
		if _, null := c.args[1].(nullT); !null {
			o.gr = c.args[1]
		}
		par := numArg(c, 2)
		n := len(par)
		o.ps, o.eps = numArg(c, 4), numArg(c, 5)
		if len(o.ps) != n || len(o.eps) != n {
			s.errorf(call, "'parscale' and 'ndeps' must have the length of 'par'")
		}
		o.checkScales(n)
		u := make([]float64, n)
		for i := range par {
			if !finite(par[i]) {
				s.errorf(call, "non-finite value supplied by optim")
			}
			u[i] = par[i] / o.ps[i]
		}
		h := make([]float64, n*n)
		g1, g2 := make([]float64, n), make([]float64, n)
		for i := 0; i < n; i++ {
			e := o.eps[i]
			v := append([]float64(nil), u...)
			v[i] = u[i] + e
			o.grad(v, g1)
			v[i] = u[i] - e
			o.grad(v, g2)
			for j := 0; j < n; j++ {
				h[i*n+j] = o.fnsc * (g1[j] - g2[j]) / (2 * e * o.ps[i] * o.ps[j])
			}
		}
		out := make([]float64, n*n)
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				out[j*n+i] = 0.5 * (h[i*n+j] + h[j*n+i]) // column-major
			}
		}
		m := &Double{V: out}
		m.Attr = []Attr{{Name: "dim", Value: &Integer{V: []int32{int32(n), int32(n)}}}}
		return m
	})
}
