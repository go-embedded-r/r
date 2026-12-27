# The oracle's clean-room guard

The R oracle (`internal/oracle/oracle.R`) runs real R as a black box to
produce goldens. The clean-room rule says its probes may observe what R
computes, never what R's own R code says. The guard exists so that a probe
cannot hand the code of a base-package closure back by accident.

## Design: scan the serialized bytes

Earlier versions re-implemented `serialize()`'s traversal by hand (lists,
symbols, environments, attributes, closure environments, parents, named
environments) and every review found another gap. The boundary now uses
R's own traversal: the reply is serialized once with
`serialize(x, NULL, xdr = TRUE, version = 3L, refhook = hook)` and those
exact bytes are scanned, then sent. The bytes checked are the bytes sent.

1. **Fingerprints.** At start, each closure of the guarded packages is
   deparsed once; the text, reduced to printable ASCII without quotes,
   backslashes or `[N]` prefixes, is cut into windows of 48 characters every
   16 characters.
2. **Scan.** The bytes are reduced the same way: serialization item headers
   (a NUL, the type byte, a NUL) are dropped and only bytes 33..126 are kept
   (strings hold no NUL, so a dropped header never eats string text). On both
   sides, backquotes and `attr(,"name")` headings are dropped too, so that
   printed symbols match their deparsed text. The result is refused when any
   48-character window is a fingerprint. The bytes are scanned twice: once
   with symbol names and references read as text, and once with them left out,
   so that attribute names lying between the pieces of a text do not break the
   windows. Every string, symbol name, attribute, raw vector and language
   object that `serialize` writes is therefore seen, wherever it hides. When
   `evalcase` refuses a value, the output and warnings captured while
   producing it are discarded with it.
3. **Environments.** `serialize` writes the global, base and empty
   environments, namespaces and `package:*` environments as references, not
   contents. That is by design and is why they are safe: nothing of their
   contents leaves the process. Every other environment, including one that
   only carries a `name` attribute, is written whole, and `refhook` is called
   for it once. The hook counts them and checks each frame's items for a base
   closure (below), then returns NULL so `serialize` still writes it. Nothing
   is skipped: the forgeable named-environment exemption of the hand walk is
   gone.
4. **Closures.** A closure's code is written as token names, not as the
   deparse text, so window matching cannot see it. Closure identity is
   therefore decided before serialization by `holds_base_closure` (the
   registry of guarded closures, `identical()`, and the environment of a
   closure being a guarded package's namespace), on the value and, through
   the hook, on every anonymous environment. Fingerprints are cut from a
   closure's body only: its signature (formals and defaults) is documented,
   and `args(utils::read.table)` returns that signature with a NULL body.
   `evalcase` prints its value, and the printed signature used to match the
   first window of the deparse, so it was refused there and answered by
   `eval`; with body-only fingerprints both answer it.
5. **Fail closed.** Any error, a missing fingerprint table once armed, a
   reply over **8 MiB** of serialized bytes, more than **20000** anonymous
   environments, more than 20000 nodes for the identity walk, or a **30 s**
   time limit refuses the reply. A refusal answers
   `oracle: printing base closures is disallowed by the clean-room rule`.
   Condition messages are checked as text too.

## Other contract items

- **Windows lying inside a string literal of the code are not
  fingerprints.** An error message that a base function raises is output
  any user sees, not code. The `call` field of an error reply is not scanned
  as text (a known limit).
- **The readers list is defence in depth.** `print`, `deparse`, `dput`,
  `body`, `as.list`, `format`, `str`, `show`, ... refuse a closure of a
  guarded package given as an argument, and so does every alias of one.
- **The parse family refuses text that names `.Internal`**; the oracle's own
  operations use the unguarded parse.
- **A session that only parses answers with its own text.** `deparse`,
  `deparse2`, `parsedata`, `tokens`, `tree` and `parseerror` only parse the
  text of their request and write it back. Until any other operation has run,
  their reply holds nothing the sender does not have, and its bytes are not
  searched for code, and the 8 MiB bound does not apply (the reply's size
  follows the request's; the identity walk still applies):
  `rparity corpus` deparses R's own source files, which it reads itself. Any
  other operation may run code that redefines what these call, so from the
  first one on every reply of the session is searched.
- **`protect(source)` is a test-only, additive operation.**
  `internal/oracle/guard_test.go` runs the bypass attempts (list splits,
  symbols, probe-built and named environments, attributes, closure
  environments and parents, `local()` closures, raw encodings, size and
  node budgets, `.Internal` reached by indirection) against such a fixture,
  never against R's code, and asserts a refusal for each, plus that
  legitimate probes are still answered.

## Known limits

- A fragment is caught only if it carries about 63 consecutive reduced
  characters of deparsed code.
- Reformatting defeats it: reversing, `chartr`, encodings, `utf8ToInt`
  (numbers are not text), splitting into single characters, or interleaving
  short pieces with other string values.
- `serialize` writes a repeated symbol as a back-reference. The scan keeps
  serialize's reference table (symbols, environments, namespaces, packages in
  order of first appearance; the payload of a raw vector is not part of it)
  and reads a reference as the symbol's text. The table is rebuilt from the
  byte patterns of the headers, not from a full unserialize, so a vector of
  data that imitates a header could shift it.
- Deparse text of a user-built closure or language object is not deparsed at
  the boundary; only what `serialize` writes is scanned.
- A probe writing to `/dev/stdout` directly, or using a C-level side
  channel, is not seen.
- Startup is 2 to 4 seconds longer (fingerprints of every guarded closure).
- A string literal of 48 or more characters in a closure is exempt.
- Live tests need R and run in CI (`RGO_REQUIRE_ORACLE=1`).
- The guard prevents accidental disclosure. A deliberately adversarial
  probe is out of scope.
