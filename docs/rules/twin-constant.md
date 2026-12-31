# `twin-constant`

A value that names something — an event, a key, an error code, a file — has a constant, and another module writes
the same value again: inline, or as a constant of its own. The value has two sources of truth.

One finding for each pair of modules that write the same values, at the first constant, listing the places. A list of
names kept in two modules is one thing to fix, however long it is.

## What counts

- **A constant**: a name whose initializer is one string literal.
  - TypeScript and JavaScript: a top-level `const`, a `static readonly` field, an enum member, a member of a
    top-level object literal (`const EVENTS = { ready: 'app:ready' }`).
  - Go: a `const`, alone or in a `const ( … )` block.
  - Python: an `UPPER_CASE` name at module level or directly in a class body. A tuple (`A = "x-1", "x-2"`) is no
    constant of its first value.
  - Rust: a `const` or a `static`.
  - Kotlin: a `const val`, or a top-level `val`.
  - Swift: a `static let`, a top-level `let`, or an enum case's raw value.
  - C#: a `const`, or a `static readonly` field.
- **The value** must read as a name a program gives something: at least 4 characters and 3 letters, a separator
  (`_ - . : /`) between its parts, and no spaces, brackets, quotes or commas. That keeps `app:ready`, `API_TOKEN`,
  `jobs-default`, `/legal/terms`, `model.onnx`, `com.example.app`, and leaves out words and property names
  (`password`, `stopLoss`, `TakeProfit`), prose and labels (`Saved, thanks!`), markup and class lists. Values a
  standard names are left out too: media types (`image/png`), time zones (`Europe/Paris`), locales (`en-US`), CSS
  lengths (`12px`, `-2deg`) and CSS keywords (`flex-start`, `ew-resize`).
- **Written again**: the same value in another module, as a literal or as another constant. Places in the constant's
  own module are fine. Import specifiers are not values.
- **The owner** is the constant the code refers to most; with no references to tell, the first one by file.
- **Can share**: within a language, the two modules must be able to share code, by the same package-root rule as
  `duplicate-code`. A Go package the owner's package imports cannot import it back, so a value there is left alone.
- **Across languages** (on by default, `crossLanguage`): a value a constant of one language declares and a module of
  another language of the repository writes again — an event a Rust core sends and a TypeScript window listens for,
  an environment variable a launcher sets and a Python server reads, a product id a Swift store and a TypeScript
  catalogue both list. On a corpus of repositories with servers, apps and native modules side by side, these were a
  third of the findings, and nearly all were real contracts between the two sides; so the mode is on. Turn it off
  with `rules.twin-constant.crossLanguage: false`.
- Tests, test support (`fixtures/`, `testing/`, `__evals__/`, …), TypeScript helpers only tests import, generated and
  excluded files are left out, and so is Rust test code inside a source file. Each file declares its own Next.js
  route options (`export const dynamic = 'force-static'`): those are not constants to share.

## Per language

The scan reads the source files with the lexer `duplicate-code` uses. A constant is told by how it is written, not
resolved: a value assembled from parts (`` `${prefix}:ready` ``, `"$name:ready"`, `"\(name):ready"`), an f-string,
bytes, a character, or a multi-line string is not read. Which constant the code uses most is counted from the model's
references. A language whose frontend is not installed is skipped, and a value one of its constants declares is not
reported in the other languages either: that constant may be the owner.

## Why

Two copies of a name are a contract nobody wrote down. Rename the event in one place and the listener in the other
waits forever; change an error code on the server and the client stops recognising it. Across languages nothing
checks it, not even a compiler.

## The message

```text
warning[twin-constant]: the value of READY_EVENT, "app:ready", is written again in src/bridge
  --> src/events.ts:2:28
   = note: src/bridge.ts:5:8 writes it inline
   = help: use READY_EVENT where the value is needed, so that it changes in one place
   = key: twin-constant:src/bridge+src/events
```

Two modules that share more than one:

```text
warning[twin-constant]: 2 values are written both in src/events and in src/legacy/names
  --> src/events.ts:2:28
   = note: src/legacy/names.ts:2:31 declares READY_EVENT, "app:ready", of src/events.ts:2, again as LegacyNames.APP_READY
   = note: src/legacy/names.ts:7:12 declares CLOSE_EVENT, "app:close", of src/events.ts:3, again as LegacyNames.APP_CLOSE
   = help: keep each value in one of the two and import it in the other, or move them to a module both can import
   = key: twin-constant:src/events+src/legacy/names
```

Across languages:

```text
warning[twin-constant]: the value of READY_EVENT, "worker:ready", is written again in ui
  --> core/events.rs:2:31
   = note: ui/api.ts:5:10 writes it inline, in TypeScript
   = help: keep the names both sides read in one file, or generate one side's from the other's, so that they cannot drift apart
   = key: twin-constant:core+ui
```

The key is the two modules; the metric is the number of places in the module that does not own the value.

## How to fix

- Import the owner wherever the value is written again, and delete the second constant.
- If the owner sits in a module the others should not depend on, move it down to one they all can: a small
  `events` or `codes` module.
- Across languages, keep the names in one file both sides read (a JSON or a schema), or generate one side's
  constants from the other's; at least, point each copy at the other in a comment.
- A value that is the same only by chance (two unrelated ids that happen to match) can stay: put the finding in the
  baseline.
