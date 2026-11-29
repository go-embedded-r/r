package eval_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-embedded-r/r/eval"
)

// Bombs of slice 32b: an objective that never returns is stopped by the
// session's time limit, a huge iteration or evaluation cap is bounded, too
// many parameters and absurd settings are refused, and the session stays
// usable afterwards.
func TestSlice32bBombs(t *testing.T) {
	underMemoryLimit(t)
	s := eval.NewSession(eval.Options{MaxVector: 1 << 22, MaxAlloc: 1 << 28, Timeout: 2 * time.Second, MaxSteps: eval.Unbounded})
	for name, src := range map[string]string{
		"nlm never returns":        `nlm(function(x) { repeat {}; 1 }, 1)`,
		"nlminb never returns":     `nlminb(1, function(x) { repeat {}; 1 })`,
		"SANN never returns":       `optim(1, function(x) { repeat {}; 1 }, method = "SANN")`,
		"SANN huge maxit":          `optim(c(1, 1), function(x) sum(x), method = "SANN", control = list(maxit = 1e15, tmax = 1e15))`,
		"nlm huge iterlim":         `nlm(function(x) -sum(x), c(1, 1), iterlim = 1e15)`,
		"nlminb huge iter.max":     `nlminb(c(1, 1), function(x) -sum(x), control = list(iter.max = 1e15, eval.max = 1e15))`,
		"nlm huge ndigit":          `nlm(function(x) sum(x^2), c(1, 1), ndigit = 1e15)`,
		"nlm huge stepmax":         `nlm(function(x) sum(x^2), c(1, 1), stepmax = 1e300)`,
		"nlm huge typsize":         `nlm(function(x) sum(x^2), c(1, 1), typsize = c(1e300, 1e-300))`,
		"NM huge maxit":            `optim(c(1, 1), function(x) -sum(x), control = list(maxit = 1e15))`,
		"nlminb unbounded descent": `nlminb(c(1, 1), function(x) -sum(x))`,
	} {
		start := time.Now()
		_, err := s.Eval(src)
		d := time.Since(start)
		t.Logf("%s: err=%v after %v", name, err, d)
		if d > 15*time.Second {
			t.Errorf("%s took %v", name, d)
		}
		if res, err := s.Eval("1 + 1"); err != nil || res.Value == nil {
			t.Fatalf("session unusable after %s: %v", name, err)
		}
	}
	big := fmt.Sprintf("rep(1, %d)", 2001)
	refused(t, s, `nlm(function(x) sum(x^2), `+big+`)`, "invalid parameter length")
	refused(t, s, `nlminb(`+big+`, function(x) sum(x^2))`, "invalid parameter length")
	refused(t, s, `optim(`+big+`, function(x) sum(x^2), method = "SANN")`, "too many parameters")
	refused(t, s, `optim(c(1, 2), function(x) 0, method = "SANN", control = list(temp = -1))`, "'temp' must be a positive number")
	refused(t, s, `optim(c(1, 2), function(x) 0, method = "SANN", control = list(tmax = -1))`, "'tmax' must be a positive integer")
	refused(t, s, `nlm(function(x) sum(x^2), c(1, 2), typsize = c(1, NA))`, "invalid 'typsize' value")
	if got := evalString(t, s, `paste(round(nlminb(c(1, 2), function(x) sum((x - 1)^2))$par, 4), collapse = " ")`); got != "1 1" {
		t.Errorf("session after the bombs: %q", got)
	}
	if !strings.Contains(evalString(t, s, `paste(round(nlm(function(x) sum((x - 1)^2), c(5, 5))$estimate, 3), collapse = " ")`), "1 1") {
		t.Errorf("nlm after the bombs")
	}
}
