..optim_control <- function(control, npar, method, who) {
  con <- list(trace = 0L, fnscale = 1, parscale = rep.int(1, npar),
              ndeps = rep.int(1e-3, npar),
              maxit = if (method == "Nelder-Mead") 500L else if (method == "SANN") 10000L else 100L,
              abstol = -Inf, reltol = sqrt(.Machine$double.eps), alpha = 1,
              beta = 0.5, gamma = 2, REPORT = if (method == "BFGS") 10L else 100L,
              warn.1d.NelderMead = TRUE, type = 1, lmm = 5, factr = 1e7,
              pgtol = 0, tmax = 10, temp = 10)
  nmsC <- names(con)
  con[(namc <- names(control))] <- control
  if (length(noNms <- namc[!namc %in% nmsC]))
    warning("unknown names in control: ", paste(noNms, collapse = ", "), call. = FALSE)
  if (method == "L-BFGS-B" && any(c("reltol", "abstol") %in% namc))
    warning("method L-BFGS-B uses 'factr' (and 'pgtol') instead of 'reltol' and 'abstol'", call. = FALSE)
  if (length(con$parscale) != npar) stop("'parscale' is of the wrong length")
  if (length(con$ndeps) != npar) stop("'ndeps' is of the wrong length")
  con
}

optim <- function(par, fn, gr = NULL, ...,
                  method = c("Nelder-Mead", "BFGS", "CG", "L-BFGS-B", "SANN", "Brent"),
                  lower = -Inf, upper = Inf, control = list(), hessian = FALSE) {
  npar <- length(par)
  nms <- names(par)
  method <- match.arg(method)
  bounded <- any(is.finite(lower)) || any(is.finite(upper)) || any(lower == Inf) || any(upper == -Inf)
  if (bounded && method %in% c("Nelder-Mead", "BFGS", "CG", "SANN")) {
    warning("bounds can only be used with method L-BFGS-B (or Brent)")
    method <- "L-BFGS-B"
  }
  con <- ..optim_control(control, npar, method)
  fn1 <- function(par) fn(par, ...)
  gr1 <- NULL
  if (!is.null(gr)) gr1 <- function(par) gr(par, ...)
  if (method == "SANN")
    stop("method \"SANN\" is not supported by this evaluator (simulated annealing is not in go-numerics/optimize yet)")
  if (method == "Brent") {
    if (npar != 1) stop("method = \"Brent\" is only available for one-dimensional optimization")
    if (!all(is.finite(lower), is.finite(upper))) stop("'lower' and 'upper' must be finite values")
    scaled <- function(x) fn(x, ...) / con$fnscale
    found <- optimize(scaled, lower = lower, upper = upper, tol = con$reltol)
    res <- list(par = found$minimum, value = found$objective * con$fnscale,
                counts = c(`function` = NA_integer_, gradient = NA_integer_),
                convergence = 0L, message = NULL)
  } else {
    if (method == "Nelder-Mead" && npar == 1 && con$warn.1d.NelderMead)
      warning("one-dimensional optimization by Nelder-Mead is unreliable:\nuse \"Brent\" or optimize() directly")
    fnn <- if (is.null(nms)) fn1 else function(par) { names(par) <- nms; fn1(par) }
    grn <- if (is.null(gr1) || is.null(nms)) gr1 else function(par) { names(par) <- nms; gr1(par) }
    res <- ..optim(fnn, grn, as.double(par), method, rep_len(as.double(lower), npar),
                   rep_len(as.double(upper), npar), con$fnscale, con$parscale, con$ndeps,
                   con$maxit, con$abstol, con$reltol, con$factr, con$pgtol, con$lmm)
    names(res$par) <- nms
  }
  if (hessian)
    res$hessian <- ..optimhess_named(fn1, gr1, res$par, con, nms)
  res
}

..optimhess_named <- function(fn1, gr1, par, con, nms) {
  fnn <- if (is.null(nms)) fn1 else function(p) { names(p) <- nms; fn1(p) }
  grn <- if (is.null(gr1) || is.null(nms)) gr1 else function(p) { names(p) <- nms; gr1(p) }
  H <- ..optimhess(fnn, grn, as.double(par), con$fnscale, con$parscale, con$ndeps)
  if (!is.null(nms)) dimnames(H) <- list(nms, nms)
  H
}

optimHess <- function(par, fn, gr = NULL, ..., control = list()) {
  npar <- length(par)
  settings <- list(fnscale = 1, parscale = rep(1, npar), ndeps = rep(1e-3, npar))
  for (key in names(control)) settings[[key]] <- control[[key]]
  if (length(settings$parscale) != npar) stop("'parscale' is of the wrong length")
  if (length(settings$ndeps) != npar) stop("'ndeps' is of the wrong length")
  objective <- function(p) fn(p, ...)
  slope <- NULL
  if (!is.null(gr)) slope <- function(p) gr(p, ...)
  ..optimhess_named(objective, slope, par, settings, names(par))
}

constrOptim <- function(theta, f, grad, ui, ci, mu = 1e-04, control = list(),
                        method = if (is.null(grad)) "Nelder-Mead" else "BFGS",
                        outer.iterations = 100, outer.eps = 1e-05, ..., hessian = FALSE) {
  # the adaptive logarithmic barrier of ?constrOptim (Lange 2001, p. 185 ff):
  # the constraints are ui %*% theta - ci >= 0
  direction <- if (isTRUE(control$fnscale < 0)) -1 else 1
  weight <- direction * mu
  slack <- function(th) as.vector(ui %*% th) - ci
  if (any(slack(theta) <= 0)) stop("initial value is not in the interior of the feasible region")
  # penalised objective around the anchor (the previous outer iterate)
  penalised <- function(th, anchor, ...) {
    g <- slack(th)
    if (any(g < 0)) return(NaN)
    pen <- sum(slack(anchor) * log(g)) - sum(ui %*% th)
    if (!is.finite(pen)) pen <- -Inf
    f(th, ...) - weight * pen
  }
  penalised_grad <- function(th, anchor, ...) {
    ratio <- slack(anchor) / slack(th)
    grad(th, ...) - weight * (as.vector(crossprod(ui, ratio)) - colSums(ui))
  }
  total <- c(`function` = 0L, gradient = 0L)
  cur <- f(theta, ...)
  pen_now <- penalised(theta, theta, ...)
  outer <- 0L
  repeat {
    outer <- outer + 1L
    anchor <- theta
    prev_obj <- cur
    pen_prev <- pen_now
    fit <- optim(anchor, function(th, ...) penalised(th, anchor, ...),
                 if (is.null(grad)) NULL else function(th, ...) penalised_grad(th, anchor, ...),
                 method = method, control = control, hessian = hessian, ...)
    pen_now <- fit$value
    total <- total + fit$counts
    if (is.finite(pen_now) && is.finite(pen_prev) &&
        abs(pen_now - pen_prev) < (0.001 + abs(pen_now)) * outer.eps) break
    theta <- fit$par
    cur <- f(theta, ...)
    if (direction * cur > direction * prev_obj || outer >= outer.iterations) break
  }
  if (outer == outer.iterations) {
    fit$convergence <- 7
    fit$message <- gettext("Barrier algorithm ran out of iterations and did not converge")
  }
  fit$outer.iterations <- outer
  fit$counts <- total
  fit$barrier.value <- fit$value
  fit$value <- f(fit$par, ...)
  fit
}
