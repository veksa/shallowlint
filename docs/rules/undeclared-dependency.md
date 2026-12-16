# `undeclared-dependency`

A package the code imports and no `package.json` declares: it is installed only because another package brought it.

One finding for each package and `package.json`, listing the imports.

## What counts

- **An import** of a package by its name, in TypeScript or JavaScript: `import`, `export … from`, `require` and
  `import()`, for values or only for types. Tests and configs count: they run too.
- **Declared**: named in `dependencies`, `devDependencies`, `peerDependencies` or `optionalDependencies` of the
  `package.json` at the file's folder or any folder above it, up to the git repository's root, also when only a folder
  of the repository is checked. A workspace's package may use what the workspace's root declares: that is how many
  repositories keep one version of everything. `@types/name` declares `name`.
- Left alone:
  - the package's own name;
  - a name the repository gives itself: an alias in the config's `paths`, a module it declares (`declare module 'x'`)
    or resolves to its own file;
  - Node.js modules, with and without `node:`, any specifier with a scheme (`bun:test`, `virtual:icons`) or a `#`;
  - `server-only`, `client-only`, `bun`, `electron`, and the names in `rules.undeclared-dependency.ignore`;
  - files under a folder with a `deno.json`, whose import map names the packages.

Which kind of dependency it is does not matter here: a published package that imports one of its `devDependencies` is
not reported.

## Per language

TypeScript and JavaScript only: other languages' build tools refuse an import they were not told about.

## Why

The code depends on a version nobody chose. An update of the package that brings it can change it or take it away,
and the build breaks, or worse, runs with another version. With a strict installer (pnpm, Yarn Plug'n'Play) it fails
at once.

## The message

```text
warning[undeclared-dependency]: @acme/slot is imported in 2 files, but package.json does not declare it
  --> src/panel.ts:1:1
   = note: imported at src/panel.ts:1
   = note: imported at src/view.ts:2
   = help: add it to package.json with the version the code is written for, or stop importing it
   = key: undeclared-dependency:.#@acme/slot
```

The key is the folder of the `package.json` and the package; the metric is the number of files.

## How to fix

- Add the package with the version that is installed now, so nothing changes but the promise.
- If another package hands out the same thing (`expo` instead of `expo-modules-core`), import it from there.
- A module the place the code runs in provides, such as an editor's API, goes in `rules.undeclared-dependency.ignore`.
