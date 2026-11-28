# shallowlint

An architecture linter for TypeScript. It finds code whose structure makes it hard to read and change: shallow
modules, leaky fields, import cycles and tangles.

It checks the shape of the code, not its style. ESLint and the type checker tell you if a line is wrong. shallowlint
tells you when the modules around that line are badly cut.

> **Status:** early development. Nothing is published yet, and the rules and output below may change.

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
| [`module-cycle`](docs/rules/module-cycle.md) | Modules that import each other in a circle. Type-only imports do not count; a circle closed only by lazy imports is a warning. |
| [`tangle`](docs/rules/tangle.md) | Items in a parent module and a child module that use each other, even with no import cycle. |
| [`field-leak`](docs/rules/field-leak.md) | A field written outside the module that owns it, or an object's field read across several modules. |
| [`shallow-module`](docs/rules/shallow-module.md) | A caller that uses more of a module's exports than it can keep in mind, while the module hides less than that. |

```text
error[field-leak]: RunQueue.items is changed and read outside src/queue/ring: 3 places in 2 modules
  --> src/queue/ring.ts:2:3
   = note: show reads it at src/report.ts:4:16
   = note: drain reads it at src/sched/policy.ts:4:23
   = note: drain writes it at src/sched/policy.ts:5:9
   = note: still kept inside: #size, limit
   = help: give src/queue/ring an operation that makes the change, and keep items inside
   = key: field-leak:src/queue/ring.ts#RunQueue.items
```

## Built for real TypeScript projects

- **Monorepos.** It finds every `tsconfig.json` and checks each package separately: the server, the web app and the
  mobile app in one repository are separate projects.
- **Node and NestJS servers, React and React Native clients.** It reads the code through the TypeScript compiler
  API, so path aliases, `index.ts` barrels, `.tsx` and platform files (`.ios.ts`, `.android.ts`, `.native.ts`) resolve
  the same way they do in your build.
- **Generated code is skipped.** `*.d.ts` files, files marked `@generated` or `DO NOT EDIT`, and the folders you list
  are not read.
- **Adopt it gradually.** Record today's findings in a baseline and fail CI only on new or worse ones.
- **CI output.** Exit codes, rustc-style messages and SARIF for code scanning.

## Usage

```bash
npx shallowlint                  # check every TypeScript project under the current directory
npx shallowlint path/to/repo     # check another folder
npx shallowlint --json           # findings as JSON (also --format sarif | github)
npx shallowlint model            # print the modules, items and imports shallowlint sees
```

Exit codes: `0` clean, warnings only or nothing new; `1` new or worse errors; `2` usage, config or git error. The
last build is kept in `node_modules/.cache/shallowlint`: the next run asks the compiler only about the files an edit
can reach, so an unchanged repository costs seconds; `--no-cache` skips the cache.

### Adopting it in a codebase that already has findings

```bash
npx shallowlint --update-baseline   # record today's findings in .shallowlint-baseline.json; commit it
npx shallowlint                     # fails only on a finding that is new or worse than recorded
npx shallowlint --shrink            # drop keys that no longer fire and lower improved metrics; never adds any
npx shallowlint --base origin/main  # compare with a git revision instead: did this branch make it worse?
```

Each finding has a key without line numbers (`field-leak:src/queue/ring.ts#RunQueue.items`) and a metric (places,
modules, exports): moving code around keeps the key, and adding one more place that reaches into the field makes it
worse. With a baseline the text output lists only the new and worse findings (`--all` lists every one) and the keys
that no longer fire. `--base` checks the revision out into a temporary git worktree under `.git/shallowlint/`, links
the current `node_modules` into it and caches its findings by commit.

In CI: `--format github` annotates the lines of a pull request, `--format sarif` is for code scanning (each result
carries `baselineState` and the key as a fingerprint).

The repository is also a GitHub Action. It builds shallowlint from its own source and checks the folder in `path`:

```yaml
jobs:
  shallowlint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0 # so the base commit is there
      - run: npm ci # the checker resolves imports through node_modules
      - uses: veksa/shallowlint@main
        with:
          base: ${{ github.event.pull_request.base.sha }} # leave out to use the baseline file
```

Its inputs are `path` (default `.`), `base`, `format` (default `github`), `output` (a file for the report, e.g.
SARIF to upload) and `node-version` (default `24`; it sets Node.js for the rest of the job too).

Configuration lives in `shallowlint.config.json` at the root, or under a `"shallowlint"` key in `package.json`. Every
key is optional. Rules can be tuned but not turned off.

```json
{
  "heldInMind": 7,
  "exclude": ["test/fixtures/"],
  "generated": ["src/api/client/**"],
  "rules": {
    "field-leak": { "reads": true, "minPlaces": 2, "minModules": 2 },
    "tangle": { "minItems": 2 },
    "shallow-module": { "types": false }
  }
}
```

Globs: `**` crosses folders, a trailing `/` means everything inside, and a pattern without `/` matches at any depth.

## For agents

Add this to your `AGENTS.md` or `CLAUDE.md`:

```markdown
- Run `npx shallowlint` to check the code's structure.
- Fix what it flags at the root, not with mechanical moves that hide it.
  - `module-cycle`, `tangle`: which layer should each module sit on? Which module should know about which?
  - `field-leak`, `shallow-module`: why do these fields and functions exist, and how are they used? Can they go
    behind a narrow interface? Fix the leaks of one type together, not one at a time.
```

`npx shallowlint agents-md` prints this block, and `npx shallowlint explain <rule>` prints a rule's page from
[docs/rules](docs/rules).

### A gate for Claude Code

`npx shallowlint init --claude` adds two hooks to `.claude/settings.json`, keeping what is already there:

- `SessionStart` runs `shallowlint hook session-start`. It records where the session began: a snapshot of the working
  tree, including uncommitted changes, and a hash of the config and the baseline. The record goes under
  `.git/shallowlint/sessions/`.
- `Stop` runs `shallowlint hook stop`. It checks the tree against that snapshot, the same way `--base` does. It
  blocks the agent from stopping while there are findings that are new or worse since the session began. It also
  blocks when the session changed the config or the baseline, because only a person moves the gate.

The same set of findings blocks once. After that the hook only reports, so a gate the agent cannot satisfy does not
loop. Problems in the hook itself never fail the session: no git repository, a broken config, a check that cannot run.

### MCP

`shallowlint mcp` serves two tools over stdio. `shallowlint_check` takes `path`, `base` and `all` and returns the
same text report as the CLI. `shallowlint_explain` takes `rule`. For Claude Code:

```sh
claude mcp add shallowlint -- npx shallowlint mcp
```

## Inspired by

- **John Ousterhout, [*A Philosophy of Software Design*](https://web.stanford.edu/~ouster/cgi-bin/book.php).** Deep
  modules, information hiding and the cost of complexity come from this book. shallowlint tries to check some of
  those ideas automatically.
- **[deterministic-machines/deslop-please](https://github.com/deterministic-machines/deslop-please)**, a linter for
  Rust built on the same ideas. The rule set and the report format follow it. shallowlint is a separate implementation
  for TypeScript and shares no code with it.

## License

[MIT](LICENSE)
