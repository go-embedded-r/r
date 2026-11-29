package eval

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// Slice 32b: optim(method = "SANN"), nlm and nlminb against the known optima
// of the MGH problems of slice 30 (the minimisers and values there), with the
// bound |f - f*| <= 1e-6 (1 + |f*|) of the brief. Iterates and counts are not
// compared with R's (the goldens compare the observable ones).

// the four zero-residual problems: Brown and Dennis is left out, its optimum
// is refined only inside TestSlice30MGHBound.
func s32Problems() []mgh { return mghProblems[:4] }

// nlmWith runs nlm with the function fn, optionally with the gradient gr
// attached as the attribute, and returns c(estimate, minimum, code).
func nlmWith(t *testing.T, p mgh, withGrad bool) []float64 {
	t.Helper()
	fn := p.fn
	if withGrad {
		fn = fmt.Sprintf("function(x) { v <- (%s)(x); attr(v, 'gradient') <- (%s)(x); v }", p.fn, p.gr)
	}
	return s30Run(t, fmt.Sprintf("r <- nlm(%s, %s, iterlim = 500); c(r$estimate, r$minimum, r$code)", fn, p.start))
}

func TestSlice32bNlmBound(t *testing.T) {
	for _, p := range s32Problems() {
		for _, withGrad := range []bool{false, true} {
			v := nlmWith(t, p, withGrad)
			n := len(p.xstar)
			fbound := 1e-6 * (1 + math.Abs(p.fstar))
			got := math.Abs(v[n] - p.fstar)
			code := v[n+1]
			t.Logf("nlm %-10s gradient=%-5v |f-f*| %.3g (bound %.3g) code %v", p.name, withGrad, got, fbound, code)
			if got > fbound || (code != 1 && code != 2) {
				t.Errorf("nlm %s gradient=%v: |f-f*| = %.3g (bound %.3g), code %v", p.name, withGrad, got, fbound, code)
			}
		}
	}
}

func TestSlice32bNlminbBound(t *testing.T) {
	for _, p := range s32Problems() {
		for _, withGrad := range []bool{false, true} {
			gr := "NULL"
			if withGrad {
				gr = p.gr
			}
			v := s30Run(t, fmt.Sprintf("r <- nlminb(%s, %s, %s, control = list(eval.max = 2000, iter.max = 1000)); c(r$par, r$objective, r$convergence)", p.start, p.fn, gr))
			n := len(p.xstar)
			fbound := 1e-6 * (1 + math.Abs(p.fstar))
			got := math.Abs(v[n] - p.fstar)
			t.Logf("nlminb %-10s gradient=%-5v |f-f*| %.3g (bound %.3g) convergence %v", p.name, withGrad, got, fbound, v[n+1])
			if got > fbound || v[n+1] != 0 {
				t.Errorf("nlminb %s gradient=%v: |f-f*| = %.3g (bound %.3g), convergence %v", p.name, withGrad, got, fbound, v[n+1])
			}
		}
	}
}

// A box with active bounds: the solution is the clipped optimum of a separable
// quadratic, and the bounds are never crossed.
func TestSlice32bNlminbBox(t *testing.T) {
	v := s30Run(t, "r <- nlminb(c(2, 2, 2), function(x) sum((x - c(5, -5, 0.5))^2), lower = c(0, 0, 0), upper = c(3, 3, 3)); c(r$par, r$objective, r$convergence)")
	want := []float64{3, 0, 0.5}
	for i, w := range want {
		if math.Abs(v[i]-w) > 1e-6 || v[i] < 0 || v[i] > 3 {
			t.Errorf("box: par %v, want %v", v[:3], want)
			break
		}
	}
	if math.Abs(v[3]-(4+25)) > 1e-5 || v[4] != 0 {
		t.Errorf("box: objective %v convergence %v", v[3], v[4])
	}
	// names survive, and the counts are named
	s := NewSession(Options{Timeout: 30 * time.Second})
	r, err := s.Eval("r <- nlminb(c(a = 1, b = 1), function(x) sum((x - 2)^2)); paste(names(r$par), names(r$evaluations), collapse = ',')")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Value.(*String).V[0].S; got != "a function,b gradient" {
		t.Errorf("names: %q", got)
	}
}

