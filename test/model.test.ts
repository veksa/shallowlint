import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { discover } from '../src/discover/projects.js';
import { buildModel, isTestFile, moduleOf } from '../src/model/build.js';
import type { Model } from '../src/model/types.js';

const fixture = (name: string): string => fileURLToPath(new URL(`./fixtures/${name}`, import.meta.url));

/** References as `file:line access`, sorted, for readable expectations. */
function references(model: Model, target: string): string[] {
  const items = new Map(model.items.map((item) => [item.key, item]));
  return model.references
    .filter((reference) => items.get(reference.target)?.name === target)
    .map((reference) => `${reference.file}:${reference.line} ${reference.access}`)
    .toSorted();
}

function imports(model: Model): string[] {
  return model.imports.map((edge) => `${edge.from} -> ${edge.to} ${edge.kind}${edge.reexport ? ' reexport' : ''}`).toSorted();
}

describe('modules', () => {
  it('names a module by its path without extension, platform suffix or index', () => {
    expect(moduleOf('src/queue/index.ts')).toBe('src/queue');
    expect(moduleOf('src/queue/ring.ios.tsx')).toBe('src/queue/ring');
    expect(moduleOf('src/queue/ring.native.ts')).toBe('src/queue/ring');
    expect(moduleOf('index.ts')).toBe('');
    expect(moduleOf('src/a.mts')).toBe('src/a');
  });
});

describe('a single project', () => {
  const model = buildModel(fixture('basic'));

  it('follows path aliases, barrels and re-exports to the declaration', () => {
    expect(references(model, 'items')).toEqual([
      'src/queue/ring.ts:8 mutate',
      'src/sched/policy.ts:14 read',
      'src/sched/policy.ts:6 mutate',
      'src/sched/policy.ts:7 mutate',
      'src/sched/policy.ts:8 read',
    ]);
    expect(references(model, 'Queue')).toEqual(['src/sched/policy.ts:14 call', 'src/sched/policy.ts:5 type']);
  });

  it('records imports between modules with their kind', () => {
    expect(imports(model)).toEqual([
      'src/queue -> src/queue/item type reexport',
      'src/queue -> src/queue/ring value reexport',
      'src/queue/ring -> src/queue/item type',
      'src/report -> src/queue/item type',
      'src/sched/policy -> src/queue type',
      'src/sched/policy -> src/queue value',
      'src/sched/policy -> src/report dynamic',
      'src/sched/policy -> src/report value',
    ]);
  });

  it('leaves out generated files', () => {
    expect(model.generated).toEqual({
      'src/proto/banner.ts': 'linguist-generated',
      'src/schema.ts': 'generated header',
    });
    expect(model.items.some((item) => item.file === 'src/schema.ts')).toBe(false);
  });

  it('builds the module tree up to the project folder', () => {
    const parents = Object.fromEntries(model.modules.map((module) => [module.id, module.parent]));
    expect(parents).toEqual({
      '': null,
      src: '',
      'src/queue': 'src',
      'src/queue/item': 'src/queue',
      'src/queue/ring': 'src/queue',
      'src/report': 'src',
      'src/sched': 'src',
      'src/sched/policy': 'src/sched',
    });
  });

  it('keeps references to locals out', () => {
    const keys = new Set(model.items.map((item) => item.key));
    expect(model.references.every((reference) => keys.has(reference.target))).toBe(true);
    expect(model.unresolvedImports).toEqual([]);
    expect(model.diagnostics).toEqual([]);
  });
});

describe('a React Native project', () => {
  const model = buildModel(fixture('native'));

  it('resolves platform files once per platform and merges them into one module', () => {
    expect(model.projects[0]?.platforms).toEqual(['ios', 'android']);
    const ring = model.modules.find((module) => module.id === 'src/ring');
    expect(ring?.files).toEqual(['src/ring.android.ts', 'src/ring.ios.ts']);
    expect(model.references.map((reference) => [reference.target, reference.platforms])).toEqual([
      ['src/ring.ios.ts:16', ['ios']],
      ['src/ring.android.ts:16', ['android']],
    ]);
    expect(model.imports.map((edge) => [edge.to, edge.platforms])).toEqual([['src/ring', ['ios', 'android']]]);
  });
});

