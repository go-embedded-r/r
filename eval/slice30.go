package eval

import (
	"math"
	"strings"

	optimize "github.com/go-numerics/optimize"
)

// Slice 30 (M4): optim and optimHess, bound to go-numerics/optimize v0.9.0
// (Minimize with NelderMead, BFGS, CG and LBFGSB). constrOptim and the
// argument handling are R code in eval/baselib/slice30a.R. Slice 32b
// (slice32b.go) moves Nelder-Mead, BFGS and CG to the library's Nash methods
// and adds SANN, nlm and nlminb.
//
// L-BFGS-B follows the library's own port, so its iterates, stopping rules and
// counts differ from R's; what is kept is the contract of the plan: the
// minimiser and its value within a stated bound (README). The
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
	if o.method == "SANN" && !finite(v) {
		return 1e35 // R's annealing treats a point with no value as a huge one
	}
	if o.nfn == 1 && o.method != "L-BFGS-B" && !finite(v) {
		o.startError() // the first evaluation of the other methods is the start
	}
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
		lbfgsb := o.method == "L-BFGS-B"
		if lbfgsb {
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
		if o.method == "SANN" {
			return o.sann(c, u, maxit)
		}
		if !lbfgsb {
			return o.nash(c, u, maxit, abstol, reltol)
		}
		// the starting value must be usable, with R's refusal
		if !finite(o.value(u)) {
			o.startError()
		}
		stopped := false
		opts.Callback = func(_ []float64, f float64) bool {
			if f <= abstol {
				stopped = true
				return true
			}
			return false
		}
		opts.Ftol = factr * 2.220446049250313e-16
		opts.Gtol = pgtol
		if pgtol <= 0 {
			opts.Gtol = math.SmallestNonzeroFloat64
		}
		opts.MaxIter = maxit
		opts.M = lmm
		res, err := optimize.Minimize(optimize.Problem{Func: o.fun, Grad: o.grad}, u, optimize.LBFGSB, opts)
		if err != nil || res == nil {
			s.errorf(call, "%s", "optimisation failed")
		}
		conv, msg := 0, Value(Null)
		if !stopped && !res.Success {
			conv, msg = 1, mkString("NEW_X")
			if res.Status != 1 {
				conv, msg = 52, mkString("ERROR: ABNORMAL_TERMINATION_IN_LNSRCH")
			}
		}
		if conv == 0 {
			if strings.Contains(strings.ToUpper(res.Message), "GRADIENT") {
				msg = mkString("CONVERGENCE: NORM OF PROJECTED GRADIENT <= PGTOL")
			} else {
				msg = mkString("CONVERGENCE: REL_REDUCTION_OF_F <= FACTR*EPSMCH")
			}
		}
		return o.result(res.X, res.Fun, o.nfn, o.ngr, conv, msg)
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