// The Hessian of nlm uses the analytic gradient when there is one: here the
// attribute disagrees with f on purpose (twice the true gradient), so the two
// ways give 4 and 2 on the diagonal.
func TestSlice32bNlmHessianSource(t *testing.T) {
	v := s30Run(t, "f <- function(x) { v <- sum((x - 1)^2); attr(v, 'gradient') <- 4 * (x - 1); v }; r <- nlm(f, c(3, 4), hessian = TRUE); c(r$hessian[1], r$hessian[4], r$hessian[2])")
	if math.Abs(v[0]-4) > 1e-4 || math.Abs(v[1]-4) > 1e-4 || math.Abs(v[2]) > 1e-4 {
		t.Errorf("analytic hessian: %v", v)
	}
	v = s30Run(t, "r <- nlm(function(x) sum((x - 1)^2) + x[1] * x[2], c(3, 4), hessian = TRUE); c(r$hessian[1], r$hessian[4], r$hessian[2], r$hessian[3])")
	if math.Abs(v[0]-2) > 1e-3 || math.Abs(v[1]-2) > 1e-3 || math.Abs(v[2]-1) > 1e-3 || v[2] != v[3] {
		t.Errorf("finite-difference hessian: %v", v)
	}
	// hessian = FALSE adds no element
	s := NewSession(Options{Timeout: 30 * time.Second})
	r, err := s.Eval("length(nlm(function(x) sum(x^2), 1))")
	if err != nil {
		t.Fatal(err)
	}
	if got := asDoubles(r.Value)[0]; got != 5 {
		t.Errorf("length without hessian = %v", got)
	}
}

func TestSlice32bNlmArguments(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	for src, want := range map[string]string{
		"nlm(function(x) c(1, 2), 1)":                                              "invalid function value in 'nlm' optimizer",
		"nlm(function(x) 'a', 1)":                                                  "invalid function value in 'nlm' optimizer",
		"nlm(function(x) sum(x^2), c(1, NA))":                                      "missing value in parameter",
		"nlm(function(x) sum(x^2), numeric(0))":                                    "invalid parameter length",
		"nlm(function(x) sum(x^2), c(1, 2), typsize = 1)":                          "'typsize'",
		"nlm(function(x) sum(x^2), c(1, 2), typsize = c(1, 0))":                    "invalid 'typsize' value",
		"nlm(function(x) sum(x^2), 1, fscale = 0)":                                 "invalid parameter value in 'nlm'",
		"nlm(function(x) sum(x^2), 1, iterlim = 0)":                                "invalid parameter value in 'nlm'",
		"nlm(function(x) sum(x^2), 1, gradtol = 0)":                                "invalid parameter value in 'nlm'",
		"nlm(function(x) sum(x^2), 1, steptol = -1)":                               "invalid parameter value in 'nlm'",
		"nlm(function(x) sum(x^2), 1, stepmax = 0)":                                "invalid parameter value in 'nlm'",
		"nlm(function(x) sum(x^2), 1, ndigit = 0)":                                 "invalid parameter value in 'nlm'",
		"nlm(function(x) { v <- sum(x^2); attr(v, 'gradient') <- 1; v }, c(1, 2))": "gradient",
		"nlminb(1, function(x) c(1, 2))":                                           "invalid function value in 'nlminb'",
		"nlminb(c(1, NA), function(x) sum(x^2))":                                   "non-finite start value",
		"..nlminb(1, function(x) x^2, NULL, c(0, 0), 1, 10, 10, 1e-10)":            "must have the length",
		"nlminb(1, function(x) x^2, gradient = function(x) c(1, 2))":               "gradient function must return",
		"nlminb(1, function(x) x^2, control = list(iter.max = 0))":                 "invalid control value",
		"nlminb(1, function(x) x^2, control = list(eval.max = 0))":                 "invalid control value",
		"nlminb(1, function(x) x^2, control = list(rel.tol = 0))":                  "invalid control value",
	} {
		_, err := s.Eval(src)
		if err == nil {
			t.Errorf("%s: not refused", src)
			continue
		}
		if !containsStr(err.Error(), want) {
			t.Errorf("%s: %q, want %q", src, err, want)
		}
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// A NaN or infinite objective is a step to back away from, not an answer.
func TestSlice32bNonFinite(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	r, err := s.Eval("suppressWarnings(r <- nlm(function(x) if (x[1] < 0) NaN else (x[1] - 1)^2, 3)); c(round(r$estimate, 3), r$code %in% 1:2)")
	if err != nil {
		t.Fatal(err)
	}
	if d := asDoubles(r.Value); math.Abs(d[0]-1) > 1e-2 || d[1] != 1 {
		t.Errorf("nlm with NaN region: %v", d)
	}
	r, err = s.Eval("w <- NULL; withCallingHandlers(nlm(function(x) if (x[1] < 0) Inf else (x[1] - 1)^2, 0.5), warning = function(c) { w <<- conditionMessage(c); invokeRestart('muffleWarning') }); is.null(w) || w == 'NA/Inf replaced by maximum positive value'")
	if err != nil {
		t.Fatal(err)
	}
	r, err = s.Eval("r <- nlminb(3, function(x) if (x < 0) NaN else (x - 1)^2); round(r$par, 3)")
	if err != nil {
		t.Fatal(err)
	}
	if d := asDoubles(r.Value); math.Abs(d[0]-1) > 1e-2 {
		t.Errorf("nlminb with NaN region: %v", d)
	}
}

func s32Seed(t *testing.T, src string) []float64 { t.Helper(); return s29Floats(t, src) }

// SANN is deterministic for a seed, advances .Random.seed, and finds the
// Rosenbrock valley to the bound of its schedule (measured 4.3e-4 for seed 123
// with the default 10000 evaluations; the bound is 1e-2).
func TestSlice32bSANN(t *testing.T) {
	a := s32Seed(t, "set.seed(123); r <- optim(c(-1.2, 1), function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2, method = 'SANN'); c(r$par, r$value, r$counts[1], .Random.seed[2])")
	b := s32Seed(t, "set.seed(123); r <- optim(c(-1.2, 1), function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2, method = 'SANN'); c(r$par, r$value, r$counts[1], .Random.seed[2])")
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("SANN is not deterministic: %v vs %v", a, b)
		}
	}
	if a[2] > 1e-2 || a[3] != 10000 {
		t.Errorf("SANN: value %v after %v evaluations", a[2], a[3])
	}
	// R's stream position after the run (measured on R 4.6.2 for seed 123)
	if a[4] != 590 {
		t.Errorf(".Random.seed[2] = %v, R has 590", a[4])
	}
	// the seed moves with maxit: 3 evaluations draw 2 normals and 2 uniforms
	if v := s32Seed(t, "set.seed(1); r <- optim(c(1, 2), function(x) 0, method = 'SANN', control = list(maxit = 3, parscale = c(1, 10))); as.numeric(.Random.seed[2])"); v[0] != 8 {
		t.Errorf("maxit 3: .Random.seed[2] = %v, R has 8", v[0])
	}
	// a non-finite value is a huge one, as in R
	v := s32Seed(t, "set.seed(1); r <- optim(c(1, 2), function(x) Inf, method = 'SANN', control = list(maxit = 20)); c(r$value, r$counts[1])")
	if v[0] != 1e35 || v[1] != 20 {
		t.Errorf("Inf objective: %v", v)
	}
	// fnscale and maxit are honoured; the value is on the user's scale
	v = s32Seed(t, "set.seed(2); r <- optim(5, function(x) (x - 2)^2, method = 'SANN', control = list(maxit = 500, fnscale = -1)); as.numeric(c(r$counts[1], r$value <= 9))")
	if v[0] != 500 {
		t.Errorf("maxit 500: %v evaluations", v[0])
	}
}

