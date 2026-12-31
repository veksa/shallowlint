# `long-function`

A function is too long to hold in mind.

One finding for each function; two of the same name in a file are one.

## What counts

- **Its own lines**: from the function's header to its end, without
  - what is inside the functions in it: a factory that returns ten short functions, or a component whose handlers have
    bodies of their own, is as long as what is left;
  - the arms of a `switch` but the longest: only one of them runs, and each is read by itself. A function that hands
    every kind of a node or an event on is as long as its longest arm (`match` in Rust, `when` in Kotlin, `select` in
    Go too).
- **More than 150 of them** (`rules.long-function.maxLines`, 60 at the least).
- **It decides something all the way through**: at least 15 decisions in those lines, and one for every 20. A decision
  is an `if`, a loop, a `catch`, `&&`, `||` or `? :`. That leaves out what is long and plain: a list of settings, the
  markup of a page, a text.
- Tests, TypeScript helpers only tests import, generated and excluded files are left out.

## Per language

The scan reads the source files with the lexer `duplicate-code` uses, so it works for every language with or without
its frontend; what a function body is stands in that rule's page. Lambdas of Kotlin, closures of Swift and Rust are a
part of the function they are in.

## Why

Length alone is not a flaw: a function that does one thing behind a plain signature may be long. But one that decides
twenty things over two hundred lines has two hundred lines of variables, each of which may matter to any decision below
it. A reader has to keep them all, and an agent that changes one place does not see the others. Such functions are
rarely written; they grow, a few lines with each task.

## The message

```text
warning[long-function]: plan has 212 lines of its own, with 31 decisions in them
  --> src/plan.ts:17:1
   = note: the functions inside it are not counted
   = help: find what it decides that a module of its own could hide — a calculation, a state, a part of the screen — and move that out whole
   = key: long-function:src/plan.ts#plan
```

The key is the file and the function's name. The metric is the length in steps of 50 lines, so a recorded function may
get a few lines more, and is worse once it grows into the next step.

## How to fix

- Look for a decision that needs only a few of the variables, and move it out with everything that is about it: how a
  size is counted, when a job is late, the part of a screen that shows one state. What is left calls it by a name that
  says what it means.
- Do not cut the function into steps (`planPart1`, `planPart2`) that hand all its variables on to each other. The reader
  has to follow the same two hundred lines, now through several functions.
- A function that is long by its nature, such as a parser or a protocol, can stay as it is: put the finding in the
  baseline.
