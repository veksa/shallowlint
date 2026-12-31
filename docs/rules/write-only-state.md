# `write-only-state`

State the code keeps up to date and nothing reads: a field that is assigned, and whose every use is a write.

One finding for each type, listing its fields.

## What counts

- **A field that is the code's own state**:
  - a field of a class. A private one always; any other only in a class with behaviour that extends and implements
    nothing, has no decorator, and is not called from outside the code (declared in an entry file, exported by a
    library): a base class, a framework or a library's user may read the rest;
  - a field of an interface or a type alias that a reducer changes through an immer draft (`produce`,
    `createReducer`, a builder's `case`/`addCase`, `reducers` of `createSlice`): a store's state.
- **A write that reads nothing**: an assignment, `x.count += 1`, `x.count++` or `delete x.key` that is a statement of
  its own. A write whose value is used reads the field: `return this.nextId++`, `a = this.b = 1`, and any `??=`, `||=`
  and `&&=`, which look at the value to decide.
- **Reported**: a field with at least one write in the code and no other use there. A field only tests read is
  reported too, and the message says so.
- Left alone:
  - a field of any other interface or type: it may belong to a value built for someone else — a request's body, a
    browser's object with an `onopen`;
  - a field whose name is read off a value of type `any`, or written as a string where a property's name may stand
    (`state['theme']`, `pick(state, 'theme')`, a list of keys to keep, `{ dataIndex: 'total' }`), or anywhere in a file
    that does not parse;
  - a field read through another type of the same shape: a named type whose every field this type has too, or a type
    with no name — a parameter's (`(state: {theme: string}) => state.theme`), or one inside another type — that the code
    hands a value of this type to. Where nothing says whose value it is, as in a hook's selector
    (`useSelector((state: {theme: string}) => state.theme)`), any type with all those fields may be the one read;
  - a field changed in place (`this.items.push(x)`): the object may be someone else's as well;
  - a field with only a declaration or an initializer, and a field with a decorator.

## Per language

TypeScript only.

## Why

Every write is code to keep right, and a reader takes it as a sign that the value matters. Often it once did, or was
meant to: a `loading` flag no screen shows, an error code the person never sees. Then the missing read is the bug, and
the state hides it, since the half that is written looks finished.

## The message

```text
warning[write-only-state]: 2 fields of CartState are written, but nothing reads them: loading, errorCode
  --> src/cart/cart.state.ts:3:5
   = note: loading is written at src/cart/cart.reducer.ts:6:15 and 1 more place
   = note: errorCode is written at src/cart/cart.reducer.ts:13:15
   = help: show or use the value where it was meant to be, or delete the field with the code that writes it
   = key: write-only-state:src/cart/cart.state.ts#CartState
```

The key is the type's file and name; the metric is the number of fields.

## How to fix

- Ask first who was meant to read it. An error code nothing reads usually means an error nobody is told about: show it.
- Otherwise delete the field, the writes, and what only they needed: a reducer's case, a field of an action.
