package eval

import (
	"math"
	"testing"
)

// The mass outside the support, and at an infinite x, is 0 (log: -Inf) for
// every table, whichever layer answers it.
func TestSlice27OutsideSupport(t *testing.T) {
	inf := math.Inf(1)
	g := newG27()
	for _, x := range []float64{inf, -inf, -1, 11} {
		chk(t, "dbinom outside", valBinom(g.ctx, kindD, x, []float64{10, .5}, true, false), 0)
		chk(t, "dbinom outside log", valBinom(g.ctx, kindD, x, []float64{10, .5}, true, true), -inf)
		chk(t, "dhyper outside", valHyper(g.ctx, kindD, x, []float64{5, 5, 6}, true, false), 0)
	}
	for _, x := range []float64{inf, -inf, -1, 56} {
		chk(t, "dsignrank outside", valSignrank(g.ctx, kindD, x, []float64{10}, true, false), 0)
		chk(t, "dsignrank outside log", valSignrank(g.ctx, kindD, x, []float64{10}, true, true), -inf)
	}
	for _, x := range []float64{inf, -inf, -1, 13} {
		chk(t, "dwilcox outside", valWilcox(g.ctx, kindD, x, []float64{3, 4}, true, false), 0)
		chk(t, "dwilcox outside log", valWilcox(g.ctx, kindD, x, []float64{3, 4}, true, true), -inf)
	}
	// a negative size or mean is NaN in the mu form, also where the other
	// parameter is a point mass (found by the fuzz, seed 44)
	nan := math.NaN()
	for _, k := range []distKind{kindD, kindP} {
		chk(t, "nbinom size<0 mu=0", valNbinom(g.ctx, k, -1, []float64{-1, 0, 1}, true, false), nan)
		chk(t, "nbinom size<0 mu>0", valNbinom(g.ctx, k, 1, []float64{-1, 2, 1}, true, false), nan)
		chk(t, "nbinom size>0 mu<0", valNbinom(g.ctx, k, 1, []float64{3, -1, 1}, true, false), nan)
	}
	chk(t, "qnbinom size>0 mu<0", valNbinom(g.ctx, kindQ, .5, []float64{3, -1, 1}, true, false), nan)
	chk(t, "dbinom p=NaN", valBinom(g.ctx, kindD, 1, []float64{10, math.NaN()}, true, false), math.NaN())
	chk(t, "pbinom p=NaN", valBinom(g.ctx, kindP, 1, []float64{10, math.NaN()}, true, false), math.NaN())
}
