# `cloned-module`

A module is written again as a near copy of another: the same functions under the same names, each body changed a
little.

One finding for each family of modules that copy each other, listing the modules and the functions they have alike.

## What counts

- Two modules of one language declare functions of the same names: at least 4 names that say what a function does.
  Names a framework or a language calls (`constructor`, `render`, `init`, `main`, `toString`, `fmt`, `onCreate`,
  Python's `__dunder__` methods, …) are left out. Generic verbs (`get`, `start`, `stop`, `update`, `handle`, …) and
  names many modules declare (more than 8, or more than one module in a hundred) are compared too, but they do not
  make two modules a pair.
- The bodies of each name the two share are compared once names are made one and literals made one, as
  `duplicate-code` reads them: keywords, punctuation and names after a dot stay as written. How alike two bodies are
  is twice the longest run of tokens they have in common, in order, over the tokens of both.
- Two modules are near copies when at least 4 of their shared functions (`minFunctions`, which can only be raised)
  are 70% alike or more, those functions have 300 tokens or more together, and at least half of the names the two
  share are alike. Each body needs 25 tokens or more: a one-line getter or a call passed on is alike in every module.
- Two modules that use the same names for different work stay clean: a thin layer that passes each call on to the
  same-named function of another module, two implementations of one interface or trait with their own bodies.
- An exact copy of a body (`duplicate-code`'s, 60 tokens or more) is not counted here: `duplicate-code` reports it.
  The finding names such copies in a note. A pair of modules whose only common part is exact copies is
  `duplicate-code`'s alone.
- The modules must be able to share code, by the same package-root rule as `duplicate-code`: two apps that each have
  their own `package.json` and lockfile are left alone.
- Pairs of near copies are joined into families: three modules that copy each other are one finding.
- Tests, TypeScript helpers only tests import, generated and excluded files are left out, and so is Rust test code
  inside a source file (`#[cfg(test)]`, `#[test]`).

## Per language

The scan reads the source files itself, with the lexer `duplicate-code` uses, so it works for every language with or
without its frontend; what a function body is, per language, is the same as there. A module is what the model calls
one: a TypeScript, Python, Kotlin, Swift, Rust or C# file, a Go package. A file of a language whose frontend could not run
is a module of its own. Methods count by their name alone: two classes of one module with a method of one name are
compared by the more alike pair.

## Why

A copy that is edited is a change made many times by hand. The next fix lands in one copy only: one service manager
learns to terminate its process gracefully, the others keep killing theirs. The copies drift apart, and a reader has to
compare them side by side to learn which differences are meant and which are forgotten.

## The message

```text
warning[cloned-module]: 3 modules are near copies of each other: 5 functions alike, 344 tokens
  --> src/daemons/indexer.ts:22:1
   = note: the modules: src/daemons/indexer, src/daemons/mailer, src/daemons/thumbnailer
   = note: alike: startService (100%), tailLog (96%), waitReady (96%), installService (92%), stopService (75%)
   = note: copied exactly, as duplicate-code reports: killOrphans, statusLine
   = help: keep what they have in common once, in a module each can use, and pass in what differs
   = key: cloned-module:src/daemons/indexer+src/daemons/mailer+src/daemons/thumbnailer
```

Each function is shown with the lowest likeness among the pairs of the family. The tokens are those of the alike
functions in the biggest copy. The key is the modules of the family, so it survives edits inside them.

## How to fix

- Write the common part once — a service manager that takes the name, the port and the command — and make each
  module a few lines that call it with what is its own.
- Where the copies differ on purpose, pass the difference in as a parameter or a small function; where they differ by
  accident (a fix that reached one copy only), the shared version settles it.
- Modules that are alike today but must grow apart can stay: put the finding in the baseline.
