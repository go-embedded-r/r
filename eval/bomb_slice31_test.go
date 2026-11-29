package eval_test

import (
	"strings"
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// Bombs and guards of slice 31: a huge 'subdivisions' is refused, an
// integrand that never returns is stopped by the session, an integrand that
// fails unwinds out of Quad and leaves the session usable, and the probe of
// the first call has the length of R's rule.
func TestSlice31Bombs(t *testing.T) {
	underMemoryLimit(t)
	s := eval.NewSession(eval.Options{MaxVector: 1 << 22, MaxAlloc: 1 << 28, Timeout: time.Second, MaxSteps: eval.Unbounded})
	refused(t, s, `integrate(dnorm, 0, 1, subdivisions = 1e9)`, "'subdivisions' is too large")
	refused(t, s, `integrate(dnorm, 0, 1, subdivisions = .Machine$integer.max)`, "'subdivisions' is too large")
	start := time.Now()
	_, err := s.Eval(`integrate(function(x) { repeat {}; x }, 0, 1)`)
	if err == nil || time.Since(start) > 10*time.Second {
		t.Errorf("an endless integrand: err=%v after %v", err, time.Since(start))
	}
	// a hard integrand with the largest allowed limit ends by itself
	start = time.Now()
	r, err := s.Eval(`integrate(function(x) 1/x, 0, 1, subdivisions = 1e6, stop.on.error = FALSE)$message`)
	t.Logf("1/x with 1e6 subdivisions: %v %v after %v", r, err, time.Since(start))
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	// an error in the integrand propagates, a warning is kept
	refused(t, s, `integrate(function(x) stop("boom"), 0, 1)`, "boom")
	// the session is usable after the bombs
	if got := evalString(t, s, `format(integrate(dnorm, -Inf, Inf)$value, digits = 7)`); got != "1" {
		t.Errorf("session after the bombs: %q", got)
	}
}

func TestSlice31Guards(t *testing.T) {
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	// the nodes have R's lengths: 21 on a finite range, 15 on a half-infinite
	// one, and on (-Inf, Inf) too since integrate v0.5.1
	for src, want := range map[string]string{
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); x }; invisible(integrate(f, 0, 1)); n[1]`:            "[1] 21",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); exp(-x) }; invisible(integrate(f, 0, Inf)); n[1]`:    "[1] 15",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); exp(-x^2) }; invisible(integrate(f, -Inf, 0)); n[1]`: "[1] 15",
		// the call counts measured on R 4.6.2 (Linux): one call per rule application,
		// every one with the same number of nodes
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); x^2 }; invisible(integrate(f, 0, 1)); length(n)`:              "[1] 1",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); 1/sqrt(x) }; invisible(integrate(f, 0, 1)); length(n)`:        "[1] 11",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); 1/sqrt(x) }; invisible(integrate(f, 0, 1)); all(n == 21)`:     "[1] TRUE",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); exp(-x) }; invisible(integrate(f, 0, Inf)); length(n)`:        "[1] 5",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); exp(-x) }; invisible(integrate(f, 0, Inf)); all(n == 15)`:     "[1] TRUE",
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); exp(-x^2/2) }; invisible(integrate(f, -Inf, Inf)); unique(n)`: "[1] 15",
		// R 4.6.2 on dnorm over (-Inf, Inf): 10 calls of 15 nodes, 3 subdivisions (QuadBatch of v0.5.1)
		`n <- NULL; f <- function(x) { n <<- c(n, length(x)); dnorm(x) }; z <- integrate(f, -Inf, Inf); paste(length(n), unique(n), z$subdivisions)`: "10 15 3",
		// a zero absolute tolerance leaves the relative one alone, and conversely
		`format(integrate(function(x) x^2, 0, 1, abs.tol = 0, rel.tol = 1e-10)$abs.error < 1e-10)`: `[1] "TRUE"`,
		`integrate(function(x) 1/x, 0, 1, stop.on.error = FALSE)$subdivisions`:                     "[1] 100",
		`integrate(function(x) 1/x, 0, 1, subdivisions = 7, stop.on.error = FALSE)$subdivisions`:   "[1] 7",
		`class(integrate(function(x) x, 0, 1))`:                                                    `[1] "integrate"`,
	} {
		want = strings.Trim(strings.TrimPrefix(want, "[1] "), `"`)
		if got := evalString(t, s, "as.character({"+src+"})"); got != want {
			t.Errorf("%s: got %s, want %s", src, got, want)
		}
	}
	refused(t, s, `integrate(function(x) "a", 0, 1)`, "wrong length")
	refused(t, s, `integrate(function(x) rep("a", length(x)), 0, 1)`, "wrong type")
	refused(t, s, `integrate(function(x) rep(TRUE, length(x)), 0, 1)`, "wrong type")
	refused(t, s, `integrate(function(x) rep(NaN, length(x)), 0, 1)`, "non-finite function value")
	refused(t, s, `integrate(function(x) ifelse(x > 0.5, NA_real_, 1), 0, 1)`, "non-finite function value")
	if got := evalString(t, s, `tryCatch(integrate(function(x) 1/x, 0, 1), error = function(e) deparse(conditionCall(e)))`); !strings.Contains(got, "integrate(") {
		t.Errorf("the error call: %s", got)
	}
}
