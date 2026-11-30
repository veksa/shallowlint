# `layers`

Code in a layer uses a layer above it.

## Configuration

The rule reports nothing until the config lists the layers, top first. A layer may use the layers below it, and
never one above it:

```json
{
  "rules": {
    "layers": {
      "order": [
        { "name": "ui", "paths": ["src/ui/", "src/screens/"] },
        { "name": "domain", "paths": ["src/domain/"] },
        { "name": "data", "paths": ["src/data/", "src/api/"] }
      ],
      "allow": ["data -> domain"],
      "ignoreTypeImports": false
    }
  }
}
```

- `order`: the layers, top first. `paths` are globs, as in `exclude`. A file belongs to the first layer whose globs
  match it. Files in no layer are free: they may use any layer, and any layer may use them. All the files of one
  module (a Go or Kotlin package, a Swift target) must fall in one layer: an order that splits a module is a config
  error naming the module and two of its files.
- `allow`: uses the order forbids but the project accepts, written `"lower -> upper"` with layer names.
- `ignoreTypeImports`: when true, a use only as a type does not count, and neither does an import of types only.
  In TypeScript, reading a member of an interface or a type alias is a use only as a type, since both are erased.

## What counts

- Every use of an item from a higher layer counts, whether or not an import line names it. Kotlin code of one
  package, and Swift code of one target, use each other with no import, and those uses are counted too.
- An import of a module from a higher layer counts even when nothing it brings in is used: importing it runs that
  module's code.
- There is one finding per pair of modules, with each place listed. A spot like `theme.accent` counts as one place.
- Tests, mocks and stories do not count.

## Why

Layers keep a change in one place: the screens can change without touching the rules of the domain, and storage
can be swapped without the domain noticing. One upward use is enough to tie a lower layer to the one above it. From
then on, a change to the screens can break the domain.

## The message

```text
error[layers]: src/domain/cart (layer domain) uses src/ui/screen (layer ui), a layer above it: 1 place
  --> src/domain/cart.ts:6:26
   = note: uses theme
   = note: at src/domain/cart.ts:6:26
   = help: move what src/domain/cart needs down into domain or below, or let src/domain/cart declare an interface that src/ui/screen implements; if domain may use ui, add "domain -> ui" to rules.layers.allow
   = key: layers:src/domain/cart->src/ui/screen
```

## How to fix

- Move what the lower layer needs down into it, or into a layer below it.
- Invert the dependency: let the lower layer declare an interface or take a callback, and let the upper layer pass
  its implementation in.
- If the use is how the project is meant to be built, write it in `allow`.
