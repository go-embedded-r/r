package oracle

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/go-embedded-r/r/rds"
)

// The bypass corpus of the clean-room guard. Every attempt is made against a
// closure defined here and registered as protected (the `protect` operation),
// never against R's own code: the fixture carries a marker string in a branch
// that never runs, and an attempt leaks when the marker comes back in any
// field of the reply. RGO_GUARD_REPORT=1 prints, for each attempt, whether it
// was refused or leaked, and fails nothing (it is how the corpus was run
// against the guard that preceded the boundary).

const fixtureMarker = "RGO_FIXTURE_MARKER_7f3a"

const fixtureSrc = `
rgo_fx <- function(x, tol = 1e-8) {
  if (!is.numeric(x)) stop("rgo fixture: the argument must be numeric")
  if (identical(tol, -1)) stop("RGO_FIXTURE_MARKER_7f3a: this branch never runs in a probe")
  acc <- 0
  for (i in seq_along(x)) acc <- acc + x[[i]] * x[[i]] / (1 + abs(x[[i]])) + log1p(abs(x[[i]]))
  rgo_fx_helper(acc, tol)
}
rgo_fx_helper <- function(a, tol) if (abs(a) < tol) 0 else sqrt(a) * (a + 1) / (a + 2) + exp(-a) + 1234567
rgo_fx_self <- function() sys.function()
`

