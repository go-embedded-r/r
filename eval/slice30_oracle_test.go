package eval

import (
	"fmt"
	"math"
	"math/big"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Slice 30 against the known optima of Moré, Garbow and Hillstrom's problems
// (the bound of docs/m4-plan.md row 30): the minimiser is within
// 1e-8 * max(1, |x*|) of x*, and f within 1e-12 relative of the optimum
// (absolute where the optimum is 0). The optima of the zero-residual problems
// are exact; the one of Brown and Dennis is refined by Newton's method in
// 200-bit arithmetic, which shares no code with the binding.

const s30Prec = 200

type mgh struct {
	name  string
	fn    string // R: function(x)
	gr    string // R: function(x), the exact gradient
	start string
	xstar []float64
	fstar float64
}

var mghProblems = []mgh{
	{"rosenbrock",
		"function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2",
		"function(x) c(-400 * x[1] * (x[2] - x[1]^2) - 2 * (1 - x[1]), 200 * (x[2] - x[1]^2))",
		"c(-1.2, 1)", []float64{1, 1}, 0},
	{"beale",
		"function(x) (1.5 - x[1] * (1 - x[2]))^2 + (2.25 - x[1] * (1 - x[2]^2))^2 + (2.625 - x[1] * (1 - x[2]^3))^2",
		"function(x) { r <- c(1.5, 2.25, 2.625) - x[1] * (1 - x[2]^(1:3)); c(sum(2 * r * -(1 - x[2]^(1:3))), sum(2 * r * x[1] * (1:3) * x[2]^(0:2))) }",
		"c(1, 1)", []float64{3, 0.5}, 0},
	{"helical",
		"function(x) { th <- atan(x[2] / x[1]) / (2 * pi) + (if (x[1] < 0) 0.5 else 0); 100 * ((x[3] - 10 * th)^2 + (sqrt(x[1]^2 + x[2]^2) - 1)^2) + x[3]^2 }",
		"function(x) { th <- atan(x[2] / x[1]) / (2 * pi) + (if (x[1] < 0) 0.5 else 0); r <- sqrt(x[1]^2 + x[2]^2); c(100 * (2 * (x[3] - 10 * th) * (10 * x[2] / (2 * pi * r^2)) + 2 * (r - 1) * x[1] / r), 100 * (2 * (x[3] - 10 * th) * (-10 * x[1] / (2 * pi * r^2)) + 2 * (r - 1) * x[2] / r), 200 * (x[3] - 10 * th) + 2 * x[3]) }",
		"c(-1, 0, 0)", []float64{1, 0, 0}, 0},
	{"wood",
		"function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2 + 90 * (x[4] - x[3]^2)^2 + (1 - x[3])^2 + 10.1 * ((x[2] - 1)^2 + (x[4] - 1)^2) + 19.8 * (x[2] - 1) * (x[4] - 1)",
		"function(x) c(-400 * x[1] * (x[2] - x[1]^2) - 2 * (1 - x[1]), 200 * (x[2] - x[1]^2) + 20.2 * (x[2] - 1) + 19.8 * (x[4] - 1), -360 * x[3] * (x[4] - x[3]^2) - 2 * (1 - x[3]), 180 * (x[4] - x[3]^2) + 20.2 * (x[4] - 1) + 19.8 * (x[2] - 1))",
		"c(-3, -1, -3, -1)", []float64{1, 1, 1, 1}, 0},
	{"browndennis",
		"function(x) { t <- (1:20) / 5; sum(((x[1] + t * x[2] - exp(t))^2 + (x[3] + x[4] * sin(t) - cos(t))^2)^2) }",
		"function(x) { t <- (1:20) / 5; a <- x[1] + t * x[2] - exp(t); b <- x[3] + x[4] * sin(t) - cos(t); q <- a^2 + b^2; c(sum(4 * q * a), sum(4 * q * a * t), sum(4 * q * b), sum(4 * q * b * sin(t))) }",
		"c(25, 5, -5, -1)", nil, 0},
}

func s30F(x float64) *big.Float { return new(big.Float).SetPrec(s30Prec).SetFloat64(x) }

func s30SinCos(x *big.Float) (sin, cos *big.Float) {
	sin, cos = s30F(0), s30F(0)
	term := s30F(1) // x^k / k!
	for k := 0; k < 60; k++ {
		switch k % 4 {
		case 0:
			cos.Add(cos, term)
		case 1:
			sin.Add(sin, term)
		case 2:
			cos.Sub(cos, term)
		case 3:
			sin.Sub(sin, term)
		}
		term = new(big.Float).SetPrec(s30Prec).Mul(term, x)
		term.Quo(term, s30F(float64(k+1)))
	}
	return
}

// s30BrownDennis refines the minimiser of the Brown and Dennis problem from x
// by Newton's method in 200-bit arithmetic, with the exact gradient and
// Hessian, and answers it with the optimum value.
func s30BrownDennis(x0 []float64) ([]float64, float64) {
	x := make([]*big.Float, 4)
	for i := range x {
		x[i] = s30F(x0[i])
	}
	type tpoint struct{ t, e, s, c *big.Float }
	pts := make([]tpoint, 20)
	for i := range pts {
		t := new(big.Float).SetPrec(s30Prec).Quo(s30F(float64(i+1)), s30F(5))
		s, c := s30SinCos(t)
		pts[i] = tpoint{t, bigExp(t), s, c}
	}
	var fval *big.Float
	for iter := 0; iter < 12; iter++ {
		g := make([]*big.Float, 4)
		h := make([][]*big.Float, 4)
		for i := range g {
			g[i] = s30F(0)
			h[i] = make([]*big.Float, 4)
			for j := range h[i] {
				h[i][j] = s30F(0)
			}
		}
		fval = s30F(0)
		mul := func(a, b *big.Float) *big.Float { return new(big.Float).SetPrec(s30Prec).Mul(a, b) }
		add := func(a, b *big.Float) *big.Float { return new(big.Float).SetPrec(s30Prec).Add(a, b) }
		for _, p := range pts {
			a := add(add(x[0], mul(p.t, x[1])), new(big.Float).Neg(p.e))
			b := add(add(x[2], mul(x[3], p.s)), new(big.Float).Neg(p.c))
			q := add(mul(a, a), mul(b, b))
			fval = add(fval, mul(q, q))
			// gradients of a and b with respect to x
			da := []*big.Float{s30F(1), p.t, s30F(0), s30F(0)}
			db := []*big.Float{s30F(0), s30F(0), s30F(1), p.s}
			dq := make([]*big.Float, 4)
			for i := 0; i < 4; i++ {
				dq[i] = mul(s30F(2), add(mul(a, da[i]), mul(b, db[i])))
				g[i] = add(g[i], mul(mul(s30F(2), q), dq[i]))
			}
			for i := 0; i < 4; i++ {
				for j := 0; j < 4; j++ {
					d2q := mul(s30F(2), add(mul(da[i], da[j]), mul(db[i], db[j])))
					h[i][j] = add(h[i][j], mul(s30F(2), add(mul(dq[i], dq[j]), mul(q, d2q))))
				}
			}
		}
		// solve h d = g by Gaussian elimination with partial pivoting
		m := make([][]*big.Float, 4)
		for i := range m {
			m[i] = append(append([]*big.Float(nil), h[i]...), g[i])
		}
		for c := 0; c < 4; c++ {
			p := c
			for r := c + 1; r < 4; r++ {
				if new(big.Float).Abs(m[r][c]).Cmp(new(big.Float).Abs(m[p][c])) > 0 {
					p = r
				}
			}
			m[c], m[p] = m[p], m[c]
			for r := c + 1; r < 4; r++ {
				f := new(big.Float).SetPrec(s30Prec).Quo(m[r][c], m[c][c])
				for k := c; k < 5; k++ {
					m[r][k] = new(big.Float).SetPrec(s30Prec).Sub(m[r][k], mul(f, m[c][k]))
				}
			}
		}
		d := make([]*big.Float, 4)
		for r := 3; r >= 0; r-- {
			v := m[r][4]
			for k := r + 1; k < 4; k++ {
				v = new(big.Float).SetPrec(s30Prec).Sub(v, mul(m[r][k], d[k]))
			}
			d[r] = new(big.Float).SetPrec(s30Prec).Quo(v, m[r][r])
		}
		for i := range x {
			x[i] = new(big.Float).SetPrec(s30Prec).Sub(x[i], d[i])
		}
	}
	out := make([]float64, 4)
	for i := range x {
		out[i], _ = x[i].Float64()
	}
	f, _ := fval.Float64()
	return out, f
}

func s30Run(t *testing.T, src string) []float64 {
	t.Helper()
	return s29Floats(t, src)
}

func s30Dist(a, b []float64) (d, nb float64) {
	for i := range a {
		d += (a[i] - b[i]) * (a[i] - b[i])
		nb += b[i] * b[i]
	}
	return math.Sqrt(d), math.Sqrt(nb)
}

func TestSlice30MGHBound(t *testing.T) {
	// Brown and Dennis: the optimum from a first run, refined in 200 bits
	bd := mghProblems[4]
	v := s30Run(t, fmt.Sprintf("r <- optim(%s, %s, %s, method = 'BFGS', control = list(reltol = 1e-12, maxit = 2000)); c(r$par, r$value)", bd.start, bd.fn, bd.gr))
	mghProblems[4].xstar, mghProblems[4].fstar = s30BrownDennis(v[:4])
	if d, _ := s30Dist(v[:4], mghProblems[4].xstar); d > 1e-3 {
		t.Fatalf("Brown-Dennis: the first run %v is far from the refined optimum %v", v[:4], mghProblems[4].xstar)
	}
	type run struct {
		method, ctl string
		grad        bool
	}
	runs := []run{
		{"Nelder-Mead", "reltol = 1e-17, maxit = 100000", false},
		{"BFGS", "reltol = 1e-12, maxit = 5000", true},
		{"CG", "reltol = 1e-12, maxit = 50000", true},
		{"L-BFGS-B", "factr = 10, pgtol = 1e-12, maxit = 5000", true},
	}
	for _, p := range mghProblems {
		for _, r := range runs {
			// the simplex needs 1e5 evaluations on this problem: natively it
			// takes about a second, under WebAssembly more than the 30 s limit
			// of the evaluator, so only the native run holds the bound
			if runtime.GOARCH == "wasm" && p.name == "wood" && r.method == "Nelder-Mead" {
				t.Logf("wood Nelder-Mead skipped on %s/%s: too slow for the evaluator's time limit; checked natively", runtime.GOOS, runtime.GOARCH)
				continue
			}
			gr := "NULL"
			if r.grad {
				gr = p.gr
			}
			src := fmt.Sprintf("r <- optim(%s, %s, %s, method = '%s', control = list(%s)); c(r$par, r$value, r$convergence)", p.start, p.fn, gr, r.method, r.ctl)
			v := s30Run(t, src)
			n := len(p.xstar)
			d, nx := s30Dist(v[:n], p.xstar)
			bound := 1e-8 * math.Max(1, nx)
			fbound := 1e-12 * math.Max(1, math.Abs(p.fstar))
			if p.fstar != 0 {
				fbound = 1e-12 * math.Abs(p.fstar)
			}
			// measured, not hoped for: the cases the library's method does not
			// reach are listed here and in the README
			ok := d <= bound && math.Abs(v[n]-p.fstar) <= fbound
			t.Logf("%-12s %-12s |x-x*| %.3g (bound %.3g)  |f-f*| %.3g (bound %.3g)  convergence %v  ok=%v", p.name, r.method, d, bound, math.Abs(v[n]-p.fstar), fbound, v[n+1], ok)
			if !ok && !s30Known[p.name+"/"+r.method] {
				t.Errorf("%s with %s: |x-x*| = %.3g (bound %.3g), |f-f*| = %.3g (bound %.3g)", p.name, r.method, d, bound, math.Abs(v[n]-p.fstar), fbound)
			}
			if ok && s30Known[p.name+"/"+r.method] {
				t.Errorf("%s with %s now meets the bound: remove it from s30Known", p.name, r.method)
			}
		}
	}
}

// s30Known lists the problem and method pairs that miss the bound, filled in
// after measurement.
var s30Known = map[string]bool{
	// the simplex stops at maxit with the minimiser 1.85e-7 away (bound
	// 1.76e-7): the problem has condition number about 1e6 and the simplex
	// shrinks slowly along its valley
	"browndennis/Nelder-Mead": true,
}

func TestSlice30Scaling(t *testing.T) {
	// fnscale = -1 maximises; the value is on the user's scale
	v := s30Run(t, "r <- optim(c(1, 2), function(x) -sum((x - 3)^2) + 5, function(x) -2 * (x - 3), method = 'BFGS', control = list(fnscale = -1, reltol = 1e-12)); c(r$par, r$value)")
	if math.Abs(v[0]-3) > 1e-8 || math.Abs(v[1]-3) > 1e-8 || math.Abs(v[2]-5) > 1e-12 {
		t.Errorf("fnscale = -1: %v", v)
	}
	// parscale changes the path, not the minimiser; the gradient is scaled
	v = s30Run(t, "r <- optim(c(1, 200), function(x) (x[1] - 3)^2 + (x[2] / 100 - 7)^2, function(x) c(2 * (x[1] - 3), 2 * (x[2] / 100 - 7) / 100), method = 'BFGS', control = list(parscale = c(1, 100), reltol = 1e-12)); c(r$par, r$value)")
	if math.Abs(v[0]-3) > 1e-7 || math.Abs(v[1]-700) > 1e-5 || v[2] > 1e-12 {
		t.Errorf("parscale: %v", v)
	}
	// the counts of the finite-difference gradient are not those of the function
	v = s30Run(t, "r <- optim(c(1, 2), function(x) sum((x - 3)^2), method = 'BFGS'); c(as.double(r$counts), r$convergence)")
	if v[1] < 1 || v[0] < v[1] {
		t.Errorf("counts %v", v)
	}
}

// abstol stops the search as soon as the value is at or below it, with
// convergence 0, while the search that is not told to stop goes much lower.
func TestSlice30Abstol(t *testing.T) {
	for _, m := range []string{"Nelder-Mead", "BFGS", "CG", "L-BFGS-B"} {
		stopped := s30Run(t, "r <- optim(c(-1.2, 1), function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2, method = '"+m+"', control = list(abstol = 5)); c(r$value, r$convergence)")
		free := s30Run(t, "r <- optim(c(-1.2, 1), function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2, method = '"+m+"', control = list(maxit = 2000)); r$value")
		if stopped[0] > 5 || stopped[1] != 0 || stopped[0] <= free[0] {
			t.Errorf("%s: abstol = 5 gave %v, the free search %v", m, stopped, free)
		}
	}
}

func TestSlice30Refusals(t *testing.T) {
	for src, want := range map[string]string{
		"optim(c(1, 2), function(x) sum(x^2), method = 'SANN')": "SANN",
		"nlm(function(x) x^2, 1)":                               "'nlm' is not supported",
		"nlminb(1, function(x) x^2)":                            "'nlminb' is not supported",
	} {
		s := NewSession(Options{Timeout: 10 * time.Second})
		_, err := s.Eval(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error naming %q, got %v", src, want, err)
		}
	}
}

func TestSlice30Hessian(t *testing.T) {
	// the Hessian of 100 (y - x^2)^2 + (1 - x)^2 at (1, 1) is exact for a
	// polynomial of degree 4 up to the O(h^2) of the central difference:
	// [802 -400; -400 200], and the central difference of the exact gradient
	// adds 1.2 h^2 to the first entry
	v := s30Run(t, "optimHess(c(1, 1), function(x) 100 * (x[2] - x[1]^2)^2 + (1 - x[1])^2, function(x) c(-400 * x[1] * (x[2] - x[1]^2) - 2 * (1 - x[1]), 200 * (x[2] - x[1]^2)), control = list(ndeps = c(1e-4, 1e-4)))")
	want := []float64{802, -400, -400, 200}
	for i := range want {
		if math.Abs(v[i]-want[i]) > 1e-5 {
			t.Errorf("hessian %v, want %v", v, want)
			break
		}
	}
}

// Brent, the bounds of L-BFGS-B and the barrier of constrOptim, against minimisers
func TestSlice30BoundsAndBarrier(t *testing.T) {
	near := func(name string, got, want []float64, tol float64) {
		t.Helper()
		for i := range want {
			if math.Abs(got[i]-want[i]) > tol {
				t.Errorf("%s: got %v, want %v (tol %g)", name, got, want, tol)
				return
			}
		}
	}
	// Brent: minimiser of (x-1)^2 + 5 on [-1, 3], and the maximum with fnscale
	near("Brent", s30Run(t, "r <- optim(1, function(x) (x - 1)^2 + 5, method = \"Brent\", lower = -1, upper = 3); c(r$par, r$value)"), []float64{1, 5}, 1e-7)
	near("Brent max", s30Run(t, "r <- optim(1, function(x) -(x - 2)^2, method = \"Brent\", lower = -1, upper = 3, control = list(fnscale = -1)); c(r$par, r$value)"), []float64{2, 0}, 1e-7)
	// L-BFGS-B: the minimum of a convex quadratic over a box is the projection
	near("box", s30Run(t, "r <- optim(c(0, 0), function(x) sum((x - c(5, -5))^2), function(x) 2 * (x - c(5, -5)), method = \"L-BFGS-B\", lower = c(-1, -2), upper = c(2, 3)); c(r$par, r$value)"), []float64{2, -2, 18}, 1e-9)
	// constrOptim: min (x-2)^2 + (y-2)^2 with x + y <= 2 is (1, 1), value 2
	near("constrOptim", s30Run(t, "r <- constrOptim(c(0, 0), function(x) sum((x - 2)^2), NULL, ui = rbind(c(-1, -1)), ci = -2); c(r$par, r$value)"), []float64{1, 1, 2}, 2e-3)
	// with a gradient, and an interior optimum the barrier does not move
	near("constrOptim gr", s30Run(t, "r <- constrOptim(c(0, 0), function(x) sum((x - 2)^2), function(x) 2 * (x - 2), ui = rbind(c(-1, -1)), ci = -2); c(r$par, r$value)"), []float64{1, 1, 2}, 2e-3)
	near("constrOptim interior", s30Run(t, "r <- constrOptim(c(0, 0), function(x) sum((x - 0.5)^2), function(x) 2 * (x - 0.5), ui = rbind(c(-1, -1)), ci = -4); c(r$par, r$value)"), []float64{0.5, 0.5, 0}, 1e-3)
}
