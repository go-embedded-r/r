# integrate and its print method, written from ?integrate (usage, arguments
# and value), the goldens of testdata/eval/slice31a.R, and the contract of the
# Go builtin ..integrate (eval/slice31.go).
#
# Texts for the QUADPACK codes: the netlib documentation of dqags and dqagi,
# https://www.netlib.org/quadpack/ (public domain), the "ier" entry. Codes 1,
# 2, 4 and 5 use the wording the goldens pin; 3 and 6 follow that entry.
..integrate_text <- c("maximum number of subdivisions reached",
                      "roundoff error was detected",
                      "extremely bad integrand behaviour",
                      "roundoff error is detected in the extrapolation table",
                      "the integral is probably divergent",
                      "the input is invalid")

# Codes -1, -2 and -3 are the builtin's own: an integrand answer of the wrong
# length, of the wrong type, or holding a value that is not finite.
..integrate_refusal <- c("evaluation of function gave a result of wrong length",
                         "evaluation of function gave a result of wrong type",
                         "non-finite function value")

integrate <- function(f, lower, upper, ..., subdivisions = 100L,
                      rel.tol = .Machine$double.eps^0.25, abs.tol = rel.tol,
                      stop.on.error = TRUE, keep.xy = FALSE, aux = NULL) {
  f <- match.fun(f)
  stopifnot(length(lower) == 1)
  stopifnot(length(upper) == 1)
  integrand <- function(x) f(x, ...)
  limit <- as.integer(subdivisions)
  rel <- as.double(rel.tol)
  abs <- as.double(abs.tol)
  # ?integrate: rel.tol may not fall below max(50 * eps, 0.5e-28) unless
  # abs.tol is positive; a limit under 1 is invalid too (QUADPACK code 6).
  floor.rel <- max(50 * .Machine$double.eps, 0.5e-28)
  no.room <- limit < 1L
  no.tolerance <- !(abs > 0 || rel >= floor.rel)
  if (no.room || no.tolerance) stop("invalid parameter values")
  res <- ..integrate(integrand, lower, upper, limit, rel, abs)
  code <- res$ierr
  if (code < 0L) stop(..integrate_refusal[-code])
  note <- if (code > 0L) ..integrate_text[code] else "OK"
  if (code > 0L && stop.on.error) stop(note)
  structure(list(value = res$value, abs.error = res$abs.error,
                 subdivisions = res$subdivisions, message = note,
                 call = match.call()),
            class = "integrate")
}

print.integrate <- function(x, digits = getOption("digits"), ...) {
  if (identical(x$message, "OK")) {
    cat(format(x$value, digits = digits), " with absolute error < ",
        format(signif(x$abs.error, 2)), "\n", sep = "")
  } else {
    cat("failed with message ", sQuote(x$message), "\n", sep = "")
  }
  invisible(x)
}
