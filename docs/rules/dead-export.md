# `dead-export`

A top-level item that nothing alive uses: no entry point reaches it.

A warning per thing to delete: a dead item at its declaration, or a whole file when every top-level item in it is dead
(one finding that lists them).

### Roots and what they keep

Dead code often hangs off other dead code. The rule reports only the **roots**: dead items and dead files that no other
dead code uses. A ring of dead code that uses only itself counts as one root. Everything below a root is listed on the
root's finding and gets no finding of its own:

- `only it keeps 3 more dead exports: … — they go with it`: dead code that only this root reaches. Delete the root and
  these go too. The finding's metric counts them.
- `with other dead code it keeps 2 more exports: …`: dead code that several roots reach. It goes when the last of
  those roots goes.

So the number of findings is the number of things to delete or to declare as an entry. When a root turns out to be
started by a framework, listing it as an entry brings back everything it keeps.

## What counts

The rule walks from the entry points through the references and marks what it reaches. Everything left is dead, in
one of three classes:

- **Unused**: nothing refers to it (`shout is exported but never used`).
- **Used only by tests**: only tests refer to it (`debugRender is used only by tests`). Tests never keep code alive:
  the test goes with the code it tests. An export made for tests in a product file (`resetCacheForTest`, `__setClock`)
  is reported too: it is a door into the module's state that only tests open.
- **Used only by dead code**: only other dead items refer to it. Such an item is listed on its root's finding (see
  above). It gets its own finding (`ping is used only by dead code: pong`) only as the head of a dead ring.

Only top-level items are reported: functions, classes, interfaces, types, enums, constants and variables, and
namespaces. The names of `export const { add, remove } = slice.actions` are exports each on its own. Members are not
reported here: a member keeps its type alive, and a live type keeps all its members alive.
[`dead-member`](dead-member.md) reports the methods of a live class that nothing calls.

A closed set is whole or not there, so its values live and die together:

- in Go, the constants of a type of their package, `Off State = "off"` or `Low Level = iota`, live with the type, as the
  members of an enum do in the other languages. One made of the others, `All = Read | Write`, is none of the set;
- in Python, the names of one unpacking, `RED, GREEN, BLUE = range(3)`.

### Liveness

- **A module's code runs when the module loads.** In TypeScript, JavaScript, Python and Go, a live module loads what it
  imports (value imports only, not type imports), and the module-level code of a loaded module uses what it refers to:
  a Go package imported for its `init` alone (`_ "app/commands/migrate"`) uses what `init` registers.
  A `require('<relative path>')` is an import too, and the names read off it are uses: `require('./a').b`,
  `const {b} = require('./a')`, and `a.b` after `const a = require('./a')`.
- **A loaded module's exports are read by the type of the place its object goes to.** `lazy(() => import('./page'))`
  hands the module object to code that expects `() => Promise<{default: T}>`: `default` is used, and an export beside
  it is still reported. So is a loader kept in a constant, a list or an object first, what `await import()` gives, and
  a callback given to `.then()`. A type parameter reads what its constraint has; a place that names nothing (`unknown`,
  `any`, an index signature, a package with no types) may read them all. `await import('./telemetry')` on its own only
  runs the module: its exports need a use of their own. A namespace import (`import * as icons`) handed on or spread is
  read the same way. `icons[name]` and `name in icons` read the exports the key's type names, or all of them when it is
  a `string`; `for (const name in icons)` reads them all.
- **Re-exports from a package's surface are alive**: `export * from './greet'` in the published entry of a library
  keeps all of `greet` alive, types included. A named one, `export {configure} from './config'`, keeps only the
  names it lists: a test hook beside them (`resetConfigForTests`) is still reported. A name the rule cannot follow (a
  renamed or default export handed on again) keeps the whole module.
- **Implementations of a live interface are alive**: a class or struct that implements, extends or conforms to a live
  type, in the same language. A Go type implements every repository interface whose methods it has.
- **A generated file keeps alive what it uses**, in every language, though it is left out of the model and no rule judges
  it: a program runs it. The function a generated client sends its requests with, the pages a generated table of routes
  takes in, the types an Alembic revision names are used. A generated test keeps nothing alive.
- **So does a Go file its package's build has no place for**: another platform's, a custom tag's, a `//go:build ignore`
  generator. The constructor it calls or the type it fills in is used, as long as its package is loaded; what a program
  of its own uses always is. A method such a file or a generated one adds to a type the model has counts as that type's, and a declaration named `_` (the
  check of the values `stringer` writes) uses nothing. A hand-written method of a generated type is never reported:
  nothing tells who calls it.
- **A file that does not parse uses what is written in it**: what the parser made out of it counts as in any file, and an
  item of the same language is alive when its name, or the name of a type it extends or implements, stands anywhere in the
  file's text. The file itself is an entry, and nothing in it is reported.
