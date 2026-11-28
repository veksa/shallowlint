import { describe, expect, it } from 'vitest';

import { locate } from '../src/syntax/facts.js';
import { readFacts } from '../src/syntax/walk.js';

function refs(source: string, name: string, file = 'a.ts') {
  return readFacts(file, source)
    .references.filter((reference) => reference.name === name)
    .map((reference) => reference.access);
}

describe('imports', () => {
  it('tells value, type, side-effect, dynamic and require imports apart', () => {
    const facts = readFacts(
      'a.ts',
      [
        "import type { A } from './a';",
        "import { b, type C } from './b';",
        "import './polyfill';",
        "export * from './c';",
        "export type { D } from './d';",
        "export { e, f } from './e';",
        "const g = import('./g');",
        "const h = require('./h');",
        'const i = import(name);',
      ].join('\n'),
    );
    expect(facts.imports.map(({ specifier, kind, reexport }) => [specifier, kind, reexport])).toEqual([
      ['./a', 'type', false],
      ['./b', 'value', false],
      ['./polyfill', 'side-effect', false],
      ['./c', 'value', true],
      ['./d', 'type', true],
      ['./e', 'value', true],
      ['./g', 'dynamic', false],
      ['./h', 'require', false],
    ]);
    expect(facts.imports[1]?.names).toEqual(['b']);
  });
});

describe('items', () => {
  it('lists top-level items, class members and parameter properties', () => {
    const source = [
      '@Injectable()',
      'export class Queue {',
      '  #items: number[] = [];',
      '  private static count = 0;',
      '  constructor(private readonly store: Store, plain: number) {}',
      '  get size() { return 1; }',
      '  set size(value: number) {}',
      '  push(item: number): void;',
      '  push(item: number) {}',
      '}',
      'interface Store { read(): number; readonly head: number }',
      'type Shape = { width: number };',
      'enum Color { Red, Green }',
      'export const api = { get() {}, base: 1 };',
      'function helper() {}',
      'export { helper };',
    ].join('\n');
    const facts = readFacts('a.ts', source);
    const rows = facts.items.map((item) => [item.name, item.kind, item.exported, item.visibility]);
    expect(rows).toEqual([
      ['Queue', 'class', true, 'public'],
      ['#items', 'field', true, '#private'],
      ['count', 'field', true, 'private'],
      ['store', 'field', true, 'private'],
      ['size', 'accessor', true, 'public'],
      ['push', 'method', true, 'public'],
      ['Store', 'interface', false, 'public'],
      ['read', 'method', false, 'public'],
      ['head', 'field', false, 'public'],
      ['Shape', 'type', false, 'public'],
      ['width', 'field', false, 'public'],
      ['Color', 'enum', false, 'public'],
      ['Red', 'enum-member', false, 'public'],
      ['Green', 'enum-member', false, 'public'],
      ['api', 'variable', true, 'public'],
      ['get', 'method', true, 'public'],
      ['base', 'property', true, 'public'],
      ['helper', 'function', true, 'public'],
    ]);
    const queue = facts.items[0];
    expect(queue?.decorators).toEqual(['Injectable']);
    expect(facts.items.find((item) => item.name === 'store')?.readonly).toBe(true);
    expect(facts.items.find((item) => item.name === 'count')?.static).toBe(true);
    expect(facts.items.find((item) => item.name === '#items')?.parent).toBe(queue?.position);
  });

  it('keys an anonymous default export at the start of export', () => {
    const source = "// header\nexport default function () {}\n";
    const [item] = readFacts('a.ts', source).items;
    expect(item).toMatchObject({ name: 'default', kind: 'default', position: source.indexOf('export') });
  });
});

