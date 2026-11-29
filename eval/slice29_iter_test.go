package eval

import (
	"context"
	"testing"
)

// A polynomial without a root to find gives an empty, non-nil answer, and a
// done context ends the search with its own message, never roots.
func TestSlice29PolyRootsEdges(t *testing.T) {
	a := []complex128{-6, 11, -6, 1}
	if r, msg := polyRoots(context.Background(), a); msg != "" || len(r) != 3 {
		t.Errorf("cubic: %v %q", r, msg)
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if r, msg := polyRoots(done, a); r != nil || msg != context.Canceled.Error() {
		t.Errorf("cancelled: %v %q", r, msg)
	}
	for _, c := range [][]complex128{nil, {0}, {5}, {0, 0, 0}} {
		if r, msg := polyRoots(context.Background(), c); r == nil || len(r) != 0 || msg != "" {
			t.Errorf("%v: %v %q", c, r, msg)
		}
	}
}
