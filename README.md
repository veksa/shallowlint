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
| `module-cycle` | Modules that import each other in a circle. Type-only imports do not count. |
| `tangle` | Items in a parent module and a child module that know each other, even with no import cycle. |
| `field-leak` | A class or object field read or written outside the module that owns it. |
| `shallow-module` | A caller that has to know most of a module's exports, so the interface is wider than how it is used. |

```text
error[field-leak]: `Queue.items` is known outside `Queue`: 4 places in 2 modules
  --> src/queue/ring.ts:7:3
  = note: src/sched/policy.ts:12:5  admit
  = note: src/sched/policy.ts:20:9  next
  = note: src/sched/report.ts:4:10  backlog
  = note: src/sched/report.ts:9:3   drained
```

## Built for real TypeScript projects

- **Monorepos.** It finds every `tsconfig.json` and checks each package separately: the server, the web app and the
  mobile app in one repository are separate projects.
- **Node and NestJS servers, React and React Native clients.** It reads the code through the TypeScript compiler
  API, so path aliases, `index.ts` barrels, `.tsx` and platform files (`.ios.ts`, `.android.ts`, `.native.ts`) resolve
  the same way they do in your build.
- **Generated code is skipped.** `*.d.ts` files, files marked `@generated` or `DO NOT EDIT`, and the folders you list
  are not read.
- **Adopt it gradually.** Write today's findings to an allowlist and fail CI only on new ones.
- **CI output.** Exit codes, rustc-style messages and SARIF for code scanning.

## Usage

```bash
npx shallowlint                                  # every TypeScript project under the current directory
npx shallowlint --update-allow .shallowlint.allow  # write today's findings to the allowlist
npx shallowlint --allow .shallowlint.allow         # report only what is not on the allowlist
```

## For agents

Add this to your `AGENTS.md` or `CLAUDE.md`:

```markdown
- Run `npx shallowlint` to check the code's structure.
- Fix what it flags at the root, not with mechanical moves that hide it.
  - `module-cycle`, `tangle`: which layer should each module sit on? Which module should know about which?
  - `field-leak`, `shallow-module`: why do these fields and functions exist, and how are they used? Can they go
    behind a narrow interface? Fix the leaks of one type together, not one at a time.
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
