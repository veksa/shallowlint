# `field-leak`

A module's state is changed, or an object's internals are read, from other modules.

One finding for each type and each module that reaches into it, listing the fields that module changes or reads:
fixing it is one change in one place — an operation on the type that the module calls instead.

## What counts

- **Writes**: assigning a field (`queue.items = []`), changing it in place (`queue.items.push(1)`, `x.count++`,
  `delete x.key`) from outside the module that declares it. Always reported.
  - A data shape (an interface or type without methods, or a class without methods, private members or constructor
    logic beyond `super(...)` and `this.x = value`, such as an error class) belongs to its folder: writes from files
    in the same folder are fine, so a reducer next to its state type is not a leak.
  - A call like `store.delete(key)` to a method the repository itself declares, or in TypeScript a package does, is a use
    of the store's interface, not a mutation of `store`.
  - Filling in an interface, a type or a data shape through a variable the function itself declares
    (`const idea = {} as Idea; idea.trending = true`, a loop variable over its own array) is building the value. A
    write through a parameter or a field (`state.count = 0`, `host.ports.push = push`) still counts — except the draft
    of an immer recipe: the first parameter of a function passed to `produce`, `createReducer` or a reducer builder's
    `case`/`addCase`, or of a method under `reducers` in `createSlice`. Writing into it builds the next state.
- **Reads**: reading a public field of a class with behaviour (methods, private state or constructor logic) in at least
  `minPlaces` places (default 2) across at least `minModules` modules (default 2), counted over all the modules that
  read it; each of them then gets its own finding, with a note naming the others. Turn off with
  `rules.field-leak.reads: false`. A getter is an accessor, not a field: reading it never counts, and neither does
  reading a field that can never be reassigned — a TypeScript `readonly`, a Kotlin `val`, a Swift `let`, a frozen
  Python field — since it reads like a getter. Rust and Go have no such keyword, so there a field nothing in the code
  assigns or mutates after the struct literal that built it reads the same way (a Rust `pub` field is handed out on
  purpose and never counts either). Writes still count.
- **Private names** used from another package: a module-level name the language marks private by convention (Python's
  `_name`) used outside the package that declares it — its folder and the folders below it. Languages whose compiler
  enforces privacy never reach this.
