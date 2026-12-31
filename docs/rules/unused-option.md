# `unused-option`

Something a function lets its callers choose and none of them does: an optional parameter, an optional member of an
options object, an optional prop of a component that no call passes.

One finding for each function, and one for each type of options, listing what nobody passes.

## What counts

- **An optional parameter**: one with `?` or a default value, of a function, a variable that holds a function, a
  namespace's function, a class's method or its constructor. Rest parameters are not read.
- **An optional member of the object a function takes** (`open(path, {retries})`): one marked `?` in the parameter's
  type, written in place or declared in the same file — an interface, a type alias, what they extend or join with `&`.
  With no type, one the pattern gives a default (`{size = 'm'}`).
- **An optional prop**: a component is a function that takes one object, and an element `<Card title="Tea">` is a call
  that sets the props it names, `children` when it has any. The props' type is the parameter's, or the one in
  `FC<Props>`, `memo<Props>(…)`, `forwardRef<Ref, Props>(…)`. An element of `memo(CardBase)` is one of `CardBase`.
- **Reported**: a parameter that stands after the last argument of every call, a member or a prop that no call names,
  when the function is called at least once outside tests and itself. Passing `undefined` by hand counts as passing it.
- **A type several functions take** is judged by the calls of all of them: a member one of them is given is in use.
- Left alone:
  - what a test passes: it is how a test puts in a clock, a fake or a smaller limit;
  - a function with any use that is not a plain call — handed on as a value (`items.map(format)`, `component={Card}`),
    bound, called with a spread, extended: what it is given is not known;
  - the members of an object that is not written at every call (`open(path, settings)`, `{...defaults, retries: 2}`,
    `<Card {...props}>`), and of a type that something other than these functions uses;
  - a prop an element may be given unseen: in one marked `asChild`, or by its name in `cloneElement(child, {active})`;
  - a method that implements or overrides another type's, is abstract or has a decorator, and a method whose name is
    read off `any` or written as a string;
  - a function whose name is written in a file that does not parse;
  - a function variable with a type of its own (`const format: Formatter = …`): the type sets the parameters;
  - platform variants of one module (`media.ts`, `media.native.ts`): they share one signature;
  - what a library or an entry file exports, and code that is dead as a whole, which `dead-export` reports.
- Not seen: a type of options declared in another file, and the props of a class component.

## Per language

TypeScript only.

## Why

A parameter is part of the interface: everyone who reads the signature has to learn it, and the body has to work for
every value it may take. An option nobody uses costs both and gives nothing. It is also untested by definition: no
call has ever run the other branch.

## The message

```text
warning[unused-option]: shorten takes 2 optional parameters that no call passes: limit, ending
  --> src/text.ts:1:17
   = note: 2 calls, with at most 1 argument
   = help: delete the parameters and keep their defaults in the body
   = key: unused-option:src/text.ts#shorten
```

A type of options is named with the functions that take it:

```text
warning[unused-option]: ICardProps has an optional footer that no call of Card passes
  --> src/card.tsx:8:3
   = note: 2 calls
   = help: delete it and keep its default in the body
   = key: unused-option:src/card.tsx#ICardProps
```

The key is the file and the name of the function or the type; the metric is the number of parameters and members.

## How to fix

- Delete the parameter, the member or the prop. Its default becomes a constant, or the branch it chose goes away.
- Check the calls first when the parameter is a cancel signal, a transaction or a limit: a call that should have passed
  it and did not is a bug.
