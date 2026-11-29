x <- c(-1, 0, 5, 12, 20, 35, 40, 41); dwilcox(x, 5, 8); signif(pwilcox(x, 5, 8), 9); signif(pwilcox(x, 5, 8, lower.tail = FALSE, log.p = TRUE), 9); qwilcox(c(0, 0.025, 0.5, 0.975, 1), 5, 8); qwilcox(c(0.025, 0.5), 5, 8, lower.tail = FALSE)
#---
signif(dwilcox(0:6, 3, 2), 9); signif(pwilcox(0:6, 1, 1), 9); signif(pwilcox(30, 12, 9), 9); signif(pwilcox(30, 30, 25, lower.tail = FALSE), 9); qwilcox(0.5, 30, 25); qwilcox(0.5, 30, 25, lower.tail = FALSE)
#---
x <- c(-1, 0, 3, 10, 27, 55, 56); dsignrank(x, 10); signif(psignrank(x, 10), 9); signif(psignrank(x, 10, lower.tail = FALSE, log.p = TRUE), 9); qsignrank(c(0, 0.025, 0.5, 0.975, 1), 10); qsignrank(c(0.025, 0.5), 10, lower.tail = FALSE)
#---
signif(psignrank(1000, 60), 9); signif(psignrank(200, 40, lower.tail = FALSE), 9); qsignrank(0.3, 100); qsignrank(0.3, 100, lower.tail = FALSE); dsignrank(1, 1); psignrank(0:1, 1)
#---
dwilcox(2.5, 4, 4); dsignrank(2.5, 6); dwilcox(2, 3.6, 4.2); psignrank(2, 6.4); qwilcox(0.5, 0, 3); dwilcox(1, 4, -1); psignrank(1, 0); dsignrank(1, c(NA, NaN, 0))
#---
qsignrank(-Inf, 10, log.p = TRUE); qsignrank(-Inf, 10, lower.tail = FALSE, log.p = TRUE); qsignrank(2, 10); qsignrank(NA, 10); pwilcox(Inf, 3, 4); pwilcox(-Inf, 3, 4); psignrank(Inf, 3); psignrank(Inf, Inf); qwilcox(0.5, Inf, 3)
