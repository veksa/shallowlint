# `scattered-env`

An environment variable is read in several modules of one package, each with its own default.

One finding for each variable and package root, listing the places that read or set it.

## What counts

- **A read** of a variable with a literal key:
  - TypeScript and JavaScript: `process.env.KEY`, `process.env['KEY']`, `import.meta.env.KEY`;
  - Go: `os.Getenv("KEY")`, `os.LookupEnv("KEY")`;
  - Python: `os.environ["KEY"]`, `os.environ.get("KEY", default)`, `os.getenv("KEY", default)`;
  - Rust: `env::var("KEY")`, `env::var_os("KEY")`, with or without `std::`;
  - Kotlin: `System.getenv("KEY")`;
  - Swift: `ProcessInfo.processInfo.environment["KEY"]`;
  - C#: `Environment.GetEnvironmentVariable("KEY")`.
- **The default** is read where the variable is: after `??` or `||` (TypeScript), `?:` (Kotlin), `??` (Swift and C#), the
  second argument of `.get` or `getenv` (Python), `.unwrap_or(…)` or `.unwrap_or_else(…)` (Rust). A comparison right
  after the read (`=== 'production'`, `== "prod"`) is shown in the notes.
- **Different defaults**: two modules or more fall back to different literals (one `'local'`, another `'dev'`). The
  program then means two things by an unset variable, a bug waiting for the one environment where it is not set.
  Reported from 2 modules, with the defaults in the message.
- **Scattered reads**: the reads agree, or give no default, and 3 modules or more read the variable (`minModules`).
  Each is one more place to change when the variable is renamed, and one more place to forget a default.
- **One package root**: modules are grouped by the nearest folder with a `package.json` (the repository otherwise), as
  `duplicate-code` groups them, and by language.
- **A module that sets the variable** (`process.env.KEY = …`, `os.Setenv`, `env::set_var`, `Environment.SetEnvironmentVariable`, `os.environ[…] = …`,
  `os.environ.setdefault`) owns it: the finding points there, and it is not counted as one of the readers.
- **Left out**: tests and test support; scripts, tools and build configs (`scripts/`, `.scripts/`, `tools/`, `build/`,
  `webpack/`, `*.config.*`); reads of a mode (`NODE_ENV`, `DEV`, `PROD`, `MODE`, `SSR`, `CI`, `DEBUG`) with no default,
  which code checks everywhere on purpose; variables the operating system sets for every program (`PATH`, `HOME`,
  `TMPDIR`, `LOCALAPPDATA`, `XDG_*`, …).

## Per language

The scan reads the source files with the lexer `duplicate-code` uses, so it works for every language with or without
its frontend. A key or a default built at run time (`process.env[name]`, `os.Getenv(prefix + "_URL")`) is not read. Go
has no default operator: its defaults sit in an `if` after the read and are not compared, only `==` and `!=`
comparisons are shown. A Kotlin or Swift read through a wrapper of the project's own is a call like any other and is
not seen.

## Why

Configuration read in many places has no owner. Each module picks its own default, and they drift: the web app
thinks an unset stage is `local`, a background job thinks it is `dev`. A rename reaches some reads and not others.

## The message

```text
warning[scattered-env]: API_URL is read in 2 modules of the package with different defaults: "http://localhost:8080", "http://localhost:9000"
  --> src/api.ts:2:31
   = note: src/upload.ts:2:19 reads it, falling back to "http://localhost:9000"
   = help: read it once, in one config module that gives it one default, and pass the value on
   = key: scattered-env:.#API_URL
```

```text
warning[scattered-env]: APP_REGION is read in 3 modules of the package
  --> src/api.ts:4:31
   = note: src/report.ts:2:18 compares it with "us"
   = note: src/upload.ts:5:37 reads it, falling back to "eu"
   = help: read it once, in one config module, and pass the value on; renaming it then is one change
   = key: scattered-env:.#APP_REGION
```

The key is the package root and the variable; the metric is the number of modules.

## How to fix

- Read the variable once, in a config module, with its one default and its type (`'prod' | 'dev' | 'local'`), and
  import that value where it is needed.
- When two defaults are both meant (a server and a worker that run in different places), give them two variables.