func TestSlice32bSANNCandidate(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	// the candidate generator is used: it moves x by a fixed step, so the walk
	// of a flat function is the arithmetic progression it dictates
	r, err := s.Eval("set.seed(1); r <- optim(c(0, 0), function(x) 0, function(x) x + c(1, 2), method = 'SANN', control = list(maxit = 6)); r$par")
	if err != nil {
		t.Fatal(err)
	}
	if d := asDoubles(r.Value); d[0] != 5 || d[1] != 10 {
		t.Errorf("walk: %v, want 5 10 (5 candidates after the start)", d)
	}
	for src, want := range map[string]string{
		"optim(c(1, 2), function(x) 0, function(x) 1, method = 'SANN')":              "candidate point in 'optim' evaluated to length 1 not 2",
		"optim(c(1, 2), function(x) 0, method = 'SANN', control = list(tmax = 0))":   "'tmax' must be a positive integer",
		"optim(c(1, 2), function(x) 0, method = 'SANN', control = list(tmax = NA))":  "'tmax' must be a positive integer",
		"optim(c(1, 2), function(x) 0, method = 'SANN', control = list(temp = 0))":   "'temp' must be a positive number",
		"optim(c(1, 2), function(x) 0, method = 'SANN', control = list(temp = Inf))": "'temp' must be a positive number",
	} {
		_, err := s.Eval(src)
		if err == nil || !containsStr(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
}

// Only the Inversion normal generator is implemented, so SANN refuses the
// others instead of drawing from the wrong stream.
func TestSlice32bSANNNormalKind(t *testing.T) {
	s := NewSession(Options{Timeout: 30 * time.Second})
	if _, err := s.Eval("RNGkind(normal.kind = 'Box-Muller')"); err != nil {
		t.Skipf("normal.kind cannot be set: %v", err)
	}
	_, err := s.Eval("optim(c(1, 2), function(x) 0, method = 'SANN', control = list(maxit = 2))")
	if err == nil || !containsStr(err.Error(), "not implemented") {
		t.Errorf("Box-Muller SANN: %v", err)
	}
}

// A region where f is NaN is a region to step back from: the minimum of
// (x1 + 0.5)^2 + (x2 - 1)^2 over x1 >= 0 (NaN elsewhere) is 0.25 at (0, 1).
func TestSlice32bNashNaNRegion(t *testing.T) {
	// (a gradient method that differences across the edge is refused, as in
	// R: "non-finite finite-difference value"; with an analytic gradient the
	// line search meets the NaN itself)
	for _, m := range []string{"Nelder-Mead", "BFGS", "CG"} {
		gr := "NULL"
		if m != "Nelder-Mead" {
			gr = "function(x) c(2 * (x[1] + 0.5), 2 * (x[2] - 1))"
		}
		v := s30Run(t, "f <- function(x) if (x[1] < 0) NaN else (x[1] + 0.5)^2 + (x[2] - 1)^2; r <- optim(c(2, 3), f, "+gr+", method = '"+m+"', control = list(maxit = 500)); c(r$par, r$value)")
		// the simplex finds the edge minimum; the gradient methods stop at the
		// edge where the step into the NaN is refused (value 0.41), both finite
		if math.IsNaN(v[2]) || v[2] > 0.5 || v[0] < -1e-9 {
			t.Errorf("%s: %v, want x1 >= 0 and a value below 0.5 (0.25 is the minimum)", m, v)
		}
	}
}

// The Nash methods report R-style counts and the code R gives.
func TestSlice32bNashCounts(t *testing.T) {
	v := s30Run(t, "fr <- function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2; gr <- function(x) c(-400 * x[1] * (x[2] - x[1]^2) - 2 * (1 - x[1]), 200 * (x[2] - x[1]^2)); a <- optim(c(-1.2, 1), fr, gr, method = 'BFGS'); b <- optim(c(-1.2, 1), fr, method = 'Nelder-Mead'); c <- optim(c(-1.2, 1), fr, gr, method = 'CG'); as.numeric(c(a$counts, a$convergence, b$counts[1], b$convergence, c$counts, c$convergence))")
	// measured on R 4.6.2: BFGS 110/43/0, Nelder-Mead 195/0, CG 402/101/1
	want := []float64{110, 43, 0, 195, 0, 402, 101, 1}
	for i, w := range want {
		if v[i] != w {
			t.Errorf("counts %v, want %v", v, want)
			break
		}
	}
	refusals := map[string]string{
		"optim(c(1, 2), function(x) sum(x^2), method = 'Nelder-Mead', control = list(alpha = 0))":   "'alpha', 'beta' and 'gamma' must be positive",
		"optim(c(1, 2), function(x) sum(x^2), method = 'Nelder-Mead', control = list(beta = -1))":   "'alpha', 'beta' and 'gamma' must be positive",
		"optim(c(1, 2), function(x) sum(x^2), method = 'Nelder-Mead', control = list(gamma = Inf))": "'alpha', 'beta' and 'gamma' must be positive",
		"optim(c(1, 2), function(x) sum(x^2), c(1, 1), method = 'CG', control = list(type = 4))":    "'type' must be 1, 2 or 3",
		"optim(c(1, 2), function(x) Inf)":                      "function cannot be evaluated at initial parameters",
		"optim(c(1, 2), function(x) NA, method = 'BFGS')":      "initial value in 'vmmin' is not finite",
		"optim(c(1, 2), function(x) Inf, method = 'L-BFGS-B')": "L-BFGS-B needs finite values of 'fn'",
		// R: the same message when the value is lost after the start
		"optim(c(0, 0), function(x) if (x[1] > 1.5) NaN else sum((x - 3)^2), function(x) 2 * (x - 3), method = 'L-BFGS-B')": "L-BFGS-B needs finite values of 'fn'",
	}
	s := NewSession(Options{Timeout: 30 * time.Second})
	for src, want := range refusals {
		_, err := s.Eval(src)
		if err == nil || !containsStr(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
}
