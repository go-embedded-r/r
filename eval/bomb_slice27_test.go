package eval_test

import (
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// Bombs of slice 27: the exact rank distributions are refused before any
// allocation when their size exceeds the limits of the build, extreme discrete
// parameters stay bounded, huge recycled results are refused, and the session
// stays usable.
func TestSlice27Bombs(t *testing.T) {
	underMemoryLimit(t)
	small := func() *eval.Session {
		return eval.NewSession(eval.Options{MaxVector: 1 << 17, MaxAlloc: 1 << 28, Timeout: 30 * time.Second, MaxDepth: 200})
	}
	t.Run("rank distributions are refused before allocating", func(t *testing.T) {
		s := small()
		const wil = "cannot allocate the exact distribution of wilcox"
		refused(t, s, `dwilcox(1, 1e5, 1e5)`, wil, "too large")
		refused(t, s, `pwilcox(1, 1e9, 3)`, wil, "too large")
		refused(t, s, `qwilcox(0.5, 1e6, 1e6)`, wil, "too large")
		refused(t, s, `dwilcox(1, 400, 400)`, wil, "too large")
		refused(t, s, `psignrank(1, 1e6)`, "signrank", "too large")
		refused(t, s, `qsignrank(0.5, 1e9)`, "signrank", "too large")
		refused(t, s, `dsignrank(1, 1001)`, "signrank", "too large")
	})
	t.Run("extreme discrete parameters are bounded", func(t *testing.T) {
		s := small()
		start := time.Now()
		for _, src := range []string{
			`qbinom(0.5, 1e15, 0.5)`, `qpois(0.5, 1e300)`, `qpois(1e-300, 1e15)`, `qgeom(1e-300, 1e-300)`,
			`qnbinom(0.5, 1e300, 0.5)`, `qnbinom(0.5, 1e-300, 0.5)`, `qnbinom(0.5, 3, mu = 1e300)`,
			// one hypergeometric CDF costs O(sqrt(N)) terms (1.2 s at N = 2e15 on
			// a fast machine, 40 times that on 32-bit CI), so the quantile is
			// probed at 1e12, which stays bounded without depending on the runner
			`qhyper(0.5, 1e12, 1e12, 1e12)`, `phyper(5, 1e15, 1e15, 1e15)`, `dbinom(5, 1e15, 0.5)`,
			`pbinom(1e300, 1e300, 0.5)`, `dpois(1e300, 1e300)`, `qbinom(-1e300, 10, 0.5, log.p = TRUE)`,
			`ptukey(3, 1e4, 5)`, `qtukey(0.5, 1e4, 3)`, `qtukey(0.5, 3, 1e300)`, `ptukey(1e300, 3, 5)`,
			`qwilcox(0.5, 1e300, 3)`, `pwilcox(2, 3, 1e300)`,
		} {
			// a refusal is a valid answer, a hang or a crash is not
			t0 := time.Now()
			s.Eval(`suppressWarnings(try(` + src + `, silent = TRUE))`)
			t.Logf("%-45s %v", src, time.Since(t0))
		}
		if d := time.Since(start); d > 25*time.Second {
			t.Errorf("extreme parameters took %v", d)
		}
	})
	t.Run("qhyper is bounded", func(t *testing.T) {
		// past the limit on the standard deviation the quantile is refused, as an
		// R-style error and before any sum (the cost of one distribution function
		// is O(sd): 1.7 s at N = 2e15 and 40 times that on 32-bit)
		s := small()
		const lim = "its standard deviation"
		t0 := time.Now()
		refused(t, s, `qhyper(0.5, 1e15, 1e15, 1e15)`, lim, "too large")
		refused(t, s, `qhyper(0.5, 2e15, 2e15, 2e15, lower.tail = FALSE)`, lim, "too large")
		refused(t, s, `qhyper(-1, 1e14, 1e14, 1e14, log.p = TRUE)`, lim, "too large")
		if d := time.Since(t0); d > time.Second {
			t.Errorf("refusals took %v", d)
		}
		// just under the limit it is answered after O(1) distribution functions,
		// and the answer is the median at the mean
		t0 = time.Now()
		res, err := s.Eval(`qhyper(0.5, 2e12, 2e12, 2e12); qhyper(0.1, 2e12, 2e12, 2e12, lower.tail = FALSE)`)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s in %v", res.Output, time.Since(t0))
		if d := time.Since(t0); d > 20*time.Second {
			t.Errorf("a quantile under the limit took %v", d)
		}
		res, err = s.Eval(`q <- qhyper(0.5, 2e12, 2e12, 2e12); p <- phyper(q, 2e12, 2e12, 2e12); p2 <- phyper(q - 1, 2e12, 2e12, 2e12); c(q == 1e12, p >= 0.5, p2 < 0.5)`)
		if err != nil || res.Output != "[1] TRUE TRUE TRUE\n" {
			t.Fatalf("%v %q", err, res.Output)
		}
	})
	t.Run("results that do not fit", func(t *testing.T) {
		s := small()
		const refusal = "cannot allocate vector"
		refused(t, s, `pbinom(1:131073, 200, 0.3)`, refusal, "too large")
		refused(t, s, `qpois(0.5, 1:131073)`, refusal, "too large")
		refused(t, s, `dhyper(1, 5, 5, rep(3, 131073))`, refusal, "too large")
		refused(t, s, `ptukey(numeric(2^31), 3, 5)`, refusal, "too large")
	})
	t.Run("what is allowed still works", func(t *testing.T) {
		s := small()
		res, err := s.Eval(`signif(pbinom(3, 10, 0.5), 6); dsignrank(3, 5); signif(ptukey(3.5, 3, 20), 4)`)
		if err != nil || res.Output == "" {
			t.Fatalf("%v %q", err, res.Output)
		}
	})
}