- Not counted:
  - `protected` members.
  - References inside decorators.
  - Tests, mocks, stories, e2e and evals: `__tests__`, `__mocks__`, `__fixtures__`, `__e2e__`, `__testing__`,
    `__evals__`, `test`, `tests`, `e2e`, `jest` folders and `.test`, `.spec`, `.db-test`, `.e2e`, `.e2e-spec`, `.eval`,
    `.stories`, `.testing` files. An `.eval` file that code other than tests imports (a runner a script starts) is that
    code's, and a file an entry glob names is an entry: neither is a test.
  - Classes decorated as entities, DTOs or GraphQL types.
  - Reads of interfaces and other data shapes.
  - Reads through a fully abstract class (only abstract members — the NestJS interface-token idiom), like reads of an
    interface.
  - Reads of the fields of a class that extends `…Error` or `…Exception`, directly or through classes of the
    repository (`error.status`, `error.code`): they are what the error is thrown to tell. Writes to them still count.
  - Reads of a field whose name ends in `$` (`cache.connect$`): an observable stream made to be subscribed to.
  - Writes to a value the function owns outright — one it built itself or holds by value (Go's composite literals
    and struct copies, Rust's by-value bindings and parameters): setting its fields builds it, whatever its type.
  - Writes inside an Expo `Prop(...)` closure (Swift and Kotlin): the declaration that wires a view prop sets the view
    from the prop.

## Kotlin

- `internal` counts as public: it is visible to the whole Gradle module, as `public` is to the repository.
- A data shape is also a `data` or `value` class, an enum, and a class annotated `@Entity`, `@Table`, `@Embeddable`,
  `@MappedSuperclass`, `@Serializable`, `@ConfigurationProperties` or `@JvmRecord`; a sealed class or an interface
  is read like a TypeScript interface.
- A nested class is judged by itself: `Engine.Gauge.level` belongs to `Gauge`, not to `Engine`.
- An `init` block is constructor logic. Companion object members are static members of the class.
- **A `val` is read-only**: reading it from outside is not a leak, whatever the class — nothing can change it behind
  the owner's back. Reading a `var` still counts, and so does every write.
- An entity (`@Entity` and the other JPA annotations) is a data shape, so it belongs to its folder: a write from
  another module still counts. Give the entity, or a service next to it, the operation that makes the change.
- A write inside an Expo `Prop("name") { view: V, value: T -> view.x = value }` closure does not count.

## Swift

- `internal` (the default) and `package` count as public; `private` and `fileprivate` do not.
- A struct is a data shape unless it has methods, and an enum is one always: filling in a struct held in a local
  variable is building the value. A class or an actor is one when it conforms to `Codable`, `Encodable` or
  `Decodable`; a protocol is read like a TypeScript interface.
- A stored property is a field; a computed property, or one with `willSet`/`didSet`, is an accessor. A nested type is
  judged by itself, as in Kotlin.
- **Observed state is made to be read.** Reads of the stored properties of an `@Observable` class, and of `@Published`
  properties, do not count: views read them by design. Writes to them still count, a view's too: give the model an
  intent method (`model.select(item)`) and let the view call it.
- **A `let` is read-only**: reading a `let` stored property from outside is not a leak, whatever the type — it can
  never change behind the owner's back, as Kotlin's `val`. Reading a `var` still counts, a `private(set) var` too:
  only its owner writes it, but it changes. Every write counts.
- A closure property that another module assigns (`player.onFinish = { … }`) is a write like any other: pass the
  callback in the initializer or as a `let`, or hand out an `AsyncStream` of the events instead.
- A write inside an Expo `Prop("name") { (view: V, value: T) in view.x = value }` closure does not count.
- A SwiftUI binding (`$model.isOn` handed to a `Toggle`) counts as a read: the binding is the channel the observed
  object offers, and the control writes through it, not the view's code.

## Rust

- `pub(crate)`, `pub(super)` and `pub(in …)` count as public, as Kotlin's `internal` does; a field without `pub` is
  private.
- **Reading a `pub` field is the type's API.** A field is private unless marked, so a `pub` one is handed out on
  purpose, like a Kotlin `val` getter: its reads do not count. Reads of a `pub(crate)`, `pub(super)` or `pub(in …)`
  field still count — they open it only to the code around it — and so does every write that is not to a value the
  function owns.
- **A field nothing writes reads like a `val`.** Rust has no readonly field, so the code says it: when no code
  assigns or mutates a field after the struct literal that built it (a device handle shared as `Arc<Gpu>`), its reads
  do not count, `pub(crate)` or not. One write anywhere, in its own `impl` too, and its reads count again.
- A struct or a union is a data shape when every field is `pub` (it is exposed as a record of its fields, whatever
  methods it has), when no inherent `impl` gives it a method that takes `self`, or when it derives `Copy`: it is copied
  by its fields, which are what it is. Deriving `PartialEq`, `Eq`, `Hash`, `Ord`, `Serialize` or `Deserialize` says
  nothing of the kind — a type with behaviour derives them too. An enum is always one; a trait is read like a
  TypeScript interface. As every data shape, a record belongs to its folder: writes from the modules of the same folder
  do not count, writes from further away do.
- Methods attach to their type from every `impl`, in any file of the crate.
- Filling in a value the function holds is building it: a local it owns, or a value kept in a field of `self`
  (`self.size.width = …` changes the type's own state, not the size's).
- **A value the function owns is its own**, for any type: a `let` bound from a struct literal, a call or a clone
  (`let mut copy = dial.clone(); copy.level = 3`), and a parameter taken by value (`mut fresh: Dial`). Writing its
  fields changes no one else's state. A write through `&mut` still counts, from another crate too.
- Code under `#[cfg(test)]`, the crate's `tests/`, benches, examples and build scripts are tests: their accesses do
  not count. A module named `tests` inside `src/` (`src/tests/mod.rs` without `#[cfg(test)]`) is the crate's own
  code and counts.

## C#

- `internal` counts as public, as Kotlin's `internal` does, and so does `private protected`; a `protected` or
  `protected internal` member is the API of a class for its subclasses and is not reported.
- **Properties.** An auto-property others may set (`{ get; set; }`, `{ get; init; }` counts as read-only) and a static
  one that hands out a collection (`static List<string> Names { get; }`) are fields; a property with code, one others
  can only read, a static one too, and an input only set from outside (`{ private get; set; }`) are accessors, whose
  reads are the type's API.
- **A property or field nothing writes reads like a `readonly` one**: when no code assigns or mutates it after the
  object initializer that built it, its reads do not count. One write anywhere, in its own type too, and they count
  again.
- A data shape: a record, an enum, a struct or class of open fields and auto-properties only (a parameter object), a
  plain class marked `[Serializable]` or `[DataContract]`, and a static class of constants. As every data shape, it
  belongs to its folder.
- **Building a value is local**: writing the members of a value the function creates (`new T { … }`, `new T()` then
  member by member, `AddComponent<T>()`), of a local it owns, or the left side of a deconstruction.
- A partial type's parts are one module, wherever they lie. Test assemblies and test projects are tests.

## Go

- A module is a package: the files of one folder. A data shape — a struct with a serialization tag on a field
  (`json:"id"`), or one that exports every field (a field is private to its package unless capitalized, so a struct
  exporting them all is a record handed out on purpose, as an all-`pub` Rust struct is), methods or not — belongs to
  its package's folder, the package and the packages below it.
- A capitalized field is public; the field of an embedded struct is the embedded type's.
- **A copy is the function's own**, for any struct: a variable that holds the struct itself, whoever it came from
  (`limits := engine.Defaults()`, `copied := *base`), a parameter, a named result or a receiver passed by value.
  Writing its fields, down through struct fields and arrays but not through a pointer, slice or map, builds a value.
  Writing through a pointer parameter still counts.
- **So is a struct the function builds behind a pointer**: a local whose every assignment is the address of a
  composite literal (`&engine.Options{}`) or `new(T)`. A pointer it got from elsewhere (`current := engine.Current()`)
  is not built, and writing through it counts.
- **An address is a change where someone writes through it.** `&gauge.Level` changes the field when it is an argument
  of a call (`json.Unmarshal(data, &gauge.Level)`), an untyped target (`map[string]any{"level.json": &gauge.Level}`,
  `[]any{…}`), or held in a local variable the function writes through (`level := &gauge.Level; *level = 0`). Returned,
  kept in a field, put in a record as an optional value (`View{Level: &gauge.Level}`) or compared, it is a read.
- A type that implements `error` is read like an error class: reading its fields (`err.RPM`) is what the error is
  returned to tell. Writes still count.
- **A field nothing writes reads like a `val`**, as in Rust: when no code assigns or mutates it after the composite
  literal that built it, its reads do not count. One write anywhere, in its own methods too, and they count again.
- The fields of a struct type declared inside a function are not items.

## Python

- A field is an attribute assigned through `self` in a method (`self.speed = 0`) or annotated in the class body; a
  `@property` is an accessor. `_name` is private and `__name` is `#private`, so a class that has either has behaviour.
- **A subclass is inside**: a subclass in another module that reads or writes a field its base class declares uses its
  own state, as Kotlin's `protected` allows.
- **A module-level `_name` is the package's own.** Using it from a module of the same package — its folder and the
  folders below — is fine; using it from another package is a finding (`_registry of demo/engine is used by
  report/summary, outside demo`): give the package a public name for what the other one needs.
- A data shape is also a `@dataclass` (and attrs' `@define`, `@frozen`, `@attr.s`), a `NamedTuple`, a `TypedDict`, an
  `Enum`, a pydantic `BaseModel` or `BaseSettings`, a msgspec `Struct` and an SQLAlchemy or SQLModel table; a `Protocol`
  is read like a TypeScript interface, and an `ABC` whose methods are all `@abstractmethod` like a fully abstract class.
- A check in `__init__` beyond assigning fields and calling `super().__init__` is constructor logic. A nested class is
  judged by itself, as in Kotlin.
- A subclass that assigns `self.x` where a base class declares `x` writes the base's field; it declares no field of its
  own.
- A write is seen when the receiver's class is known: from an annotation, a constructor call, a return type or
  `self`. An attribute of an object whose type the code does not state gives no reference.

## Why

A field that others write is a field the owner can no longer reason about: any invariant it keeps can be broken from
anywhere. A field that many modules read has become part of the interface without being designed as one, and changing
it means changing them all.

## The message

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

When the module reaches several fields of the type, the message counts them (`2 fields of Engine are changed by
control, outside engine: 2 places`) and a note lists them; each place names the field. The key is the type and the
module, so it survives adding or removing a field from the list; the metric is the number of places.

## How to fix

- Add a method that does the change (`queue.clear()`) and make the field private.
- For reads, ask the object for what the caller needs (`queue.isEmpty()`) instead of handing out the field.
