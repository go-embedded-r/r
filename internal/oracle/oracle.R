# The oracle: a request/reply loop around GNU R, written for this repository
# (BSD-3-Clause, no code from R). It is run by internal/oracle as
#
#     Rscript --vanilla -e <bootstrap>
#
# where the bootstrap (see oracle.go) reads this file from standard input, as a
# length-prefixed frame, and evaluates it: Rscript refuses a long -e argument.
#
# Framing. A request is a 4-byte big-endian length followed by that many bytes
# of serialize() output (XDR, written by the Go side): a list whose first
# element is the operation name (a character vector of length 1) and whose
# other elements are its arguments. A reply is one line of lowercase hex: the
# serialize(xdr = TRUE, version = 3) bytes of a list. The first reply is the
# greeting, sent before any request is read. Hex keeps the reply on a text
# stdout, which R cannot write raw bytes to.
#
# Every reply is list(ok = TRUE, ...) or list(ok = FALSE, class, message).
# Nothing a request evaluates can write to the reply stream: printed output is
# captured and returned as `output`.

local({
  stdin_con <- get0(".rgo_stdin", envir = globalenv(), ifnotfound = file("stdin", "rb"))
  # leave the global environment as R starts it: requests can observe it
  if (exists(".rgo_stdin", envir = globalenv(), inherits = FALSE)) rm(".rgo_stdin", envir = globalenv())
  reply_con <- stdout()

  # a reply is checked here, last, whatever produced it (see the boundary below)
  boundary <- function(x) {
    if (!is.null(x$ready) || busy) return(x)
    busy <<- TRUE
    on.exit(busy <<- FALSE)
    if (holds_base_closure(x) || leaks_code(x))
      return(list(ok = FALSE, class = c("simpleError", "error", "condition"), message = refusal))
    x
  }

  send <- function(x) {
    x <- boundary(x)
    bytes <- serialize(x, NULL, xdr = TRUE, version = 3L)
    cat(paste(as.character(bytes), collapse = ""), "\n", sep = "", file = reply_con)
    flush(reply_con)
  }

  failure <- function(cond) {
    list(ok = FALSE, class = class(cond), message = conditionMessage(cond))
  }

  # ---- the clean-room guard ------------------------------------------------
  # R's own R code is GPL; the oracle must give its answers (values, output),
  # never its source. A closure of base, stats, utils, methods, ... must not be
  # printed, deparsed, serialized, listed (as.list, body) or returned. The
  # functions below are the ways to read a closure's source; each gets a check
  # of its supplied arguments prepended to its body, so its formals, calls and
  # errors stay what R has. The check, and what it needs, are copies made
  # before any function is changed. A request cannot reach .Internal (refused
  # in the source). A copy of a base closure made elsewhere (environment<-,
  # body<-, as.function) is recognised by identical(): the body and formals
  # equal those of a function of the packages (a body of 100 serialized bytes
  # or more is matched without the formals, so that changing them does not
  # help). There is no size below which a body is let through: a user function
  # that is textually a base function, such as `function(x) x` (identity), is
  # refused too.
  refusal <- "oracle: printing base closures is disallowed by the clean-room rule"
  guard_pkgs <- c("base", "stats", "utils", "methods", "graphics", "grDevices",
                  "datasets", "tools", "grid", "splines", "stats4", "parallel",
                  "compiler", "tcltk")
  orig <- list(serialize = serialize, body = body, as.list = as.list,
               set_body = `body<-`, topenv = topenv, envname = environmentName,
               environment = environment, is.function = is.function,
               is.primitive = is.primitive, formals = formals,
               deparse = deparse, parse = parse, gsub = gsub, grepl = grepl,
               substring = substring, nchar = nchar, paste = paste, match = match,
               format = format, as.character = as.character,
               env_list = as.list.environment, parent = parent.env)
  # the operations below parse the text of a request with the parse as R has
  # it: the parse the requests can reach is wrapped (see guard_text), and a
  # parser test may well parse a text that names .Internal
  parse <- orig$parse
  # a cheap key for the body, then identical() decides
  body_key <- function(b) {
    s <- orig$serialize(b, NULL, version = 3L)
    list(key = paste(length(s), sum(as.numeric(s) * ((seq_along(s) %% 251L) + 1))),
         long = length(s) >= 100L)
  }
  # a reader as wrapped: its body starts with the guard (serializing it would
  # drag in the guard's environment, so it is recognised by that first step)
  is_wrapper <- function(b)
    is.call(b) && length(b) >= 2L &&
      (identical(b[[2L]], guard_call) || identical(b[[2L]], text_call) || identical(b[[2L]], deny_call))
  registry <- NULL  # built below, once the readers are wrapped (their bodies change)
  busy <- FALSE
  is_base_closure <- function(f) {
    if (!orig$is.function(f) || orig$is.primitive(f)) return(FALSE)
    env <- orig$environment(f)
    if (is.environment(env) &&
        orig$envname(tryCatch(orig$topenv(env), error = function(e) emptyenv())) %in% guard_pkgs)
      return(TRUE)
    b <- orig$body(f)
    if (is_wrapper(b)) return(TRUE)
    k <- tryCatch(body_key(b), error = function(e) NULL)
    if (is.null(k) || !exists(k$key, envir = registry, inherits = FALSE)) return(FALSE)
    fm <- orig$formals(f)
    for (known in get(k$key, envir = registry, inherits = FALSE))
      if (identical(known$body, b) && (k$long || identical(known$formals, fm))) return(TRUE)
    FALSE
  }
  # does v hold a base closure, in itself, its elements or its attributes?
  holds_base_closure <- function(v, budget = new.env()) {
    if (is.atomic(v) && is.null(attributes(v))) return(FALSE)
    budget$n <- (if (is.null(budget$n)) 0L else budget$n) + 1L
    if (budget$n > 20000L) return(TRUE)
    if (orig$is.function(v)) return(is_base_closure(v))
    if (is.environment(v) || is.null(v) || (is.atomic(v) && is.null(attributes(v)))) return(FALSE)
    items <- if (is.list(v) || is.pairlist(v) || is.call(v) || is.expression(v)) orig$as.list(unclass(v)) else list()
    for (i in seq_along(items))
      if (holds_base_closure(items[[i]], budget)) return(TRUE)
    at <- attributes(v)
    if (!is.null(at)) for (i in seq_along(at))
      if (holds_base_closure(at[[i]], budget)) return(TRUE)
    FALSE
  }
  # ---- the boundary: what leaves the oracle is checked, whatever produced it
  # The readers above are a list; this check is not. Every reply (and every
  # value an operation returns) is searched for the TEXT of the packages' R
  # code: each closure of the packages is deparsed once, its text stripped of
  # white space, and fingerprinted by windows of fp_width characters taken
  # every fp_step characters. A reply, whichever function wrote it, is refused
  # when any fp_width-character window of its stripped text (a string, a line
  # of output, or the deparse of a language object, a closure or a list's
  # parts) is a fingerprint, that is when it carries about fp_width + fp_step
  # consecutive characters of that code. See docs/oracle-guard.md.
  fp_width <- 48L
  fp_step <- 16L
  fp_keys <- character()
  fp_chunk <- 100000L
  # white space, quotes, backslashes and the [N] index prefixes of a printed
  # vector are dropped on both sides (the code's and the reply's), so that code
  # printed as a character vector, one short line per element, still matches
  strip_text <- function(x) {
    s <- orig$gsub("[[:space:]]+", "", orig$paste(x, collapse = ""), useBytes = TRUE)
    orig$gsub("\\[+[0-9]+\\]+|[\"\\\\]", "", s, useBytes = TRUE)
  }
  windows <- function(s, step) {
    n <- orig$nchar(s)
    if (is.na(n) || n < fp_width) return(character())
    st <- seq.int(1L, n - fp_width + 1L, by = step)
    orig$substring(s, st, st + fp_width - 1L)
  }
  # the fingerprints of one closure
  # the strings a piece of code holds (its messages and constants)
  literals <- function(e, out = new.env()) {
    if (is.character(e)) {
      out$v <- c(out$v, e)
    } else if (is.call(e) || is.pairlist(e) || is.expression(e) || is.list(e)) {
      items <- orig$as.list(e)
      for (i in seq_along(items)) tryCatch(literals(items[[i]], out), error = function(c) NULL)
    }
    out$v
  }
  fingerprints <- function(f) {
    s <- tryCatch(strip_text(orig$deparse(f, width.cutoff = 500L)), error = function(e) "")
    w <- tryCatch(windows(s, fp_step), error = function(e) character())
    # a window lying inside one of the code's own strings is a message the
    # code raises, which any user of the function sees, not code: drop it
    # (as the string is, and as print shows it, with its escapes)
    lit <- tryCatch({
      raw <- unique(literals(list(orig$body(f), orig$formals(f))))
      unique(c(vapply(raw, strip_text, ""),
               vapply(raw, function(s) strip_text(orig$deparse(s, width.cutoff = 500L)), "")))
    }, error = function(e) character())
    lit <- lit[orig$nchar(lit) >= fp_width]
    for (l in lit) w <- w[!vapply(w, function(k) orig$grepl(k, l, fixed = TRUE), NA)]
    w
  }
  text_leaks <- function(x) {
    if (!length(fp_keys)) return(FALSE)
    # text that cannot be measured (invalid bytes) cannot be judged: refuse it
    s <- tryCatch(strip_text(x), error = function(e) NULL)
    if (is.null(s)) return(TRUE)
    n <- tryCatch(orig$nchar(s), error = function(e) NULL)
    if (is.null(n)) return(TRUE)
    if (is.na(n) || n < fp_width) return(FALSE)
    from <- 1L
    while (from <= n - fp_width + 1L) {
      to <- min(from + fp_chunk - 1L, n - fp_width + 1L)
      st <- from:to
      w <- orig$substring(s, st, st + fp_width - 1L)
      if (any(orig$match(w, fp_keys, 0L) > 0L)) return(TRUE)
      from <- to + 1L
    }
    FALSE
  }
  # every string a value holds, in order, so that code split over the items
  # of a list (one line per element) is searched as one text
  # An environment that is not a package's or the session's (a frame a probe
  # built) is written whole by serialize(): its objects are searched too.
  anon_env <- function(v) is.environment(v) && !nzchar(orig$envname(v)) &&
    !identical(v, globalenv())
  chars_of <- function(v, out, budget) {
    if (is.character(v)) {
      out$v <- c(out$v, v)
    } else if (is.symbol(v)) {
      out$v <- c(out$v, orig$as.character(v))
    } else if (anon_env(v)) {
      key <- orig$format(v)
      if (!is.null(budget$seen[[key]])) return(invisible())
      budget$seen[[key]] <- TRUE
      budget$n <- budget$n + 1L
      if (budget$n > 20000L) { out$over <- TRUE; return(invisible()) }
      items <- orig$env_list(v, all.names = TRUE, sorted = TRUE)
      for (i in seq_along(items)) chars_of(items[[i]], out, budget)
      # serialize writes the parents too, up to the global or a package's
      chars_of(orig$parent(v), out, budget)
    } else if (orig$is.function(v)) {
      # and a closure's environment
      budget$n <- budget$n + 1L
      if (budget$n > 20000L) { out$over <- TRUE; return(invisible()) }
      e <- orig$environment(v)
      if (!is.null(e)) chars_of(e, out, budget)
    } else if (is.list(v) || is.pairlist(v) || is.expression(v) || is.language(v)) {
      budget$n <- budget$n + 1L
      if (budget$n > 20000L) { out$over <- TRUE; return(invisible()) }
      items <- orig$as.list(unclass(v))
      for (i in seq_along(items)) chars_of(items[[i]], out, budget)
    }
    at <- attributes(v)
    if (!is.null(at)) for (i in seq_along(at)) chars_of(at[[i]], out, budget)
    invisible()
  }
  # the guard fails closed: a value too large to be searched is refused
  leaks_code <- function(v, budget = new.env()) {
    if (is.atomic(v) && !is.character(v) && is.null(attributes(v))) return(FALSE)
    budget$n <- (if (is.null(budget$n)) 0L else budget$n) + 1L
    if (budget$n > 20000L) return(TRUE)
    if (is.null(budget$joined)) {
      budget$joined <- TRUE
      out <- new.env()
      out$v <- character()
      bud <- new.env()
      bud$n <- 0L
      bud$seen <- list()
      chars_of(v, out, bud)
      if (isTRUE(out$over)) return(TRUE)
      if (length(out$v) > 1L && text_leaks(out$v)) return(TRUE)
    }
    if (is.character(v)) {
      if (length(v) && text_leaks(v)) return(TRUE)
    } else if (is.symbol(v)) {
      if (text_leaks(orig$as.character(v))) return(TRUE)
    } else if (is.environment(v)) {
      if (!anon_env(v)) return(FALSE)
      key <- orig$format(v)
      if (!is.null(budget$seen[[key]])) return(FALSE)
      budget$seen[[key]] <- TRUE
      items <- orig$env_list(v, all.names = TRUE, sorted = TRUE)
      for (i in seq_along(items)) if (leaks_code(items[[i]], budget)) return(TRUE)
      return(leaks_code(orig$parent(v), budget))
    } else if (is.null(v)) {
      return(FALSE)
    } else if (orig$is.function(v) || is.language(v) || is.expression(v)) {
      t <- tryCatch(orig$deparse(v, width.cutoff = 500L), error = function(e) NULL)
      if (!is.null(t) && text_leaks(t)) return(TRUE)
    } else if (is.atomic(v) && is.null(attributes(v))) {
      return(FALSE)
    }
    if (orig$is.function(v)) {
      e <- orig$environment(v)
      if (!is.null(e) && leaks_code(e, budget)) return(TRUE)
    }
    if (is.list(v) || is.pairlist(v) || is.expression(v)) {
      items <- orig$as.list(unclass(v))
      # the call of an error reply is the one expression that failed, which R
      # shows every user ("Error in if (...) stop(...)"): not checked as text
      # (one short line only: a long or multi-line call is checked like any text)
      skip <- if (is.list(v) && identical(v$ok, FALSE) && is.character(v$call) &&
                  length(v$call) == 1L && !is.na(v$call) && orig$nchar(v$call) <= 200L &&
                  !orig$grepl("\n", v$call, fixed = TRUE)) orig$match("call", names(v), 0L) else 0L
      for (i in seq_along(items)) if (i != skip && leaks_code(items[[i]], budget)) return(TRUE)
    }
    at <- attributes(v)
    if (!is.null(at)) for (i in seq_along(at)) if (leaks_code(at[[i]], budget)) return(TRUE)
    FALSE
  }
  refuse_value <- function(v) {
    if (!busy) {
      busy <<- TRUE
      on.exit(busy <<- FALSE)
      if (holds_base_closure(v) || leaks_code(v)) stop(refusal, call. = FALSE)
    }
    invisible(v)
  }
  # the check prepended to a function: its supplied arguments are inspected
  guard_args <- function(env) {
    if (busy) return(invisible())
    # force the supplied arguments first, with the guard still armed: they are
    # promises, and the code in them (print(print(f))) must be checked too
    seen <- list()
    for (nm in ls(env, all.names = TRUE)) {
      if (nm == "...") {
        seen <- c(seen, eval(quote(list(...)), env))
      } else if (!eval(call("missing", as.name(nm)), env)) {
        seen[[length(seen) + 1L]] <- get(nm, envir = env, inherits = FALSE)
      }
    }
    busy <<- TRUE
    on.exit(busy <<- FALSE)
    for (v in seen) if (holds_base_closure(v)) stop(refusal, call. = FALSE)
    invisible()
  }
  guard_call <- as.call(list(guard_args, quote(environment())))
  # the parse family: a text that names .Internal is refused (guard_source
  # does this for the source of a request; this is for the text a request
  # parses itself, eval(parse(text = ".Int" ...)))
  guard_text <- function(env) {
    if (busy) return(invisible())
    for (nm in ls(env, all.names = TRUE)) {
      if (nm == "..." || eval(call("missing", as.name(nm)), env)) next
      v <- get(nm, envir = env, inherits = FALSE)
      if (is.character(v) && any(orig$grepl(".Internal", v, fixed = TRUE, useBytes = TRUE)))
        stop(refusal, call. = FALSE)
    }
    invisible()
  }
  text_call <- as.call(list(guard_text, quote(environment())))
  # a function that computes code text and has no use here is refused outright
  guard_deny <- function(env) stop(refusal, call. = FALSE)
  deny_call <- as.call(list(guard_deny, quote(environment())))
  guard_source <- function(exprs) {
    if (any(all.names(exprs) %in% ".Internal"))
      stop(refusal, call. = FALSE)
    exprs
  }
  wrap <- function(env, name, call = guard_call) {
    f <- get0(name, envir = env, inherits = FALSE)
    if (is.null(f) || !orig$is.function(f) || orig$is.primitive(f)) return(invisible())
    b <- orig$body(f)
    if (is_wrapper(b)) return(invisible())
    f <- orig$set_body(f, value = as.call(list(as.name("{"), call, b)))
    # base's closures are byte-compiled, and an error raised under the
    # interpreter carries another call: compile the wrapper again
    # (the compiler reads the closure through the readers being wrapped:
    # the guard is off while it does)
    was <- busy
    busy <<- TRUE
    f <- tryCatch(compiler::cmpfun(f), error = function(e) f)
    busy <<- was
    unlockBinding(name, env)
    assign(name, f, envir = env)
    lockBinding(name, env)
  }
  # the environments a package's functions are reached through
  reach <- function(pkg) {
    ns <- tryCatch(asNamespace(pkg), error = function(e) NULL)
    at <- tryCatch(as.environment(paste0("package:", pkg)), error = function(e) NULL)
    Filter(Negate(is.null), list(ns, at))
  }
  readers <- list(
    base = c("print", "print.default", "print.function", "deparse", "deparse1",
             "dput", "dump", "body", "as.list", "as.list.function", "format",
             "format.default", "toString", "toString.default", "serialize",
             "saveRDS", "save", "as.character.default", "show"),
    utils = "str",
    methods = c("show", "showDefault"))
  # the readers as they are before any is wrapped: a reader reached by another
  # name (methods::functionBody is body, copied) is found by identity, not
  # by the list
  reader_fns <- list()
  for (pkg in names(readers))
    for (env in reach(pkg)) for (nm in readers[[pkg]]) {
      f <- get0(nm, envir = env, inherits = FALSE)
      if (orig$is.function(f) && !orig$is.primitive(f)) reader_fns[[length(reader_fns) + 1L]] <- f
    }
  for (pkg in names(readers))
    for (env in reach(pkg)) for (nm in readers[[pkg]]) tryCatch(wrap(env, nm), error = function(e) NULL)
  for (pkg in intersect(guard_pkgs, loadedNamespaces()))
    for (env in reach(pkg)) for (nm in ls(env, all.names = TRUE)) tryCatch({
      f <- get0(nm, envir = env, inherits = FALSE)
      if (orig$is.function(f) && !orig$is.primitive(f))
        for (r in reader_fns) if (identical(f, r)) { wrap(env, nm); break }
    }, error = function(e) NULL)
  # the parse family, and the one function that computes code text for nothing else
  for (nm in c("parse", "str2lang", "str2expression")) tryCatch(wrap(asNamespace("base"), nm, text_call), error = function(e) NULL)
  for (env in reach("compiler")) tryCatch(wrap(env, "disassemble", deny_call), error = function(e) NULL)
  # every function of the packages as it now is (the wrapped readers included)
  registry <- new.env(hash = TRUE, parent = emptyenv())
  fp_found <- list()
  for (pkg in intersect(guard_pkgs, loadedNamespaces())) {
    ns <- asNamespace(pkg)
    for (nm in ls(ns, all.names = TRUE)) {
      f <- tryCatch(get0(nm, envir = ns, inherits = FALSE), error = function(e) NULL)
      if (orig$is.function(f) && !orig$is.primitive(f)) {
        fp_found[[length(fp_found) + 1L]] <- fingerprints(f)
        tryCatch({
          b <- orig$body(f)
          if (is_wrapper(b)) stop("recognised by its guard")
          k <- body_key(b)$key
          assign(k, c(get0(k, envir = registry, inherits = FALSE),
                      list(list(body = b, formals = orig$formals(f)))), envir = registry)
        }, error = function(e) NULL)
      }
    }
  }
  fp_keys <- unique(unlist(fp_found, use.names = FALSE))
  rm(fp_found)

  # Run expr with output and warnings captured; never lets a condition out.
  guarded <- function(expr) {
    warnings <- character()
    out <- NULL
    res <- tryCatch(
      withCallingHandlers(
        {
          out <- utils::capture.output(value <- expr)
          refuse_value(value)
          list(ok = TRUE, value = value)
        },
        warning = function(w) {
          warnings <<- c(warnings, conditionMessage(w))
          invokeRestart("muffleWarning")
        },
        # a message goes to standard error, which no reply carries: it is
        # checked, then left alone
        message = function(m) {
          if (!busy && text_leaks(conditionMessage(m))) stop(refusal, call. = FALSE)
        }
      ),
      error = failure
    )
    res$output <- out
    res$warnings <- warnings
    res
  }

  hx <- function(s) {
    if (is.na(s)) "NA" else paste(as.character(charToRaw(s)), collapse = "")
  }
  dbits <- function(x) {
    paste(as.character(writeBin(x, raw(), endian = "big")), collapse = "")
  }

  # dump_tree(expression vector): "top N", then each expression, one node per
  # line, children indented by one "." per level. Strings and names are hex
  # (UTF-8 bytes), doubles are their IEEE bits, so that nothing depends on a
  # printing rule. A named argument is preceded by a "name" line.
  dump_tree <- function(exprs) {
    out <- character()
    emit <- function(d, s) out[[length(out) + 1L]] <<- paste0(strrep(".", d), s)
    node <- function(lst, i, d) {
      el <- lst[i]
      if (identical(el[[1L]], quote(expr = ))) return(emit(d, "missing"))
      x <- el[[1L]]
      if (is.call(x)) {
        xl <- as.list(x)
        if (identical(xl[[1L]], as.name("function"))) {
          fl <- as.list(xl[[2L]])
          emit(d, "fn")
          for (k in seq_along(fl)) {
            emit(d + 1L, paste0("formal ", hx(names(fl)[k])))
            if (identical(fl[k][[1L]], quote(expr = ))) emit(d + 2L, "nodefault")
            else node(fl, k, d + 2L)
          }
          node(xl, 3L, d + 1L)
        } else {
          emit(d, "call")
          nms <- names(xl)
          for (k in seq_along(xl)) {
            if (k > 1L && !is.null(nms) && nzchar(nms[k])) emit(d + 1L, paste0("name ", hx(nms[k])))
            node(xl, k, d + 1L)
          }
        }
      } else if (is.name(x)) emit(d, paste0("sym ", hx(as.character(x))))
      else if (is.null(x)) emit(d, "null")
      else if (is.logical(x)) emit(d, paste0("lgl ", if (is.na(x)) "NA" else if (x) "T" else "F"))
      else if (is.integer(x)) emit(d, paste0("int ", if (is.na(x)) "NA" else x))
      else if (is.double(x)) emit(d, paste0("dbl ", dbits(x)))
      else if (is.complex(x)) emit(d, paste0("cplx ", dbits(Re(x)), " ", dbits(Im(x))))
      else if (is.character(x)) emit(d, paste0("str ", hx(x)))
      else emit(d, paste0("other ", typeof(x)))
    }
    emit(0L, paste0("top ", length(exprs)))
    el <- as.list(exprs)
    for (i in seq_along(el)) node(el, i, 1L)
    out
  }

  ops <- list(
    # eval(source): evaluate every expression of the text in a fresh child
    # of the global environment; the value is that of the last one.
    eval = function(args) {
      guarded(eval(guard_source(parse(text = args[[1L]], keep.source = FALSE)),
                   new.env(parent = globalenv())))
    },
    # deparse(source): parse, then deparse each top-level expression; the
    # value is a list of character vectors, one per expression.
    deparse = function(args) {
      guarded(lapply(parse(text = args[[1L]], keep.source = FALSE), deparse))
    },
    # parsedata(source): getParseData() of the parse with source references.
    parsedata = function(args) {
      guarded({
        p <- parse(text = args[[1L]], keep.source = TRUE)
        utils::getParseData(p, includeText = NA)
      })
    },
    # describe(source): evaluate one expression; the value is a list holding
    # the bytes serialize() writes for the result and what R says about it.
    describe = function(args) {
      guarded({
        v <- eval(guard_source(parse(text = args[[1L]], keep.source = FALSE)),
                  new.env(parent = globalenv()))
        refuse_value(v)
        list(bytes = serialize(v, NULL, xdr = TRUE, version = 3L),
             typeof = typeof(v), length = length(v), class = class(v))
      })
    },
    # reserialize(bytes): unserialize and serialize again; the value is the
    # raw vector R writes for the object it read.
    reserialize = function(args) {
      guarded({
        v <- unserialize(args[[1L]])
        refuse_value(v)
        serialize(v, NULL, xdr = TRUE, version = 3L)
      })
    },
    # tree(source): the parse as a canonical one-node-per-line dump (see
    # dump_tree); the value is a character vector of lines.
    tree = function(args) {
      guarded(dump_tree(parse(text = args[[1L]], keep.source = FALSE)))
    },
    # tokens(source): the terminal rows of getParseData(), one string per
    # token in source order: "line1:col1-line2:col2 TOKEN hex(text)".
    tokens = function(args) {
      guarded({
        p <- parse(text = args[[1L]], keep.source = TRUE)
        d <- utils::getParseData(p, includeText = NA)
        if (is.null(d)) {
          character()
        } else {
          d <- d[d$terminal, , drop = FALSE]
          d <- d[order(d$line1, d$col1), , drop = FALSE]
          sprintf("%d:%d-%d:%d %s %s", d$line1, d$col1, d$line2, d$col2,
                  d$token, vapply(d$text, hx, ""))
        }
      })
    },
    # parseerror(source): the message of the error parse() raises, or NULL.
    parseerror = function(args) {
      guarded(tryCatch({
        parse(text = args[[1L]], keep.source = FALSE)
        NULL
      }, error = function(e) conditionMessage(e)))
    },
    # benchparse(texts): seconds R spends in parse(text=, keep.source=FALSE) on
    # each text (a character vector), by elapsed time.
    benchparse = function(args) {
      guarded({
        texts <- args[[1L]]
        t0 <- proc.time()[["elapsed"]]
        for (s in texts) parse(text = s, keep.source = FALSE)
        proc.time()[["elapsed"]] - t0
      })
    },
    # primitives(): the names bound to primitives in the base environment.
    primitives = function(args) {
      guarded({
        nm <- sort(ls(baseenv(), all.names = TRUE))
        nm[vapply(nm, function(n) is.primitive(get(n, baseenv())), NA)]
      })
    },
    # deparse2(source, mode): deparse of each top-level expression as
    # deparse() does by default, or as print() writes a language object.
    deparse2 = function(args) {
      guarded({
        exprs <- parse(text = args[[1L]], keep.source = FALSE)
        lapply(exprs, function(e) {
          if (identical(args[[2L]], "print") && (is.call(e) || is.name(e))) {
            utils::capture.output(print(e))
          } else deparse(e)
        })
      })
    },
    # nonprint(): the ranges of code points above 127 that R's string
    # encoder escapes, as a vector start1, end1, start2, end2, ...
    nonprint = function(args) {
      guarded({
        cps <- c(128L:55295L, 57344L:1114111L)
        x <- intToUtf8(cps, multiple = TRUE)
        bad <- encodeString(x, quote = '"') != paste0('"', x, '"')
        b <- cps[bad]
        if (!length(b)) integer() else {
          brk <- c(TRUE, diff(b) != 1L)
          starts <- b[brk]
          ends <- b[c(brk[-1L], TRUE)]
          as.integer(rbind(starts, ends))
        }
      })
    },
    # evalcase(source): evaluate every expression in a fresh child of the
    # global environment, as a notebook cell: the serialized last value, its
    # visibility, the warnings (messages), or the error (message and call).
    evalcase = function(args) {
      warnings <- character()
      oc <- rawConnection(raw(0), "wb")
      ec <- rawConnection(raw(0), "wb")
      sink(oc)
      sink(ec, type = "message")
      res <- tryCatch(
        withCallingHandlers({
          env <- new.env(parent = globalenv())
          exprs <- guard_source(parse(text = args[[1L]], keep.source = FALSE))
          wv <- list(value = NULL, visible = FALSE)
          for (e in exprs) {
            wv <- withVisible(eval(e, env))
            if (wv$visible) print(wv$value)   # the console's auto-print
          }
          val <- wv$value
          refuse_value(val)
          if ((is.atomic(val) && !is.null(val)) || is.list(val)) {   # version 2 has no ALTREP: 1:3 becomes a plain vector, nested ones too
            val <- tryCatch(unserialize(serialize(val, NULL, xdr = TRUE, version = 2L)), error = function(e) val)
          }
          list(ok = TRUE, bytes = serialize(val, NULL, xdr = TRUE, version = 3L),
               typeof = typeof(wv$value), visible = wv$visible)
        }, warning = function(w) {
          warnings <<- c(warnings, conditionMessage(w))
          invokeRestart("muffleWarning")
        }),
        error = function(e) list(ok = FALSE, message = conditionMessage(e),
          call = {
            cl <- paste(deparse(conditionCall(e)), collapse = "\n")
            # the harness's own eval() is not part of what a cell sees
            if (is.null(conditionCall(e)) || cl %in% c("eval(e, env)", "eval(expr, p)")) "" else cl
          })
      )
      sink(type = "message")
      sink()
      res$output <- rawToChar(rawConnectionValue(oc))
      res$stderr <- rawToChar(rawConnectionValue(ec))
      close(oc)
      close(ec)
      res$warnings <- warnings
      guarded(res)
    },
    # sleep(seconds): for the timeout test.
    sleep = function(args) {
      guarded(Sys.sleep(as.numeric(args[[1L]])))
    },
    # protect(source): for the tests of the guard. The expressions are
    # evaluated in an environment whose parent is baseenv(), so that the
    # closures they define are protected as R's own are, and their text is
    # fingerprinted; each is also bound in the global environment, where a
    # request finds it. It only ever adds protection. The value is the names.
    protect = function(args) {
      guarded({
        env <- new.env(parent = baseenv())
        for (e in parse(text = args[[1L]], keep.source = FALSE)) eval(e, env)
        nms <- ls(env)
        fp_new <- list()
        for (nm in nms) {
          f <- get(nm, envir = env, inherits = FALSE)
          if (orig$is.function(f)) {
            fp_new[[length(fp_new) + 1L]] <- fingerprints(f)
            k <- body_key(orig$body(f))$key
            assign(k, c(get0(k, envir = registry, inherits = FALSE),
                        list(list(body = orig$body(f), formals = orig$formals(f)))), envir = registry)
          }
          assign(nm, f, envir = globalenv())
        }
        fp_keys <<- unique(c(fp_keys, unlist(fp_new, use.names = FALSE)))
        nms
      })
    }
  )

  send(list(
    ok = TRUE, ready = TRUE,
    version = paste(R.version$major, R.version$minor, sep = "."),
    svn = R.version$`svn rev`,
    platform = R.version$platform,
    banner = R.version.string
  ))

  repeat {
    n <- readBin(stdin_con, "integer", 1L, size = 4L, endian = "big")
    if (length(n) == 0L) break
    req <- unserialize(readBin(stdin_con, "raw", n))
    op <- req[[1L]]
    handler <- ops[[op]]
    if (is.null(handler)) {
      send(list(ok = FALSE, class = "oracleError",
                message = paste0("unknown operation '", op, "'")))
    } else {
      send(handler(req[-1L]))
    }
  }
})
