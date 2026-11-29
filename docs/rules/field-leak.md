# `field-leak`

A module's state is changed, or an object's internals are read, from other modules.

## What counts

- **Writes**: assigning a field (`queue.items = []`), changing it in place (`queue.items.push(1)`, `x.count++`,
  `delete x.key`) from outside the module that declares it. Always reported.
  - A data shape (an interface or type without methods, or a class without methods, private members or constructor
    logic beyond `super(...)` and `this.x = value`, such as an error class) belongs to its folder: writes from files in the same folder are fine, so a reducer next to its state type
    is not a leak.
  - A call like `store.delete(key)` to a method the repository itself declares is a use of the store's interface, not a
    mutation of `store`.
  - Filling in an interface, a type or a data shape through a variable the function itself declares
    (`const idea = {} as Idea; idea.trending = true`, a loop variable over its own array) is building the value. A
    write through a parameter or a field (`state.count = 0`, `host.ports.push = push`) still counts — except the draft
    of an immer recipe: the first parameter of a function passed to `produce`, `createReducer` or a reducer builder's
    `case`/`addCase`, or of a method under `reducers` in `createSlice`. Writing into it builds the next state.
- **Reads**: reading a public field of a class with behaviour (methods, private state or constructor logic) in at least
  `minPlaces` places (default 2) across at least `minModules` modules (default 2). Turn off with
  `rules.field-leak.reads: false`.
- Not counted:
  - `protected` members.
  - References inside decorators.
  - Tests, mocks, stories, e2e and evals: `__tests__`, `__mocks__`, `__fixtures__`, `__e2e__`, `__testing__`,
    `__evals__`, `test`, `tests`, `e2e` folders and `.test`, `.spec`, `.db-test`, `.e2e`, `.e2e-spec`, `.eval`,
    `.stories`, `.testing` files.
  - Classes decorated as entities, DTOs or GraphQL types.
  - Reads of interfaces and other data shapes.
  - Reads through a fully abstract class (only abstract members — the NestJS interface-token idiom), like reads of an
    interface.
  - Reads of the fields of a class that extends `…Error` or `…Exception` (`error.status`, `error.code`): they are
    what the error is thrown to tell. Writes to them still count.
  - Reads of a field whose name ends in `$` (`cache.connect$`): an observable stream made to be subscribed to.

## Kotlin

- `internal` counts as public: it is visible to the whole Gradle module, as `public` is to the repository.
- A data shape is also a `data` or `value` class, an enum, and a class annotated `@Entity`, `@Table`, `@Embeddable`,
  `@MappedSuperclass`, `@Serializable`, `@ConfigurationProperties` or `@JvmRecord`; a sealed class or an interface
  is read like a TypeScript interface.
- A nested class is judged by itself: `Engine.Gauge.level` belongs to `Gauge`, not to `Engine`.
- An `init` block is constructor logic. Companion object members are static members of the class.
- A `val` is read like a `readonly` field: reading it from outside counts as a read like any field's.

## Swift

- `internal` (the default) and `package` count as public; `private` and `fileprivate` do not.
- A struct is a data shape unless it has methods, and an enum is one always: filling in a struct held in a local
  variable is building the value. A class or an actor is one when it conforms to `Codable`, `Encodable` or
  `Decodable`; a protocol is read like a TypeScript interface.
- A stored property is a field; a computed property, or one with `willSet`/`didSet`, is an accessor. A nested type is
  judged by itself, as in Kotlin.
- **Observed state is made to be read.** Reads of the stored properties of an `@Observable` class, and of `@Published`
  properties, do not count: views read them by design. Writes to them still count, a view's too.
- A SwiftUI binding (`$model.isOn` handed to a `Toggle`) counts as a read: the binding is the channel the observed
  object offers, and the control writes through it, not the view's code.

## Rust

- `pub(crate)`, `pub(super)` and `pub(in …)` count as public, as Kotlin's `internal` does; a field without `pub` is
  private.
- A struct or a union is a data shape when no `impl` gives it a method that takes `self`, or when it derives what makes
  it a value — `Copy`, `PartialEq`, `Eq`, `Hash`, `PartialOrd`, `Ord`, `Serialize` or `Deserialize`: it is compared,
  hashed, copied or sent by its fields, which are what it is. An enum is always one; a trait is read like a TypeScript
  interface.
- Methods attach to their type from every `impl`, in any file of the crate.
- Filling in a value the function holds is building it: a local it owns, or a value kept in a field of `self`
  (`self.size.width = …` changes the type's own state, not the size's).
- Code under `#[cfg(test)]`, integration tests, benches, examples and build scripts are left out.

## Go

- A module is a package: the files of one folder. A data shape — a struct with a serialization tag on a field
  (`json:"id"`) — belongs to its package's folder, the package and the packages below it.
- A capitalized field is public; the field of an embedded struct is the embedded type's.
- Building a value is local: writing the fields of a variable the function declares, or of a parameter or receiver
  passed by value (a copy), down through struct fields and arrays but not through a pointer, slice or map. Writing
  through a pointer parameter still counts.
- The fields of a struct type declared inside a function are not items.

## Python

- A field is an attribute assigned through `self` in a method (`self.speed = 0`) or annotated in the class body; a
  `@property` is an accessor. `_name` is private and `__name` is `#private`, so a class that has either has behaviour.
  Python has no `protected`: a subclass in another module that reads or writes an inherited public field counts.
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
error[field-leak]: RunQueue.items is changed and read outside src/queue/ring: 3 places in 2 modules
  --> src/queue/ring.ts:2:3
   = note: show reads it at src/report.ts:4:16
   = note: drain writes it at src/sched/policy.ts:5:9
   = note: still kept inside: #size, limit
   = help: give src/queue/ring an operation that makes the change, and keep items inside
   = key: field-leak:src/queue/ring.ts#RunQueue.items
```

## How to fix

- Add a method that does the change (`queue.clear()`) and make the field private.
- For reads, ask the object for what the caller needs (`queue.isEmpty()`) instead of handing out the field.
