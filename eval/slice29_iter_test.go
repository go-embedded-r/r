package eval

import "testing"

// The sweeps of polyroot are bounded: a polynomial that needs more than the
// allowed sweeps is an error, never roots that did not converge; and a
// polynomial without a root to find gives an empty, non-nil answer.
func TestSlice29PolyRootsIterationBound(t *testing.T) {
	a := []complex128{-6, 11, -6, 1}
	if _, msg := polyRoots(a, func() {}, 1); msg != "root finding code failed" {
		t.Errorf("one sweep: msg %q", msg)
	}
	if r, msg := polyRoots(a, func() {}, maxRootIter); msg != "" || len(r) != 3 {
		t.Errorf("full sweeps: %v %q", r, msg)
	}
	for _, c := range [][]complex128{nil, {0}, {5}, {0, 0, 0}} {
		if r, msg := polyRoots(c, func() {}, maxRootIter); r == nil || len(r) != 0 || msg != "" {
			t.Errorf("%v: %v %q", c, r, msg)
		}
	}
}