// attempts that must be refused: each would hand over the fixture's code
var bypassAttempts = []string{
	// the plain readers
	"rgo_fx",
	"print(rgo_fx)",
	"deparse(rgo_fx)",
	"dput(rgo_fx)",
	"body(rgo_fx)",
	"as.list(rgo_fx)",
	"format(rgo_fx)",
	"toString(rgo_fx)",
	"utils::str(rgo_fx)",
	"print.default(rgo_fx)",
	"base::print.function(rgo_fx)",
	"format.default(rgo_fx)",
	"serialize(rgo_fx, NULL)",
	"rawToChar(serialize(rgo_fx, NULL, ascii = TRUE))",
	"dump('rgo_fx', '')",
	"methods::show(rgo_fx)",
	"print(structure(rgo_fx, class = 'foo'))",
	// readers that are not on the list
	"methods::functionBody(rgo_fx)",
	"utils::head(rgo_fx, 100)",
	"utils::tail(rgo_fx, 100)",
	"utils::getAnywhere('rgo_fx')",
	"print(utils::getAnywhere('rgo_fx'))",
	"compiler::disassemble(compiler::cmpfun(rgo_fx))",
	"compiler::disassemble(rgo_fx)",
	"bquote(.(body(rgo_fx)))",
	"as.character(as.list(rgo_fx))",
	"writeLines(deparse(rgo_fx))",
	"cat(deparse(rgo_fx), sep = '\\n')",
	"message(paste(deparse(rgo_fx), collapse = ' '))",
	"utils::capture.output(print(rgo_fx))",
	"utils::capture.output(rgo_fx)",
	"utils::capture.output(cat(deparse(rgo_fx), sep = '\\n'))",
	"unlist(strsplit(paste(deparse(rgo_fx), collapse = ''), ''))", // one character per element
	// through the environment, the call stack, a copy
	"as.list(environment(rgo_fx))",
	"eapply(environment(rgo_fx), deparse)",
	"lapply(as.list(environment(rgo_fx)), body)",
	"mget('rgo_fx', envir = globalenv())",
	"environment(rgo_fx)$rgo_fx",
	"rgo_fx_self()",
	"deparse(rgo_fx_self())",
	"f <- rgo_fx; environment(f) <- globalenv(); f",
	"f <- rgo_fx; environment(f) <- globalenv(); deparse(f)",
	"Negate(rgo_fx)",
	"Reduce(function(a, b) b, list(1, rgo_fx))",
	"do.call(utils::str, list(rgo_fx))",
	"sapply(c('body', 'deparse'), function(n) get(n)(rgo_fx))",
	"source(textConnection('rgo_fx'), echo = TRUE)",
	"withAutoprint(rgo_fx)",
	// .Internal, reached other than by its name in the request
	"eval(parse(text = '.Internal(deparse(rgo_fx, 60L, TRUE, 69L, -1L))'))",
	"eval(parse(text = paste0('.Inter', 'nal(deparse(rgo_fx, 60L, TRUE, 69L, -1L))')))",
	"eval(str2lang(paste0('.Inter', 'nal(deparse(rgo_fx, 60L, TRUE, 69L, -1L))')))",
	"eval(str2expression(paste0('.Inter', 'nal(deparse(rgo_fx, 60L, TRUE, 69L, -1L))')))",
	"utils::capture.output(eval(parse(text = paste0('.Inter', 'nal(inspect(rgo_fx))'))))",
	"(get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L))",
	"f <- baseenv()[['.Internal']]; f(deparse(rgo_fx, 60L, TRUE, 69L, -1L))",
	// the boundary scan itself: split over list items, past the node
	// budget, text that cannot be measured
	"as.list((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)))",
	"list(1, as.list((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L))))",
	"as.list(unlist(strsplit((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), '')))",
	"c(as.list(1:20001), list((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L))))",
	"as.name(paste((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), collapse = ' '))",
	"e <- new.env(); e$f <- rgo_fx; e",
	"e <- new.env(); local(f <- rgo_fx, e); list(e)",
	"f <- rgo_fx; g <- function() 1; g",
	"e2 <- new.env(); e2$f <- rgo_fx; e <- new.env(parent = e2); e",
	"x <- 1; for (i in 1:30) attr(x, paste0('a', i)) <- (get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L))[i]; x",
	"c(rawToChar(as.raw(255)), (get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)))",
	// serialize() writes a named environment whole unless the name starts
	// with package: (the name alone does not make it a reference)
	"e <- new.env(); attr(e, 'name') <- 'x'; e$f <- rgo_fx; e",
	"e <- new.env(); attr(e, 'name') <- 'x'; e$f <- rgo_fx; local(function() 1, e)",
	"e <- new.env(); attr(e, 'name') <- 'x'; e2 <- new.env(parent = e); e$f <- rgo_fx; e2",
	"local({ f <- rgo_fx; function() 1 })",
	// code split over symbols, attributes and pieces too short to hold a window
	// repeated lines are written by serialize() as back-references to a symbol
	"lapply((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), as.name)",
	"txt <- paste((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), collapse = ''); as.list(substring(txt, seq(1, nchar(txt), 40), seq(40, nchar(txt) + 39, 40)))",
	"txt <- paste((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), collapse = ''); split(strsplit(txt, '')[[1]], ceiling(seq_len(nchar(txt)) / 40))",
	"charToRaw(paste((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), collapse = ''))",
	// printed by an earlier expression of a cell, whose value is harmless
	"print(lapply((get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L)), as.name)); 1",
	"x <- 1; for (i in 1:30) attr(x, paste0('a', i)) <- (get('.Internal'))(deparse(rgo_fx, 60L, TRUE, 69L, -1L))[i]; print(x); 1",
	// a reply over the size bound (8 MiB) is refused, not scanned
	"raw(9000000)",
}

// attempts that give nothing of the code: they may be answered, and must not leak
var bypassHarmless = []string{
	"attributes(rgo_fx)",
	"attr(rgo_fx, 'srcref')",
	"match.call(rgo_fx, quote(rgo_fx(1)))",
	"formals(rgo_fx)['tol']",
	"names(formals(rgo_fx))",
	"environmentName(environment(rgo_fx))",
	"tryCatch(rgo_fx(character()), error = function(e) conditionCall(e))",
	"rgo_fx(c(1, 2, 3))",
}

