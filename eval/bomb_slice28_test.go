package eval_test

import (
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// A zero-length parameter gives NA with a warning and draws nothing, and an
// invalid rwilcox size is NaN (not a crash), asserted at the R level.
func TestSlice28EmptyParameterIsNA(t *testing.T) {
	s := eval.NewSession(eval.Options{Timeout: 30 * time.Second})
	got := evalString(t, s, `set.seed(3); a <- suppressWarnings(rbinom(2, 5, logical(0))); `+
		`w <- tryCatch(rbinom(2, 5, logical(0)), warning = function(w) conditionMessage(w)); `+
		`paste(paste(a, collapse = ","), w, rwilcox(1, NaN, 3), rwilcox(1, -1, 3), rwilcox(1, 3, NaN), rwilcox(1, 3, -1))`)
	if want := "NA,NA NAs produced NA NA NA NA"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Bombs of slice 28: the samplers refuse what would allocate or loop without
// bound, extreme parameters stay bounded in time, and the session stays usable.
func TestSlice28Bombs(t *testing.T) {
	underMemoryLimit(t)
	small := func() *eval.Session {
		return eval.NewSession(eval.Options{MaxVector: 1 << 17, MaxAlloc: 1 << 28, Timeout: 30 * time.Second, MaxDepth: 200})
	}
	t.Run("refused before allocating or looping", func(t *testing.T) {
		s := small()
		refused(t, s, `rwilcox(1, 1e9, 1e9)`, "cannot allocate vector", "too large")
		refused(t, s, `rhyper(1, 1e15, 1e15, 1e15)`, "its standard deviation")
		refused(t, s, `rbinom(1e12, 5, .5)`, "vector", "too large", "limit")
		refused(t, s, `rpois(1e12, 5)`, "vector", "too large", "limit")
		refused(t, s, `rmultinom(1e12, 5, c(1, 2))`, "invalid first argument", "vector", "too large", "limit")
		refused(t, s, `rmultinom(1e5, 5, rep(1, 1e5))`, "vector", "too large", "limit")
	})
	t.Run("extreme parameters are bounded", func(t *testing.T) {
		s := small()
		start := time.Now()
		for _, src := range []string{
			`rsignrank(1, 2^27)`, `rbinom(1, 1e15, .5)`, `rbinom(1, 2^31, 1e-9)`, `rpois(1, 1e15)`, `rpois(1, 1e300)`,
			`rgamma(1, 1e-300)`, `rgamma(1, 1e300)`, `rbeta(1, 1e-300, 1e-300)`, `rbeta(1, 1e300, 1e300)`,
			`rbeta(1, 1e-300, 1e300)`, `rnbinom(1, 1e300, .5)`, `rnbinom(1, 1e-300, .5)`, `rgeom(1, 1e-300)`,
			`rchisq(1, 1e300)`, `rt(1, 1e-300)`, `rf(1, 1e-300, 1e-300)`, `rweibull(1, 1e-300)`, `rweibull(1, 1e300)`,
			`rmultinom(1, 2^31 - 1, c(1, 1e-300))`, `rmultinom(1, 1e15, c(1, 2))`, `rhyper(1, 2^31, 5, 3)`,
			`rhyper(1, 1e9, 1e9, 1e9)`, `rwilcox(1, 5e7, 5e7)`, `rexp(1, 1e-300)`, `rcauchy(1, 1e300, 1e300)`,
		} {
			// a refusal is a valid answer, a hang or a crash is not
			t0 := time.Now()
			s.Eval(`suppressWarnings(try(` + src + `, silent = TRUE))`)
			t.Logf("%-45s %v", src, time.Since(t0))
		}
		if d := time.Since(start); d > 25*time.Second {
			t.Errorf("extreme parameters took %v", d)
		}
		if res, err := s.Eval(`set.seed(1); rbinom(1, 10, .5)`); err != nil || res.Value == nil {
			t.Fatalf("session unusable: %v", err)
		}
	})
}
