package eval

import (
	"strings"
	"testing"
	"time"
)

// A zero relative tolerance switches that criterion off (Quad reads a zero as
// "default" and a negative as "off"): only the absolute one stops the
// refinement. With the default relative tolerance the integrand below stops
// with abs.error 0.38; with the criterion off it is driven under 1e-3.
func TestSlice31ZeroRelTol(t *testing.T) {
	v := s29Floats(t, `r <- integrate(function(x) 1e8 * cos(300 * x)^2, 0, 1, rel.tol = 0, abs.tol = 1e-3); c(r$value, r$abs.error)`)
	if v[1] > 1e-3 || v[1] <= 0 {
		t.Errorf("rel.tol = 0: value %v abs.error %v", v[0], v[1])
	}
}

// The same with a zero absolute tolerance: only the relative one stops it, so
// a tiny integrand is refined (with the default absolute tolerance of 1.49e-8
// it would stop at once with abs.error 5e-9).
func TestSlice31ZeroAbsTol(t *testing.T) {
	v := s29Floats(t, `r <- integrate(function(x) 1e-6 * sqrt(x), 0, 1, rel.tol = 1e-6, abs.tol = 0); c(r$value, r$abs.error)`)
	if v[1] > 1e-15 || v[1] <= 0 {
		t.Errorf("abs.tol = 0: value %v abs.error %v", v[0], v[1])
	}
}

// The builtin `..integrate` keeps its own refusal of a NaN limit, for a caller
// that reaches it without the R wrapper (which refuses it first).
func TestSlice31NaNLimit(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	for _, src := range []string{
		`..integrate(function(x) x, NaN, 1, 100L, 1e-4, 1e-4)`,
		`..integrate(function(x) x, 0, NaN, 100L, 1e-4, 1e-4)`,
	} {
		_, err := s.Eval(src)
		if err == nil || !strings.Contains(err.Error(), "a limit is NA or NaN") {
			t.Errorf("%s: got %v", src, err)
		}
	}
}
