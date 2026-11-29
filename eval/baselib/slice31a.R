integrate <- function(f, lower, upper, ..., subdivisions = 100L,
                      rel.tol = .Machine$double.eps^0.25, abs.tol = rel.tol,
                      stop.on.error = TRUE, keep.xy = FALSE, aux = NULL) {
  f <- match.fun(f)
  if (!isTRUE(length(lower) == 1)) stop("length(lower) == 1 is not TRUE")
  if (!isTRUE(length(upper) == 1)) stop("length(upper) == 1 is not TRUE")
  if (is.na(lower) || is.na(upper)) stop("a limit is NA or NaN")
  integrand <- function(x) f(x, ...)
  limit <- as.integer(subdivisions)
  tiny <- max(50 * .Machine$double.eps, 5e-29)
  tolBad <- abs.tol <= 0 && rel.tol < tiny
  if (limit < 1L || tolBad) stop("invalid parameter values")
  fit <- ..integrate(integrand, as.double(lower), as.double(upper), limit,
                     as.double(rel.tol), as.double(abs.tol))
  ier <- fit$ierr
  msg <- switch(as.character(ier),
                "0" = "OK",
                "-1" = "evaluation of function gave a result of wrong length",
                "-2" = "evaluation of function gave a result of wrong type",
                "-3" = "non-finite function value",
                "1" = "maximum number of subdivisions reached",
                "2" = "roundoff error was detected",
                "3" = "extremely bad integrand behaviour",
                "4" = "roundoff error is detected in the extrapolation table",
                "5" = "the integral is probably divergent",
                "the input is invalid")
  if (ier < 0 || ier == 6L) stop(msg)
  if (ier > 0 && stop.on.error) stop(msg)
  res <- list()
  res[["value"]] <- fit$value
  res[["abs.error"]] <- fit$abs.error
  res[["subdivisions"]] <- fit$subdivisions
  res[["message"]] <- msg
  res[["call"]] <- match.call()
  class(res) <- "integrate"
  res
}

print.integrate <- function(x, digits = getOption("digits"), ...) {
  line <- if (identical(x[["message"]], "OK")) {
    paste0(format(x[["value"]], digits = digits),
           " with absolute error < ", format(x[["abs.error"]], digits = 2L))
  } else paste0("failed with message ", sQuote(x[["message"]]))
  cat(line, "\n", sep = "")
  invisible(x)
}