describe('references', () => {
  it('classifies reads, writes, mutations, calls and types', () => {
    const source = [
      'function run(q: Queue) {',
      '  q.items.push(1);',
      '  q.items[0] = 2;',
      '  q.items = [];',
      '  q.count++;',
      '  q.items!.length;',
      '  q.flush();',
      '  new Queue();',
      '  return q.items;',
      '}',
    ].join('\n');
    expect(refs(source, 'items')).toEqual(['mutate', 'mutate', 'write', 'read', 'read']);
    expect(refs(source, 'count')).toEqual(['write']);
    expect(refs(source, 'flush')).toEqual(['call']);
    expect(refs(source, 'Queue')).toEqual(['type', 'call']);
  });

  it('records destructured keys and shorthand values as reads', () => {
    const source = 'function run(q: Queue) { const { items, head: first } = q; return { items }; }';
    expect(refs(source, 'items')).toEqual(['read', 'read']);
    expect(refs(source, 'head')).toEqual(['read']);
    expect(refs(source, 'first')).toEqual([]);
  });

  it('marks references inside decorators and functions', () => {
    const source = [
      "import { Inject, Type } from 'di';",
      'export class Service {',
      '  constructor(@Inject(Token) private readonly token: string) {}',
      '  @Type(() => Item) item?: Item;',
      '}',
      'const atLoad = Token;',
    ].join('\n');
    const tokens = readFacts('a.ts', source).references.filter((reference) => reference.name === 'Token');
    expect(tokens.map(({ inDecorator, inFunction }) => [inDecorator, inFunction])).toEqual([
      [true, false],
      [false, false],
    ]);
    const items = readFacts('a.ts', source).references.filter((reference) => reference.name === 'Item');
    expect(items.map(({ access, inDecorator, inFunction }) => [access, inDecorator, inFunction])).toEqual([
      ['read', true, true],
      ['type', false, false],
    ]);
  });

  it('records JSX components but not intrinsic tags or attributes', () => {
    const source = 'const view = <View style={s}><Text.Bold value={1} /><div /></View>;';
    const names = readFacts('a.tsx', source).references.map((reference) => [reference.name, reference.access]);
    expect(names).toEqual([
      ['View', 'call'],
      ['s', 'read'],
      ['Text', 'call'],
      ['Bold', 'read'],
    ]);
  });

  it('marks writes through variables the enclosing function declares', () => {
    const source = [
      'export function f(given: S): void {',
      '  const made = {} as S;',
      '  made.a = 1;',
      '  for (const { item } of list) item.a = 2;',
      '  given.a = 3;',
      '  const run = () => { made.a++; };',
      '}',
      'const top = {} as S;',
      'top.a = 4;',
    ].join('\n');
    const local = readFacts('a.ts', source).references.filter((reference) => reference.name === 'a');
    expect(local.map((reference) => reference.onLocal)).toEqual([true, true, false, true, false]);
  });

  it('treats the draft of an immer recipe as a local', () => {
    const source = [
      'export const reducer = createReducer(initial).case(set, (state, { value }) => { state.a = value; });',
      'export const next = produce(base, (draft) => { draft.inner.deep.a = 1; });',
      'export const slice = createSlice({ name: "s", reducers: { put(state) { state.a = 2; }, drop: (state) => { state.a = 3; } } });',
      'export const handler = on(event, (message) => { message.a = 4; });',
      'export const hooks = { reducers: 1, run(state: S) { state.a = 5; } };',
    ].join('\n');
    const writes = readFacts('a.ts', source).references.filter((reference) => reference.name === 'a');
    expect(writes.map((reference) => reference.onLocal)).toEqual([true, true, true, true, false, false]);
  });

  it('treats a write through named members of a literal-built local as building it, not through an index', () => {
    const source = [
      'export function next(prev: C, id: string) {',
      '  const built: C = { ...prev, attributes: { ...prev.attributes } };',
      '  built.attributes.a = 1;',
      '  const copy = { ...prev.items };',
      '  copy[id].a = 2;',
      '  const found = prev.items[id];',
      '  found.inner.a = 3;',
      '}',
    ].join('\n');
    const writes = readFacts('a.ts', source).references.filter((reference) => reference.name === 'a');
    expect(writes.map((reference) => reference.onLocal)).toEqual([true, false, false]);
  });

  it('marks names that are only passed on', () => {
    const source = 'combine(a, b);\nconst list = [a, ...b];\nconst map = { a, key: b };\na();\nb.c;\nconst d = a;';
    const passed = readFacts('a.ts', source).references.filter((reference) => reference.name === 'a' || reference.name === 'b');
    expect(passed.map((reference) => `${reference.name}:${reference.handedOver}`)).toEqual([
      'a:true',
      'b:true',
      'a:true',
      'b:true',
      'a:true',
      'b:true',
      'a:false',
      'b:false',
      'a:false',
    ]);
  });

  it('attributes references to the innermost item', () => {
    const source = 'class A { m() { return b(); } }\nconst top = b();';
    const facts = readFacts('a.ts', source);
    const method = facts.items.find((item) => item.name === 'm');
    const top = facts.items.find((item) => item.name === 'top');
    expect(facts.references.filter((r) => r.name === 'b').map((r) => r.from)).toEqual([method?.position, top?.position]);
  });
});

