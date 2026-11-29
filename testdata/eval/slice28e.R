P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (p in list(c(3, 2), c(0.5, 7), c(0, 3), c(10, 0.1), c(1, 40), c(2.5, 0))) { set.seed(11); print(P(rchisq(300, p[1], ncp = p[2]))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (p in list(c(5, 1), c(0.7, -2), c(30, 0), c(Inf, 1.5), c(2, 8))) { set.seed(12); print(P(rt(300, p[1], ncp = p[2]))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (p in list(c(4, 6, 2), c(0.5, 3, 1), c(Inf, 5, 2), c(3, Inf, 1), c(4, 6, 0), c(7, 2, 12))) { set.seed(13); print(P(rf(300, p[1], p[2], ncp = p[3]))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (p in list(c(2, 3, 1.5), c(0.5, 0.5, 2), c(5, 1, 0.3), c(2, 3, 0), c(1, 1, 30))) { set.seed(14); print(P(rbeta(300, p[1], p[2], ncp = p[3]))) }
#---
s <- function(e) { set.seed(3); v <- e; print(v); print(runif(1)) }; s(rchisq(3, NaN, ncp = 1)); s(rchisq(3, 2, ncp = NaN)); s(rchisq(3, 2, ncp = Inf)); s(rchisq(3, -1, ncp = 1)); s(rchisq(3, 2, ncp = -1)); s(rchisq(3, Inf, ncp = 0)); s(rchisq(3, Inf, ncp = 2)); s(rchisq(3, 0, ncp = 0))
#---
s <- function(e) { set.seed(3); v <- e; print(v); print(runif(1)) }; s(rchisq(c(3, 1, 1), c(1, 2, 3), ncp = c(0, 1))); s(rt(5, c(2, 9), ncp = c(1, 0, -1))); s(rf(5, c(2, 9), 4, ncp = c(1, 0, 3))); s(rbeta(5, c(2, 9), 3, ncp = c(1, 0)))
