# `dead-export`

A top-level item that nothing alive uses: no entry point reaches it.

One finding per dead item, at its declaration, as a warning. When every top-level item of a file is dead, the file
gets one finding instead, listing them.

## What counts

The rule walks from the entry points through the references and marks what it reaches. Everything left is dead, in
one of three classes:

- **Unused**: nothing refers to it (`shout is exported but never used`).
- **Used only by tests**: only tests refer to it (`debugRender is used only by tests`). Tests never keep code alive:
  the test goes with the code it tests.
- **Used only by dead code**: only other dead items refer to it (`palette is used only by dead code: oldTheme`).
  Delete the dead users first, and this goes with them.

Only top-level items are reported: functions, classes, interfaces, types, enums, constants and variables, and
namespaces. Members are not reported. A member keeps its type alive, and a live type keeps all its members alive.

### Liveness

- **A module's code runs when the module loads.** In TypeScript, JavaScript and Python, a live module loads what it
  imports (value imports only, not type imports), and the module-level code of a loaded module uses what it refers to.
- **Re-exports from a package's surface are alive**: `export * from './greet'` in the published entry of a library
  keeps all of `greet` alive, types included.
- **Implementations of a live interface are alive**: a class or struct that implements, extends or conforms to a live
  type, in the same language.
- **Platform variants keep each other alive**: the same name in `src/debug` and `src/release`, `src/main` and
  `src/test`, `androidMain` and `iosMain`. When one variant is used, they all are.
- **Test helpers are left alone**: a module that only tests and other helpers import (a fixture, a fake, a test
  server) is test code, wherever it sits. Its uses count as test uses.

## Entry points

The walk starts from:

- **Entry files**: what a tool or a platform starts by itself.
  - `package.json` `main`, `bin`, `exports`, the files its `scripts` run.
  - The files that shell scripts, Dockerfiles, Procfiles and Makefiles run. A path counts from the file's folder or
    any folder above it.
  - The source files a known tool's config names in quotes (`metro.config.js`, `vite.config.ts`, `jest.config.ts`):
    bundler aliases, setup files. A tsconfig `paths` entry is not one: the build already resolves imports through it.
  - Configs (`*.config.*`, `webpack.ts`), stories, workers, `main`, `index`, `App`, `app`, `server` and `proxy` at a
    project's root, `src/` or `app/`.
  - File-router pages (Next.js `app/` and `pages/`, Expo Router `_layout` and `+` files), Next.js `middleware` and
    `instrumentation`.
  - Files under `scripts/`, `bin/`, `tools/` or a hidden folder (`.storybook/`, `.github/`).
  - A file that starts with `#!`.
  - Python: `__main__.py`, `manage.py`, `wsgi.py`, `asgi.py`, `setup.py`, `conftest.py`, and any file with an
    `if __name__ == "__main__":` guard.
  - Python and JavaScript scripts: a file nothing imports whose module-level code calls something
    (`python run.py`).
  - Rust: `main.rs`, `build.rs`, `bin/`, `examples/`, `benches/`.
  - Swift: `main.swift`, and a file with code at its top level.
- **Names in manifests**: classes that `AndroidManifest.xml`, `Info.plist`, storyboards and XIBs,
  `expo-module.config.json` and podspecs name.
- **Annotations and decorators** frameworks find by themselves: Spring stereotypes and mappings, JPA, NestJS
  (`@Module`, `@Catch`, `@WebSocketGateway`, `@Resolver`, `@Processor`), Hilt and Room, Compose `@Preview`, `@Keep`,
  Swift `@main` and `@objc`, Rust `#[no_mangle]` and `#[proc_macro]`, Python routes, commands, tasks, signal receivers
  and validators, Modal functions.
- **Base types** a platform builds by itself: Android components, Expo modules and lifecycle listeners, Apple app,
  scene and extension delegates, widgets and intents, JPA converters, Spring runners, NestJS guards and interceptors. A
  Kotlin or Swift type that extends an outside class whose name ends in `Activity`, `Service`, `Worker`, `Receiver`,
  `Provider` or `Application` is one too.
- **`main`**: a function named `main` (not in Python), and Go's `init`.
- **A library's public items**: see `mode`.

## Libraries

What a published library hands to its users is alive, though nothing in the repository uses it:

- TypeScript: the files a non-private `package.json` names in `main`, `module`, `types`, `exports` and `bin`.
- Swift: `public` and `open` items of a package with a `.library` product, and of a podspec.
- Kotlin: `public` items of a Gradle module that publishes (`maven-publish`).
- Rust: `pub` items of a crate with `src/lib.rs` and no binary.
- Go: exported names of a module with no `main` package, outside `internal/`.

## Kotlin

- `internal` and `private` items are reported like public ones: in an app, nothing outside the module could use them
  either.
- A callable reference (`::Wrap`) uses its target. When it cannot be resolved (its receiver's type comes from a library
  off the classpath), a bare `::Name` is the class of that name in the file's package.
- A call that is ambiguous because the same function exists in two source sets compiled together uses all of them.

## Swift

- An extension of a type from outside the repository (`extension View`) is not reported: its members are.
- A podspec's files are one module, all its subspecs together.

## Rust

- `#[cfg(test)]` code is left out of the model, so it never keeps code alive. An item only it uses is reported as
  never used, not as used only by tests.

## Config

```json
{
  "rules": {
    "dead-export": {
      "mode": "auto",
      "entry": ["src/jobs/**"],
      "annotations": ["Scheduled"],
      "baseTypes": ["Plugin"]
    }
  }
}
```

| Key | Default | Meaning |
|---|---|---|
| `mode` | `auto` | `app`: no library surface, every item must be used in the repository. `library`: every project is a library and its public items are alive. `auto`: libraries by their build files, as above. |
| `entry` | `[]` | Globs of more entry files. |
| `annotations` | `[]` | More annotations or decorators that make an item an entry point. |
| `baseTypes` | `[]` | More base types whose subclasses and implementations are entry points. |

## Why

Code nobody calls still costs: it is read, kept compiling, migrated and searched through, and it suggests ways of
doing things the project has moved away from. Code only its tests call is the same, with the tests as extra weight.

## The message

```text
warning[dead-export]: palette is used only by dead code: oldTheme
  --> src/ui/theme.ts:1:14
   = help: nothing alive reaches the code that uses it: delete them together
   = help: if a framework, the platform or a script starts it, list it in rules.dead-export (entry, annotations, baseTypes)
   = key: dead-export:src/ui/theme.ts#palette
```

A whole dead file reads `nothing in src/text/legacy.ts is used: its 2 exports are dead (oldGreet, oldShout)`, and a
file only tests use reads `src/demo/sample.ts is used only by tests: its 2 exports (…)`. The key is the item, or the
file for a whole file; the metric is the number of dead items.

## How to fix

- Delete it. When it is used only by dead code, delete that code too: the notes name it.
- Used only by tests: delete it with its tests, or move it into the tests if it is a test helper.
- When something the rule cannot see starts it (a framework, a reflection call, a file loaded by a computed path), list
  it under `rules.dead-export`: the file in `entry`, the annotation in `annotations`, the base type in `baseTypes`.
