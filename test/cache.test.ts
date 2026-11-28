import { appendFileSync, cpSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterAll, describe, expect, it } from 'vitest';

import { discover } from '../src/discover/projects.js';
import { loadModel } from '../src/model/cache.js';
import { stradaBackend } from '../src/semantic/strada/index.js';

const scratch = mkdtempSync(path.join(tmpdir(), 'shallowlint-cache-'));
afterAll(() => rmSync(scratch, { recursive: true, force: true }));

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

  it('builds afresh when the cache is off', () => {
    expect(loadModel(discover(path.join(scratch, 'basic')), stradaBackend, { cache: false }).fromCache).toBe(false);
  });
});
