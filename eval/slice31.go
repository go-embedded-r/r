package eval

import (
	"errors"
	"math"

	integrate "github.com/go-numerics/integrate"
)

// Slice 31 (M4): integrate, bound to go-numerics/integrate v0.4.0 Quad
// (QUADPACK's QAGS on finite ranges, QAGI on infinite ones). The argument
// handling, the messages and the print method are R code in
// eval/baselib/slice31a.R, written from ?integrate.
//
// R calls the integrand with a vector of nodes (21 for a finite range, 15 for
// an infinite one). Quad takes a scalar integrand, so each node is a call with
// a vector of length one, and the first call is preceded by one probe with a
// vector of the rule's length so that an integrand that is not vectorised is
// refused as R refuses it. QuadVec, released in the same version, is a
// vector-valued integrand (several components at one node) without the
// epsilon extrapolation or the QUADPACK diagnostics, so it does not serve.

// maxIntegrateLimit bounds 'subdivisions': Quad allocates a few float64 per
// subinterval.
const maxIntegrateLimit = 1 << 20

// integrandFail is the panic that unwinds Quad out of a refused integrand;
// code is -1 (wrong length), -2 (wrong type) or -3 (non-finite value).
type integrandFail struct{ code int }

type integrand struct {
	s      *Session
	fn     Value
	probed bool
	nodes  int
	calls  int
}

// values reads one result of the integrand: the length, then the type, then
// finiteness, in R's order.
func (g *integrand) values(r Value, want int) []float64 {
	var d []float64
	switch t := r.(type) {
	case *Double:
		d = t.V
	case *Integer:
		d = asDoubles(t)
	default:
		if Length(r) != want {
			panic(integrandFail{-1})
		}
		panic(integrandFail{-2})
	}
	if len(d) != want {
		panic(integrandFail{-1})
	}
	for _, v := range d {
		if !finite(v) {
			panic(integrandFail{-3})
		}
	}
	return d
}

func (g *integrand) eval(x float64) float64 {
	g.s.checkInterrupt()
	if !g.probed {
		g.probed = true
		xs := make([]float64, g.nodes)
		for i := range xs {
			xs[i] = x
		}
		g.calls++
		g.values(g.s.callFunction(g.fn, []Value{&Double{V: xs}}), g.nodes)
	}
	g.calls++
	return g.values(g.s.callFunction(g.fn, []Value{&Double{V: []float64{x}}}), 1)[0]
}

func init() {
	// ..integrate(f, lower, upper, limit, rel.tol, abs.tol): the integral of
	// ?integrate. Answers list(value, abs.error, subdivisions, ierr, calls); ierr
	// is QUADPACK's code (0 for success), or -1, -2, -3 for an integrand that
	// returned the wrong length, the wrong type or a non-finite value.
	regBuiltin("..integrate", func(s *Session, c *callInfo) Value {
		call := s.currentCall()
		lo, hi := firstNumber(c.args[1]), firstNumber(c.args[2])
		limit := int(math.Min(math.Max(firstNumber(c.args[3]), 1), maxIntegrateLimit))
		if firstNumber(c.args[3]) > maxIntegrateLimit {
			s.errorf(call, "'subdivisions' is too large: the limit is %d", maxIntegrateLimit)
		}
		if math.IsNaN(lo) || math.IsNaN(hi) {
			s.errorf(call, "a limit is NA or NaN")
		}
		nodes := 21
		if math.IsInf(lo, 0) || math.IsInf(hi, 0) {
			nodes = 15
		}
		g := &integrand{s: s, fn: c.args[0], nodes: nodes}
		rel, abs := firstNumber(c.args[4]), firstNumber(c.args[5])
		opts := &integrate.QuadOptions{EpsRel: rel, EpsAbs: abs, Limit: limit}
		// Quad switches a criterion off with a negative tolerance; R's zero is
		// "none"
		if rel <= 0 {
			opts.EpsRel = -1
		}
		if abs <= 0 {
			opts.EpsAbs = -1
		}
		var res integrate.QuadResult
		var err error
		code := 0
		func() {
			defer func() {
				if r := recover(); r != nil {
					f, ok := r.(integrandFail)
					if !ok {
						panic(r)
					}
					code = f.code
				}
			}()
			res, err = integrate.Quad(g.eval, lo, hi, opts)
		}()
		if code == 0 && err != nil {
			var qe *integrate.QuadError
			if errors.As(err, &qe) {
				code = qe.Ier
			} else {
				code = 6
			}
		}
		return mkNamedList([]string{"value", "abs.error", "subdivisions", "ierr", "calls"},
			mkDouble(res.Value), mkDouble(res.AbsErr), mkInt(int32(res.NIntervals)), mkInt(int32(code)), mkInt(int32(g.calls)))
	})
}
