P <- function(p) { set.seed(1); s <- .Random.seed; s[2] <- p; assign(".Random.seed", s, envir = globalenv()); x <- runif(3); list(x, .Random.seed[2]) }
print(P(0L)); print(P(1L)); print(P(623L)); print(P(624L))
#---
P <- function(p) { set.seed(1); s <- .Random.seed; s[2] <- p; assign(".Random.seed", s, envir = globalenv()); x <- runif(3); list(x, .Random.seed[2]) }
print(P(625L)); print(P(626L)); print(P(700L)); print(P(1000000L)); print(P(2147483647L))
#---
P <- function(p) { set.seed(1); s <- .Random.seed; s[2] <- p; assign(".Random.seed", s, envir = globalenv()); x <- sample(10); list(x, .Random.seed[2]) }
print(P(0L)); print(P(625L)); print(P(626L))
#---
P <- function(p) { set.seed(1); s <- .Random.seed; s[2] <- p; assign(".Random.seed", s, envir = globalenv()); x <- round(rnorm(3), 9); list(x, .Random.seed[2]) }
print(P(0L)); print(P(625L)); print(P(626L))
