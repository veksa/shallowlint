# shallowlint

An architecture linter for TypeScript, Kotlin, Swift, Rust, C#, Go and Python. It finds code whose structure makes it
hard to read and change: shallow modules, leaky fields, import cycles, tangles, shared mutable globals and broken
layers.

It checks the shape of the code, not its style. ESLint and the type checker tell you if a line is wrong. shallowlint
tells you when the modules around that line are badly cut.

> **Status:** early development. The rules and output below may change between minor versions.

## The idea

**Deep modules, narrow interfaces.** A good module hides a lot of work behind a small interface. You only need to
keep the interface in your head, not what is behind it. A shallow module turns that around: its interface is about as
big as its implementation, so it hides nothing and every caller has to know its internals.

This matters more now that agents write a large share of the code. An agent rarely writes a single wrong line. What
goes wrong is the structure: helpers that only pass calls through, fields read and written from all over the code,
modules that import each other. shallowlint makes those visible, so a person or an agent can fix the design instead
of hiding the symptom.

## Rules

| Rule | What it flags |
|---|---|
| [`module-cycle`](https://github.com/veksa/shallowlint/blob/main/docs/rules/module-cycle.md) | Modules that import each other in a circle. Type-only imports do not count; a circle closed only by lazy imports is a warning. |
| [`tangle`](https://github.com/veksa/shallowlint/blob/main/docs/rules/tangle.md) | Items in a parent module and a child module that use each other, even with no import cycle. |
| [`field-leak`](https://github.com/veksa/shallowlint/blob/main/docs/rules/field-leak.md) | A field written outside the module that owns it, or an object's field read across several modules: one finding per type and module that reaches in. |
| [`shallow-module`](https://github.com/veksa/shallowlint/blob/main/docs/rules/shallow-module.md) | A caller that uses more of a module's exports than it can keep in mind, while the module hides less than that. |
| [`shared-mutable-state`](https://github.com/veksa/shallowlint/blob/main/docs/rules/shared-mutable-state.md) | A global (top-level variable or static member) changed at runtime and touched from more than one module. An error when another module writes it, a warning when only its own module does. |
| [`layers`](https://github.com/veksa/shallowlint/blob/main/docs/rules/layers.md) | A use of a layer above, with the layers set in the config (off until they are). Uses count with or without an import line. |
| [`dead-export`](https://github.com/veksa/shallowlint/blob/main/docs/rules/dead-export.md) | A top-level item no entry point reaches: never used, or used only by tests. Dead code that only other dead code uses is listed on the root that keeps it. One finding for a file when all of it is dead. A warning. |
| [`dead-member`](https://github.com/veksa/shallowlint/blob/main/docs/rules/dead-member.md) | A method of a live class that no code calls, or only tests call (TypeScript, Kotlin, C#, Go). Members reached another way — overrides, implementations, a type the class is handed to, decorators, names a framework calls, public members of a class an entry file declares or an entry annotation starts — are left alone. One finding per class. A warning. |
| [`duplicate-code`](https://github.com/veksa/shallowlint/blob/main/docs/rules/duplicate-code.md) | A function body copied into another file, or written again in the same one: the same tokens once names are renamed and literals made one, 60 tokens or more. Tests are left out, and so are copies between package roots that cannot share code (two apps with their own package.json and lockfile); the copies between the same files are one finding. A warning. |
| [`cloned-module`](https://github.com/veksa/shallowlint/blob/main/docs/rules/cloned-module.md) | A module written again as a near copy of another: 4 or more functions of the same names whose bodies are mostly alike once names and literals are made one, but not the same. Modules that copy each other are one family and one finding; exact copies stay with `duplicate-code`. A warning. |
| [`twin-constant`](https://github.com/veksa/shallowlint/blob/main/docs/rules/twin-constant.md) | A value that names something (an event, a key, an error code, a file) declared as a constant and written again in another module, inline or as a constant of its own: two sources of truth. Across languages too: a Rust event a TypeScript window listens for, an environment variable a launcher sets and a Python server reads. A warning. |
| [`scattered-env`](https://github.com/veksa/shallowlint/blob/main/docs/rules/scattered-env.md) | An environment variable read in several modules of one package: from two modules when they fall back to different defaults (one says `local`, another `dev`), from three otherwise. Tests, scripts and build configs, mode checks (`NODE_ENV`) and the operating system's variables are left out. A warning. |
| [`dead-handler`](https://github.com/veksa/shallowlint/blob/main/docs/rules/dead-handler.md) | A message factory (an action creator of typescript-fsa, Redux Toolkit or NgRx) that reducers or effects handle and no production code sends: the handlers wait for a message that never comes. Handing the factory to a function of the repository, an object or a JSX attribute counts as sending it. TypeScript. A warning. |
| [`write-only-state`](https://github.com/veksa/shallowlint/blob/main/docs/rules/write-only-state.md) | State the code keeps up to date and nothing reads: a field of a class with behaviour, or a field of a store that reducers change, whose every use is a write. Names read off `any` or written as strings are left out. TypeScript. A warning. |
| [`unused-option`](https://github.com/veksa/shallowlint/blob/main/docs/rules/unused-option.md) | An optional parameter, an optional member of an options object or an optional prop of a component that no call passes: the function offers a choice nobody makes. Functions handed on as values, platform variants, a library's exports and what only tests pass (a clock, a fake) are left out. TypeScript. A warning. |
| [`undeclared-dependency`](https://github.com/veksa/shallowlint/blob/main/docs/rules/undeclared-dependency.md) | A package the code imports and no `package.json` at its folder or above declares: it is there only because another package brought it. Path aliases, ambient modules of the repository, Node.js modules and folders with a Deno config are left out. TypeScript and JavaScript. A warning. |
| [`unused-dependency`](https://github.com/veksa/shallowlint/blob/main/docs/rules/unused-dependency.md) | A `package.json` that names packages of the repository nothing in its folder uses: lines that came along with a copied `package.json`, or stayed when the code moved. Peers, native packages and plugins of tools are left out, and so is everything from a registry. A warning. |
| [`stale-doc`](https://github.com/veksa/shallowlint/blob/main/docs/rules/stale-doc.md) | A Markdown document that points to what is gone: the path of a file git once had, a script a `package.json` once had, a link that leads nowhere, a glob of an agent's rule that matches no file. Paths that were never there, code blocks and changelogs are left alone. One finding per document. A warning. |
| [`doc-size`](https://github.com/veksa/shallowlint/blob/main/docs/rules/doc-size.md) | A Markdown document longer than its reader takes in: more than Codex reads of an `AGENTS.md`, more than Claude Code wants in a `CLAUDE.md`, a skill's description over 1,024 characters, or the limit you set for it. A warning. |
| [`orphan-doc`](https://github.com/veksa/shallowlint/blob/main/docs/rules/orphan-doc.md) | A Markdown document that no other document and no code points to, neither to it nor to its folder: a report somebody left. Documents read by their name or place (a README, a skill, a changelog) are left alone. A warning. |
| [`long-function`](https://github.com/veksa/shallowlint/blob/main/docs/rules/long-function.md) | A function with more than 150 lines of its own that decides something all the way through. The functions inside it are not counted, of a `switch` only the longest arm is, and settings, texts and the markup of a page are left out. A warning. |

```text
error[field-leak]: RunQueue.items is changed and read by src/sched/policy, outside src/queue/ring: 2 places
  --> src/queue/ring.ts:2:3
   = note: drain reads it at src/sched/policy.ts:4:23
   = note: drain writes it at src/sched/policy.ts:5:9
   = note: also read by src/report
   = note: still kept inside: #size, limit
   = help: give src/queue/ring an operation that makes the change, and keep items inside
   = key: field-leak:src/queue/ring.ts#RunQueue<-src/sched/policy
```

## Built for real projects

- **Seven languages, one report.** TypeScript and JavaScript, Go and Python are built in; Kotlin, Swift, Rust and C#
  come with an opt-in frontend package (see [Languages](#languages)). The rules are the same for all of them, and each
  rule's docs say how it reads each language.
- **Monorepos.** It finds every project under the folder — a `tsconfig.json`, a Gradle project, a Swift package or
  Xcode project, a Cargo package, a .NET or Unity project, a Go module, a Python project — and checks each separately: the server, the web app
  and the mobile app in one repository are separate projects.
- **Node and NestJS servers, React and React Native clients.** Every TypeScript reference goes through the type
  checker, so path aliases, `index.ts` barrels, `.tsx` and platform files (`.ios.ts`, `.android.ts`, `.native.ts`)
  resolve the same way they do in your build.
- **One native binary on the TypeScript 7 compiler.** shallowlint is written in Go on top of the Go port of the
  TypeScript compiler, the one TypeScript 7 ships. npm installs only the binary for your platform. It is two to four
  times faster than the earlier build on the TypeScript 6 JavaScript API: 7 s instead of 15 s on a 24.8k-file
  monorepo.
- **Generated code is skipped.** `*.d.ts` files, files whose first lines carry a generator's comment in any language
  (`@generated`, `Do not edit`, `AUTO-GENERATED`, `Code generated … DO NOT EDIT.`, a comment that opens with
  `Generated by …`), `linguist-generated` files, the globs you list, and in every language `*.generated.*`,
  `*.pb.swift`, `*.pb.go`, `*_pb2.py` and `generated`, `__generated__` and `__proto-generator` folders are left out of
  the model. What such a file uses still counts as used.
- **Adopt it gradually.** Record today's findings in a baseline and fail CI only on new or worse ones.
- **CI output.** Exit codes, rustc-style messages, JSON, GitHub annotations and SARIF for code scanning.

## Usage

```bash
npm install --save-dev shallowlint   # or yarn add -D, pnpm add -D
```

npm installs the binary for your platform from an optional dependency (`@veksa/shallowlint-<platform>-<arch>`, for
macOS, Linux and Windows on x64 and arm64). Every [GitHub release](https://github.com/veksa/shallowlint/releases) also
carries the six binaries, for machines without Node.js.

```bash
npx shallowlint                  # check every project under the current directory
npx shallowlint path/to/repo     # check another folder
npx shallowlint --json           # findings as JSON (also --format sarif | github)
npx shallowlint model            # print the modules, items and imports shallowlint sees
```

### Commands and options

| Command | What it does |
|---|---|
| `shallowlint [check] [path]` | Check every project under `path` (default: the current directory). `check` is the default command. |
| `shallowlint model [path] [--json]` | Print the projects, modules, items and references shallowlint sees, and the imports that did not resolve; `--json` prints the whole model. |
| `shallowlint explain <rule>` | Print a rule's docs. |
| `shallowlint agents-md` | Print the block for `AGENTS.md` or `CLAUDE.md` (see [For agents](#for-agents)). |
| `shallowlint init --claude --codex [path]` | Add the gate's hooks to `.claude/settings.json`, to `.codex/hooks.json`, or to both, and have git merge baselines by itself (see [A gate for Claude Code and Codex](#a-gate-for-claude-code-and-codex)). |
| `shallowlint hook session-start\|stop [path]` | The gate itself, run by the hooks of Claude Code and Codex with the hook's JSON on stdin. |
| `shallowlint copies <folder>… [--json]` | List the code that stands in several repositories (see [Copies between repositories](#copies-between-repositories)). |
| `shallowlint mcp` | Serve the check and explain tools over MCP on stdio (see [MCP](#mcp)). |

| Option | What it does |
|---|---|
| `--format <f>` | `text` (default), `json`, `sarif` or `github` (workflow annotations). |
| `--json` | The same as `--format json`; with `model`, the whole model as JSON; with `copies`, every copy as JSON. |
| `--all` | Text: list the findings the baseline covers too; with `copies`, every folder and every place. |
| `--baseline <file>` | Read and write the baseline here instead of `.shallowlint-baseline.json` at the root. |
| `--config <file>` | Read the config from this file instead of `shallowlint.config.json` or `package.json` at the root. |
| `--update-baseline` | Record the current findings as the baseline and exit 0. |
| `--shrink` | Drop stale keys and lower improved metrics in the baseline, never add any; then check. Not with `--update-baseline`. |
| `--base <rev>` | Compare with the findings of a git revision instead of the baseline file. |
| `--at <rev>` | Check the code, the config and the baseline of a git revision instead of the files as they are (see [Before a push](#before-a-push)). |
| `--no-cache` | Build the model afresh and do not store it. |
| `--claude`, `--codex` | `init`: write the hooks of Claude Code, of Codex. |
| `-h`, `--help` / `-v`, `--version` | Show the help or the version. |

**Exit codes:** `0` clean, or nothing new or worse than the baseline or `--base` revision; `1` a new or worse finding,
warnings included (also an unexpected internal failure); `2` usage, config or git error, no project found under the
path, or a baseline to write while a file does not parse. With nothing to compare with, only errors give `1`.

**A file that does not parse** — one an agent is in the middle of — does not stop the check. In TypeScript, Go and Python
it is named on stderr with the line and the parser's message, nothing in it is reported, and every name written in it
counts as used, so the code only that file uses does not look dead. A baseline waits until all files parse: written before
that, it would lose what those files have. A template with the extension of a source file goes in `exclude`.

### Output

The text report prints one block per finding (as in [Rules](#rules)) and a summary line. `--format json` prints the
same findings as an object: the version, what they were compared with (the baseline file, `rev:<rev>` for `--base`,
or `null`), each finding with its `status` against it (`new`, `worse`, `known` or `better`) and the metric recorded
there (`was`), and the baseline keys that no longer fire (`stale`, each with its `key` and `metric`):

```json
{
  "version": "0.1.1",
  "baseline": ".shallowlint-baseline.json",
  "findings": [
    {
      "rule": "field-leak",
      "key": "field-leak:src/queue/ring.ts#RunQueue<-src/report",
      "severity": "error",
      "message": "RunQueue.items is read by src/report, outside src/queue/ring: 2 places",
      "file": "src/queue/ring.ts",
      "line": 2,
      "column": 3,
      "notes": [
        { "kind": "note", "text": "show reads it at src/report.ts:4:16" },
        { "kind": "note", "text": "count reads it at src/report.ts:8:16" },
        { "kind": "note", "text": "also read by src/sched/policy" },
        { "kind": "note", "text": "still kept inside: #size, limit" },
        { "kind": "help", "text": "ask RunQueue for what src/report needs instead of handing out items" }
      ],
      "metric": 2,
      "status": "worse",
      "was": 1
    }
  ],
  "stale": []
}
```

`--format github` prints `::error` and `::warning` workflow commands, and `--format sarif` a SARIF 2.1.0 log.

**Cache.** The last build is kept in `node_modules/.cache/shallowlint`: the next run asks the TypeScript compiler
only about the files an edit can reach, so an unchanged repository costs seconds. The other languages' models are
cached by the content of their files, in the same folder or, for a repository without `node_modules`, in the user's
cache folder (`shallowlint/<hash of the path>` under `~/Library/Caches`, `~/.cache` or `%LocalAppData%`).
`--no-cache` skips the cache.

### Adopting it in a codebase that already has findings

```bash
npx shallowlint --update-baseline   # record today's findings in .shallowlint-baseline.json; commit it
npx shallowlint                     # fails only on a finding that is new or worse than recorded
npx shallowlint --shrink            # drop keys that no longer fire and lower improved metrics; never adds any
npx shallowlint --base origin/main  # compare with a git revision instead: did this branch make it worse?
```

Each finding has a key without line numbers (`field-leak:src/queue/ring.ts#RunQueue<-src/sched/policy`) and a metric (places,
modules, exports): moving code around keeps the key, and adding one more place that reaches into the field makes it
worse. With a baseline the text output lists only the new and worse findings (`--all` lists every one) and the keys
that no longer fire. `--base` checks the revision out into a temporary git worktree under `.git/shallowlint/`, links
the installed packages into it and remembers its findings, so the next check against the same code is quick. New and
worse warnings fail the check as errors do; the ones recorded never do.

Two branches that both change the baseline need not conflict. With this line in `.gitattributes`, which `init` writes
too, git keeps the lines of both, and shallowlint reads the result:

```gitattributes
.shallowlint-baseline.json merge=union
```

### Before a push

A folder that several people or agents work in at once always holds somebody's unfinished edit. `--at <rev>` checks a
commit instead: the folder itself when its files are the commit's, otherwise a temporary checkout of the kind `--base`
uses, with the config and the baseline the commit brings. So a git hook can check exactly what is pushed:

```sh
#!/bin/sh
# .git/hooks/pre-push
while read -r _ commit _; do
  case $commit in *[!0]*) npx shallowlint --at "$commit" || exit 1 ;; esac # all zeros: a branch is deleted
done
```

When the hook runs a script that has shallowlint among other checks, set `SHALLOWLINT_AT` to the commit instead: it is
`--at` for every plain check of that repository.

### In CI

`--format github` annotates the lines of a pull request, `--format sarif` is for code scanning (each result
carries `baselineState` and the key as a fingerprint).

The repository is also a GitHub Action. It builds the shallowlint binary from its own source with Go and checks the folder
in `path`:

```yaml
jobs:
  shallowlint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0 # so the base commit is there
      - run: npm ci # the checker resolves imports through node_modules
      - uses: veksa/shallowlint@main
        with:
          base: ${{ github.event.pull_request.base.sha }} # leave out to use the baseline file
```

Its inputs are `path` (default `.`), `base`, `format` (default `github`), `output` (a file for the report, e.g.
SARIF to upload). Its `actions/setup-go` step puts Go on the `PATH` for the rest of the job.

The action builds only the main binary: TypeScript, Go and Python need nothing more. Kotlin, Swift, Rust and C# are read
when their frontend packages are in the repository's `devDependencies` (so `npm ci` installs them into
`node_modules`) or when the `SHALLOWLINT_*` variables point at them; Kotlin needs Java 17+ on the runner, and Swift a
macOS runner. Without them those languages are skipped with a warning.

### Copies between repositories

A check compares the code of one repository. Several products of one team carry the same files from one to the next, and
nothing tells when they drift apart. `copies` compares checkouts and lists what a package they share could hold:

```bash
npx shallowlint copies ~/code/bakery ~/code/cinema ~/code/harbor   # these repositories
npx shallowlint copies ~/code                                      # every repository right in a folder
```

```text
packages/routing: 3 files in 3 repositories, 412 lines to save
     248  generatePath.ts: bakery, cinema, harbor
     131  matchPath.ts: bakery, harbor
      33  parseQuery.ts: bakery, cinema

shallowlint: 3 copied files in 3 repositories, 412 lines to save
```

Two files are one when their code is the same, comments and imports aside, or when they share at least 40% of the bodies
of their functions (names of variables and literals aside); a single function of 100 tokens or more counts too. Tests,
generated files, vendored folders and what a repository's own config excludes are left out. It reads every language
shallowlint does, needs no frontend and writes nothing. It is a list to choose from, not a check: the exit code is `0`.
`--json` has each place with its lines and how many of them an earlier copy has too.

### Configuration

Configuration lives in `shallowlint.config.json` at the root, or under a `"shallowlint"` key in `package.json`. Every
key is optional; an unknown key is an error (exit 2), except `$schema` at the top. Rules can be tuned but not turned
off.

```json
{
  "heldInMind": 7,
  "exclude": ["test/fixtures/"],
  "generated": ["src/api/client/**"],
  "tests": ["tools/**/*_self_check.py"],
  "rules": {
    "field-leak": { "reads": true, "minPlaces": 2, "minModules": 2 },
    "tangle": { "minItems": 2 },
    "shallow-module": { "types": false },
    "layers": {
      "order": [
        { "name": "ui", "paths": ["src/ui/"] },
        { "name": "domain", "paths": ["src/domain/"] }
      ],
      "allow": [],
      "ignoreTypeImports": false
    },
    "dead-export": { "mode": "auto", "entry": [], "annotations": [], "baseTypes": [] },
    "duplicate-code": { "minTokens": 60 },
    "cloned-module": { "minFunctions": 4 },
    "twin-constant": { "crossLanguage": true },
    "scattered-env": { "minModules": 3 },
    "dead-handler": { "matchers": [] },
    "undeclared-dependency": { "ignore": [] },
    "unused-dependency": { "ignore": [] },
    "stale-doc": { "history": ["docs/plans/"] },
    "doc-size": { "limits": { "/CLAUDE.md": 15000, "*/**/CLAUDE.md": 5000 } },
    "orphan-doc": { "entry": [] },
    "long-function": { "maxLines": 150 }
  }
}
```

| Key | Default | Meaning |
|---|---|---|
| `heldInMind` | `7` | How many exports a caller can keep in mind (`shallow-module`). |
| `exclude` | `[]` | Globs of files not to read at all. |
| `generated` | `[]` | Globs of generated files: read so that references into them resolve and what they use counts as used, but left out of the model and never reported. |
| `tests` | `[]` | Globs of files that are tests though their name does not say so, such as a self-check script: read like any test, never counted as callers. A file `rules.dead-export.entry` names is an entry, not a test. A glob that matches no file shallowlint reads is a config warning. |
| `rules.field-leak.reads` | `true` | Report reads, not only writes. |
| `rules.field-leak.minPlaces` | `2` | Places, over all outside modules, a field must be read in before its reads count. |
| `rules.field-leak.minModules` | `2` | Outside modules a field must be read from before its reads count. |
| `rules.tangle.minItems` | `2` | Items needed on each side of a tangle. |
| `rules.shallow-module.types` | `false` | Count uses only as types. |
| `rules.layers.order` | `[]` | The layers, top first: `{ "name", "paths" }` with globs. A layer may use only the layers below it. Empty turns `layers` off. |
| `rules.layers.allow` | `[]` | Upward uses the project accepts, as `"lower -> upper"`. |
| `rules.layers.ignoreTypeImports` | `false` | Uses only as types, and imports of types only, do not count for `layers`. |
| `rules.dead-export.mode` | `auto` | `app`: every item must be used in the repository. `library`: every project's public items are alive. `auto`: libraries by their build files. |
| `rules.dead-export.entry` | `[]` | Globs of more entry files. A glob that matches no file shallowlint reads (one no project holds, an excluded or a generated one) is a config warning. A glob that names files wins over a test name (`*.eval.ts`): the files it matches are entries, not tests. Not needed for suites a runner loads by a pattern it quotes (`f.endsWith('.eval.ts')`, `'src/commands/*.ts'`) and imports by a path built at run time: those are entries on their own. |
| `rules.dead-export.annotations` | `[]` | More annotations or decorators that make an item an entry point. |
| `rules.dead-export.baseTypes` | `[]` | More base types whose subclasses are entry points. |
| `rules.duplicate-code.minTokens` | `60` | The fewest tokens a copied function body needs to be reported. It can only be raised: below 60 counts as 60. |
| `rules.cloned-module.minFunctions` | `4` | The fewest alike functions two modules need to be reported as near copies. It can only be raised: below 4 counts as 4. |
| `rules.twin-constant.crossLanguage` | `true` | Report a value one language's constant declares and another language's module writes again. |
| `rules.scattered-env.minModules` | `3` | Modules that must read a variable with one default, or none, before it is reported; reads with different defaults are reported from 2. |
| `rules.dead-handler.matchers` | `[]` | More functions that take a message factory to recognise its messages, besides the libraries' `ofType`, `isTypeOf`, `case` and the like: handing a factory to one receives it. |
| `rules.undeclared-dependency.ignore` | `[]` | Packages the place the code runs in provides (an editor's or a game's API), so no `package.json` declares them. |
| `rules.unused-dependency.ignore` | `[]` | Packages of the repository that are needed in a way no file shows. |
| `rules.stale-doc.history` | `[]` | Globs of documents about the past (plans that were carried out, notes on a migration): what they point to may be gone. |
| `rules.doc-size.limits` | `{}` | The most characters a document may have, by glob. Of several globs that match a document the smallest limit holds; it holds instead of the built-in one. |
| `rules.orphan-doc.entry` | `[]` | Globs of documents that something outside the repository leads to. |
| `rules.long-function.maxLines` | `150` | The most lines of its own a function may have. Below 60 counts as 60. |

Globs are paths relative to the checked folder, where the config sits (a `--config` file elsewhere does not move them): `**` crosses any number of folders, none included (`src/**/suites/*.eval.ts` matches `src/suites/a.eval.ts`); `*` and `?` stay within one folder name; `{a,b}` is each of its choices (`{app,lib/{a,b}}/*.ts`); a leading `./` or `/` is the root; a trailing `/`, or a glob that names a folder, means everything inside; and a pattern without `/` matches at any depth (`/CLAUDE.md` is only the root's).

## Languages

| Language | Install | Needs | A project is |
|---|---|---|---|
| TypeScript, JavaScript | built in | the project's `node_modules` installed | a folder with a `tsconfig.json`; a `.ts` file no tsconfig includes (a script run with tsx) joins the nearest one above it; one a tsconfig excludes stays out, unless it is a test; in a hidden folder, which a tsconfig's wildcards skip, a file joins when it uses the repository's code (`.storybook/preview.ts`), a package.json script runs it, or it is in `.scripts/`, `.bin/` or `.tools/`; a script a package.json runs, or a hidden folder's file that uses the repository's code, where no tsconfig is above it (`.ts` or `.js`) is read with default options, with the files it imports that no project holds |
| Go | built in | nothing (the module cache for a fuller model) | a folder with a `go.mod` |
| Python | built in | nothing | a folder with a `pyproject.toml`, `setup.py`, `setup.cfg` or `Pipfile`; loose scripts are one more |
| Kotlin | `@veksa/shallowlint-kotlin` | Java 17+ | a Gradle project |
| Swift | `@veksa/shallowlint-swift` | macOS | a `Package.swift`, an `.xcodeproj` or a `.podspec` |
| Rust | `@veksa/shallowlint-rust` | macOS or Linux (arm64, x64), or Windows x64 | a Cargo package |
| C# | `@veksa/shallowlint-csharp` | macOS, Linux with glibc 2.35+ (arm64, x64), or Windows x64 | a folder with a `.csproj`, or a Unity project |

All of them land in one report and one model. A frontend package is installed next to `shallowlint` in the same
version; shallowlint finds it through its variable below, in a `node_modules` above the repository, beside its own
package, or (Swift, Rust and C#) as `shallowlint-swift`, `shallowlint-rust` or `shallowlint-csharp` on `PATH`. A missing frontend skips its
language with one warning. One that is installed and fails (no Java, too little memory) stops the check with exit
code 2: without that language's findings it would pass. A frontend that speaks another protocol is refused with a message to install the same
version of both. `shallowlint model` lists every project with its language.

Tests are read in every language, by its own rules (below), and listed in the model's `tests`: the model knows
what only tests use, and the rules never count a test as a caller.

| Variable | What it does |
|---|---|
| `SHALLOWLINT_BINARY` | The `npx shallowlint` launcher runs this binary instead of the platform package's. |
| `SHALLOWLINT_AT` | `--at` for every check that writes no baseline, in the repository that has the revision. |
| `SHALLOWLINT_KOTLIN_JAR` | The Kotlin frontend's jar, instead of the package. |
| `SHALLOWLINT_KOTLIN_CLASSPATH` | A file of classpath entries, one per line, for Kotlin references into libraries. |
| `SHALLOWLINT_JAVA_OPTS` | JVM options for the Kotlin frontend, replacing the heap shallowlint picks (`-Xmx4g`). |
| `SHALLOWLINT_SWIFT` | The Swift frontend's binary, instead of the package. |
| `SHALLOWLINT_RUST` | The Rust frontend's binary, instead of the package. |
| `SHALLOWLINT_CSHARP` | The C# frontend's binary, instead of the package. |
| `SHALLOWLINT_CSHARP_REFERENCES` | A file of assemblies (`.dll`), one per line, for C# references into libraries. |

## Kotlin

shallowlint checks the Kotlin of Gradle projects too, in the same report as the other languages, when its Kotlin
frontend is installed next to it:

```bash
npm install --save-dev shallowlint @veksa/shallowlint-kotlin   # the same version as shallowlint
```

- **Needs Java 17 or later**: `JAVA_HOME`, or `java` on `PATH`. The frontend is a jar with the Kotlin 2.4 compiler's
  frontend (K2): it resolves every name the way the compiler does, and stops there — no build, no checkers, no
  bytecode.
- **No Gradle run.** A Gradle project is a folder with a `build.gradle(.kts)` or `settings.gradle(.kts)` that holds
  `.kt` files. Its sources are `src/<set>/kotlin` and `src/<set>/java` of the project and of the modules its settings
  `include(...)`; test source sets (`src/test*`, `src/androidTest*`, `src/*Test`) are read as tests.
- **No classpath by default.** References into libraries stay unresolved and are left out, which the rules do not
  need: they look at the repository's own code. `SHALLOWLINT_KOTLIN_CLASSPATH` names a file of classpath entries, one
  per line, for a fuller model.
- **Cached** by the content of every `.kt`, `.java` and Gradle file, the jar and the classpath: in
  `node_modules/.cache/shallowlint`, or in the user's cache folder for a repository with no `node_modules`.
- The JVM gets a heap by the number of files (1–8 GB, about 3 GB for 4,700); `SHALLOWLINT_JAVA_OPTS` replaces it (`-Xmx4g`).
  `SHALLOWLINT_KOTLIN_JAR` points at a jar instead of the package.
- Without the frontend, Kotlin is skipped with one warning; `shallowlint model` lists the Kotlin projects with
  `"language": "kotlin"` in `--json`.
- How the rules read Kotlin — `internal`, data classes, `val` reads, constructor injection, Expo `Prop` closures,
  nested classes, `init` — is in each rule's docs
  (`shallowlint explain <rule>`).

## Swift

shallowlint checks Swift too, on macOS, when its Swift frontend is installed next to it:

```bash
npm install --save-dev shallowlint @veksa/shallowlint-swift   # the same version as shallowlint
```

- **macOS only, nothing else to install.** The frontend is a native binary (arm64 or x64, the one npm picks for the
  machine) with swift-syntax 604 inside: it parses and resolves names itself — no Xcode, no `swift build`, no
  `xcodebuild`. On Linux and Windows the package installs nothing and Swift is skipped with one warning.
- **Projects are what Xcode and SwiftPM see.** A project is a folder with a `Package.swift`, an `.xcodeproj` or a
  `.podspec`. Targets come from `Package.swift` (`target`, `executableTarget`, their `path`, `sources` and `exclude`),
  from `project.pbxproj` (build-phase files and synchronized folders with their exceptions) and from a podspec's
  `source_files`; test targets are read as tests. A file no target claims is read as a target of its own folder.
- **Names resolve within the repository.** A target sees its own files and the targets it imports; references into
  Apple's frameworks and other packages are left out.
- `SHALLOWLINT_SWIFT` points at a binary instead of the package. Without the frontend, Swift is skipped with one
  warning; `shallowlint model --json` lists the Swift projects with `"language": "swift"`.
- How the rules read Swift — structs and enums, `internal`, `let` reads, `@Observable` and `@Published`, Expo `Prop`
  closures, lazy globals — is in each rule's docs (`shallowlint explain <rule>`).

## Rust

shallowlint checks the Rust of Cargo packages too, when its Rust frontend is installed next to it:

```bash
npm install --save-dev shallowlint @veksa/shallowlint-rust   # the same version as shallowlint
```

- **Nothing else to install.** The frontend is a native binary (macOS arm64 and x64, Linux arm64 and x64, Windows x64;
  npm picks the machine's) with syn inside: it parses the code and resolves names itself — no cargo, no rustc, no
  rust-analyzer, no build. On another platform the package installs nothing and Rust is skipped with one warning.
- **Projects are Cargo packages.** A project is a folder with a `Cargo.toml` that holds `.rs` files; a workspace's
  members are projects of their own. Its library and binaries (`src/lib.rs`, `src/main.rs`, `src/bin/`, or the
  paths `[lib]` and `[[bin]]` give) are walked through their `mod` declarations, `#[path]` included; a file no `mod`
  reaches is read as a module of its own. Integration tests, benches, examples, fuzz targets and build scripts are
  read as tests: crates of their own that see the library by its name and the `[dev-dependencies]`. An inline
  `#[cfg(test)]` module is walked for its uses, marked as test uses; it declares nothing in the model.
- **Names resolve within the repository.** A crate sees its own modules and the path dependencies of its
  `Cargo.toml`, workspace ones included; references into the standard library and crates.io are left out, and a
  `use` of one gives a `package:` edge. Macros are not expanded: an item-level macro whose body reads as Rust items
  (`define_class!(struct V; impl V { … })`) is read as written; other items a macro declares are not in the model,
  and the model's diagnostics count the macro calls it skipped and name each `include!` of build output.
- `SHALLOWLINT_RUST` points at a binary instead of the package. Without the frontend, Rust is skipped with one
  warning; `shallowlint model --json` lists the Rust projects with `"language": "rust"`.
- How the rules read Rust — `pub` reads, all-`pub` records, `pub(crate)`, value structs, owned values, `impl` blocks
  in other files, why every cycle is lazy — is in each rule's docs (`shallowlint explain <rule>`).

## C#

shallowlint checks the C# of .NET projects and of Unity projects too, when its C# frontend is installed next to it:

```bash
npm install --save-dev shallowlint @veksa/shallowlint-csharp   # the same version as shallowlint
```

- **Nothing else to install.** The frontend is a native binary (macOS arm64 and x64, Linux arm64 and x64 with glibc
  2.35 or later, Windows x64; npm picks the machine's) with Roslyn inside, compiled ahead of time: no .NET SDK, no
  MSBuild, no Unity, no build. It carries the .NET 10 reference assemblies and a small stub of Unity's API, and binds
  the code against them.
- **Projects are what the build sees.** A project is a folder with a `.csproj`, or a Unity project (a folder with
  `ProjectSettings/ProjectVersion.txt`). Assemblies come from `.csproj` files (their `ProjectReference`s,
  `InternalsVisibleTo`, `Compile` items and `EnableDefaultCompileItems`, with the properties in their paths filled in;
  a project with no sources of its own stands for those it compiles in) and, in Unity, from `.asmdef` and `.asmref`
  files, with Unity's predefined assemblies (`Assembly-CSharp`, `-Editor`, `-firstpass`) for code under none; the
  `.csproj` files Unity writes are not read. A test project (`*.Tests`, one that references a test framework) and a
  Unity test assembly are read as tests. Files with a generated name (`.g.cs`, `.Designer.cs`, `.Generated.cs`) or an
  `<auto-generated>` marker are read for names and left out.
- **Every `#if` branch is read.** A file is bound once per set of defines it tests (`UNITY_IOS`, `UNITY_EDITOR`, a
  framework's `NET8_0_OR_GREATER` …), so the code of another platform is not dead.
- **A module is a file**, joined with the other files of its partial types. Usings of namespaces outside the
  repository give `package:` edges.
- **Unity is a preset of entry points.** Unity calls a `MonoBehaviour`'s messages (`Awake`, `Update`, `OnGUI` …), a
  script a scene or prefab attaches (by the GUID in its `.meta` file), a handler a `UnityEvent` names
  (`m_MethodName`), an animation event's function, a method with `[MenuItem]`, `[InitializeOnLoadMethod]`,
  `[RuntimeInitializeOnLoadMethod]` and the like, a class an `AndroidJavaProxy` hands to Java, and a static method a
  script runs with `-executeMethod` or the config of a build names in full (`Tools.Build.Run`). A `.csproj` with a
  `PackageId` (or `IsPackable`) and a Unity package that no `Packages/manifest.json` of the repository uses are
  libraries: their public API is alive.
- **Names resolve within the repository and .NET.** References into NuGet packages, Unity packages and Unity's API
  beyond the stub are left out; `SHALLOWLINT_CSHARP_REFERENCES` names a file of assemblies for a fuller model.
- `SHALLOWLINT_CSHARP` points at a binary instead of the package. Without the frontend, C# is skipped with one
  warning; `shallowlint model --json` lists the C# projects with `"language": "csharp"`.
- How the rules read C# — `internal`, properties, records and bags of fields, static classes, extension members,
  constructor injection, Unity's serialized fields — is in each rule's docs (`shallowlint explain <rule>`).

## Go

shallowlint checks Go too, in the same report, with nothing to install: the binary reads Go with the standard
library's parser and type checker (`go/parser`, `go/types`).

- **A project is a Go module**, a folder with `go.mod`. A module of the model is a **package**: its folder, under a
  module for each folder above it up to the project's (`internal/store` sits in `internal/store/`, which also holds
  the packages below it). A whole package is one module because Go draws its privacy line there: an unexported name
  is visible to every file of the package.
- **Nothing is run and nothing is written.** No `go list`, no `go mod download`, not even `go env`: imports resolve
  from disk the way the go command would — the modules of the repository and of its `go.work`, the `replace` lines,
  the standard library (`GOROOT`), `vendor/`, then the module cache at the version `go.mod` requires. An import that
  is not on disk stays unresolved: its names are unknown, the rest of the package is still read, and
  `shallowlint model` lists it. Run `go mod download` yourself first for a fuller model; the rules look at the
  repository's own code and rarely need it.
- **One platform per package**: Linux, macOS or Windows, whichever keeps the most of its files under their build
  constraints. No rule judges the others — another platform's, a custom tag's, a `//go:build ignore` generator — but
  what they use counts as used. A cgo file is read with its C names unknown.
- **Tests**: `_test.go` files are read as `go test` builds them — the in-package ones with the package, the external
  `_test` package against that build — and marked as tests.
- **Left out**: `testdata/`, `vendor/`, folders starting with `_` or `.`, and generated files (a
  `// Code generated … DO NOT EDIT.` header or another generator's comment in the first lines, `*.pb.go`, the default
  list above, the config's `generated` globs, `linguist-generated`).
- **The mapping**: a struct is a class — a data shape when a field has a serialization tag (`json`, `yaml`, `db`, …) or every field is exported;
  an interface is an interface, abstract with its methods; any other named type or alias is a type. Methods belong
  to their receiver's type in whichever file they are. An embedded field is a field named after its type, and the
  first one is what the struct extends. A capitalized name is exported. Constants are read-only variables; `init`
  and type parameters are not items.
- **Speed**: about 0.7 s and 240 MB for this repository; 0.5 s to read the 540 Go files of typescript-go.
- How the rules read Go — structs a function builds, `error` types, why every cycle is an error — is in each rule's
  docs (`shallowlint explain <rule>`).

## Python

shallowlint checks Python too, with nothing more to install: its Python frontend is built in.

- **It reads the code, never runs it.** shallowlint parses every file with its own parser (Python 3.15 syntax, older
  code too), resolves imports the way Python's finder does, and infers types from annotations, constructor calls,
  return values and fields assigned through `self`. It needs no interpreter, no virtual environment and no installed
  packages: names from outside the repository are packages, and an attribute whose receiver's type the code does not
  state gives no reference. On 934 files of a real repository its references agree with pyright's go-to-definition at
  100% precision and 99.7% recall, and builds in 0.15 s.
- **Projects** are folders with a `pyproject.toml`, `setup.py`, `setup.cfg` or `Pipfile`; the `.py` files no project
  owns are one more project at the root (`*.py`), as scripts are. A module is a `.py` file, a package its folder, with
  or without `__init__.py`.
- **Imports** resolve from the script's own folder, the folder above its top package, the project's folder and its
  `src`, and the folders above the file — the places code is run from — then from the repository's other projects, as
  one it installs, when a single one has the module. Relative, star (honouring `__all__`) and
  `TYPE_CHECKING` imports are read; an import inside a function is lazy.
- `_name` is not exported and private (in a class and at module level), `__name` is mangled (`#private`), and a literal `__all__` names
  the exports. A dataclass, `NamedTuple`, `TypedDict`, `Enum` or pydantic model is a data shape, a `Protocol` an
  interface, and a `@property` an accessor.
- **Tests** are read and marked as tests: `test`, `tests` and `testing` folders, `test_*.py`, `*_test.py`,
  `conftest.py`, and any file that imports `pytest` or `unittest` (`unittest.mock` included).
- **Left out:** migrations,
  virtual environments, build output, notebooks, and generated files (`*_pb2.py`, Alembic versions, a `generated`
  folder, a header comment such as `# Code generated … DO NOT EDIT`, the config's `generated` globs,
  `linguist-generated`).
- How the rules read Python — subclasses inside, module-level `_name` kept to its package, `self` fields, lazy
  imports, `__init__.py` on the import path, `TYPE_CHECKING` — is in each rule's docs
  (`shallowlint explain <rule>`).

## For agents

Add this to your `CLAUDE.md`, or to the `AGENTS.md` that Codex and other agents read:

```markdown
- Run `npx shallowlint` to check the code's structure.
- Fix what it flags at the root, not with mechanical moves that hide it.
  - `module-cycle`, `tangle`: which layer should each module sit on? Which module should know about which?
  - `field-leak`, `shallow-module`: why do these fields and functions exist, and how are they used? Can they go
    behind a narrow interface? Fix the leaks of one type together, not one at a time.
  - `shared-mutable-state`, `layers`: which module should own this state? Which way should the dependency point?
  - `dead-export`: delete what nothing reaches, with its tests; if a framework starts it, list it as an entry.
  - `dead-member`: delete the methods nothing calls, with their tests; if a framework calls one by name, say so in the code.
  - `duplicate-code`: which module should own this code? Keep one copy there and call it from each place.
  - `cloned-module`: what do these modules have in common? Write it once and let each pass in what is its own.
  - `twin-constant`: which module owns this name? Import its constant everywhere; across languages, share one file or generate one side.
  - `scattered-env`: read the variable once, in one config module with one default, and pass the value on.
  - `dead-handler`: is this message still meant to happen? Dispatch it where it happens, or delete it with its handlers.
  - `write-only-state`: who was meant to read this? Use the value there, or delete the field with the code that writes it.
  - `unused-option`: does anyone need this choice? Delete the parameter and keep its default in the body.
  - `undeclared-dependency`: add the package to the package.json of the code that imports it, or stop importing it.
  - `unused-dependency`: was this list copied from another package? Take out what the code here does not need.
  - `stale-doc`: say what holds now, or delete it. Does the document need a list the code already gives?
  - `doc-size`: what does every reader need? Move the rest to documents of their own and point to them.
  - `orphan-doc`: who should read this, and from where do they come? Link it there, or delete it.
  - `long-function`: what does it decide that a module of its own could hide? Do not cut it into steps that share its variables.
```

`npx shallowlint agents-md` prints this block, and `npx shallowlint explain <rule>` prints a rule's page from
[docs/rules](https://github.com/veksa/shallowlint/tree/main/docs/rules).

### A gate for Claude Code and Codex

`npx shallowlint init --claude` adds two hooks to `.claude/settings.json`, and `init --codex` the same two to
`.codex/hooks.json`, keeping what is already there. Codex runs the hooks of a project only once you trust them: open the
project in it and type `/hooks`.

- `SessionStart` runs `shallowlint hook session-start`. It notes where the session begins: the files as they are at that
  moment, uncommitted and untracked ones included. A session that is resumed, or goes on after its context was
  compacted, keeps the start it had. The notes go under `.git/shallowlint/`. When an earlier session left findings
  here that no baseline lets in, the agent is told of them.
- `Stop` runs `shallowlint hook stop`. It compares the files with that start, the same way `--base` does, and blocks the
  agent from stopping while there are findings that are new or worse: errors and warnings alike. The agent reads the
  findings, what to ask about each rule that fired, and the older findings in the files it changed; those block nothing.
  A file that no longer parses blocks too: nothing in it is checked until it is mended.
  When the agent has moved into another worktree of the repository, that one is checked too.

Only a person moves the gate: the hook also blocks when the session changed the config, or let findings into the
baseline. `--shrink`, which only takes them out, is fine.

The same findings block once. After that the hook only reports, so a gate the agent cannot satisfy does not loop, and the
next session is told what is left. A stop costs one check, or nothing when no file changed. Problems in the hook itself
never fail the session: no git repository, a broken config, a check that cannot run.

### MCP

`shallowlint mcp` serves two tools over stdio. `shallowlint_check` takes `path`, `base` and `all` and returns the
same text report as the CLI. `shallowlint_explain` takes `rule`. For Claude Code and Codex:

```sh
claude mcp add shallowlint -- npx shallowlint mcp
codex mcp add shallowlint -- npx shallowlint mcp
```

## How it compares

TypeScript has the most tools to compare with, so the comparison is there.

| Tool | Sees | Does not see |
|---|---|---|
| dependency-cruiser | file and folder edges, cycles, rules you declare; a good baseline (new / same / stale, `shrink-only`) | symbols, fields, interface width; no SARIF |
| madge, skott | file cycles, orphans | everything else; no baseline |
| knip, fallow | unused files, exports and dependencies, with plugins for entry points; fast (oxc); fallow has a baseline and SARIF | boundaries, depth |
| Nx boundaries, Sheriff, eslint-plugin-boundaries | boundaries you declare; Sheriff treats `index.ts` as the public API | anything not declared; a deep import is either allowed or not |
| ESLint / oxlint `import/no-cycle`, Biome | file cycles at each import | the whole graph; the ESLint rule is a known performance trap |
| ts-arch, ArchUnitTS | architecture written as tests; cohesion and instability metrics | no baseline; slow |

No other TypeScript tool measures how wide an interface is against how it is used, flags field writes from outside
the owner, or finds parent–child tangles without a file cycle. None tells a cycle that breaks loading from a lazy one,
or picks the cheapest edge to cut. None ships a ratchet that tracks a metric, or a gate for agents.

### Cycles: accuracy

A synthetic monorepo has 8 planted cycles: 5 at load time, 3 through lazy imports. It also has 3 look-alikes that are
not cycles at run time: imports of types only, and imports TypeScript erases. Only shallowlint, dependency-cruiser (by
default), dpdm `-T` and fallow get all 11 cases right, at 2k and at 25k files. The rest:

- madge, dpdm, skott and oxlint by default count type imports as edges. They report the look-alikes, plus 68 (2k) or
  about 904 (25k) extra cycles in the clean part of the code.
- madge and skott with types off, oxlint, Biome and ESLint `import-x` skip only `import type`. They report a value
  import that TypeScript erases because its names are only used as types.
- knip and oxlint miss a cycle through `import()`. Biome and skott do not resolve a tsconfig path that points to a
  folder; Biome also misses `from '..'`. ESLint `import-x` timed out after 600 s at 25k files.

On 20 real repositories (about 45k files) shallowlint, dependency-cruiser and fallow find the same 8 cycles and
nothing else. Biome, ESLint and madge without types report 3 more, all through erased type imports. Tools that count
types report 20 to 25 more, all type-only. knip stops on repositories without a root `package.json`, and skott misses
a cycle through path aliases.

### Speed and memory

A cold `check --no-cache`, one run each on a shared machine, so read the order of magnitude:

| Repository | shallowlint | shallowlint on Node (TS 6) | fallow | oxlint | Biome | dependency-cruiser | madge | dpdm | skott | knip | ESLint |
|---|---|---|---|---|---|---|---|---|---|---|---|
| monorepo, 24.8k files, 7 projects | 7.1 s / 2.3 GB | 15.4 s / 3.1 GB | 4.4 s / 0.7 GB | 0.6 s / 0.5 GB | 7.2 s / 1.0 GB | 27.7 s / 1.5 GB | 20.3 s / 1.2 GB | 11.0 s / 2.3 GB | 42.4 s / 0.8 GB | 16.7 s / 0.9 GB | 27.9 s / 2.6 GB |
| full-stack monorepo, 4.3k files | 3.7 s / 1.8 GB | 14.9 s / 2.6 GB | 0.4 s / 0.3 GB | 0.4 s / 1.4 GB | 3.5 s / 1.9 GB | 38.2 s / 0.8 GB | 13.6 s / 1.7 GB | 5.2 s / 0.5 GB | 15.8 s / 0.6 GB | 10.5 s / 1.6 GB | 40.5 s / 4.0 GB |
| React Native app, 1.4k files, 3 platforms | 2.8 s / 1.1 GB | 10.0 s / 2.2 GB | 0.3 s / 0.2 GB | 0.1 s / 0.4 GB | 2.6 s / 0.5 GB | 3.4 s / 0.5 GB | 3.3 s / 0.5 GB | 1.3 s / 0.5 GB | 29.3 s / 1.1 GB | 94.3 s / 4.0 GB | 8.0 s / 1.2 GB |
| package monorepo, 570 files | 0.7 s / 0.4 GB | 3.1 s / 1.2 GB | 0.2 s / 0.1 GB | 0.2 s / 0.5 GB | 0.3 s / 0.3 GB | 11.5 s / 0.3 GB | 7.9 s / 0.2 GB | 5.0 s / 0.2 GB | 15.6 s / 0.3 GB | 0.8 s / 0.4 GB | 5.7 s / 2.2 GB |

shallowlint is faster than the JavaScript graph tools (dependency-cruiser, madge, skott, ESLint). It is slower than
the Rust tools (fallow, oxlint, Biome) and uses more memory than most, because it builds the full type checker: the
symbol-level rules and the split between load-time and lazy references need it. From the cache, an unchanged
repository costs a fraction of this.

## Limitations

- **TypeScript: it runs its own TypeScript 7 compiler**, not the `typescript` your project installs. TypeScript 7
  changed a few things. It no longer reads `baseUrl`, so shallowlint maps a lone `baseUrl` to a `"*"` path. It
  resolves `moduleResolution: node10` as `bundler`, and it warns about options it removed, such as `target: es3`.
- **TypeScript: memory follows the program size.** The checker holds every syntax tree of a project: about 2.3 GB for
  a 24.8k-file monorepo.
- **TypeScript packages resolve through `node_modules`.** Install dependencies before a check, in CI too.
  `shallowlint model` lists the imports that do not resolve.
- **The rules are judgments, not proofs.** Tune the thresholds or record findings in the baseline; rules cannot be
  turned off.
- **TypeScript, JavaScript, Go, Python and, with their frontends, Kotlin, Swift, Rust and C#.** Other JVM languages
  are not read: Java sources only help Kotlin resolve. Objective-C is not read: Swift that calls it sees no
  references there.
- **Go is read for one platform per package**, and the fields of a struct type declared inside a function are not
  items. An import that is not on disk stays unresolved.
- **Kotlin, Swift and Rust see only the repository.** References into libraries, Apple's frameworks, the standard
  library and crates.io are left out (a Kotlin classpath can be given). Kotlin needs Java 17+, Swift needs macOS, and
  Rust macros are not expanded (a macro body that reads as items is read as written).
- **C# is bound against .NET 10 and a stub of Unity.** Every target framework of a multi-targeted project is read
  against the .NET 10 reference set; Unity's API beyond the stub, NuGet and Unity packages are unresolved, so a call
  on their values gives no reference. Source generators do not run: what they would add is not in the model. Unity's
  reflection beyond the preset (`SendMessage("Name")`, `[SerializeReference]` types picked in the inspector, Addressables
  by name) is not seen: an entry there is a `rules.dead-export` setting.
- **Python follows the types the code states.** An attribute of an object whose type is not stated or inferred from
  an annotation, a constructor call, a return value or `self` gives no reference.

## Inspired by

- **John Ousterhout, [*A Philosophy of Software Design*](https://web.stanford.edu/~ouster/cgi-bin/book.php).** Deep
  modules, information hiding and the cost of complexity come from this book. shallowlint tries to check some of
  those ideas automatically.
- **[deterministic-machines/deslop-please](https://github.com/deterministic-machines/deslop-please)**, a linter for
  Rust built on the same ideas. The rule set and the report format follow it. shallowlint is a separate implementation
  for TypeScript, Kotlin, Swift, Rust, C#, Go and Python, and shares no code with it.

## License

[MIT](https://github.com/veksa/shallowlint/blob/main/LICENSE)
