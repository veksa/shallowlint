/**
 * Indexes over the model that several rules share: items by key and by
 * parent, the top-level item a member belongs to, the module tree, and the
 * references that count — those from real code, not tests.
 */
import { isTestFile } from '../model/build.js';
import type { Item, Model, Reference } from '../model/types.js';
import type { DeclKey } from '../semantic/backend.js';

/** Validator, ORM and schema decorators: a class carrying them describes stored or transferred data. */
const DATA_DECORATORS = new Set([
  'Entity',
  'ViewEntity',
  'Column',
  'PrimaryColumn',
  'PrimaryGeneratedColumn',
  'ObjectType',
  'InputType',
  'ArgsType',
  'InterfaceType',
  'Field',
  'Schema',
  'Prop',
  'ApiProperty',
  'ApiPropertyOptional',
  'Expose',
  'Exclude',
  'Type',
  'IsString',
  'IsNumber',
  'IsInt',
  'IsBoolean',
  'IsOptional',
  'IsEnum',
  'IsArray',
  'ValidateNested',
  'Table',
  'Model',
]);

export interface Facts {
  readonly items: ReadonlyMap<string, Item>;
  readonly children: ReadonlyMap<string, readonly Item[]>;
  /** References from code that is not a test, mock or story. */
  readonly references: readonly Reference[];
  /** References into each item, from code that is not a test. */
  readonly into: ReadonlyMap<string, readonly Reference[]>;
  /** The top-level item an item belongs to: itself for a top-level one. */
  readonly topOf: (key: string) => Item | undefined;
  /** The parent module of each module; `null` at a project root. */
  readonly parents: ReadonlyMap<string, string | null>;
  /** `inner` is `outer` or below it in the module tree. */
  readonly within: (inner: string, outer: string) => boolean;
  readonly isTest: (file: string) => boolean;
  /** A class or a type that only describes data: no behaviour to protect. */
  readonly isDataShape: (item: Item) => boolean;
}

export function buildFacts(model: Model): Facts {
  const items = new Map(model.items.map((item) => [item.key, item]));
  const children = new Map<string, Item[]>();
  for (const item of model.items) {
    if (item.parent === null) continue;
    const list = children.get(item.parent) ?? [];
    list.push(item);
    children.set(item.parent, list);
  }
  const tops = new Map<string, Item | undefined>();
  const topOf = (key: string): Item | undefined => {
    if (tops.has(key)) return tops.get(key);
    let item = items.get(key as DeclKey);
    for (let guard = 0; item && item.parent !== null && guard < 64; guard++) item = items.get(item.parent);
    tops.set(key, item);
    return item;
  };
  const parents = new Map(model.modules.map((module) => [module.id, module.parent]));
  const within = (inner: string, outer: string): boolean => {
    let current: string | null | undefined = inner;
    for (let guard = 0; current !== null && current !== undefined && guard < 256; guard++) {
      if (current === outer) return true;
      current = parents.get(current);
    }
    return false;
  };
  const tests = new Map<string, boolean>();
  const isTest = (file: string): boolean => {
    let value = tests.get(file);
    if (value === undefined) tests.set(file, (value = isTestFile(file)));
    return value;
  };
  const references = model.references.filter((reference) => !isTest(reference.file));
  const into = new Map<string, Reference[]>();
  for (const reference of references) {
    const list = into.get(reference.target) ?? [];
    list.push(reference);
    into.set(reference.target, list);
  }

  const shapes = new Map<string, boolean>();
  const isDataShape = (item: Item): boolean => {
    let value = shapes.get(item.key);
    if (value !== undefined) return value;
    const members = children.get(item.key) ?? [];
    if (item.kind === 'interface' || item.kind === 'type') {
      value = !members.some((member) => member.kind === 'method');
    } else if (item.kind === 'class') {
      const decorated =
        item.decorators.some((name) => DATA_DECORATORS.has(name)) ||
        members.some((member) => member.decorators.some((name) => DATA_DECORATORS.has(name)));
      const behaviour = members.some(
        (member) =>
          member.kind === 'method' ||
          member.kind === 'accessor' ||
          member.visibility === 'private' ||
          member.visibility === '#private',
      );
      value = decorated || (!behaviour && !item.constructorLogic);
    } else {
      value = false;
    }
    shapes.set(item.key, value);
    return value;
  };

  return { items, children, references, into, topOf, parents, within, isTest, isDataShape };
}