describe('files', () => {
  it('spots generated headers', () => {
    expect(readFacts('a.ts', '// @generated by a tool\nexport const a = 1;').generatedHeader).toBe(true);
    expect(readFacts('a.ts', '/* DO NOT EDIT */\nexport const a = 1;').generatedHeader).toBe(true);
    expect(readFacts('a.ts', 'export const a = 1; // auto-generated later').generatedHeader).toBe(false);
  });

  it('turns positions into lines and columns', () => {
    const { lineStarts } = readFacts('a.ts', 'const a = 1;\nconst b = 2;\n');
    expect(locate(lineStarts, 0)).toEqual({ line: 1, column: 1 });
    expect(locate(lineStarts, 19)).toEqual({ line: 2, column: 7 });
  });
});

/** Each item's name with the name it forwards to, or `null`. */
function forwards(source: string) {
  return Object.fromEntries(
    readFacts('a.ts', source).items.map((item) => [item.name, item.forward === null ? null : source.slice(item.forward).match(/^\w+/)?.[0]]),
  );
}

describe('forwarders', () => {

  it('spots functions that only pass their own parameters on', () => {
    const source = [
      'export function find(id: string) { return repository.find(id); }',
      'export const load = async (...args: string[]) => await this.store.load(...args);',
      'export class Service {',
      '  get(id: string, all?: boolean) { return this.repository.get(all, id); }',
      '  list() { this.repository.list(); }',
      '  twice(id: string) { return this.repository.get(id, id); }',
      '  literal() { return this.repository.get(1); }',
      '  logic(id: string) { const a = id; return this.repository.get(a); }',
      '  computed(id: string) { return this.handlers[id](id); }',
      '}',
    ].join('\n');
    expect(forwards(source)).toEqual({
      find: 'find',
      load: 'load',
      Service: null,
      get: 'get',
      list: 'list',
      twice: null,
      literal: null,
      logic: null,
      computed: null,
    });
  });

  it('marks consts that hold values fixed when written', () => {
    const facts = readFacts(
      'a.ts',
      [
        'export const limit = 32_000;',
        'export const ttl = 30 * 24 * 60 * 60;',
        'export const pattern = /^[a-z]+$/;',
        "export const kinds = ['js', 'native'] as const;",
        "export const types = new Set(['md', 'txt']);",
        "export const prefix = `client`;",
        'export const now = Date.now();',
        'export let counter = 0;',
        'export const join = (a: string) => a;',
        'export const made = `${limit}`;',
        'export const size = length(160);',
        'export const gap = spacing * 3;',
        'export const pick = Platform.select({ ios: 1, android: 2 });',
        'export const alias = limit;',
        'export const box = createBox(load());',
        'export const keyOf = (id: string) => `key-${id}`;',
        'export const claimOf = (id: string) => `${keyOf(id)}-claim`;',
        'export const built = (id: string) => { return `key-${id}`; };',
        'export const wrap = (id: string) => format(id);',
        "export const waits = { [Kind.Header]: { timeout: 200, id: [Kind.Body] }, ['body']: { timeout: 0 } };",
        'export const member = Kind.Body;',
        'export const byKey = { [key()]: 1 };',
      ].join('\n'),
    );
    expect(facts.items.map((item) => [item.name, item.constant])).toEqual([
      ['limit', true],
      ['ttl', true],
      ['pattern', true],
      ['kinds', true],
      ['types', true],
      ['prefix', true],
      ['now', false],
      ['counter', false],
      ['join', false],
      ['made', false],
      ['size', true],
      ['gap', true],
      ['pick', true],
      ['alias', false],
      ['box', false],
      ['keyOf', true],
      ['claimOf', true],
      ['built', false],
      ['wrap', false],
      ['waits', true],
      ['member', false],
      ['byKey', false],
    ]);
  });

  it('tells constructors with logic from those that only set fields up', () => {
    const facts = readFacts(
      'a.ts',
      [
        'class A { constructor(private readonly b: B) {} }',
        "class C extends Error { constructor(readonly d: number) { super('d'); this.name = 'C'; } }",
        'class E { constructor() { this.f = load(); validate(this.f); } }',
        'class G {}',
      ].join('\n'),
    );
    expect(facts.items.filter((item) => item.kind === 'class').map((item) => item.constructorLogic)).toEqual([
      false,
      false,
      true,
      false,
    ]);
  });
});
