package main

import (
	"fmt"
	"math/rand"
	"strings"
)

// The slice27 mode: random calls of d, p and q of binom, pois, geom, hyper,
// nbinom (size and prob, or size and mu), wilcox and signrank, and of ptukey and
// qtukey, over ordinary values, non-integer arguments, the parameter edges (0,
// negative, Inf, NA, NaN) and the flags log, lower.tail and log.p. The first
// line is "# family". Every call ends in "# libm": compared within --ulp (4)
// units in the last place after rounding to nine digits (edge calls: six). The
// tolerance is there because R's own signif() is off by a unit in the last place
// at extreme exponents (signif(9.33264e-302, 6) differs from the correctly
// rounded decimal), not because the distributions are loose. The Tukey calls are
// rounded to three digits: R's qtukey is a secant iteration good to about 1e-4.
// Narrowed on purpose (README, divergences): the tails of a log.p quantile are
// at most e^-20 because R's qhyper slack of about 2e-13 swamps smaller ones, the
// wilcox m and n are scalar because R's vector call answers garbage, and qtukey
// is fuzzed without nranges because R answers NaN for many nranges > 1.

var fuzzFams27 = []fuzzFam{
	{"binom", [][2][]string{
		{{"1", "5", "20", "100", "1000", "40"}, {"0", "-1", "Inf", "NA", "5.5", "2.5"}},
		{{"0.3", "0.5", "0.013", "0.87", "0.9973"}, {"0", "1", "-0.1", "1.5", "NA", "NaN"}}},
		[]string{"-1", "0", "1", "2", "5", "7", "30", "300", "999", "2.5", "1e30", "1e-8"}, []string{"size", "prob"}},
	{"pois", [][2][]string{
		{{"0.5", "3", "7", "30", "700", "1e5"}, {"0", "-1", "Inf", "NA", "NaN"}}},
		[]string{"-1", "0", "1", "3", "7", "10", "30", "690", "710", "1e5", "2.5"}, []string{"lambda"}},
	{"geom", [][2][]string{
		{{"0.3", "0.5", "0.013", "0.87", "0.9973"}, {"0", "1", "-0.1", "1.5", "NA", "NaN"}}},
		[]string{"-1", "0", "1", "2", "5", "30", "400", "1e4", "2.5"}, []string{"prob"}},
	{"hyper", [][2][]string{
		{{"50", "5", "1", "300", "10"}, {"0", "-1", "NA", "5.5"}},
		{{"70", "7", "300", "2", "10"}, {"0", "-1", "NA", "7.5"}},
		{{"40", "4", "1", "60", "10"}, {"0", "-1", "NA", "500"}}},
		[]string{"-1", "0", "1", "2", "4", "17", "30", "40", "2.5"}, []string{"m", "n", "k"}},
	{"nbinom", [][2][]string{
		{{"1", "3", "0.5", "20", "100"}, {"0", "-1", "Inf", "NA"}},
		{{"0.4", "0.5", "0.013", "0.87", "0.9973"}, {"0", "1", "-0.1", "1.5", "NA", "NaN"}}},
		[]string{"-1", "0", "1", "2", "4", "30", "400", "1e4", "2.5"}, []string{"size", "prob"}},
	// R's wilcox tables are cached across the elements of one call, and a call
	// whose m and n vary answers garbage (README, divergences): m and n are
	// scalars here
	{"wilcox", [][2][]string{
		{{"1", "3", "5", "10", "12"}, {"0", "-1", "NA", "2.5", "3.4"}},
		{{"1", "4", "6", "12", "9"}, {"0", "-1", "NA", "2.5"}}},
		[]string{"-1", "0", "1", "3", "10", "50", "100", "400", "1000", "2.5"}, []string{"m", "n"}},
	{"signrank", [][2][]string{
		{{"1", "3", "5", "10", "30", "100"}, {"0", "-1", "NA", "2.5", "3.4"}}},
		[]string{"-1", "0", "1", "3", "10", "50", "100", "400", "2500", "2.5"}, []string{"n"}},
}

