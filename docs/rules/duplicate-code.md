# `duplicate-code`

A function body is copied into another file, or written again in the same one.

## What counts

- Each function body is cut into tokens, comments left out. Names are renamed in the order they first appear,
  strings and numbers become one token each, and the result is fingerprinted. Two bodies with the same fingerprint
  are copies, whatever their names and their local variables.
- Names after a dot stay as they are written: `row.price` and `line.price` match, `row.price` and `row.cost` do not.
  Two bodies that call the same members on things named differently are copies; two that only share a shape, like
  two request handlers with the same steps over different fields, are not.
- Keywords stay as they are: an `if` matches an `if`, never a `while`.
- A body needs 60 tokens or more (`minTokens`, which can only be raised): shorter ones, like a clamp or a getter, are
  copied freely and are cheap to keep in step.
- Copies may differ in up to four literals, or in fewer than a third of them: those are what a caller could pass in.
  With more, two functions stand side by side as tables do, the names and the labels of the same states, a text in two
  languages or a shape drawn by numbers, and only their form is the same.
- The copies must be able to share code. A file belongs to the package root it is in: the nearest folder with a
  `package.json`, or the repository when there is none. Two files can share code when they are in one package root,
  or when one root depends on the other, or both depend on a third package of the repository. A dependency counts as
  the package manager resolves it: by a folder spec (`file:`, `link:`, `portal:`), or by name among the packages of
  the same workspace (`workspaces` of the nearest `package.json` above that lists the folder). One that stands only in
  `devDependencies`, or is an optional peer, counts once the package's own code imports it: until then only its tests
  have it, as they have the emulator of a service, and what ships could not find it. Two apps that each
  have their own `package.json` and lockfile are independent even when each has a package of the same name: a copy
  between them has nowhere to go that both could import, and is not reported. A set of copies is cut into the groups
  whose files can share code, linked through any pair that can; a group of one file is not reported.
- Tests, and TypeScript helpers only tests import, are left out: a test may copy the code it checks. So are
  generated and excluded files, which are not in the model.
- A copy inside a bigger copy already reported is not reported again. All the copies between the same set of files
  are one finding, so a file copied whole is one finding with every function listed.
- There is no inline suppression. A copy that has to stay goes in the baseline.

## Per language

The scan reads the source files itself, with one lexer for the seven languages. A language whose frontend is not
installed is skipped here as in every rule: only the frontend can tell which of its files are tests. What a function
body is:

- **TypeScript and JavaScript**: the braces of a `function`, a method, a getter or setter, a constructor, and an arrow
  function with a block body. An arrow with an expression body has no braces and is not a body. Template literals and
  regular expressions are read, so braces in them do not count.
- **Kotlin**: the braces of a `fun`, a `constructor` and of `init`. Lambdas are not bodies: they are a part of the function they are in.
- **Swift**: the braces of a `func`, an `init` and a `deinit`. Closures and computed properties are not bodies.
- **Go**: the braces of a `func`, a method or a function literal. The braces of a table of functions
  (`map[string]func() string{…}`) are not a body; each function in it is.
- **Rust**: the braces of an `fn`. Closures are not bodies, and neither is test code in a file that is not a test: an
  item under an attribute that names `test` (`#[cfg(test)] mod tests`, `#[test]`, `#[tokio::test]`).
- **C#**: the braces of a method, a constructor, an operator and a local function, and of a lambda or a `delegate` with
  a block body; accessors are not bodies, nor is the initialiser a method of one expression ends with.
  Preprocessor lines (`#if`, `#region`) are skipped; verbatim, interpolated and raw strings are read.
- **Python**: the indented block of a `def` or an `async def`.

A function with no name of its own is shown by the declaration it is in: `a function in replyEpic`.

## Why

A copy is a change made twice. A fix lands in one copy and not in the other, the two drift apart, and a reader has
to compare them line by line to learn whether the difference matters.

## The message

```text
warning[duplicate-code]: the body of cartTotal is copied in 2 files: 11 lines, 73 tokens
  --> src/mobile/price.ts:3:1
   = note: the same body is at src/web/price.ts:8 (totalOf)
   = help: keep one copy in a module every place can use and call it from each, or let them differ where they must
   = key: duplicate-code:src/mobile/price.ts+src/web/price.ts
```

Several copies between the same files:

```text
warning[duplicate-code]: 2 function bodies of src/mobile/layout.ts are copied in 2 files: 184 tokens
  --> src/mobile/layout.ts:6:1
   = note: copied: fitRow (line 6), splitRows (line 12)
   = note: the copies are in src/web/layout.ts
   = help: keep one copy in a module every place can use and call it from each, or let them differ where they must
   = key: duplicate-code:src/mobile/layout.ts+src/web/layout.ts
```

Copies inside one file:

```text
warning[duplicate-code]: the body of pause is written 2 times in src/queue.ts: 9 lines, 66 tokens
  --> src/queue.ts:9:1
   = note: stop (line 19) has the body of pause (line 9)
   = help: write it once and pass in what differs, or let them differ where they must
   = key: duplicate-code:src/queue.ts
```

The key is the files the copies are in, so it survives edits inside them.

## How to fix

- Move the body to a module every place can import, and call it from each. Code shared by a web and a mobile app
  goes to a package both depend on.
- Two copies that differ in a value or a call: pass the value or the call in as a parameter.
- Code that is the same today but should change on its own, like two screens that will grow apart, can stay copied:
  put the finding in the baseline.
