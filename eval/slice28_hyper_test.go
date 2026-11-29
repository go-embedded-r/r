package eval

import (
	"math"
	"runtime"
	"testing"

	"github.com/go-statistics/stats"
)

// The stepped quantile of a large hypergeometric law (hyperQuantile) answers
// what the general search (discQ) answers, in every tail, at the ends and for
// invalid probabilities, whatever the guess: the guess comes from the
// parameters passed beside the law, so a test pushes it too low, too high and
// beyond the step budget by passing others.
func TestSlice28HyperQuantileMatchesSearch(t *testing.T) {
	type law struct{ m, n, k float64 }
	cases := []law{{3e9, 2e9, 1e9}, {1e9, 5e9, 3e9}, {1e5, 3e9, 2e9}, {40, 2e9, 1e9}, {2e9, 40, 1e9}}
	probs := []float64{1e-300, 1e-200, 1e-13, 1e-8, 0.001, 0.2, 0.5, 0.9, 0.999999, 1 - 1e-13, 1 - 1e-16, 0, 1, -1, 2, math.NaN()}
	logs := []float64{-800, -700, -30, -1, -1e-9, 0, -math.MaxFloat64, math.Inf(-1), 1, math.NaN()}
	// Under WebAssembly this search is the slowest test of the package and the
	// suite sits near the CI timeout (a main run timed out at 10 minutes): the
	// native run holds all the cases, the wasm run one law and one guess (two laws and two guesses took 56 s
	// under wazero on an arm64 laptop, so the full test is estimated at 280 s).
	wasm := runtime.GOOS == "wasip1" || runtime.GOOS == "js"
	if wasm {
		cases = cases[:1]
	}
	for _, c := range cases {
		h, err := stats.NewHypergeometric(int64(c.m+c.n), int64(c.m), int64(c.k), 0)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := h.Support()
		// guess parameters: the true ones, a law with the mean at either end of the
		// support, and a law with a mean 1e4 sd away
		guesses := []law{c, {c.k, c.n + c.m, c.k}, {1, c.n + c.m, 1}, {c.m, c.n, c.k / 2}}
		if wasm {
			guesses = guesses[:1]
		}
		for gi, g := range guesses {
			for _, lower := range []bool{true, false} {
				check := func(p float64, logp bool) {
					got := hyperQuantile(h, g.m, g.n, g.k, lo, hi, p, lower, logp)
					want := discQ(h, lo, hi, p, lower, logp, fuzzHyp, [3]float64{})
					if got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
						// the one tolerated difference: the threshold falls within the
						// rounding of the distribution function (the stepped sum and the
						// direct one differ by 1e-14 relative), and the answers are
						// adjacent
						if !logp && math.Abs(got-want) == 1 {
							j := math.Min(got, want)
							c, pp := h.CDF(j), p*(1-fuzzHyp)
							if !lower {
								c, pp = h.SF(j), p*(1+fuzzHyp)
							}
							if math.Abs(c-pp) < 1e-13*pp {
								return
							}
						}
						t.Errorf("%v guess %d p=%v log=%v lower=%v: stepped %v, search %v", c, gi, p, logp, lower, got, want)
					}
				}
				for _, p := range probs {
					check(p, false)
				}
				for _, p := range logs {
					check(p, true)
				}
			}
		}
	}
	if sd := hyperSD(5, 5, 5); sd <= 0 || hyperSD(0, 0, 0) != 0 || hyperSD(1, 0, 1) != 0 {
		t.Errorf("hyperSD = %v", sd)
	}
}

// evalCount counts the distribution function evaluations (each costs O(sd)).
type evalCount struct {
	discDist
	n    int
	bias float64
}

func (e *evalCount) CDF(k float64) float64 { e.n++; return e.discDist.CDF(k) + e.bias }
func (e *evalCount) SF(k float64) float64  { e.n++; return e.discDist.SF(k) }

// A guess within the step budget costs one evaluation of the distribution
// function, on either side of the answer and in either tail, and the walk down
// stops at the low end of the support even when the rounding of the
// distribution function there leaves a residue above the threshold.
func TestSlice28HyperQuantileEvaluations(t *testing.T) {
	const m, n, k = 3e9, 2e9, 1e9
	h, err := stats.NewHypergeometric(m+n, m, k, 0)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := h.Support()
	for _, dm := range []float64{-250, 250} {
		for _, lower := range []bool{true, false} {
			e := &evalCount{discDist: h}
			got := hyperQuantile(e, m+dm, n, k, lo, hi, 0.5, lower, false)
			want := discQ(h, lo, hi, 0.5, lower, false, fuzzHyp, [3]float64{})
			if got != want || e.n != 1 {
				t.Errorf("dm=%v lower=%v: %v after %d evaluations, want %v after 1", dm, lower, got, e.n, want)
			}
		}
	}
	small, err := stats.NewHypergeometric(2e9+40, 40, 1e9, 0)
	if err != nil {
		t.Fatal(err)
	}
	slo, shi := small.Support()
	e := &evalCount{discDist: small, bias: 1e-18}
	if got := hyperQuantile(e, 1e9, 1e9, 1e9, slo, shi, 1e-200, true, false); got != slo {
		t.Errorf("answer %v at the low end %v", got, slo)
	}
	if e.n != 1 {
		t.Errorf("%d evaluations at the low end, want 1", e.n)
	}
}

// flatLaw is uniform on 0..40 (the mass 1/41), with a residue of 1e-3 on the
// distribution function: walking down from the top, the value at the low end
// stays above a tiny threshold, so only the support's end stops the walk.
type flatLaw struct {
	discDist
	n int
}

func (f *flatLaw) PMF(k float64) float64 {
	if k < 0 || k > 40 {
		return 0
	}
	return 1.0 / 41
}
func (f *flatLaw) CDF(k float64) float64 { f.n++; return (k+1)/41 + 1e-3 }
func (f *flatLaw) SF(k float64) float64  { f.n++; return (40 - k) / 41 }

func TestSlice28HyperQuantileStopsAtTheSupport(t *testing.T) {
	f := &flatLaw{}
	if got := hyperQuantile(f, 1e9, 1e9, 1e9, 0, 40, 1e-200, true, false); got != 0 || f.n != 1 {
		t.Errorf("answer %v after %d evaluations, want 0 after 1", got, f.n)
	}
}
