package eval_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// Guards of slice 29: the texts the user sees when the arguments are wrong,
// and the exits taken before a search that would not end.
func TestSlice29Guards(t *testing.T) {
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	got := evalString(t, s, `m <- function(expr) tryCatch({ expr; "ok" }, error = function(e) conditionMessage(e), warning = function(w) paste("W:", conditionMessage(w)));
paste(
 m(optimize(function(x) x, lower = 1, upper = 0)),
 m(optimize(function(x) x, c(0, 1), tol = -1)),
 m(optimize(function(x) "a", c(0, 1))),
 m(uniroot(function(x) x^2 + 1, c(0, 1))),
 m(uniroot(function(x) x, c(1, 0), lower = 3)),
 m(uniroot(function(x) x - 0.3, c(-1, 1), maxiter = -1)),
 m(uniroot(function(x) x - 0.3, c(-1, 1), tol = 0)),
 m(uniroot(function(x) x^3 - 2, c(0, 5), maxiter = 2)),
 m(uniroot(function(x) x^3 - 2, c(0, 5), maxiter = 2, check.conv = TRUE)),
 m(uniroot(function(x) x^2 + 1, c(0, 1), extendInt = "yes", maxiter = 6)),
 m(polyroot(c(1, NA))), m(polyroot("a")), sep = " | ")`)
	want := "'xmin' not less than 'xmax' | invalid 'tol' value | invalid function value in 'optimize' | " +
		"f() values at end points not of opposite sign | lower < upper  is not fulfilled | 'maxiter' must be positive | " +
		"invalid 'tol' value | W: _NOT_ converged in 2 iterations | _NOT_ converged in 2 iterations | " +
		"no sign change found in 6 iterations | invalid polynomial coefficient | unimplemented type 'character' in 'polyroot'\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// Values that only a count or an order shows: the ends of the bracket are not
// evaluated again (R calls f twice for them, once for f.root and iter times in
// the search), the roots come back by increasing modulus and, for a pair, with
// the positive imaginary part first, and a polynomial the iteration cannot
// solve is an error, not a wrong answer. runif(1500) fails in R ("root finding
// code failed"); optimize's PolyrootContext converges on it (a documented
// divergence), and the 1e308 coefficients still fail.
func TestSlice29Values(t *testing.T) {
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	got := evalString(t, s, `n <- 0; z <- uniroot(function(x) { n <<- n + 1; x^2 - 2 }, c(0, 2));
paste(n == z$iter + 3, z$iter,
 paste(round(Re(polyroot(c(24, -50, 35, -10, 1))), 6), collapse = ","),
 paste(round(Im(polyroot(c(1, 0, 1))), 6), collapse = ","),
 paste(round(Mod(polyroot(c(-2, 3, 0, 0, 1))), 4), collapse = ","),
 length(polyroot(5)), length(polyroot(c(0, 0, 0))), length(polyroot(c(7, 0))),
 tryCatch(length(polyroot(c(1e308, 1e308, 1e308))), error = function(e) conditionMessage(e)))`)
	want := "TRUE 6 1,2,3,4 1,-1 0.618,1.4142,1.4142,1.618 0 0 0 root finding code failed"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The documented divergence on a polynomial of degree 1499, which R cannot solve.
// It runs natively only: with the compensated Horner scheme of optimize v0.16.1
// it took 40 s on the wasip1 runner against the session's limit of 30 s.
func TestSlice29LargePolyroot(t *testing.T) {
	skipOnWasm(t)
	if strconv.IntSize == 32 { // 386 CI took 30 s and more for this one search (run 46298017359)
		t.Skip("a degree-1500 search is past the 30 s limit on 32-bit targets")
	}
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	got := evalString(t, s, `paste(tryCatch({ set.seed(1); length(polyroot(runif(1500))) }, error = function(e) conditionMessage(e)))`)
	if want := "1499"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// polyroot polls the session's time limit through its context, so a search
// that outlasts the limit ends with the limit's message.
func TestPolyrootHonoursTimeLimit(t *testing.T) {
	skipOnWasm(t)
	underMemoryLimit(t)
	s := eval.NewSession(eval.Options{MaxVector: 1 << 22, MaxAlloc: 1 << 28, Timeout: 5 * time.Millisecond, MaxDepth: 200})
	start := time.Now()
	refused(t, s, `set.seed(1); polyroot(runif(2000))`, "time limit")
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("ran past the limit: %v", d)
	}
}

// Bombs of slice 29: a degree that would cost cubic time is refused, a search
// that can never change sign stops when its ends stop being finite instead of
// running the iterations it was allowed, and the session stays usable.
func TestSlice29Bombs(t *testing.T) {
	underMemoryLimit(t)
	s := eval.NewSession(eval.Options{MaxVector: 1 << 22, MaxAlloc: 1 << 28, Timeout: 30 * time.Second, MaxDepth: 200})
	refused(t, s, `polyroot(c(1, rep(0, 5000), 1))`, "polynomial degree is too large")
	refused(t, s, `uniroot(function(x) x^2 + 1, c(0, 1), extendInt = "yes", maxiter = 1e9)`, "no sign change found")
	refused(t, s, `uniroot(function(x) 1, c(0, 1), extendInt = "yes", maxiter = 1e9)`, "no sign change found")
	start := time.Now()
	if _, err := s.Eval(`z <- uniroot(function(x) x - 0.3, c(-1, 1), maxiter = 1e12, tol = 1e-300); o <- optimize(function(x) x^2, c(-1, 1), tol = 1e-300)`); err != nil {
		t.Fatalf("huge maxiter or tiny tol: %v", err)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
	if _, err := s.Eval(`polyroot(runif(1500))`); err != nil {
		t.Logf("degree 1499: %v", err) // a refusal is allowed, a hang or a crash is not
	}
}
