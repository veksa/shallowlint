import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { main } from '../src/cli/main.js';

function run(...argv: string[]): { code: number; out: string; err: string } {
  let out = '';
  let err = '';
  const code = main(argv, { out: (text) => (out += text), err: (text) => (err += text) });
  return { code, out, err };
}

const fixture = (name: string): string => fileURLToPath(new URL(`./fixtures/${name}`, import.meta.url));

describe('the command line', () => {
  it('prints the module tree and totals', () => {
    const { code, out } = run('model', fixture('native'), '--no-cache');
    expect(code).toBe(0);
    const body = out.split('\n').slice(1).join('\n');
    expect(body).toMatchInlineSnapshot(`
      "
      tsconfig.json  native  (react-native, ios, android)
        .
          src
            app  1 items · 2 refs · 1 imports
            ring  2 items · 0 refs · 0 imports

      1 projects · 4 modules · 3 items · 2 references · 1 imports
      "
    `);
  });

  it('prints the model as JSON', () => {
    const { code, out } = run('model', fixture('native'), '--json', '--no-cache');
    expect(code).toBe(0);
    expect(JSON.parse(out).projects[0].platforms).toEqual(['ios', 'android']);
  });

  it('fails on an unknown folder or command and on a folder without projects', () => {
    expect(run('lint').code).toBe(2);
    expect(run('model', fixture('native/src')).code).toBe(2);
    expect(run('--version').out).toMatch(/^\d+\.\d+\.\d+\n$/);
  });
});