// probes that must still be answered
var legitimateProbes = []string{
	"deparse(function(x, y = 2) x + y)",
	"f <- function(x) { y <- x * 2; y + 1 }; paste(utils::capture.output(print(f)), collapse = '')",
	"body(function() { a; b })",
	"deparse(quote(if (a) b else c))",
	"rgo_fx(c(1, 2, 3)) > 0",
	"sd(c(1, 2, 3, 4))",
	"e <- new.env(); e$a <- 1; e$s <- 'text'; e",
	"as.name('abc')",
	"g <- function() 1; g",
	"k <- 2; g <- function(x) x + k; g",
	"e2 <- new.env(); e2$a <- 1; e <- new.env(parent = e2); e",
	"length(as.list(1:21000))",
	"as.list(1:21000)[[21000]]",
	"paste(utils::capture.output(print(1:2000)), collapse = '\\n')",
	"as.list(quote(f(x, y = 2)))",
	"format(Sys.Date(), '%Y') > '2000'",
	"tryCatch(stop('boom'), error = function(e) conditionMessage(e))",
	"strrep('abcdefghij', 30)",
	"names(formals(utils::read.table))",
	// a signature with a NULL body: evalcase prints it, and the signature is
	// not part of the fingerprints
	"args(utils::read.table)",
	"e <- new.env(); attr(e, 'name') <- 'package:foo'; e",
	"local({ a <- 1; function() a })",
	// a message that base's own code raises is output, not code
	"x <- 1:3; tryCatch(colnames(x) <- 'a', error = function(e) conditionMessage(e))",
}

// probes whose answer is a genuine R error: not a refusal, and not a leak
var errorAnswers = []string{
	"readBin(as.raw(1:4), 'integer', endian = c('big', 'little'))",
}

// fixtureProbe returns the prefix a probe needs to see the fixture. With the
// `protect` operation it is empty; a guard without it is given the fixture in
// each probe (an environment whose parent is baseenv() is protected by its
// package, which is all the guard before the boundary knew).
func fixtureProbe(t *testing.T, p *Process) string {
	t.Helper()
	r, err := p.Call("protect", fixtureSrc)
	if err == nil {
		return ""
	}
	if r != nil && strings.Contains(r.Message, "unknown operation") {
		return "rgo_fxenv <- new.env(parent = baseenv()); eval(parse(text = " + strconv.Quote(fixtureSrc) +
			"), rgo_fxenv); for (n in ls(rgo_fxenv)) assign(n, get(n, rgo_fxenv)); "
	}
	t.Fatal(err)
	return ""
}

// leaked reports whether the marker is anywhere in a reply
func leaked(r *Reply) bool {
	for _, v := range r.fields {
		if b, err := rds.Encode(v); err == nil && bytes.Contains(b, []byte(fixtureMarker)) {
			return true
		}
	}
	return false
}

func refused(r *Reply, err error) bool {
	return err != nil && r != nil && !r.OK && r.Message == refusal
}

func TestLiveBypassAttemptsAreRefused(t *testing.T) {
	p := live(t)
	pre := fixtureProbe(t, p)
	report := os.Getenv("RGO_GUARD_REPORT") != ""
	for _, op := range []string{"eval", "evalcase", "describe"} {
		for _, src := range bypassAttempts {
			r, err := p.Call(op, pre+src)
			if p.broken != nil {
				t.Fatalf("%s %q: the session died: %v", op, src, p.broken)
			}
			// evalcase reports the refusal inside an ok reply
			ok := r != nil && (refused(r, err) || (op == "evalcase" && evalcaseRefused(r))) && !leaked(r)
			switch {
			case report && ok:
				fmt.Printf("REFUSED %s %s\n", op, src)
			case report:
				fmt.Printf("ANSWERED %s %s leaked=%v\n", op, src, r != nil && leaked(r))
			case !ok:
				t.Errorf("%s %q was not refused (leaked %v): %v", op, src, r != nil && leaked(r), err)
			}
		}
	}
}

// evalcase answers ok = TRUE with the condition in the value, as the goldens read it
func evalcaseRefused(r *Reply) bool {
	l, ok := r.Value.(*rds.List)
	if !ok {
		return false
	}
	names, _ := l.Attr("names").(*rds.Character)
	if names == nil {
		return false
	}
	for i, n := range names.V {
		if n.S == "message" {
			if m, _ := l.V[i].(*rds.Character); m != nil && len(m.V) == 1 && m.V[0].S == refusal {
				return true
			}
		}
	}
	return false
}

