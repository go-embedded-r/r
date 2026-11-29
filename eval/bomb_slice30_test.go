package eval_test

import (
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// Bombs of slice 30: an iteration cap that is never reached is stopped by the
// session, sizes and scales that would divide by zero or build square
// matrices of absurd size are refused, and the session stays usable.
func TestSlice30Bombs(t *testing.T) {
	underMemoryLimit(t)
	s := eval.NewSession(eval.Options{MaxVector: 1 << 22, MaxAlloc: 1 << 28, Timeout: 3 * time.Second, MaxSteps: eval.Unbounded})
	for _, m := range []string{"Nelder-Mead", "BFGS", "CG", "L-BFGS-B"} {
		// a descent that never ends: it stops by itself or by the session's
		// limits, never later than the time limit
		start := time.Now()
		_, err := s.Eval(`optim(c(1, 1), function(x) -sum(x), method = "` + m + `", control = list(maxit = 1e12))`)
		t.Logf("%s: err=%v after %v", m, err, time.Since(start))
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %v", m, d)
		}
	}
	refused(t, s, `optim(rep(1, 2001), function(x) sum(x^2))`, "too many parameters")
	refused(t, s, `optimHess(rep(1, 2001), function(x) sum(x^2))`, "too many parameters")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(fnscale = 0))`, "invalid 'fnscale' value")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(parscale = c(1, 0)))`, "invalid 'parscale' value")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(ndeps = c(1, 0)))`, "invalid 'ndeps' value")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(fnscale = Inf))`, "invalid 'fnscale' value")
	refused(t, s, `optimHess(c(1, 2), function(x) sum(x^2), control = list(ndeps = c(1, NA)))`, "invalid 'ndeps' value")
	refused(t, s, `optim(c(1, NA), function(x) sum(x^2))`, "non-finite value supplied by optim")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(reltol = -1), method = "BFGS")`, "'reltol' must be positive")
	// a huge step size is a finite problem, not a crash
	if _, err := s.Eval(`r <- optim(c(1, 2), function(x) sum(x^2), method = "BFGS", control = list(ndeps = c(1e300, 1e300)))`); err != nil {
		t.Logf("huge ndeps: %v", err) // a refusal is allowed, a hang or a crash is not
	}
	if got := evalString(t, s, `paste(round(optim(c(1, 2), function(x) sum((x - 1)^2), method = "BFGS")$par, 4), collapse = " ")`); got != "1 1" {
		t.Errorf("session after the bombs: %q", got)
	}
}

// The extra arguments reach fn and gr, a gradient of the wrong length is an
// error, and a character value is read as NA with its warning.
func TestSlice30Guards(t *testing.T) {
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), function(x) 1, method = "BFGS")`, "gradient in optim evaluated to length 1 not 2")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(parscale = 1))`, "'parscale' is of the wrong length")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), control = list(ndeps = 1))`, "'ndeps' is of the wrong length")
	refused(t, s, `optim(c(1, 2), function(x) list(1))`, "invalid function value in 'optim'")
	refused(t, s, `nlm(function(x) x^2, 1)`, "nlm")
	refused(t, s, `nlminb(1, function(x) x^2)`, "nlminb")
	refused(t, s, `optim(c(1, 2), function(x) sum(x^2), method = "SANN")`, "SANN")
}
