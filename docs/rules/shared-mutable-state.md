# `shared-mutable-state`

A global that code changes while the program runs is shared by more than one module.

## What counts

- A global is a top-level variable or a static field or property: a Kotlin `object` or companion member, a Swift
  `static var`, a Python class attribute, a Rust `static`, a Go package `var`.
- It counts only when code changes it at runtime: a write or an in-place change (`push`, `add`, `[key] =`, a field of
  it set) inside a function. Setting it where it is declared, or at load time, is building it. A constant, a
  read-only binding nothing changes in place, and an enum member never count.
- It is reported when the code of two or more modules touches it, its own module included. Written from a module
  other than its own, it is an error; changed only by its own module and read by others, a warning.
- Tests, mocks and stories do not count: a test may reset what it likes.
- A static field is judged here, not by `field-leak`.
- There is no inline suppression. A global that has to stay, such as a flag a signal handler reads, goes in the
  baseline.

## Per language

- **TypeScript**: `export let` and module-level objects and arrays changed in place, `static` class fields.
  A `const` binding counts once something changes it in place. A method named like a change (`set`, `add`, `delete`) is
  one when it is the language's or the platform's own, as on a `Map`; on a class of a package or of the repository
  (`queue.add('job')` of a job queue) it is a call to its interface.
- **Kotlin**: top-level `var`, `object` and companion `var`, and `val` collections or atomics changed through a
  mutating call. `x++` and `x += 1` are writes. Calls into `kotlin.text`, like `Regex.replace`, change nothing.
- **Swift**: top-level `var` and `static var`, written or changed in place (`append`, `+=`).
- **Rust**: `static mut`, and a `static` that a `Mutex`, an `RwLock` or an atomic lets code change
  (`lock().push`, `store`, `fetch_add`). A lock makes the change safe, but the modules still depend on each other
  through it. `thread_local!` statics are not read: each thread has its own.
- **C#**: `static` fields and static auto-properties that are not `readonly` or `const`, written outside their
  initializer or changed in place. A `static readonly` collection changed through a mutating call counts too. A
  property only its own type sets (`IsOpen { get; private set; }`) is the operation this rule asks for: the value is
  private, and the others ask its type; one that hands out a collection still counts once something changes that.
- **Go**: package `var`s written, or changed through their fields or keys at any depth (`Current.Server.Port = 1`), or
  through a pointer: one a call gets (`json.Unmarshal(data, &settings)`) or a local variable writes through
  (`hit := &hits[i]; hit.visits++`). A pointer a function only returns (`return &plans[i]`) changes nothing, and
  neither does locking a `sync.Mutex`. `init` runs at load time: a table it fills is being built. A function literal
  inside it runs later, and counts.
- **Python**: module globals written (`global x` in a function, or `module.x = …` from outside), or changed in place,
  and class attributes set on the class. One that code sets only on instances (`out.done = True`) is each
  instance's own.

## Why

Whoever reads a global depends on whoever writes it, and nothing in any signature says so. The order of calls starts
to matter, tests leak into each other, and finding who changed a value means searching the whole codebase.

## The message

```text
error[shared-mutable-state]: hooks is global state changed at runtime and shared by 3 modules: 1 write
  --> src/state/index.ts:3:14
   = note: a mutates it at src/a/index.ts:4:3
   = note: read by src/b
   = help: keep hooks inside src/state and give it operations for the changes, or pass the state to the code that needs it
   = key: shared-mutable-state:src/state/index.ts#hooks
```

## How to fix

- Keep the value private to its module and give the module operations: `register(hook)`, `bump()`, `current()`.
  The changes then have one place.
- Better still, make it an object that the code which needs it receives as a parameter or through its constructor.
  Then every dependency is visible.
- A value that is only set once at startup can be passed in where it is needed, instead of being written into a
  global.