func fuzzSlice27(r *rand.Rand) string {
	if r.Intn(8) == 0 {
		return fuzzTukey(r)
	}
	f := fuzzFams27[r.Intn(len(fuzzFams27))]
	kind := []string{"d", "p", "q"}[r.Intn(3)]
	logq := r.Intn(3) == 0
	lower := r.Intn(2) == 0
	dlog := kind == "d" && r.Intn(2) == 0
	edge := r.Intn(4) == 0
	pick := func(p []string) string { return p[r.Intn(len(p))] }
	vec := func(vals, ev []string, noInf bool) string {
		n := 1 + r.Intn(4)
		one := func() string {
			if edge && r.Intn(3) == 0 {
				return pick(ev)
			}
			return pick(vals)
		}
		if n == 1 {
			return one()
		}
		parts := make([]string, n)
		for i := range parts {
			parts[i] = one()
		}
		return "c(" + strings.Join(parts, ", ") + ")"
	}
	var first string
	switch {
	case kind == "q" && logq:
		first = vec([]string{"-1e-5", "-0.1", "-0.7", "-2", "-20"}, []string{"0", "-Inf", "0.5", "NA", "NaN"}, false)
	case kind == "q":
		first = vec([]string{"0.001", "0.1", "0.25", "0.5", "0.9", "0.999", "1e-10"}, []string{"0", "1", "-0.5", "1.5", "NA", "NaN"}, false)
	default:
		first = vec(f.xs, []string{"Inf", "-Inf", "NA", "NaN"}, false)
	}
	args := first
	names := append([]string(nil), f.names...)
	if f.name == "nbinom" && r.Intn(3) == 0 {
		names[1] = "mu"
	}
	for i, nm := range names {
		var v string
		if nm == "mu" {
			v = vec([]string{"0.5", "2.2", "30", "400"}, []string{"0", "-1", "Inf", "NA"}, false)
		} else if f.name == "wilcox" {
			v = pick(f.params[i][0])
			if edge && r.Intn(3) == 0 {
				v = pick(f.params[i][1])
			}
		} else {
			v = vec(f.params[i][0], f.params[i][1], false)
		}
		if r.Intn(2) == 0 || nm == "mu" {
			args += ", " + nm + " = " + v
		} else {
			args += ", " + v
		}
	}
	switch kind {
	case "d":
		if dlog {
			args += ", log = TRUE"
		}
	default:
		if !lower {
			args += ", lower.tail = FALSE"
		}
		if logq {
			args += ", log.p = TRUE"
		}
	}
	call := fmt.Sprintf("%s%s(%s)", kind, f.name, args)
	if edge {
		return "# " + f.name + "\n" + "signif(" + call + ", 6) # libm"
	}
	return "# " + f.name + "\n" + "signif(" + call + ", 9) # libm"
}

func fuzzTukey(r *rand.Rand) string {
	pick := func(p []string) string { return p[r.Intn(len(p))] }
	flags := ""
	if r.Intn(2) == 0 {
		flags += ", lower.tail = FALSE"
	}
	logp := r.Intn(4) == 0
	if logp {
		flags += ", log.p = TRUE"
	}
	// values whose tails are not smaller than 1e-3: R's absolute error is about
	// 1e-15, so a smaller tail would be compared at its noise
	nm := pick([]string{"2", "3", "4", "5", "8", "10", "2.5"})
	df := pick([]string{"2", "5", "10", "30", "100", "1000", "2.5", "30000", "Inf"})
	nr := ""
	if r.Intn(4) == 0 {
		nr = ", nranges = " + pick([]string{"1", "2", "3", "2.5"})
	}
	if r.Intn(2) == 0 {
		q := pick([]string{"1", "2", "3", "4", "2.5"})
		return "# tukey\nsignif(ptukey(" + q + ", " + nm + ", " + df + nr + flags + "), 3) # tukey"
	}
	p := pick([]string{"0.01", "0.1", "0.5", "0.9", "0.95", "0.99"})
	// R's qtukey secant iteration answers NaN ("convergence failed") for many
	// nranges > 1, so the quantile is fuzzed with the default nranges only
	nr = ""
	if logp {
		p = pick([]string{"-0.05", "-0.5", "-3"})
	}
	// R's quantile is a secant iteration good to 1e-4, so the answer is compared
	// through the distribution function: both must return p to three digits
	args := ", " + nm + ", " + df + nr + flags
	return "# tukey\nsignif(ptukey(qtukey(" + p + args + ")" + args + "), 3) # tukey"
}
