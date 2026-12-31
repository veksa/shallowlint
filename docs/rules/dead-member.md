# `dead-member`

A method or accessor of a live class that no code calls but tests.

A warning per class, at its first dead member, listing all of them: `2 members of Store are never called: compact,
dump`, or `Backlog.peek is called only by tests`. `dead-export` reports whole top-level items that nothing reaches;
this rule looks inside the classes that stay alive.

## What counts

- **Languages**: TypeScript and JavaScript, Kotlin, C# and Go. Their compilers resolve a call on a value to the member it
  goes to. Swift, Rust and Python calls on a value are matched by name in the model, so a member the frontend could not
  place would read as dead: their members are not read.
- **Members**: methods and getters and setters of a class (a Kotlin `class` or `object`, a Go struct or other named
  type). Fields are not: `field-leak` and `shallow-module` look at them. A Kotlin property, computed or not, is not
  reported unless it is `private`: a JSON mapper reads every public property of what it writes. The same goes for a
  C# property: serializers, the inspector and data bindings read it.
- **The class is alive**: the rule reports members only of a class `dead-export` keeps. A dead class is one
  `dead-export` finding, not one per member.
- **Calls**: any reference to the member from code other than tests: a call, a read of a getter, a method passed by
  name (`items.map(this.format)`), a callable reference (`::format`). A TypeScript call through a union
  (`storage.load()` on a `FileStorage | MemoryStorage`) calls the member of each of its types. A member only tests
  call is reported as called only by tests: the test goes with the code it tests.
- **Platform variants**: the same member of the same class in another platform file (`player.ts` and
  `player.native.ts`), source set or build variant (`src/debug` and `src/release`) keeps it alive, and a test that calls
  one tests them all.

## What is left alone

A member is not reported when something other than a direct call may reach it:

- **It overrides or implements** a member of a type its class extends, implements or conforms to — inside the repository
  or outside it (`render` of a React component, a Kotlin `override`, a Go method an interface in the repository has,
  named or written in place, or one in a package it imports or the standard library, inside its functions too). A
  generic Go type or interface is matched for any value of its type parameters, a constraint (`interface{ comparable;
  Key() string }`) by the methods it has, and a method may be called through a type that embeds its own. A Go interface
  is known only when its package is on disk: with no module cache (`go mod download` not run), any exported method may be
  called through one, in the packages that import a missing package or are connected with such by imports. The same in
  TypeScript for a class over one from a package that is not installed, or has no types. A C# member that names its
  interface (`event Action IDoor.Opened`) can be called through the interface alone, so it is left alone also when the
  interface comes from a package. A C# method with a parameter of a type nothing resolves (a package's, Unity's `Rect`)
  meets the interface's method of the same name and number of parameters.
- **TypeScript checks types by shape**: a class whose instance goes where another type is expected — an argument, an
  initializer, a returned value, a property or an array element, an assigned value, an `as` — meets that type without
  naming it, and the members the type has are called through it. So does one inside what goes there (a list, a map, a
  promise, an object, a function that returns it), and one given to a type parameter, which has what its constraint
  has. A constructor handed where `Type<T>` is expected meets what it builds; one handed where it builds an untyped
  value (a dependency container's `useClass`) may have any member called. One a container lists under its own name
  (`providers: [Store]`) may not: the code that asks for it names it.
- **It is abstract**, or **carries an annotation or a decorator**: a framework finds it by itself.
- **A language or a framework calls it by its name**: Kotlin operators and conventions (`invoke`, `getValue`,
  `iterator`, `compareTo`, `close`, `toString`), JavaScript `toJSON`, `valueOf` and `then`, React's static
  `getDerivedStateFromError` and `getDerivedStateFromProps`, Nest lifecycle hooks (`onModuleInit`, …), Go `String`,
  `Error`, `Format`, `Unwrap`, `Is`, `As` and, in a program that serves `net/rpc`, methods of the shape it calls
  (`func (t *T) Name(args A, reply *R) error`), Expo module `component*` functions, C# patterns (`GetEnumerator`,
  `GetAwaiter`, `Deconstruct`, `Add`, `Dispose`, `ToString`, an async method builder's members), Unity messages
  (`Awake`, `Update`, `OnValidate` …) of a class that derives from Unity's, and the methods of a class an
  `AndroidJavaProxy` hands to Java.
- **A Unity file calls it by its name**: a `UnityEvent` handler a scene or prefab names (`m_MethodName`), an
  animation event's function.
- **A Unity build starts it by its name**: a static method a script runs with `-executeMethod`, or a script, a config or
  a doc names in full (`Tools.Build.Run`); see `dead-export`.
- **A name the frontend could not resolve may be it**: a Kotlin call on a value whose type comes from a library off the
  classpath, a TypeScript read off a value of type `any` (`error.toError` in a `catch`), or a name Go code calls by its
  text — one a template uses (`{{ .Title }}` in a string, in a file the code embeds with `//go:embed` or names, as
  `ParseFiles("web/list.html")` does) or `MethodByName("Title")`. Any member of that name in the same language is left
  alone.
- **A file that does not parse has its name in it**: what that file calls is not known until it does.
- **Tests of another Go package call it** (`outbox.Wait(ctx)` in the tests of the server): a method is declared in the
  package of its type, and what a `_test.go` file declares only the tests of that package see, so it has no other place.
  One only the tests of its own package call is reported: it goes into a `_test.go` file there.
- **It is public in a library**: the library's users call it (and, in C#, override its `protected` members). Libraries are the ones `rules.dead-export.mode` finds.
- **It is public in a class an entry declares**: a class in an entry file (`rules.dead-export.entry`, a manifest's
  `main`, a script a package.json runs) or one an entry annotation or decorator starts (`@Controller`, `@Resolver`,
  `@AndroidEntryPoint`, `rules.dead-export.annotations`) is called from outside the code — a host that loads the
  file, a framework that finds the class — so its public members are its API. Its private members can still be dead.

## Why

A class that stays alive keeps every method in it compiling, read and migrated, though nothing calls some of them. A
method only its tests call is the same, with the tests as extra weight: it suggests a way of using the class that the
code has moved away from.

## The message

```text
warning[dead-member]: 2 members of Store are never called: compact, dump
  --> src/cache/store.ts:12:3
   = help: delete them
   = help: if a framework calls a member by its name, mark it with the framework's annotation or implement the interface it calls
   = key: dead-member:src/cache/store.ts#Store
```

A member only tests call adds a note naming the tests: `peek is used only by tests: backlog.test.ts`. The key is the
class; the metric is the number of dead members.

## How to fix

- Delete it, and the tests that test only it.
- Called only by tests: test the public path that should call it, or delete it with its tests.
- When a framework calls it by its name, mark it with the framework's annotation, or implement the interface the
  framework calls it through, so the code says why it is there.

The rule shares `rules.dead-export` (`mode`, `entry`, `annotations`, `baseTypes`): they decide which classes are alive
and which projects are libraries.
