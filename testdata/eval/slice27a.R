k <- c(-1, 0, 3, 7, 20, 25); signif(dbinom(k, 20, 0.3), 9); signif(pbinom(k, 20, 0.3), 9); signif(pbinom(k, 20, 0.3, lower.tail = FALSE, log.p = TRUE), 9); signif(dbinom(k, 20, 0.3, log = TRUE), 9)
#---
p <- c(0, 0.001, 0.1, 0.5, 0.9, 0.999, 1); qbinom(p, 50, 0.4); qbinom(p, 50, 0.4, lower.tail = FALSE); qbinom(log(p[2:6]), 50, 0.4, log.p = TRUE)
#---
k <- c(-1, 0, 2, 5, 12, 40); signif(dpois(k, 4.5), 9); signif(ppois(k, 4.5), 9); signif(ppois(k, 4.5, lower.tail = FALSE), 9); signif(ppois(k, 700), 9); qpois(c(0, 0.01, 0.5, 0.99, 1), 4.5); qpois(c(0.1, 0.5), 0.5)
#---
k <- c(-1, 0, 1, 4, 30); signif(dgeom(k, 0.2), 9); signif(pgeom(k, 0.2), 9); signif(pgeom(k, 0.2, lower.tail = FALSE, log.p = TRUE), 9); qgeom(c(0, 0.1, 0.5, 0.99, 1), 0.2); qgeom(0.5, 1)
#---
k <- 0:6; signif(dhyper(k, 10, 7, 6), 9); signif(phyper(k, 10, 7, 6), 9); signif(phyper(k, 10, 7, 6, lower.tail = FALSE), 9); qhyper(c(0, 0.2, 0.5, 0.9, 1), 10, 7, 6); qhyper(c(0.2, 0.5), 10, 7, 6, lower.tail = FALSE)
#---
k <- c(-1, 0, 2, 6, 40); signif(dnbinom(k, 3, 0.4), 9); signif(pnbinom(k, 3, 0.4), 9); signif(pnbinom(k, size = 2.5, mu = 4, lower.tail = FALSE), 9); qnbinom(c(0, 0.2, 0.5, 0.95, 1), 3, 0.4); qnbinom(c(0.2, 0.5), size = 2.5, mu = 4); dnbinom(0:2, 0, 0.5); qnbinom(0.5, 0, mu = 3)
#---
dbinom(2.5, 10, 0.5); dpois(1.5, 2); dgeom(0.5, 0.5); dhyper(1.5, 5, 5, 4); dnbinom(1.5, 3, 0.5); signif(pbinom(2.0000001, 10, 0.5), 9); qbinom(0.5, 10.4, 0.5); dbinom(2, 10.5, 0.5)
#---
dbinom(1, Inf, 0.5); pbinom(1, Inf, 0.5); qbinom(0.5, Inf, 0.5); dpois(1, Inf); ppois(3, Inf); ppois(Inf, Inf); qpois(0.5, Inf); dnbinom(1, Inf, 0.5); pnbinom(1, Inf, 0.5); qnbinom(c(0, 0.2, 0.8, 1), Inf, 0.4); phyper(1, Inf, 3, 2); dbinom(1, 5, c(-0.1, 1.5, NA, NaN))
#---
qpois(0.1, 0.5); 1 / qpois(0.1, 0.5); 1 / qbinom(0.1, 20, 0.01); 1 / qnbinom(0.1, 100, 0.999); 1 / qgeom(0.1, 0.9); 1 / qhyper(0.1, 3, 20, 2)
