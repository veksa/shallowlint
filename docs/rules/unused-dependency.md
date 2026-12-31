# `unused-dependency`

A `package.json` names a package of the repository that nothing in its folder uses.

One finding for each `package.json`, listing the packages.

## What counts

- **The repository's own packages**, named in `dependencies` or `devDependencies`: found by their name in the same
  workspace, or by a folder (`file:`, `link:`, `portal:`). What comes from a registry is not looked at: too much of it
  is used in ways no file shows.
- **Nothing in the folder uses it**: no import leads to it, by its name, an alias or a path, and no file of the folder
  names the package, a command of it (`bin`) or its folder. A folder with a `package.json` of its own inside is not a
  part of it. All text files are searched, configs and scripts too, and the other fields of the `package.json`; of
  Markdown only the lines that import, and lock files are not. For a workspace's root the scripts of all its packages
  are searched.
- Left alone:
  - what the `package.json` also has in `peerDependencies` or `optionalDependencies`;
  - what another package the folder depends on asks for: it has it in `peerDependencies`, or it depends on it and both
    are linked by their folders;
  - packages a native build finds by itself: with an `expo-module.config.json`, a `react-native.config.js`, an
    `app.plugin.js`, a podspec, or an `android` or `ios` folder;
  - packages a tool finds by a shorter name (`@acme/eslint-config` for `extends: "@acme"`), `@types/…`, and packages
    with no JavaScript or TypeScript;
  - names the code puts together, when their start fits (`` import(`@acme/${name}`) ``);
  - a `package.json` with a file in its folder that does not parse: what the file imports is not known;
  - a `package.json` under `fixtures`, `testdata`, `templates` or `__tests__`, or excluded in the config;
  - the names in `rules.unused-dependency.ignore`.

## Per language

`package.json` only, whatever the package is written in.

## Why

The list is what tells how the packages of a repository hang together. Most of the lines nobody needs come along when a
new package starts as a copy of another one; the rest stay behind when code moves away. They make a package look as if it
knew about half of the others. The build then waits for them and builds it again when they change, two packages that name
each other become a cycle, and a person or an agent that reads the list to learn what the package does learns it wrong.

## The message

```text
warning[unused-dependency]: packages/queue/package.json names 2 packages of the repository that nothing in its folder uses
  --> packages/queue/package.json:6:1
   = note: line 6: @acme/log
   = note: line 9: @acme/testing
   = help: take them out, so that the list says what the code needs; one that is needed in a way no file shows goes in rules.unused-dependency.ignore
   = key: unused-dependency:packages/queue
```

The key is the folder of the `package.json`; the metric is the number of packages.

## How to fix

- Take the lines out, install again so the lock file follows, and run the checks.
- If only generated code that git ignores uses the package, or something outside the repository does, put its name in
  `rules.unused-dependency.ignore`.
