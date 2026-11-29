optimize <- function(f, interval, ..., lower = min(interval), upper = max(interval),
                     maximum = FALSE, tol = .Machine$double.eps^0.25) {
  g <- if (maximum) function(arg) -f(arg, ...) else function(arg) f(arg, ...)
  at <- ..fmin(g, lower, upper, tol)
  out <- list(at, f(at, ...))
  names(out) <- c(if (maximum) "maximum" else "minimum", "objective")
  out
}

optimise <- optimize

# One step outward: each end that has to move does so by a step of 1% of its
# size (at least 1e-6), which doubles every time the end moves again.
..uniroot_widen <- function(f, lower, upper, flo, fup, how, maxiter, ...) {
  step <- 0.01 * pmax(1e-4, abs(c(lower, upper)))
  n <- 0L
  while (n < maxiter) {
    n <- n + 1L
    moveUp <- how == "yes" || (how == "upX" && fup < 0) || (how == "downX" && fup > 0)
    moveDown <- how == "yes" || (how == "upX" && flo > 0) || (how == "downX" && flo < 0)
    if (moveDown) {
      lower <- lower - step[1L]
      step[1L] <- 2 * step[1L]
      flo <- f(lower, ...)
    }
    if (moveUp) {
      upper <- upper + step[2L]
      step[2L] <- 2 * step[2L]
      fup <- f(upper, ...)
    }
    if (is.na(flo) || is.na(fup) || !is.finite(lower) || !is.finite(upper)) stop("no sign change found in ", n, " iterations")
    if (!(flo * fup > 0)) return(list(lower, upper, flo, fup, n))
  }
  stop(sprintf("no sign change found in %d iterations", n))
}

..uniroot_check <- function(interval, lower, upper, f.lower, f.upper, maxiter) {
  # the first condition that holds is the error, in this order
  bad <- c(
    "'interval' must be a vector of length 2" = !is.null(interval) && length(interval) != 2L,
    "lower < upper  is not fulfilled" = !(is.numeric(lower) && is.numeric(upper) && lower < upper),
    "f.lower = f(lower) is NA" = anyNA(f.lower),
    "f.upper = f(upper) is NA" = anyNA(f.upper),
    "'maxiter' must be positive" = anyNA(maxiter[1L]) || maxiter[1L] <= 0)
  if (any(bad)) stop(names(bad)[which(bad)[1L]], call. = FALSE)
}

uniroot <- function(f, interval, ..., lower = min(interval), upper = max(interval),
                    f.lower = f(lower, ...), f.upper = f(upper, ...),
                    extendInt = c("no", "yes", "downX", "upX"), check.conv = FALSE,
                    tol = .Machine$double.eps^0.25, maxiter = 1000, trace = 0) {
  ..uniroot_check(if (missing(interval)) NULL else interval, lower, upper, f.lower, f.upper, maxiter)
  extendInt <- match.arg(extendInt)
  extended <- NA_integer_
  if (f.lower * f.upper > 0) {
    if (extendInt == "no") stop("f() values at end points not of opposite sign")
    w <- ..uniroot_widen(f, lower, upper, f.lower, f.upper, extendInt, maxiter, ...)
    lower <- w[[1L]]; upper <- w[[2L]]; f.lower <- w[[3L]]; f.upper <- w[[4L]]
    extended <- w[[5L]]
  }
  z <- ..zeroin(function(arg) f(arg, ...), lower, upper, f.lower, f.upper, tol, maxiter)
  if (z[4L] == 0) {
    msg <- sprintf("_NOT_ converged in %d iterations", as.integer(z[2L]))
    if (check.conv) stop(msg) else warning(msg)
  }
  list(root = z[1L], f.root = f(z[1L], ...),
       iter = as.integer(z[2L]) + if (is.na(extended)) 0L else extended,
       init.it = extended, estim.prec = z[3L])
}

polyroot <- function(z) ..polyroot(z)
