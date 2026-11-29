package eval

import (
	"fmt"
	"math"
	"math/big"
	"testing"
	"time"
)

// Slice 31 against exact integrals refined in 320-bit arithmetic (the bound of
// docs/m4-plan.md row 31): the true error of `integrate` is within the
// tolerance requested, and abs.error bounds it. The exact values are closed
// forms (rationals, pi, exp, sin, tanh) built with math/big, sharing no code
// with the binding.

func s31F(x float64) *big.Float { return new(big.Float).SetPrec(expPrec).SetFloat64(x) }
func s31I(n int64) *big.Float   { return new(big.Float).SetPrec(expPrec).SetInt64(n) }

func s31Pi() *big.Float {
	p, _, _ := big.ParseFloat("3.14159265358979323846264338327950288419716939937510582097494459230781640628620899862803482534211706798", 10, expPrec, big.ToNearestEven)
	return p
}

// s31Sin is sin(x) by its Taylor series, enough terms for |x| up to a few
// hundred in 320 bits plus the cancellation.
func s31Sin(x *big.Float) *big.Float {
	sum, term := s31F(0), new(big.Float).SetPrec(expPrec).Set(x)
	x2 := new(big.Float).SetPrec(expPrec).Mul(x, x)
	for k := 1; k < 2000; k += 2 {
		sum.Add(sum, term)
		term.Mul(term, x2)
		term.Quo(term, s31I(int64((k+1)*(k+2))))
		term.Neg(term)
		if term.Sign() == 0 || (term.MantExp(nil) < -expPrec-20 && k > 2*int(x.MantExp(nil))) {
			break
		}
	}
	return sum
}

func s31Tanh(y *big.Float) *big.Float {
	e := bigExp(new(big.Float).SetPrec(expPrec).Mul(y, s31I(2)))
	num := new(big.Float).SetPrec(expPrec).Sub(e, s31I(1))
	den := new(big.Float).SetPrec(expPrec).Add(e, s31I(1))
	return num.Quo(num, den)
}

func s31Sqrt(x *big.Float) *big.Float { return new(big.Float).SetPrec(expPrec).Sqrt(x) }

func s31Quo(a, b *big.Float) *big.Float { return new(big.Float).SetPrec(expPrec).Quo(a, b) }
func s31Mul(a, b *big.Float) *big.Float { return new(big.Float).SetPrec(expPrec).Mul(a, b) }
func s31Add(a, b *big.Float) *big.Float { return new(big.Float).SetPrec(expPrec).Add(a, b) }

type s31Case struct {
	name   string
	fn     string // R: function(x), vectorised
	lo, hi string
	exact  func() *big.Float
}

var s31Cases = []s31Case{
	// endpoint singularities
	{"x^-1/2", "function(x) 1/sqrt(x)", "0", "1", func() *big.Float { return s31I(2) }},
	{"x^-9/10", "function(x) x^-0.9", "0", "1", func() *big.Float { return s31I(10) }},
	{"log", "function(x) log(x)", "0", "1", func() *big.Float { return s31I(-1) }},
	{"log^2", "function(x) log(x)^2", "0", "1", func() *big.Float { return s31I(2) }},
	{"sqrt endpoint 1", "function(x) 1/sqrt(1 - x)", "0", "1", func() *big.Float { return s31I(2) }},
	// oscillatory
	{"cos 20x", "function(x) cos(20 * x)", "0", "1", func() *big.Float { return s31Quo(s31Sin(s31I(20)), s31I(20)) }},
	{"cos 50x", "function(x) cos(50 * x)", "0", "1", func() *big.Float { return s31Quo(s31Sin(s31I(50)), s31I(50)) }},
	{"exp(-x) cos 10x", "function(x) exp(-x) * cos(10 * x)", "0", "Inf", func() *big.Float { return s31Quo(s31I(1), s31I(101)) }},
	// infinite ranges
	{"x exp(-x)", "function(x) x * exp(-x)", "0", "Inf", func() *big.Float { return s31I(1) }},
	{"1/(1+x^2)", "function(x) 1/(1 + x^2)", "-Inf", "Inf", s31Pi},
	{"exp(-x^2)", "function(x) exp(-x^2)", "-Inf", "Inf", func() *big.Float { return s31Sqrt(s31Pi()) }},
	{"exp(-x)/sqrt(x)", "function(x) exp(-x)/sqrt(x)", "0", "Inf", func() *big.Float { return s31Sqrt(s31Pi()) }},
	{"1/((1+x) sqrt(x))", "function(x) 1/((x + 1) * sqrt(x))", "0", "Inf", s31Pi},
	{"1/x^2", "function(x) 1/x^2", "1", "Inf", func() *big.Float { return s31I(1) }},
	{"exp(x)", "function(x) exp(x)", "-Inf", "0", func() *big.Float { return s31I(1) }},
	// peaks
	{"sech^2 peak", "function(x) 1/cosh(100 * (x - 0.3))^2", "0", "1", func() *big.Float {
		c := s31F(0.3)
		a := s31Tanh(s31Mul(s31I(100), new(big.Float).SetPrec(expPrec).Sub(s31I(1), c)))
		b := s31Tanh(s31Mul(s31I(100), c))
		return s31Quo(s31Add(a, b), s31I(100))
	}},
	{"narrow sech^2", "function(x) 1/cosh(1000 * (x - 0.5))^2", "0", "1", func() *big.Float {
		return s31Quo(s31Mul(s31I(2), s31Tanh(s31I(500))), s31I(1000))
	}},
}

