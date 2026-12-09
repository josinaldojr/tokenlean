# Mean of x.
mean2 <- function(x, na.rm = FALSE) {
  if (na.rm) {
    x <- x[!is.na(x)]
  }
  sum(x) / length(x)
}

square = function(x) x^2

helper.fn <- function(a,
                      b) {
  a + b
}

x <- 1:10
