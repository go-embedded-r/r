P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (a in c(0.1, 0.5, 0.99)) { set.seed(1); print(P(rgamma(600, a))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (a in c(1, 1.5, 3, 3.7, 10, 13.1, 50, 1000)) { set.seed(2); print(P(rgamma(600, a, scale = 2))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); set.seed(3); print(P(rexp(600))); set.seed(3); print(P(rexp(600, 5))); set.seed(3); print(P(rweibull(600, 2.5, 3))); set.seed(3); print(P(rcauchy(600, 1, 2))); set.seed(3); print(P(rlogis(600, 1, 2))); set.seed(3); print(P(rlnorm(600, 0.5, 0.3)))
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (ab in list(c(0.5, 0.5), c(0.3, 2), c(2, 0.3), c(1, 1), c(2, 3), c(5.5, 1.2), c(30, 40), c(0.9, 7))) { set.seed(4); print(P(rbeta(600, ab[1], ab[2]))) }
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); for (d in c(0.5, 1, 2.5, 7, 30, Inf)) { set.seed(5); print(P(rt(600, d))); set.seed(5); print(P(rchisq(600, d))) }; set.seed(5); print(P(rf(600, 3, 7))); set.seed(5); print(P(rf(600, Inf, 7))); set.seed(5); print(P(rf(600, 3, Inf)))
#---
P <- function(x) list(signif(head(x, 4), 10), signif(c(sum(x), sum(x * seq_along(x))), 10), .Random.seed[2]); set.seed(6); print(P(rchisq(300, 3, ncp = 2))); set.seed(6); print(P(rt(300, 5, ncp = 1))); set.seed(6); print(P(rf(300, 4, 6, ncp = 2))); set.seed(6); print(P(rbeta(300, 2, 3, ncp = 1.5)))
