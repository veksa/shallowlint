import { appendFileSync, cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterAll, describe, expect, it } from 'vitest';

import { discover } from '../src/discover/projects.js';
import { buildModel } from '../src/model/build.js';
import { loadModel } from '../src/model/cache.js';
import type { Model } from '../src/model/types.js';
import { stradaBackend } from '../src/semantic/strada/index.js';

const scratch = mkdtempSync(path.join(tmpdir(), 'shallowlint-cache-'));
afterAll(() => rmSync(scratch, { recursive: true, force: true }));

/** The order of rows is not part of the model's meaning. */
function canon(model: Model): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(model).map(([key, value]) => [key, Array.isArray(value) ? value.map((row) => JSON.stringify(row)).toSorted() : value]),
  );
}

describe('the model cache', () => {
  it('serves an unchanged repository from the cache and rebuilds after an edit', () => {
    const root = path.join(scratch, 'basic');
    cpSync(fileURLToPath(new URL('./fixtures/basic', import.meta.url)), root, { recursive: true });
    mkdirSync(path.join(root, 'node_modules'));
    const load = () => loadModel(discover(root), stradaBackend, { cache: true });

    const first = load();
    expect(first.fromCache).toBe(false);
    const second = load();
    expect(second.fromCache).toBe(true);
    expect(second.model).toEqual(first.model);

    appendFileSync(path.join(root, 'src/report.ts'), '\nexport const extra = 1;\n');
    const third = load();
    expect(third.fromCache).toBe(false);
    expect(third.model.items.some((item) => item.name === 'extra')).toBe(true);
  });

  it('asks the compiler only about what an edit can reach, and builds what a fresh build would', () => {
    const root = path.join(scratch, 'incremental');
    cpSync(fileURLToPath(new URL('./fixtures/basic', import.meta.url)), root, { recursive: true });
    mkdirSync(path.join(root, 'node_modules'));
    const file = (relative: string) => path.join(root, relative);
    const step = (edit: () => void) => {
      edit();
      const cached = loadModel(discover(root), stradaBackend, { cache: true });
      expect(canon(cached.model)).toEqual(canon(buildModel(root, { backend: stradaBackend })));
      return cached.resolved;
    };

    step(() => {});
    expect(step(() => {})).toBe(0);
    // `banner` is read by `report`, and `report` by `policy`; the queue does not see it.
    expect(step(() => appendFileSync(file('src/proto/banner.ts'), "export const prompt = '$';\n"))).toBe(3);

    const policy = readFileSync(file('src/sched/policy.ts'), 'utf8');
    step(() => writeFileSync(file('src/sched/policy.ts'), `import { rank } from './rank';\n${policy}\nexport const first = rank;\n`));
    // A new file that an unresolved import was waiting for: that import now resolves.
    const added = step(() => writeFileSync(file('src/sched/rank.ts'), 'export const rank = 1;\n'));
    expect(added).toBeLessThan(5);
    expect(step(() => unlinkSync(file('src/sched/rank.ts')))).toBeLessThan(5);

    // A script declares global names: every program has it, so all seven owned files are asked again.
    step(() => writeFileSync(file('src/env.ts'), 'declare const stage: string;\n'));
    expect(step(() => writeFileSync(file('src/env.ts'), 'declare const stage: number;\n'))).toBe(7);
  });

  it('builds afresh when the cache is off', () => {
    expect(loadModel(discover(path.join(scratch, 'basic')), stradaBackend, { cache: false }).fromCache).toBe(false);
  });
});