func TestSlice31OracleBound(t *testing.T) {
	// the first tolerance is R's default, 1.22e-4; the second is tight
	for _, tol := range []string{"", ", rel.tol = 1e-10, abs.tol = 1e-10"} {
		for _, c := range s31Cases {
			v := s29Floats(t, fmt.Sprintf("r <- integrate(%s, %s, %s%s); c(r$value, r$abs.error)", c.fn, c.lo, c.hi, tol))
			ex := c.exact()
			bound := 1.220703125e-4
			if tol != "" {
				bound = 1e-10
			}
			xf, _ := ex.Float64()
			errTrue := new(big.Float).SetPrec(expPrec).Sub(s31F(v[0]), ex)
			e, _ := errTrue.Abs(errTrue).Float64()
			want := math.Max(bound, bound*math.Abs(xf))
			// abs.error bounds the true error up to the rounding of the sum
			slack := 4 * 2.220446049250313e-16 * math.Abs(xf)
			t.Logf("%-20s tol%-3q value %.17g exact %.17g true err %.2e abs.error %.2e", c.name, tol, v[0], xf, e, v[1])
			if e > want {
				t.Errorf("%s%s: true error %.3e exceeds the tolerance %.3e", c.name, tol, e, want)
			}
			if e > v[1]+slack {
				t.Errorf("%s%s: true error %.3e exceeds abs.error %.3e", c.name, tol, e, v[1])
			}
		}
	}
}

// subdivisions, stop.on.error and the messages: the failures are QUADPACK's
// own codes.
func TestSlice31Failures(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	for src, want := range map[string]string{
		`integrate(function(x) 1/x, 0, 1, stop.on.error = FALSE)$message`:                                          "maximum number of subdivisions reached",
		`integrate(function(x) x^2, 0, Inf, stop.on.error = FALSE)$message`:                                        "the integral is probably divergent",
		`integrate(function(x) sin(1/x), 0, 1, subdivisions = 5, stop.on.error = FALSE)$message`:                   "maximum number of subdivisions reached",
		`integrate(function(x) x, 0, 1, rel.tol = 1e-20, stop.on.error = FALSE)$message`:                           "roundoff error was detected",
		`integrate(sin, -Inf, 0, stop.on.error = FALSE)$message`:                                                   "roundoff error is detected in the extrapolation table",
		`tryCatch(integrate(function(x) 1, 0, 1), error = function(e) conditionMessage(e))`:                        "evaluation of function gave a result of wrong length",
		`tryCatch(integrate(function(x) rep(NA_real_, length(x)), 0, 1), error = function(e) conditionMessage(e))`: "non-finite function value",
	} {
		r, err := s.Eval(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := asStrings(r.Value); len(got) != 1 || got[0].S != want {
			t.Errorf("%s: got %v, want %q", src, got, want)
		}
	}
}
