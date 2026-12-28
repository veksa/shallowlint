# `shallow-module`

A caller needs to know more of a module than it can keep in mind, and the module hides less than it hands that caller.

## What counts

- For a module (a file, or a folder with everything below it) and a caller module outside it: the caller uses more than
  `heldInMind` exports (default 7), and the module keeps fewer items hidden than that.
- Hidden items are the module's top-level items and `private` or `#` members that nothing outside it references.
- Counted once:
  - A class and all its members.
  - A forwarder and the function it forwards to.
  - All of a module's constants and plain data objects: limits, patterns, lists and sets of literals, sizes worked
    out from other constants (`spacing * 3`, `length(720)`), tokens, dictionaries, and key or code builders that
    only fill a template (`(id) => \`code-${id}\``).
  - All the items the caller only passes on — call arguments, array elements, object values — without calling or
    looking into them: a root epic that hands twenty epics to `combineEpics`, a list of routes or handlers.
  - All the components that the caller only places in JSX (`<Row />`): a component kit is read like the
    tags of a markup language.
  - Same-named exports of the files in a folder: the web and native variants of one item (`files.ts`,
    `files.native.ts`), or a folder of documents or plugins that each export `doc` and `meta`.
- Not counted:
  - Uses inside decorators.
  - Uses only as types. Turn these on with `rules.shallow-module.types: true`.
  - Uses of error classes (`extends Error`, directly or through classes of the repository) with no methods, private
    fields or logic of their own: telling failures apart is knowing data, as with an enum. They are not hidden either.
  - Uses of interfaces and types, enums, fully abstract classes, and the types their language declares as data
    (Kotlin data and value classes, and classes annotated `@Entity`, `@Serializable` and the like; Swift structs
    without methods and `Codable` classes; Rust structs without inherent `self` methods, deriving `Copy`, or with
    every field `pub`; C# records, enums, bags of open fields and `[Serializable]` classes; Go structs with a serialization tag or every field exported; Python dataclasses,
    `NamedTuple`, `TypedDict`, `Enum`, pydantic models and `Protocol`s), down to a nested one: knowing them is
    knowing the data, not the module.
- When a folder and a file inside it both fire for the same caller, only the folder is reported.

## Go

A module is a package, or a folder with the packages below it. Exports are capitalized top-level names; a struct
counts once with its fields and methods. Named non-struct types, interfaces and tagged structs are data and do not
count.

## Kotlin

A module is a `.kt` file, or a folder with everything below it. `internal` counts as exported. A class counts once
with its members and its companion object. A class that only arrives as a constructor parameter (an injected
service) is used, not only named as a type: the caller cannot be built without it.

## Swift

A module is a `.swift` file, or a folder with everything below it. `internal`, `package` and `public` count as
exported; `private` and `fileprivate` items are hidden. A type counts once with its members and its extensions.

## Rust

A module is a `.rs` file (a `mod.rs`, `lib.rs` or `main.rs` stands for its folder), or a folder with everything
below it. Any `pub`, `pub(crate)` included, counts as exported. A type counts once with the methods of all its
`impl` blocks.

## C#

A module is a `.cs` file, joined with the other files of its partial types, or a folder with everything below it.
`public` and `internal` count as exported. A type counts once with its members, its extension members included — but
each member of a static class counts on its own: a static class is a namespace of helpers, not one object, so using
five of its helpers is five exports. A static class of constants and read-only values only is data.

## Python

A module is a `.py` file, or a package folder with everything below it. A name without a leading `_`, or one a
literal `__all__` lists, is exported. A class counts once with its members.

## Why

A deep module gives a lot of behaviour for a small interface. When a caller has to juggle a dozen of a module's
functions, and the module keeps hardly anything to itself, the work has been pushed onto the caller: the module is
an interface with little behind it.

## The message

```text
error[shallow-module]: src/app uses 9 exports of src/store, which hides 2
  --> src/store.ts:4:17
   = note: uses: getTeam, getUser, listTeams, listUsers, removeTeam, removeUser, resetAll, setTeam, setUser
   = note: hides: teams, users
   = help: find the two or three operations src/app really needs and let src/store do the rest
   = key: shallow-module:src/store<-src/app
```

## How to fix

Look at what the caller does with the exports. Usually a few operations stand behind the many calls: move them into
the module and export those instead.