- **Platform variants keep each other alive**: the same name in `media.ts` and `media.native.ts`, `src/debug` and
  `src/release`, `src/main` and `src/test`, `androidMain` and `iosMain`. When one variant is used, they all are, and
  when only tests or dead code use one, the finding says so for all. Overloads in one Kotlin or Swift file are not
  variants: a call uses the overload it goes to.
- **Test helpers are left alone**: a module that only tests and other helpers import (a fixture, a fake, a test
  server) is test code when it says so — by its path or name (`fixtures/`, `mocks/`, `testing/`, `testutil/`,
  `conftest.py`, `test-utils.ts`, `testing.go`, `test-harness.ts`, `fakeClock.ts`, `store_mock.py`, `*.fixture.ts`,
  `orderFixtures.ts`, `*.contract.ts`) or by importing a test framework itself (`vitest`, `jest`, `@nestjs/testing`, Go
  `testing`, `pytest`, a package's `/testing` entry). Its uses count as test uses. A product file only its own test imports is
  not a helper: nothing alive uses it, so it is reported as used only by tests. A module whose top-level code calls
  its own `main`, `run` or `start` is a program run by its path (`tsx server.ts`), not a helper, even when only tests
  import it.
- **An entry glob wins over a test name**: a file an `entry` glob names (`src/quality/**/suites/*.eval.ts`) is an
  entry and not a test, even with a test's name, so what it uses is alive. Only a glob whose last segment names files
  does this; a glob of a folder (`src/quality/**`, `src/quality/`) makes its files entries and keeps its tests tests.
- **An eval suite a program imports is not a test**: `*.eval.ts` is a test when an eval runner finds it by its name,
  but one that code other than tests imports — a runner a package.json script starts — is that code's, and what it
  uses is alive with no config.
- **A file a loader loads by a pattern is an entry**: a source that is not a test and imports by a path built at run
  time (`await import(file)`, `require(path.join(dir, name))`, `` import(`./suites/${name}`) ``) loads the files the
  patterns it quotes name: a suffix with a kind (`'.eval.ts'`, `'.command.js'`) at any depth under the loader's
  folder, or a glob (`'src/commands/*.ts'`) read from the loader's folder and each one above it up to its package's.
  A glob with no literal folder (`'**/*.eval.ts'`) is read from the loader's folder only. Those files are entries, and
  an eval suite among them is not a test; a file named as a test (`*.test.ts`) a custom runner loads stays a test. A
  bare extension (`'.ts'`) or `'**/*.ts'` names no kind of file and loads nothing: list such a folder in `entry`.

## Entry points

The walk starts from:

- **Entry files**: what a tool or a platform starts by itself.
  - `package.json` `main`, `bin`, `exports`, the files its `scripts` run.
  - The files that shell scripts, Dockerfiles, Procfiles and Makefiles run. A path counts from the file's folder or
    any folder above it.
  - The Python modules commands name by their import path: `uvicorn app.server:api`, `gunicorn app.wsgi`,
    `celery -A app.tasks worker`, `python -m app.worker` — in those files, compose files, GitHub workflows,
    `package.json` scripts and `pyproject.toml`. A module run with `-m` is an entry file. One a server or a queue loads
    is not: its module-level code runs and the object the command names is alive (with none named, `app`,
    `application`, `celery`, `create_app` and `make_app`), but not what else the file holds. A module is looked up from
    the file's folder and those above it, then from the Python projects' folders, `src/` beside each.
  - The source files a known tool's config names in quotes (`metro.config.js`, `vite.config.ts`, `jest.config.ts`):
    bundler aliases, setup files. A tsconfig `paths` entry is not one: the build already resolves imports through it.
  - Configs (`*.config.*`, `webpack.ts`), stories, workers, `main`, `index`, `App`, `app`, `server` and `proxy` at a
    project's root, `src/` or `app/`.
  - File-router pages (Next.js `app/` and `pages/`, Expo Router `_layout` and `+` files), Next.js `middleware` and
    `instrumentation`.
  - Files under `scripts/`, `bin/`, `tools/` or a hidden folder (`.storybook/`, `.github/`). A TypeScript file in a
    hidden folder is read when it imports the repository's code from outside that folder, when a package.json script
    runs it or when it sits in `.scripts/`, `.bin/` or `.tools/`, even though the tsconfig's wildcards skip it. The
    folders of tools themselves (`.git/`, `.yarn/`, `.next/`, `.vscode/` …) are never read.
  - A TypeScript or JavaScript file a package.json script runs (`tsx`, `ts-node`, `node`, `node --import tsx`, `bun`,
    `deno`, `vite-node`) in a folder no tsconfig covers is read too, with default options (bundler resolution,
    JavaScript allowed), along with the files it imports by a relative path that no project holds. So is a file of a
    hidden folder there, and a JavaScript one anywhere (`.storybook/preview.js`), that imports the repository's code.
    What they import from a project's files is alive.
  - A file that starts with `#!`.
  - Python: `__main__.py`, `main.py`, `manage.py`, `wsgi.py`, `asgi.py`, `setup.py`, `conftest.py`, and any file with an
    `if __name__ == "__main__":` guard, or module-level code that reads the command line (`sys.argv`,
    `parser.parse_args()`).
  - JavaScript and TypeScript: a file with a `require.main === module` or `import.meta.main` guard.
  - Python and JavaScript scripts: a file nothing imports whose module-level code calls something
    (`python run.py`). In Python a call of library code that stands alone is enough (`print(total)`,
    `Path(out).write_text(page)`), when no test imports the file either. A call that only fills a table
    (`NAMES.append(…)`) or sets the process up (`logging.basicConfig()`, `sys.path.insert(…)`) is not: a file with
    nothing else at its top level is a module, dead when nothing imports it.
  - Rust: `main.rs`, `build.rs`, `bin/`, `examples/`, `benches/`.
  - Swift: `main.swift`, and a file with code at its top level.
  - C#: `Program.cs` and a file with top-level statements.
- **Names in manifests**: classes that `AndroidManifest.xml` (its components, and a class it hands a library in the value of a
  `<meta-data>`), Android layouts and other XML resources, `Info.plist` (under the keys the system reads, and as
  `$(PRODUCT_MODULE_NAME).Relay` under any key), storyboards and XIBs, `expo-module.config.json` and podspecs name;
  fully qualified class names in JVM resources
  (`src/main/resources/*.properties`, `.yaml`, `.xml`, `META-INF` imports); classes Java code builds or names
  (`new Registrar(…)`, `Registrar.class`), since Java itself is not read.
- **Annotations and decorators** frameworks find by themselves: Spring stereotypes and mappings, JPA, NestJS
  (`@Module`, `@Catch`, `@WebSocketGateway`, `@Resolver`, `@Processor`), Hilt and Room, Compose `@Preview`, `@Keep`,
  Swift `@main` and `@objc`, Rust `#[no_mangle]` and `#[proc_macro]`, Python routes, commands, tasks, signal receivers
  and validators, Modal functions. In Go, the comments that hand a function out: `//export`, `//go:wasmexport`,
  `//go:linkname`.
- **Base types** a platform builds by itself: Android components, Expo modules and lifecycle listeners, Apple app,
  scene and extension delegates, widgets and intents, JPA converters, Spring runners, NestJS guards and interceptors. A
  Kotlin or Swift type that extends an outside class whose name ends in `Activity`, `Service`, `Worker`, `Receiver`,
  `Provider` or `Application` is one too.
- **Unity** (C#): a script a scene, prefab or asset attaches (the GUID in its `.meta` file), a `UnityEvent` handler
  (`m_MethodName`) and its type, an animation event's function, `[MenuItem]`, `[InitializeOnLoad]`,
  `[RuntimeInitializeOnLoadMethod]`, `[CustomEditor]`, `[PostProcessBuild]` and the other hooks the editor finds by
  attribute, and the subclasses Unity builds by itself (`Editor`, `EditorWindow`, `AssetPostprocessor`,
  `IPreprocessBuildWithReport`, `IPostGenerateGradleAndroidProject` …).
- **A method a Unity build starts** (C#): a static method that a script, a doc or a config runs with `-executeMethod`,
  also one passed to a shell function, built from a template (`Build.Run${suffix}` keeps `Run…` alive) or held in a
  variable (`Tools.Build.$method` keeps the methods of `Build` whose names the file writes), and one a comment of the
  C# code gives that command for. In a repository with a Unity project, any script, doc or config keeps a static method
  it names in full, `Tools.Build.Run`, with the type's namespace: the config of a build tool does not say
  `-executeMethod`.
- **.NET** (C#): ASP.NET controllers and hubs, hosted services, Roslyn analyzers and generators (`[Generator]`,
  `[DiagnosticAnalyzer]`), and a type of a `System.*` namespace written into the repository (a polyfill the compiler
  uses by name).
- **`main`**: a function named `main` (not in Python; `Main` in C#), and Go's `init`.
- **A library's public items**: see `mode`.

## Libraries

What a published library hands to its users is alive, though nothing in the repository uses it:

- TypeScript: the files a non-private `package.json` names in `main`, `module`, `types`, `exports` and `bin`.
- Swift: `public` and `open` items of a package with a `.library` product, and of a podspec.
- Kotlin: `public` items of a Gradle module that publishes (`maven-publish`).
- Rust: `pub` items of a crate with `src/lib.rs` and no binary.
- Go: exported names of a module with no `main` package, outside `internal/`. A library may keep commands of its own (a
  generator under `cmd/`): a module is one too when its commands reach less than half of the packages it has for
  others, those outside `internal/`, `cmd/` and `main`. An application's commands run on its packages, so a package
  they leave out is dead. A `main` in `examples/` shows how to use a library and is no command.
- C#: `public` items of a `.csproj` that makes a package (`PackageId`, `IsPackable`, `GeneratePackageOnBuild`) and
  is not an app or a test, and every file of a Unity package (`package.json` with `unity`) that no
  `Packages/manifest.json` of the repository uses.

## Kotlin

- `internal` and `private` items are reported like public ones: in an app, nothing outside the module could use them
  either.
- A callable reference (`::Wrap`) uses its target. When it cannot be resolved (its receiver's type comes from a library
  off the classpath), a bare `::Name` is the class of that name in the file's package.
- A call that is ambiguous because the same function exists in two source sets compiled together uses all of them.

## Swift

- An extension of a type from outside the repository (`extension View`) is not reported, and neither are its members:
  the rule reports top-level items, and the extension is not one of its own to delete.
- A podspec's files are one module, all its subspecs together.
- A call to an overloaded top-level function uses the overload its argument labels pick. When the labels fit more than
  one (a defaulted argument, a trailing closure for a labelled parameter) or the function is passed by name, it uses
  every overload it may be.
- A private or fileprivate top-level declaration is seen only by its own file: two files' `private let timeout` are
  two items, and a use of one is no use of the other.
- An implicit member with no context the frontend sees (`.buttonStyle(.card(radius: 8))`) goes to the static members
  of that name in extensions that pin `Self` to a type (`extension ButtonStyle where Self == CardButtonStyle`), and
  uses that type too.

## Rust

- A `#[cfg(test)]` module written inside a source file is read as test code: its uses never keep code alive, and an
  item only it uses is reported as used only by tests. Other `#[cfg(test)]` items are left out of the model; what a
  `#[cfg(test)]` or `#[test]` function outside a test module calls counts as a test use.
- A constant a format string names in its braces is used: `"{NAME}"`, `"{NAME:?}"`, the width and the precision of
  `"{x:>WIDTH$.PLACES$}"`. Format strings are those of the standard library's macros (`format!`, `println!`, `write!`,
  `assert!`, `panic!` …), of `log` and `tracing`, of `anyhow!`, `bail!`, `ensure!` and `eyre!`, and of a macro of the
  repository that calls one of them. `{{NAME}}`, and braces in any other text, name nothing.
- Macros are not expanded, but what a macro call names is used, whatever the macro's grammar: `json!({ "key": NAME,
  "free": seats(1) })`, the arms of `tokio::select!`, `lazy_static! { static ref LIST: Vec<u8> = load(PATH); }`, a type
  given to a macro of the repository. A name before a colon or an equals sign (`{ title: 1 }`) is a field of that
  grammar: it uses a constant or a type of that name, not a function.

## C#

- A module is a file, joined with the other files of its partial types. `internal` and `private` types are reported
  like public ones, as in Kotlin.
- What a test assembly uses is a test use: a type only tests use is reported as used only by tests. A reference to a
  `.csproj` that only compiles in the sources of another folder, as one that builds a Unity project's scripts without
  Unity does, leads to those sources.

## Python

- **Objects named in a string.** `uvicorn.run("app.server:api")` imports the module when it runs and uses its object: a
  string that is `package.module:name` of the repository's code is a use of that name.
- **Modules loaded by their name.** `importlib.import_module("app.reports")`, also with a relative name and its package,
  is an import put off until it is needed: what the code reads of its value is read of the module.
- **Plugin packages.** Code that loads a package's modules by a name it builds —
  `importlib.import_module(f"{__package__}.plugins.{name}")` or `"app.plugins." + name` — uses the public
  module-level names of those modules that it reads by name: one read through `getattr(module, "NAME")` with a
  literal, and the package's protocol — a name two of its modules or more define, read on a value of no known type
  (`module.PLUGIN`). A name only one plugin defines and nothing reads by name is still dead.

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
| `entry` | `[]` | Globs of more entry files. A glob that matches no file shallowlint reads (one no project holds, an excluded or a generated one) is a config warning. |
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

- Delete it. When it is used only by dead code, delete that code too: the notes name it. A Go constant with live ones
  after it in its `iota` group leaves a `_` in its place, or theirs would change value.
- Used only by tests: test the public path that should use it, move it into a test helper, or delete it with its
  tests. A test hook (`…ForTest`, `__…`): move the state it reaches into a test helper the tests import, or test the
  public path instead.
- When something the rule cannot see starts it (a framework, a reflection call, a file loaded by a computed path), list
  it under `rules.dead-export`: the file in `entry`, the annotation in `annotations`, the base type in `baseTypes`.
