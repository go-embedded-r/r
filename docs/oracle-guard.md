# The oracle's clean-room guard

The R oracle (`internal/oracle/oracle.R`) runs real R as a black box to
produce goldens. The clean-room rule says its probes may observe what R
computes, never what R's own R code says. The guard exists so that a probe
cannot hand the code of a base-package closure back by accident.

## Contract

1. **The boundary is the control.** Every reply, and every value an
   operation returns, is searched for the text of the packages' R code. At
   start, each closure of the guarded packages is deparsed once, its
   text, stripped of white space, quotes, backslashes and the `[N]` index
   prefixes of a printed vector (so that code printed one short line per
   element still matches), is cut into windows of 48 characters every 16
   characters, and those windows are the fingerprints. A reply is refused
   when any 48-character window of its stripped text is a fingerprint. The
   text searched is: character strings, output lines, and the deparse of
   language objects, closures, and the parts of lists, pairlists and
   attributes, symbols and the objects of an environment a probe built (not a
   package's or the global one), followed through their parents and through
   the environment of a closure up to the global, a package's or the base one
   (cycles and the node budget are bounded); the strings of a value, its items and its
   attributes are also searched as one text, in order, so code split over the
   items of a list or over attributes is caught. The scan fails closed:
   a value of more than 20000 nodes that are not plain numbers, or text that
   cannot be measured (invalid bytes), is refused. Condition messages are
   checked too. A refusal answers
   `oracle: printing base closures is disallowed by the clean-room rule`.
2. **Windows lying inside a string literal of the code are not
   fingerprints.** An error message that a base function raises is output
   any user sees, not code (`colnames(x) <- "a"` on a vector).
   The `call` field of an error reply (the single expression that failed,
   which R prints to every user) is not checked as text: some goldens hold
   one. A probe that builds an error whose call is a piece of base code
   could carry it out that way (a known limit).
3. **The readers list is defence in depth.** `print`, `deparse`, `dput`,
   `body`, `as.list`, `format`, `str`, `show`, ... refuse a closure of a
   guarded package given as an argument, and so does every alias of one
   found by identity (`methods::functionBody`).
4. **The parse family refuses text that names `.Internal`**
   (`parse`, `str2lang`, `str2expression`; other routes such as
   `textConnection` or `as.call` are not covered, and are left to the
   boundary of item 1), and `compiler::disassemble` is
   refused. The oracle's own operations (`tree`, `tokens`, `parse`
   goldens) use the unguarded parse, so parser tests may name `.Internal`.
5. **`protect(source)` is a test-only, additive operation.** It evaluates
   the source, registers each function as protected, and exposes it in the
   global environment. `internal/oracle/guard_test.go` runs about 55
   bypass attempts through `eval`, `evalcase` and `describe` against such a
   fixture, never against R's code, and asserts a refusal for each, plus
   that legitimate probes are still answered.

## Known limits

- A fragment is caught only if it carries about 63 consecutive stripped
  characters of deparsed code (48 + 16 - 1). Shorter fragments are not.
- Reformatting defeats it: reversing, `chartr`, encodings, `utf8ToInt`,
  splitting into characters and reordering.
- Only the default deparse text is fingerprinted. Other deparse options,
  `as.character` forms, and non-text dumps (`.Internal(inspect())`) are not
  matched; `.Internal` itself is stopped when it is named in a probe's
  text, and otherwise (via `get` or `baseenv()[[...]]`) only by the
  boundary.
- `formals` and `args` expose signatures and defaults, which are documented.
- A probe writing to `/dev/stdout` directly, or using a C-level side
  channel, is not seen. Raw serialization bytes are not text-scanned (the
  value check runs before serialization).
- Startup is 2 to 4 seconds longer (fingerprints of every guarded closure).
- A string literal of 48 or more characters in a closure is exempt, as
  item 2 says.
- `utils::str(list(...))` is refused (its default formals hold copies of
  base closures): an existing false positive.
- The guard prevents accidental disclosure. A deliberately adversarial
  probe is out of scope, and the verification uses our own fixture closures
  only.
