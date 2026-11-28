/**
 * The model the rules read: modules, the items they declare, who refers to
 * which item and how, and the imports between modules. It is plain data —
 * serializable, cacheable and free of compiler objects.
 */
import type { Platform, Preset } from '../discover/projects.js';
import type { DeclKey } from '../semantic/backend.js';
import type { AccessKind, ImportKind, ItemKind, Visibility } from '../syntax/facts.js';

/**
 * A module is a folder or a file without its extension and platform suffix:
 * `src/queue` holds `src/queue/index.ts`, `src/queue/ring` holds
 * `ring.ts`, `ring.ios.ts` and `ring.android.ts`. Its parent is the folder
 * above, up to the project's folder.
 */
export interface Module {
  readonly id: string;
  readonly parent: string | null;
  readonly files: readonly string[];
  /** Config of the project the module belongs to. */
  readonly project: string;
}

export interface Item {
  readonly key: DeclKey;
  readonly name: string;
  readonly kind: ItemKind;
  readonly module: string;
  readonly file: string;
  readonly line: number;
  readonly column: number;
  /** The enclosing item: a field's class, a member's interface. */
  readonly parent: DeclKey | null;
  readonly exported: boolean;
  readonly visibility: Visibility;
  readonly static: boolean;
  readonly readonly: boolean;
  readonly decorators: readonly string[];
  /** For a forwarder, the item it calls on with its own parameters. */
  readonly forwardsTo: DeclKey | null;
  /** A class whose constructor runs statements beyond parameter properties, `super(...)` and `this.x = value`. */
  readonly constructorLogic: boolean;
  /** A `const` holding a value fixed when written: a number, a pattern, a list or set of literals. */
  readonly constant: boolean;
  /** The name of the class a class extends, `null` for none or an expression. */
  readonly extends: string | null;
}

export interface Reference {
  readonly target: DeclKey;
  /** The item the reference is written in, `null` at module level. */
  readonly from: DeclKey | null;
  readonly module: string;
  readonly file: string;
  readonly line: number;
  readonly column: number;
  readonly access: AccessKind;
  readonly inFunction: boolean;
  readonly inDecorator: boolean;
  /** A write or mutate through a variable declared in the enclosing function: building an object, not reaching into one. */
  readonly onLocal: boolean;
  /** Written as a JSX element: `<Row />`. */
  readonly jsx: boolean;
  /** Only passed on — a call argument, an array element, an object value — not called or looked into. */
  readonly handedOver: boolean;
  /** The platforms on which this reference resolves to `target`; `[null]` off React Native. */
  readonly platforms: readonly Platform[];
}

export interface ImportEdge {
  readonly from: string;
  /** A module id, or `package:<name>` for a package outside the repository. */
  readonly to: string;
  readonly kind: ImportKind;
  readonly reexport: boolean;
  readonly specifier: string;
  readonly file: string;
  readonly line: number;
  readonly platforms: readonly Platform[];
}

export interface ProjectSummary {
  readonly config: string;
  readonly dir: string;
  readonly package: string | null;
  readonly presets: readonly Preset[];
  readonly platforms: readonly Platform[];
  readonly files: number;
}

export interface Model {
  readonly version: string;
  readonly backend: string;
  readonly root: string;
  readonly projects: readonly ProjectSummary[];
  readonly modules: readonly Module[];
  readonly items: readonly Item[];
  readonly references: readonly Reference[];
  readonly imports: readonly ImportEdge[];
  /** Files left out as generated, with the reason. */
  readonly generated: Readonly<Record<string, string>>;
  /** Imports no platform could resolve, as `file: specifier`. */
  readonly unresolvedImports: readonly string[];
  readonly diagnostics: readonly string[];
}
