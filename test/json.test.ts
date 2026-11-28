import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { buildModel } from '../src/model/build.js';
import { writeJson } from '../src/report/json.js';

const written = (value: unknown): string => {
  let text = '';
  writeJson(value, (piece) => (text += piece));
  return text;
};

describe('JSON in pieces', () => {
  it('writes what JSON.stringify writes', () => {
    const model = buildModel(fileURLToPath(new URL('./fixtures/basic', import.meta.url)));
    expect(written(model)).toBe(JSON.stringify(model, null, 2));
    for (const value of [
      {},
      [],
      [1, { a: [2] }],
      null,
      'text',
      { empty: [], gone: undefined, run: () => 1, nested: { list: [1, 'two'], deep: { x: null } }, rows: [{ a: 1 }, undefined, [3]] },
    ]) {
      expect(written(value)).toBe(JSON.stringify(value, null, 2));
    }
  });
});
