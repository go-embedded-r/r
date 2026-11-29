signif(ptukey(c(0, 1, 2.5, 3.5, 5, 8), 4, 20), 6); signif(ptukey(c(1, 3.5, 5), 4, 20, lower.tail = FALSE), 6); signif(ptukey(3.5, 4, 20, log.p = TRUE), 6)
#---
signif(ptukey(c(2, 3.5, 5), 3, Inf), 6); signif(ptukey(3, 5, 30, nranges = 2), 6); signif(ptukey(3.5, 2.5, 10.5), 5); signif(ptukey(3.5, 3, 25001), 6) == signif(ptukey(3.5, 3, Inf), 6)
#---
signif(qtukey(c(0.5, 0.9, 0.95, 0.99), 4, 20), 3); signif(qtukey(0.05, 4, 20, lower.tail = FALSE), 3); signif(qtukey(c(0, 1), 3, 10)); signif(qtukey(0.95, 10, Inf), 3); signif(qtukey(log(0.9), 5, 15, log.p = TRUE), 3)
#---
ptukey(c(NA, NaN, Inf, -1), 3, 10); ptukey(3, 1, 10); ptukey(3, 3, 1); ptukey(3, 3, 10, nranges = 0.5); ptukey(3, Inf, 10); qtukey(c(-0.1, 1.1, NA), 3, 10); qtukey(0.5, 3, 10, nranges = Inf)
