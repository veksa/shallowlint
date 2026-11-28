import { execFileSync } from 'node:child_process';
import { cpSync, mkdtempSync, readFileSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterEach, describe, expect, it } from 'vitest';

import { main } from '../src/cli/main.js';
import { compare, shrink } from '../src/ratchet/baseline.js';
import type { Finding } from '../src/rules/finding.js';

const fixture = fileURLToPath(new URL('./fixtures/rules/field-leak/fires', import.meta.url));
const folders: string[] = [];

afterEach(() => {
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true });
});

/** A copy of the fixture with two field leaks: `RunQueue.items` (3 places) and `State.count` (1). */
function copy(): string {
  const folder = mkdtempSync(path.join(tmpdir(), 'shallowlint-ratchet-'));
  folders.push(folder);
  cpSync(fixture, folder, { recursive: true });
  return folder;
}

function run(...argv: string[]): { code: number; out: string; err: string } {
  let out = '';
  let err = '';
  const code = main([...argv, '--no-cache'], { out: (text) => (out += text), err: (text) => (err += text) });
  return { code, out, err };
}

function git(folder: string, ...args: string[]): string {
  return execFileSync(
    'git',
    ['-c', 'user.name=test', '-c', 'user.email=test@example.com', '-c', 'commit.gpgsign=false', ...args],
    { cwd: folder, encoding: 'utf8' },
  );
}

const extraRead = "import type { RunQueue } from './queue/ring';\n\nexport const size = (queue: RunQueue): number => queue.items.length;\n";

describe('the baseline', () => {
  const finding = (key: string, metric: number): Finding => ({
    rule: 'field-leak',
    key,
    severity: 'error',
    message: key,
    file: 'a.ts',
    line: 1,
    column: 1,
    notes: [],
    metric,
  });

  it('tells new, worse, known, better and stale keys apart', () => {
    const baseline = new Map([
      ['known', 2],
      ['worse', 2],
      ['better', 5],
      ['gone', 1],
    ]);
    const { findings, stale } = compare(
      [finding('known', 2), finding('worse', 3), finding('better', 4), finding('fresh', 1)],
      baseline,
    );
    expect(findings.map((judged) => [judged.key, judged.status, judged.was])).toEqual([
      ['known', 'known', 2],
      ['worse', 'worse', 2],
      ['better', 'better', 5],
      ['fresh', 'new', null],
    ]);
    expect(stale).toEqual([{ key: 'gone', metric: 1 }]);
  });

  it('shrinks without adding or raising a key', () => {
    const baseline = new Map([
      ['known', 2],
      ['worse', 2],
      ['better', 5],
      ['gone', 1],
    ]);
    const shrunk = shrink(baseline, [finding('known', 2), finding('worse', 3), finding('better', 4), finding('fresh', 1)]);
    expect(Object.fromEntries(shrunk)).toEqual({ known: 2, worse: 2, better: 4 });
  });

  it('records the findings, then fails only on new and worse ones', () => {
    const folder = copy();
    expect(run(folder).code).toBe(1);

    expect(run(folder, '--update-baseline').code).toBe(0);
    const file = path.join(folder, '.shallowlint-baseline.json');
    expect(JSON.parse(readFileSync(file, 'utf8'))).toEqual({
      shallowlint: 1,
      findings: {
        'field-leak:src/queue/ring.ts#RunQueue.items': 3,
        'field-leak:src/state/types.ts#State.count': 1,
      },
    });

    const known = run(folder);
    expect(known.code).toBe(0);
    expect(known.out).toBe('2 findings no worse than the baseline (--all lists them)\n\nshallowlint: 2 errors (0 new), 0 warnings\n');
    expect(run(folder, '--all').out).toMatch(/^error\[field-leak\]: RunQueue\.items/);

    writeFileSync(path.join(folder, 'src/extra.ts'), extraRead);
    const worse = run(folder);
    expect(worse.code).toBe(1);
    expect(worse.out).toContain('= note: worse than the baseline: 3 → 4');
    expect(worse.out).toContain('shallowlint: 2 errors (0 new, 1 worse), 0 warnings');
    unlinkSync(path.join(folder, 'src/extra.ts'));

    writeFileSync(path.join(folder, 'src/ui/view.ts'), "import type { State } from '../state/types';\n\nexport const read = (state: State): number => state.count;\n");
    const stale = run(folder);
    expect(stale.code).toBe(0);
    expect(stale.out).toContain('1 baseline key no longer fires:\n  field-leak:src/state/types.ts#State.count');

    const shrunk = run(folder, '--shrink');
    expect(shrunk.code).toBe(0);
    expect(shrunk.err).toBe('shallowlint: baseline shrunk: 1 stale key dropped, 0 lowered\n');
    expect(Object.keys(JSON.parse(readFileSync(file, 'utf8')).findings)).toEqual(['field-leak:src/queue/ring.ts#RunQueue.items']);
  });

  it('refuses a broken baseline and clashing options', () => {
    const folder = copy();
    writeFileSync(path.join(folder, '.shallowlint-baseline.json'), '{"findings": {}}');
    expect(run(folder).code).toBe(2);
    expect(run(folder, '--update-baseline', '--shrink').code).toBe(2);
    expect(run(folder, '--base', 'HEAD', '--shrink').code).toBe(2);
    expect(run(folder, '--format', 'xml').code).toBe(2);
  });
});

describe('--base', () => {
  it('compares with the findings of a revision and leaves no worktree behind', () => {
    const folder = copy();
    git(folder, 'init', '--quiet');
    git(folder, 'add', '.');
    git(folder, 'commit', '--quiet', '-m', 'start');

    expect(run(folder, '--base', 'HEAD').code).toBe(0);

    writeFileSync(path.join(folder, 'src/extra.ts'), extraRead);
    const worse = run(folder, '--base', 'HEAD');
    expect(worse.code).toBe(1);
    expect(worse.out).toContain('worse than the baseline: 3 → 4');

    expect(git(folder, 'worktree', 'list').trim().split('\n')).toHaveLength(1);
    expect(run(folder, '--base', 'no-such-rev').err).toBe('no such revision: no-such-rev\n');
  });
});

describe('formats', () => {
  it('writes SARIF with baseline states and GitHub annotations for new findings only', () => {
    const folder = copy();
    run(folder, '--update-baseline');
    writeFileSync(path.join(folder, 'src/extra.ts'), extraRead);

    const sarif = JSON.parse(run(folder, '--format', 'sarif').out);
    const results = sarif.runs[0].results as { ruleId: string; baselineState: string; partialFingerprints: Record<string, string> }[];
    expect(results.map((result) => [result.partialFingerprints['shallowlintKey'], result.baselineState])).toEqual([
      ['field-leak:src/queue/ring.ts#RunQueue.items', 'updated'],
      ['field-leak:src/state/types.ts#State.count', 'unchanged'],
    ]);

    const github = run(folder, '--format', 'github').out.split('\n');
    expect(github[0]).toMatch(/^::error file=src\/queue\/ring\.ts,line=\d+,col=\d+,title=shallowlint field-leak::RunQueue\.items/);
    expect(github[1]).toBe('shallowlint: 2 errors (0 new, 1 worse), 0 warnings');

    const json = JSON.parse(run(folder, '--json').out);
    expect(json.baseline).toBe('.shallowlint-baseline.json');
    expect(json.findings.map((judged: { status: string }) => judged.status)).toEqual(['worse', 'known']);
  });
});
