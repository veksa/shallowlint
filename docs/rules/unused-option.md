# `unused-option`

An optional parameter that no call passes: the function offers a choice nobody makes.

One finding for each function, listing its parameters.

## What counts

- **An optional parameter**: one with `?` or a default value, of a function, a variable that holds a function, a
  namespace's function or a class's method. Destructured and rest parameters are not read.
- **Reported**: a parameter that stands after the last argument of every call, when the function is called at least
  once outside tests and itself. Passing `undefined` by hand counts as passing it.
- Left alone:
  - a parameter a test passes: it is how a test puts in a clock, a fake or a smaller limit;
  - a function with any use that is not a plain call — handed on as a value (`items.map(format)`), bound, called with
    a spread: what it is given is not known;
  - a method that implements or overrides another type's, is abstract or has a decorator, and a method whose name is
    read off `any` or written as a string;
  - a function whose name is written in a file that does not parse;
  - a function variable with a type of its own (`const format: Formatter = …`): the type sets the parameters;
  - platform variants of one module (`media.ts`, `media.native.ts`): they share one signature;
  - what a library or an entry file exports, and code that is dead as a whole, which `dead-export` reports.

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

The key is the function's file and name; the metric is the number of parameters.

## How to fix

- Delete the parameter. Its default becomes a constant, or the branch it chose goes away.
- Check the calls first when the parameter is a cancel signal, a transaction or a limit: a call that should have passed
  it and did not is a bug.
