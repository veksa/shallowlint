/**
 * What the syntax layer learns about one source file without the type checker:
 * its imports, the items it declares and every position that may name an item
 * elsewhere. Positions are UTF-16 offsets into the file's text, the same unit
 * the TypeScript compiler uses, so the semantic layer can resolve them as-is.
 */

/** How a module is imported. `type` imports vanish at runtime; `dynamic` and `require` load lazily or conditionally. */
export type ImportKind = 'value' | 'type' | 'dynamic' | 'require' | 'side-effect';

export interface ImportFact {
  readonly specifier: string;
  readonly kind: ImportKind;
  /** `export … from`: the module re-exports what it imports. */
  readonly reexport: boolean;
  /** Local names bound by a value import, for telling later whether they are used only as types. */
  readonly names: readonly string[];
  /** Every local name the import binds, value or type: `Foo` in `import Foo from`, `B` in `import { A as B }`. */
  readonly bindings: readonly string[];
  readonly position: number;
}

/**
 * How a reference uses what it names:
 * `write` assigns it, `mutate` changes it in place (`q.items.push(x)`, `q.items[0] = x`),
 * `call` calls or constructs it, `type` names it in a type position.
 */
export type AccessKind = 'read' | 'write' | 'mutate' | 'call' | 'type';

export interface ReferenceFact {
  /**
   * For a `mutate` through a mutating method — `x.items.push(1)` — the position of the method name, so the model
   * can tell a built-in collection's `push` from a call to the repository's own method of that name.
   */
  readonly via: number | null;
  /**
   * A write or mutate whose receiver is a variable declared inside an enclosing function — `idea.trending = true`
   * on an object the function itself built or is building.
   */
  readonly onLocal: boolean;
  /** Written as a JSX element: `<Row />`, `<parts.Row />`. */
  readonly jsx: boolean;
  /** Only passed on — a call argument, an array element, an object value — not called or looked into. */
  readonly handedOver: boolean;
  /** Start of the identifier that names the target. */
  readonly position: number;
  readonly name: string;
  readonly access: AccessKind;
  /** Position of the innermost item the reference sits in, `null` at module level. */
  readonly from: number | null;
  /** Inside a function body: does not run when the module loads. */
  readonly inFunction: boolean;
  /** Inside a decorator's arguments (`@Inject(Foo)`, `@Type(() => Foo)`). */
  readonly inDecorator: boolean;
}

export type ItemKind =
  | 'function'
  | 'class'
  | 'interface'
  | 'type'
  | 'enum'
  | 'enum-member'
  | 'variable'
  | 'field'
  | 'method'
  | 'accessor'
  | 'property'
  | 'default';

export type Visibility = 'public' | 'protected' | 'private' | '#private';

export interface ItemFact {
  /** Start of the item's name; for an anonymous default export, the start of `export`. */
  readonly position: number;
  readonly name: string;
  readonly kind: ItemKind;
  /** Position of the enclosing item (class, interface, object), `null` at top level. */
  readonly parent: number | null;
  readonly exported: boolean;
  readonly visibility: Visibility;
  readonly static: boolean;
  readonly readonly: boolean;
  /** Names of the decorators on the item (`Column`, `Injectable`). */
  readonly decorators: readonly string[];
  /**
   * A forwarder — a function or method whose body only calls one other function with its own parameters
   * (`find(id) { return this.repository.find(id); }`) — holds the position of the callee's name.
   */
  readonly forward: number | null;
  /** A class whose constructor runs statements of its own, beyond parameter properties, `super(...)` and `this.x = value`. */
  readonly constructorLogic: boolean;
  /** A `const` holding a value fixed when written: `32_000`, `/^a+$/`, `['js', 'native'] as const`, `new Set(['md'])`. */
  readonly constant: boolean;
  /** The name of the class a class extends, `null` for none or an expression. */
  readonly extends: string | null;
}

export interface FileFacts {
  readonly imports: readonly ImportFact[];
  readonly items: readonly ItemFact[];
  readonly references: readonly ReferenceFact[];
  /** Offsets where each line starts, for turning positions into line and column. */
  readonly lineStarts: readonly number[];
  /** Local names exported without a source: `X` in `export { X }`, a value use of an imported `X`. */
  readonly localExports: readonly string[];
  /** A leading comment says the file is generated (`@generated`, `DO NOT EDIT`). */
  readonly generatedHeader: boolean;
  readonly parseErrors: readonly string[];
}

/** 1-based line and column of `position`. */
export function locate(lineStarts: readonly number[], position: number): { line: number; column: number } {
  let low = 0;
  let high = lineStarts.length - 1;
  while (low < high) {
    const middle = (low + high + 1) >> 1;
    if ((lineStarts[middle] ?? 0) <= position) low = middle;
    else high = middle - 1;
  }
  return { line: low + 1, column: position - (lineStarts[low] ?? 0) + 1 };
}
