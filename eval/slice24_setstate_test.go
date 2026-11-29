package eval

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-ndarray/ndarray/random"
)

// ndarray v0.47.0 made SetState return an error for a position outside
// [0, 624]. The loaders normalise first, so the refusal is reached only by a
// bug; these tests force it to prove it is not swallowed.
func TestRngSetStateRefusalIsNotSwallowed(t *testing.T) {
	old := rngSetState
	defer func() { rngSetState = old }()
	rngSetState = func(*random.MT19937, random.MT19937State) error { return errors.New("forced") }

	func() {
		defer func() {
			r := recover()
			if s, _ := r.(string); !strings.Contains(s, "forced") {
				t.Fatalf("rngSeed did not panic with the refusal: %v", r)
			}
		}()
		rngSeed(new(random.MT19937), 1)
	}()

	rngSetState = old
	s := NewSession(Options{MaxVector: 1 << 20, MaxAlloc: 1 << 26, Timeout: 30 * time.Second})
	if _, err := s.Eval(`set.seed(1); .Random.seed -> s0`); err != nil {
		t.Fatal(err)
	}
	rngSetState = func(*random.MT19937, random.MT19937State) error { return errors.New("forced") }
	_, err := s.Eval(`runif(1)`)
	if err == nil || !strings.Contains(err.Error(), "could not be loaded: forced") {
		t.Fatalf("rngLoad did not report the refusal: %v", err)
	}
}

// The normalised position is always one the generator accepts.
func TestRngLoadPositionsAreAccepted(t *testing.T) {
	s := NewSession(Options{MaxVector: 1 << 20, MaxAlloc: 1 << 26, Timeout: 30 * time.Second})
	for _, p := range []string{"0L", "1L", "623L", "624L", "625L", "626L", "2147483647L"} {
		src := `set.seed(1); s <- .Random.seed; s[2] <- ` + p + `; .Random.seed <- s; length(runif(2))`
		if _, err := s.Eval(src); err != nil {
			t.Errorf("position %s: %v", p, err)
		}
	}
}
