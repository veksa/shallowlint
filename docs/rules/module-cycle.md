# `module-cycle`

Two or more modules import each other at load time.

## What counts

- A module is a file without its extension and platform suffix (`ring.ios.ts` and `ring.android.ts` are one module),
  or a folder through its `index` file.
- Edges are value imports, `require`, side-effect imports and value re-exports. With `emitDecoratorMetadata`, an
  import used only as a constructor parameter type is a value edge too, because the type is emitted.
- `import type`, and value imports whose names are only used as types, are erased by the compiler and do not count.
- A **lazy** edge is a dynamic `import()`, or an import whose names are used only inside functions. A cycle closed only
  by lazy edges is a **warning**: nothing breaks at load time yet, but the modules still depend on each other.

## Kotlin

Kotlin has no load-time imports: a module is a `.kt` file, and an edge is a reference from one file to a declaration
in another — a value edge when anything but a type is used, lazy when every use runs only later: inside a
function, a constructor, an `init` block or a member property's initializer. Only top-level and `object`
initializers run at load time. **A constructor parameter's type is a value edge, used at once**: a class cannot be
built without what it is given, so two classes that take each other in their constructors (injected services) form a
cycle that is an **error**, even if each uses the other only in its methods.

## Swift

Swift has no imports between the files of a target: a module is a `.swift` file, and an edge is a reference from one
file to a declaration in another, as in Kotlin. Swift initializes globals and static properties lazily, on first use,
so every edge is lazy — only the top-level code of a `main.swift` runs at load time — and a Swift cycle is a
**warning**, between the files of one target too. A type used only as a type gives a type edge, which does not count.

## Rust

A module is a `.rs` file (a `mod.rs`, `lib.rs` or `main.rs` stands for its folder), and an edge is a reference from
one file to an item in another, `use` or not. Rust runs no code when a module loads — a `const` is computed by the
compiler and a `static` is initialized before `main` without code of the crate — so every edge is lazy and a Rust
cycle is a **warning**. A type used only as a type, in a signature or a field, gives a type edge, which does not
count. Most Rust cycles run between a crate root and its children: the root calls into a child, and the child uses
the root's types and helpers through `crate::` or `super::`; they stay warnings too.

## C#

A module is a `.cs` file (joined with the other files of its partial types), and an edge is a reference from one file
to a type or member in another, `using` or not. The runtime initializes a type's statics on first use, so only a
reference from a static initializer or a constructor parameter (an injected service) is eager; the rest are lazy and
make a cycle a **warning**. A type used only as a type gives a type edge, which does not count.

## Go

A module is a package and an edge is an import. The go command refuses an import cycle between packages, so this
fires only on code that does not build yet — and **every Go cycle is an error**, however late the names are used: no
edge is lazy. A name used only as a type does not count. File by file, cycles inside a package would be common and
harmless: they are not reported.

## Python

A module is a `.py` file; a package is its folder, through `__init__.py` when it has one. An `import` or `from … import`
at module level runs when the module loads: a value edge. One inside a function runs only when the function is called,
so it is lazy, as is a module-level import whose names are used only inside functions; a cycle closed only by them is a
**warning** — the usual way Python code breaks a cycle, which still leaves the modules depending on each other.
Imports under `if TYPE_CHECKING:` are type edges and do not count. `import a.b.c` gives an edge to the deepest module
of the repository it names, and one to each package on the way whose `__init__.py` holds code (`a`, `a.b`): Python runs
them first. An empty `__init__.py`, or one with only a docstring, gives none. `from . import views` in a package's own
`__init__.py` gives one to the submodule, so a `views.py` that imports the package back closes a cycle.

## Why

A cycle makes the modules one unit: you can't understand, test or move one without the others. At load time it shows
up as `undefined` imports, depending on which file loads first.

## The message

```text
error[module-cycle]: 2 modules import each other: src/kinds, src/socket
  --> src/kinds.ts:1:1
   = note: src/kinds -> src/socket at src/kinds.ts:1 uses send
   = note: src/socket -> src/kinds at src/socket.ts:1 uses KINDS
   = help: cut src/kinds -> src/socket: 1 reference
   = key: module-cycle:src/kinds+src/socket
```

One note per edge in the cycle, with the names it uses. The `help` line names the cheapest edge to cut: it carries
the fewest references, and an edge up to an enclosing folder wins a tie. When a file imports its own folder's
`index`, the message says which files to import directly instead.

In a language whose files see each other without an import (Kotlin, Swift, Rust, C#) it reads `2 modules use each
other: src/Alpha, src/Beta`. A cycle closed only by lazy edges reads `a lazy import hides a cycle between 2 modules`
in TypeScript and Python.

## How to fix

- Move what both modules need into a third module that imports neither.
- Turn the dependency around: pass the function or value in instead of importing it.
- Inside a folder, import the sibling file rather than the folder's `index`.

The key is the sorted list of modules, so it survives edits that don't change the cycle.
