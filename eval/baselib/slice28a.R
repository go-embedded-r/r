# Base library, slice 28 (random variates). Written from the help pages of
# R 4.6.2 (?Binomial, ?Poisson, ?GammaDist, ?Beta, ?Hypergeometric, ?Exponential,
# ?Weibull, ?Geometric, ?NegBinomial, ?Chisquare, ?TDist, ?FDist, ?Cauchy,
# ?Logistic, ?Lognormal, ?rmultinom, ?SignRank, ?Wilcoxon) and from experiments
# with the oracle. The generators are Go (..rdist, ..rmultinom).

rbinom <- function(n, size, prob) ..rdist("rbinom", n, size, prob)

rpois <- function(n, lambda) ..rdist("rpois", n, lambda)

rgeom <- function(n, prob) ..rdist("rgeom", n, prob)

rnbinom <- function(n, size, prob, mu) {
  if (!missing(mu)) {
    if (!missing(prob)) stop("'prob' and 'mu' both specified")
    ..rdist("rnbinomMu", n, size, mu)
  } else ..rdist("rnbinom", n, size, prob)
}

rhyper <- function(nn, m, n, k) ..rdist("rhyper", nn, m, n, k)

rsignrank <- function(nn, n) ..rdist("rsignrank", nn, n)

rwilcox <- function(nn, m, n) ..rdist("rwilcox", nn, m, n)

rexp <- function(n, rate = 1) ..rdist("rexp", n, 1/rate)

rgamma <- function(n, shape, rate = 1, scale = 1/rate) {
  both <- !missing(rate) && !missing(scale)
  if (both && !(abs(rate * scale - 1) < 1e-15))
    stop("specify 'rate' or 'scale' but not both")
  if (both) warning("specify 'rate' or 'scale' but not both")
  ..rdist("rgamma", n, shape, scale)
}

# The non-central variants follow the definitions of the help pages
# (?Chisquare, ?TDist, ?Beta, ?FDist): every central part is drawn for all n
# values at once, in the order the formula reads.

# a Poisson mixture of central chi-squares: see rnchisq in Go
rchisq <- function(n, df, ncp = 0) {
  if (missing(ncp)) return(..rdist("rchisq", n, df))
  ..rdist("rnchisq", n, df, ncp)
}

# (Z + ncp) / sqrt(V / df), Z standard normal, V chi-squared on df
rt <- function(n, df, ncp) {
  if (missing(ncp)) return(..rdist("rt", n, df))
  z <- rnorm(n, mean = ncp)
  v <- rchisq(n, df) / df
  z / sqrt(v)
}

# X / (X + Y), X non-central chi-squared on 2 * shape1, Y central on 2 * shape2
rbeta <- function(n, shape1, shape2, ncp = 0) {
  if (missing(ncp)) return(..rdist("rbeta", n, shape1, shape2))
  x <- rchisq(n, 2 * shape1, ncp = ncp)
  y <- rchisq(n, 2 * shape2)
  x / (x + y)
}

# (X / df1) / (Y / df2), X non-central chi-squared on df1, Y central on df2
rf <- function(n, df1, df2, ncp) {
  if (missing(ncp)) return(..rdist("rf", n, df1, df2))
  x <- rchisq(n, df1, ncp = ncp) / df1
  y <- rchisq(n, df2) / df2
  x / y
}

rcauchy <- function(n, location = 0, scale = 1) ..rdist("rcauchy", n, location, scale)

rlogis <- function(n, location = 0, scale = 1) ..rdist("rlogis", n, location, scale)

rlnorm <- function(n, meanlog = 0, sdlog = 1) ..rdist("rlnorm", n, meanlog, sdlog)

rweibull <- function(n, shape, scale = 1) ..rdist("rweibull", n, shape, scale)

rmultinom <- function(n, size, prob) {
  K <- length(prob)
  r <- matrix(..rmultinom(n, size, prob), nrow = K, ncol = n)
  if (!is.null(nm <- names(prob))) dimnames(r) <- list(nm, NULL)
  r
}