describe('a workspace with project references', () => {
  it('reads each package as its own project and skips the solution config', () => {
    const workspace = discover(fixture('workspace'));
    expect(
      workspace.projects.map((project) => [project.config, project.package?.name, [...project.presets], project.files]),
    ).toEqual([
      ['packages/app/tsconfig.json', '@example/app', ['nest'], ['packages/app/src/main.ts']],
      ['packages/core/tsconfig.json', '@example/core', [], ['packages/core/src/index.ts']],
    ]);
  });

  it('follows an import of a referenced project to its source, not its build output', () => {
    const model = buildModel(fixture('workspace'));
    expect(imports(model)).toEqual(['packages/app/src/main -> packages/core/src type']);
    expect(references(model, 'value')).toEqual(['packages/app/src/main.ts:4 read', 'packages/app/src/main.ts:4 write']);
  });
});

describe('a monorepo whose packages node_modules does not link', () => {
  it('follows an import of an own package, and a path inside it, to its sources', () => {
    const workspace = discover(fixture('monorepo'));
    expect([...workspace.packages]).toEqual([
      ['@demo/app', 'packages/app'],
      ['@demo/core', 'packages/core'],
    ]);
    const model = buildModel(fixture('monorepo'), { workspace });
    expect(imports(model)).toEqual([
      'packages/app/src/main -> packages/core/src value',
      'packages/app/src/main -> packages/core/src/money type',
      'packages/core/src -> packages/core/src/money value reexport',
    ]);
    expect(references(model, 'zero')).toEqual(['packages/app/src/main.ts:4 read']);
    expect(references(model, 'amount')).toEqual(['packages/app/src/main.ts:4 read', 'packages/app/src/main.ts:4 read']);
  });
});

describe('a project whose config takes in the whole repository', () => {
  it('builds its program from its own files and still sees the global names others declare', () => {
    const workspace = discover(fixture('wide-config'));
    expect(workspace.projects.map((project) => [project.config, project.files])).toEqual([
      ['apps/api/tsconfig.json', ['apps/api/src/main.ts']],
      ['tsconfig.json', ['src/env.ts']],
    ]);
    const model = buildModel(fixture('wide-config'), { workspace });
    expect(references(model, 'mode')).toEqual(['apps/api/src/main.ts:1 read']);
  });
});

describe('decorator metadata', () => {
  it('keeps type imports at runtime only in a file with decorators', () => {
    const model = buildModel(fixture('metadata'));
    expect(imports(model)).toEqual([
      'src -> src/area value reexport',
      'src -> src/shape type reexport',
      'src -> src/store value reexport',
      'src/area -> src type',
      'src/store -> src value',
    ]);
  });
});

describe('a folder with a web config and a native config', () => {
  it('reads the native files through their own config and skips a base config others extend', () => {
    const workspace = discover(fixture('split'));
    expect(workspace.projects.map((project) => [project.config, project.files])).toEqual([
      ['tsconfig.json', ['src/app.ts', 'src/store.ts']],
      ['tsconfig.native.json', ['src/store.native.ts']],
    ]);
    const model = buildModel(fixture('split'));
    expect(model.references.map((reference) => `${reference.target} ${reference.platforms.join(',')}`).toSorted()).toEqual([
      'src/store.native.ts:16 ios,android',
      'src/store.ts:16 web',
    ]);
  });
});

describe('test files', () => {
  it('knows tests, mocks, e2e, evals and stories by folder and suffix', () => {
    const tests = [
      'src/__tests__/a.ts',
      'src/__e2e__/app.ts',
      '_e2e/pages/login/src/login.page.ts',
      'src/billing/__testing__/world.ts',
      'src/__evals__/intent.ts',
      'test/a.ts',
      'src/a.test.ts',
      'src/a.db-test.ts',
      'src/a.e2e-spec.ts',
      'src/a.e2e.ts',
      'src/intent.eval.ts',
      'src/_helpers/fakeTables.testing.ts',
      'src/Button.stories.tsx',
    ];
    const code = ['src/release.latest.ts', 'src/contest.ts', 'src/testing.ts', 'src/evaluate.ts', 'src/inspect.ts', 'src/my_e2e/a.ts'];
    expect(tests.filter((file) => !isTestFile(file))).toEqual([]);
    expect(code.filter((file) => isTestFile(file))).toEqual([]);
  });
});
