# `twin-constant`

A value that names something — an event, a key, an error code, a file — has a constant, and another module that could
use it writes the same value again: inline, or as a constant of its own. The value has two sources of truth.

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
  standard or a tool names are left out too: media types, whole or up to the slash (`image/png`, `image/`), time zones
  (`Europe/Paris`), locales (`en-US`), CSS lengths (`12px`, `-2deg`) and CSS keywords (`flex-start`, `ew-resize`), files a
  tool looks for by name (`package.json`, `index.html`), folders a system or a container has (`/tmp`, `/data`). So are a
  word of a text with a hyphen of its own (`Sign-in`, `E-mail`), a text in another alphabet (`déjà-vu`) and a style: what a
  `className="…"` of the repository lists.
- **Written again**: the same value in another module, as a literal or as another constant. Places in the constant's
  own module are fine. Import specifiers are not values, and neither is an id a screen gives an element for its tests
  (`testID="…"`, `data-testid="…"`), nor the name of an environment variable where it is read (`os.Getenv("QUEUE_URL")`):
  `scattered-env` tells of those.
- **A side** is one language in the packages that can share code, by the same package-root rule as `duplicate-code`. Each
  side is looked at on its own: a name two apps or two languages share has to be written in each, and once is enough. So
  an error code a Go server and its TypeScript client both write is not reported, however many such codes there are;
  the client that writes it in three modules is.
- **The owner** is the constant of the side the code refers to most; with no references to tell, the first one by file.
  A Go package the owner's package imports cannot import it back, so a value there is left alone.
- **A name known from another language** (on by default, `crossLanguage`): a side writes a value in two modules and has no
  constant for it, but a constant of another language does — an event a Rust core sends and two TypeScript windows
  listen for. That constant tells the value is a name, and the side is asked for one of its own. A path of one word
  (`/orders`) tells nothing: a page of a site and a route of a server are called alike by chance. Neither does a phrase
  with hyphens (`sign-in`). Turn it off with `rules.twin-constant.crossLanguage: false`.
- **One phrase for two things**: `CHANNEL_ID = 'daily_digest'` in one module and `MESSAGE_TYPE = 'daily_digest'` in another
  are not reported. The value is made of plain words, and the names have no word in common and are not called after it: either
  may change without the other. `STORE_ID` and `PACKAGE` that both hold `com.example.app` are.
- **Two types that meet in one value**: `type Reason string` with `ForRefund Reason = "paid_back"` in one Go package and
  `type Subject string` with `AboutRefund Subject = "paid_back"` in another are not reported, and neither are members of two
  enums. Each type lists its own values. Two types that share more than one, or have one name, are copies.
- **A union type** that lists the value (`type Stage = 'draft:open' | 'draft:sent'`) is the side's home for it, and the
  compiler checks every place the type reaches: the side is left alone. So is the list a union type of the same file is made
  of: `const stages = ['draft:open', 'draft:sent'] as const; type Stage = (typeof stages)[number]`.
- **A place the compiler checks** is left out when the union belongs to a dependency: `onEnd('job:sent')` where the package
  takes `'job:sent' | 'job:lost'`, a comparison with a value of such a type, a `case`, a key of an object. A misspelled value
  does not compile there. A function that takes any string, or makes its type of the value it is given, checks nothing.
- Tests, test support (`fixtures/`, `fixtures.ts`, `testing/`, `__evals__/`, …), TypeScript helpers only tests import, generated and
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
waits forever; change an error code on the server and three places of the client have to follow, not one.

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

A name known from another language, with no constant on this side:

```text
warning[twin-constant]: "worker:ready" is written both in ui and in ui/panel
  --> ui/api.ts:5:10
   = note: ui/panel/status.ts:5:10 writes it inline too; core/events.rs:2 names it READY_EVENT, in Rust
   = help: give the name one constant in TypeScript and use that in both
   = key: twin-constant:ui+ui/panel
```

The key is the two modules; the metric is the number of places in the module that does not own the value.

## How to fix

- Import the owner wherever the value is written again, and delete the second constant.
- If the owner sits in a module the others should not depend on, move it down to one they all can: a small
  `events` or `codes` module.
- With no constant on this side yet, declare one in the module both can import and use it in both.
- Many names shared by two languages are worth one file both read (a JSON, a schema) or a generator that writes one
  side's constants from the other's. The rule does not ask for it: nothing here tells whether the two still agree.
- A value that is the same only by chance (two unrelated ids that happen to match) can stay: put the finding in the
  baseline.
