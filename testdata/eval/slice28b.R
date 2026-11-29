P <- function(x) list(head(x, 6), c(sum(x), sum(x * seq_along(x))), .Random.seed[2]); for (pr in list(c(10, .3), c(10, .8), c(50, .5), c(100, .3), c(100, .9), c(1000, .5), c(5000, .01), c(1e5, .3), c(1e7, .5), c(3, .5), c(1, .5), c(40, .75))) { set.seed(1); print(P(rbinom(3000, pr[1], pr[2]))) }
#---
P <- function(x) list(head(x, 6), c(sum(x), sum(x * seq_along(x))), .Random.seed[2]); for (m in c(0.01, 0.5, 1, 2.5, 5, 9.9, 10, 10.5, 15, 25, 100, 1000, 1e5)) { set.seed(2); print(P(rpois(3000, m))) }
#---
P <- function(x) list(head(x, 6), c(sum(x), sum(x * seq_along(x))), .Random.seed[2]); set.seed(3); print(P(rgeom(3000, 0.2))); set.seed(3); print(P(rgeom(3000, 0.01))); set.seed(3); print(P(rgeom(3000, 0.9))); set.seed(3); print(P(rnbinom(3000, 3, 0.4))); set.seed(3); print(P(rnbinom(3000, 0.5, 0.1))); set.seed(3); print(P(rnbinom(3000, 10, mu = 4))); set.seed(3); print(P(rnbinom(3000, 2.5, mu = 100)))
#---
P <- function(x) list(head(x, 6), c(sum(x), sum(x * seq_along(x))), .Random.seed[2]); for (pr in list(c(5, 5, 3), c(10, 7, 8), c(20, 30, 10), c(100, 200, 50), c(500, 300, 400), c(1000, 1000, 600), c(30, 2000, 100), c(3000, 5000, 4000), c(60, 40, 90), c(4, 6, 10), c(50, 50, 0), c(70, 30, 100))) { set.seed(4); print(P(rhyper(2000, pr[1], pr[2], pr[3]))) }
#---
P <- function(x) list(head(x, 6), c(sum(x), sum(x * seq_along(x))), .Random.seed[2]); set.seed(5); print(P(rsignrank(2000, 10))); set.seed(5); print(P(rsignrank(2000, 50))); set.seed(5); print(P(rwilcox(2000, 5, 7))); set.seed(5); print(P(rwilcox(2000, 20, 30))); set.seed(5); print(P(rwilcox(2000, 3, 0)))
#---
set.seed(6); x <- rmultinom(5, 20, c(a = 0.2, b = 0.5, c = 0.3)); print(x); print(.Random.seed[2]); set.seed(6); print(rmultinom(3, 100, c(1, 2, 3, 0, 4))); set.seed(6); print(rmultinom(4, 7, c(1, 1))); print(.Random.seed[2]); set.seed(6); print(rmultinom(2, 1000, rep(1, 6)))
#---
set.seed(7); print(rbinom(6, c(5, 50, 500), c(0.2, 0.5))); print(.Random.seed[2]); set.seed(7); print(rpois(6, c(1, 20))); set.seed(7); print(rhyper(6, c(5, 50), 20, 10)); print(.Random.seed[2])
#---
set.seed(8); print(rbinom(3, 1e10, 0.5)); print(.Random.seed[2]); set.seed(8); print(typeof(rbinom(2, 10, 0.5))); print(typeof(rbinom(2, 1e10, 0.5))); set.seed(8); print(rpois(3, 1e10) > 0); print(typeof(rpois(2, 3e9)))
