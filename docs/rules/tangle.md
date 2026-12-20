# `tangle`

Items of a module and items of a module below it use each other, in both directions.

## What counts

- References between top-level items (functions, classes, constants, types; a member counts as its class or
  object) form a graph. A group of items that all reach each other is a tangle when it spans a module and a module
  below it in the tree, with at least `rules.tangle.minItems` items (default 2) on each side.
- The pair is not reported when it is already in a load-time `module-cycle`: that error covers it. A tangle held
  together by type uses or by calls inside functions is reported here.

## Go

Rarely fires: references between packages follow their imports, and a package cannot import the one that imports it.
Only code with an import cycle, which does not build, can tangle a package with one below it.

## Kotlin, Swift, Rust, C# and Python

The modules are their files and folders, as in `module-cycle`, and references between them follow the code, `import`
or not. In Rust a child module using its crate root's items through `crate::` or `super::` while the root calls into
it is the usual tangle. A Python `_name` or a Kotlin `internal` item counts like any other.

## Why

The folder tree says the child is a part of the parent: something the parent is built from. When the child also
calls back into the parent, the two are really one piece split across two places, and neither can be read alone.

## The message

```text
error[tangle]: src/kernel and src/kernel/timers below it use each other: 2 items above, 2 below
  --> src/kernel/index.ts:5:17
   = note: start (src/kernel) uses schedule (src/kernel/timers) at src/kernel/index.ts:6
   = note: tick (src/kernel/timers) uses start (src/kernel) at src/kernel/timers.ts:9
   = help: lift what both sides need into one module, or let only one side call the other
   = key: tangle:src/kernel>src/kernel/timers
```

## How to fix

- Let the child take callbacks or return values instead of calling the parent.
- Move the shared part into the child, or into a sibling both sides use.
