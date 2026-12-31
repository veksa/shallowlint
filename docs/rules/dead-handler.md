# `dead-handler`

A message is handled but never sent: reducers or effects wait for an action that no production code dispatches.

One finding for each such message factory, listing the handlers.

## What counts

- **A message factory**: a variable whose initializer is a call and whose type, as the type checker sees it, can be
  called and has a `type` or a `match` property — an action creator of typescript-fsa, Redux Toolkit's
  `createAction`, NgRx's `createAction` and libraries like them. At the top level of a file or exported from a
  namespace (`export namespace CartAction { export const add = create('ADD') }`).
- **Received** — a reference that handles the factory's messages:
  - the factory handed to a matcher of a library, a function declared outside the repository: `isType`, `isTypeOf`,
    `ofType`, `ofAction`, `isActionOf`, `case`, `cases`, `addCase`, `addMatcher`, `on`, `OnEvent`, `filterAction`,
    `matchAction`, the variants that start with `isTypeOf` or `ofType` (`isTypeOfAndGetPayload`), and the names in
    `rules.dead-handler.matchers`;
  - a call of its `match` (`add.match(action)`).
- **Sent** — any other reference: a call of the factory (`dispatch(add(item))`), or the factory handed on to anything
  that is not a library's matcher — a function of the repository (one that dispatches it on a timer or on a
  subscription), an object (`{ onReset: CartAction.clear }`), an array, a JSX attribute. Code that hands a factory on
  usually sends it later, so it counts as sending; without this the rule reports every action dispatched through a
  helper.
- Neither: a use only as a type, and a member read off the factory other than `match` (its `type`).
- **Reported**: a factory received at least once and sent nowhere. When only tests send it, the message says so.
- Names resolve through the type checker: two namespaces of one name in two packages (an app's and another app's
  copy of a store) are two sets of factories, and sending one does not send the other.
- A factory a test file declares is left alone, and references from tests never receive.
- A factory whose name is written in a file that does not parse is left alone: that file may send it.

## Per language

TypeScript and JavaScript only: the factory is told by its type, which only the TypeScript checker gives here.
Factories that come out of a destructuring (`export const { add } = slice.actions` of Redux Toolkit's `createSlice`)
are not read: the slice that declares one handles it, so `dead-export` tells the ones nobody sends. Enum variants, sealed classes and message classes of the other languages
are not read yet.

## Why

A handler nothing triggers is dead code that looks alive: it is kept in step with every change of the state shape,
its tests pass, and the feature it stands for does nothing. Often the dispatch was lost in a refactor — a screen that
used to send the action was rewritten — and the bug is that the feature no longer runs.

## The message

```text
warning[dead-handler]: CartAction.clear is handled in 1 place, but no code sends it
  --> src/cart/cart.action.ts:7:16
   = note: cartReducer handles it at src/cart/cart.reducer.ts:7:20, through case
   = help: dispatch it where the event happens, or delete it with the handlers that wait for it
   = key: dead-handler:src/cart/cart.action.ts#CartAction.clear
```

```text
warning[dead-handler]: CartAction.restore is handled in 1 place, but only tests send it
  --> src/cart/cart.action.ts:8:16
   = note: isRestore handles it at src/cart/cart.epic.ts:4:46, through isTypeOf
   = help: dispatch it where the event happens, or delete it with the handlers that wait for it
   = key: dead-handler:src/cart/cart.action.ts#CartAction.restore
```

The key is the factory's file and name; the metric is the number of handlers.

## How to fix

- If the event still happens, dispatch the action where it happens: the screen, the effect, the subscription.
- If it does not, delete the factory together with its reducer cases and effects, and their tests.
- A project's own matcher (a helper that wraps `ofType`) goes in `rules.dead-handler.matchers`, so that handing a
  factory to it counts as handling.
