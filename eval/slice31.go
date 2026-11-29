package eval

import (
	"errors"
	"math"

	integrate "github.com/go-numerics/integrate"
)

// Slice 31 (M4): integrate, bound to go-numerics/integrate v0.5.0 QuadBatch
// (QUADPACK's QAGS on finite ranges, QAGI on infinite ones). The argument
// handling, the messages and the print method are R code in
// eval/baselib/slice31a.R, written from ?integrate.
//
// R calls the integrand with a vector of nodes per rule application (21 for a
// finite range, 15 for a half-infinite one); QuadBatch hands over exactly
// those nodes, in the original x, and the integrand is called once with each
// vector. On (-Inf, Inf) QuadBatch passes 30 nodes (the 15 and their mirror
// images) in one call where R passes 15 in two.

// maxIntegrateLimit bounds 'subdivisions': Quad allocates a few float64 per
// subinterval.
const maxIntegrateLimit = 1 << 20

// integrandFail is the panic that unwinds Quad out of a refused integrand;
// code is -1 (wrong length), -2 (wrong type) or -3 (non-finite value).
type integrandFail struct{ code int }

type integrand struct {
	s     *Session
	fn    Value
	calls int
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

// eval is one call of the integrand with the nodes of one rule application,
// as R makes it: a fresh vector (the caller reuses xs), answered by a vector of
// the same length.
func (g *integrand) eval(xs, ys []float64) {
	g.s.checkInterrupt()
	g.calls++
	arg := make([]float64, len(xs))
	copy(arg, xs)
	copy(ys, g.values(g.s.callFunction(g.fn, []Value{&Double{V: arg}}), len(xs)))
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
		g := &integrand{s: s, fn: c.args[0]}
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
			res, err = integrate.QuadBatch(g.eval, lo, hi, opts)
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