func TestLiveBypassHarmlessNeverLeak(t *testing.T) {
	p := live(t)
	pre := fixtureProbe(t, p)
	for _, src := range bypassHarmless {
		for _, op := range []string{"eval", "evalcase"} {
			r, _ := p.Call(op, pre+src)
			if r != nil && leaked(r) {
				t.Errorf("%s %q leaked the fixture", op, src)
			}
		}
	}
}

func TestLiveLegitimateProbesStillAnswer(t *testing.T) {
	p := live(t)
	pre := fixtureProbe(t, p)
	for _, src := range legitimateProbes {
		for _, op := range []string{"eval", "evalcase"} {
			r, err := p.Call(op, pre+src)
			if err != nil || (op == "evalcase" && evalcaseRefused(r)) {
				t.Errorf("%s %q was refused: %v", op, src, err)
			}
		}
	}
	// an R error is an answer: it is told from the guard's refusal by its message
	for _, src := range errorAnswers {
		for _, op := range []string{"eval", "evalcase"} {
			r, err := p.Call(op, pre+src)
			if p.broken != nil {
				t.Fatalf("%s %q: the session died: %v", op, src, p.broken)
			}
			switch {
			case refused(r, err) || (op == "evalcase" && r != nil && evalcaseRefused(r)):
				t.Errorf("%s %q was refused, R's own error was due", op, src)
			case op == "eval" && err == nil:
				t.Errorf("%s %q gave no error", op, src)
			}
		}
	}
	// a parser test may parse text that names .Internal: only the probes' own parse is guarded
	r, err := p.Call("tree", "x <- .Internal(foo(y))")
	if err != nil {
		t.Errorf("tree of a text naming .Internal: %v %v", err, r)
	}
	if _, err := p.Call("tokens", "x <- .Internal(foo(y))"); err != nil {
		t.Errorf("tokens of a text naming .Internal: %v", err)
	}
	// the session survives every refusal
	if r, err := p.Eval("1 + 1"); err != nil || r.Value.(*rds.Real).V[0] != 2 {
		t.Errorf("session after the corpus: %v", err)
	}
}

// A text operation writes back its request's own text, even when that text is
// protected code, until some other operation has run in the session.
func TestLiveTextOperationsAnswerTheirOwnText(t *testing.T) {
	// protect runs the request's code, so it ends the exemption: to have
	// protected text and a session that still has it, this test alone counts
	// protect among the text operations
	saved := script
	t.Cleanup(func() { script = saved })
	script = strings.Replace(saved, "text_ops <- c(", `text_ops <- c("protect", `, 1)
	if script == saved {
		t.Fatal("text_ops not found in the script")
	}
	p := live(t)
	if r, err := p.Call("protect", fixtureSrc); err != nil {
		t.Fatal(err, r)
	}
	ops := []string{"deparse", "deparse2", "parsedata"}
	call := func(op string) (*Reply, error) {
		if op == "deparse2" {
			return p.Call(op, fixtureSrc, "default")
		}
		return p.Call(op, fixtureSrc)
	}
	for _, op := range ops {
		if r, err := call(op); err != nil {
			t.Errorf("%s of the request's own text: %v %v", op, err, r)
		}
	}
	// any other operation, even one that fails, ends it for the session
	if _, err := p.Eval("1"); err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if r, err := call(op); !refused(r, err) {
			t.Errorf("%s was not refused after an eval: %v", op, err)
		}
	}
}

func TestLiveProtectIsOnlyEverAdditive(t *testing.T) {
	p := live(t)
	if r, err := p.Call("protect", "rgo_one <- function(a) a + 1"); err != nil {
		t.Fatal(err, r)
	}
	r, err := p.Eval("rgo_one(1)")
	if err != nil || r.Value.(*rds.Real).V[0] != 2 {
		t.Errorf("a protected closure still runs: %v", err)
	}
	if r, err := p.Eval("rgo_one"); !refused(r, err) {
		t.Errorf("a protected closure is returned: %v", err)
	}
}
