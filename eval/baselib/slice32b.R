nlm <- function(f, p, ..., hessian = FALSE, typsize = rep(1, length(p)),
                fscale = 1, print.level = 0, ndigit = 12, gradtol = 1e-06,
                stepmax = max(1000 * sqrt(sum((p/typsize)^2)), 1000),
                steptol = 1e-06, iterlim = 100, check.analyticals = TRUE) {
  objective <- function(x) f(x, ...)
  ..nlm(objective, as.double(p), isTRUE(hessian), as.double(typsize), fscale,
        ndigit, gradtol, stepmax, steptol, iterlim)
}

nlminb <- function(start, objective, gradient = NULL, hessian = NULL, ...,
                   scale = 1, control = list(), lower = -Inf, upper = Inf) {
  npar <- length(start)
  nms <- names(start)
  settings <- list(eval.max = 200L, iter.max = 150L, trace = 0L, abs.tol = 0,
                   rel.tol = 1e-10, x.tol = 1.5e-08, xf.tol = 2.2e-14,
                   step.min = 1, step.max = 1, sing.tol = 1e-10)
  stray <- setdiff(names(control), names(settings))
  for (key in stray)
    warning("unrecognized control element named ", sQuote(key), " ignored", call. = FALSE)
  for (key in setdiff(names(control), stray)) settings[[key]] <- control[[key]]
  named <- function(p) { names(p) <- nms; p }
  value <- function(p) objective(named(p), ...)
  slope <- NULL
  if (!is.null(gradient)) slope <- function(p) gradient(named(p), ...)
  res <- ..nlminb(as.double(start), value, slope, rep_len(as.double(lower), npar),
                  rep_len(as.double(upper), npar), settings$eval.max,
                  settings$iter.max, settings$rel.tol)
  names(res$par) <- nms
  res
}
