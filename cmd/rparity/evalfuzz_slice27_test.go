package main

import (
	"math/rand"
	"strings"
	"testing"
)

// The generator's branch probabilities are what makes the fuzz reach the
// edges, so each is asserted as a population over many draws.
func TestFuzzSlice27Shapes(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	var tukey, other, ptukey, qtukey, edge, plain, edgeTok, plainTok, scalar, vector int
	for i := 0; i < 4000; i++ {
		s := fuzzSlice27(r)
		if strings.HasPrefix(s, "# tukey") {
			tukey++
			if strings.Contains(s, "ptukey(qtukey(") {
				qtukey++
			} else {
				ptukey++
			}
			continue
		}
		other++
		hasTok := strings.Contains(s, "NA") || strings.Contains(s, "Inf")
		if strings.Contains(s, ", 6) # libm") {
			edge++
			if hasTok {
				edgeTok++
			}
		} else if strings.Contains(s, ", 9) # libm") {
			plain++
			if hasTok {
				plainTok++
			}
		} else {
			t.Fatalf("unexpected case %q", s)
		}
		if strings.HasPrefix(s, "# signrank") {
			call := s[strings.Index(s, "signif(")+7:]
			call = call[strings.Index(call, "(")+1:]
			if strings.HasPrefix(call, "c(") {
				vector++
			} else {
				scalar++
			}
		}
	}
	frac := func(a, b int) float64 { return float64(a) / float64(a+b) }
	if f := frac(tukey, other); f < 0.07 || f > 0.18 {
		t.Errorf("tukey share %.3f, want about 1/8", f)
	}
	if f := frac(edge, plain); f < 0.18 || f > 0.32 {
		t.Errorf("edge share %.3f, want about 1/4", f)
	}
	if plainTok != 0 {
		t.Errorf("%d non-edge cases hold an edge value", plainTok)
	}
	if f := frac(edgeTok, edge-edgeTok); f < 0.3 || f > 0.99 {
		t.Errorf("edge cases holding an edge value: %.3f", f)
	}
	if f := frac(ptukey, qtukey); f < 0.4 || f > 0.6 {
		t.Errorf("ptukey share %.3f, want about 1/2", f)
	}
	if f := frac(scalar, vector); f < 0.15 || f > 0.35 {
		t.Errorf("scalar share of a vector draw %.3f, want about 1/4", f)
	}
}
