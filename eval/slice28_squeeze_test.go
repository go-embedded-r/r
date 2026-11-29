package eval

import "testing"

// The squeezes of rgamma and rpois and the polynomial form of the gamma
// quotient are shortcuts: a value computed without them is the same, so no
// value test can hold them. They are held by their counters instead: over a
// fixed stream each shortcut must be taken, and, being a shortcut, not by
// every draw.
func TestSlice28ShortcutsAreTaken(t *testing.T) {
	const draws = 20000
	r, _ := twin(21)
	for i := 0; i < draws; i++ {
		r.rgamma(2.5, 1)
		r.rgamma(20, 1)
		r.rpois(30)
	}
	for _, c := range []struct {
		name string
		k    int
	}{
		{"rgamma squeeze", takenGammaSqueeze},
		{"rgamma polynomial quotient", takenGammaPoly},
		{"rpois squeeze", takenPoisSqueeze},
	} {
		if n := r.taken[c.k]; n == 0 || n >= 3*draws {
			t.Errorf("%s taken %d times in %d draws of each kind", c.name, n, draws)
		}
	}
}
