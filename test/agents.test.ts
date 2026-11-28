import { execFileSync } from 'node:child_process';
import { cpSync, mkdtempSync, readFileSync, rmSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { afterEach, describe, expect, it } from 'vitest';

import { AGENTS_BLOCK } from '../src/agents/guide.js';
import { main } from '../src/cli/main.js';

const fixture = fileURLToPath(new URL('./fixtures/rules/field-leak/fires', import.meta.url));
const readme = fileURLToPath(new URL('../README.md', import.meta.url));
const folders: string[] = [];

afterEach(() => {
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true });
});

function temp(): string {
  const folder = mkdtempSync(path.join(tmpdir(), 'shallowlint-agents-'));
  folders.push(folder);
  return folder;
}

function run(argv: string[], input = ''): { code: number; out: string; err: string } {
  let out = '';
  let err = '';
  const code = main(argv, { out: (text) => (out += text), err: (text) => (err += text), input: () => input });
  return { code, out, err };
}

function git(folder: string, ...args: string[]): void {
  execFileSync('git', ['-c', 'user.name=test', '-c', 'user.email=test@example.com', '-c', 'commit.gpgsign=false', ...args], {
    cwd: folder,
  });
}

describe('guides', () => {
  it('prints the AGENTS.md block the README shows', () => {
    expect(run(['agents-md']).out).toBe(AGENTS_BLOCK);
    expect(readFileSync(readme, 'utf8')).toContain(`\`\`\`markdown\n${AGENTS_BLOCK}\`\`\``);
  });

  it('explains a rule from its docs page', () => {
    expect(run(['explain', 'field-leak']).out).toMatch(/^# `field-leak`/);
    const unknown = run(['explain', 'nope']);
    expect(unknown.code).toBe(2);
    expect(unknown.err).toBe('explain one rule: module-cycle, tangle, field-leak, shallow-module\n');
  });
});

describe('init --claude', () => {
  it('adds the hooks once and keeps the other settings', () => {
    const folder = temp();
    run(['init', folder]);
    expect(run(['init', folder]).code).toBe(2);
    const settings = path.join(folder, '.claude', 'settings.json');
    execFileSync('mkdir', ['-p', path.dirname(settings)]);
    writeFileSync(settings, JSON.stringify({ permissions: { allow: ['Bash(ls)'] }, hooks: { Stop: [{ hooks: [{ type: 'command', command: 'echo bye' }] }] } }));

    expect(run(['init', '--claude', folder]).out).toBe('shallowlint: added SessionStart and Stop hooks to .claude/settings.json\n');
    expect(run(['init', '--claude', folder]).out).toBe('shallowlint: the hooks are already in .claude/settings.json\n');
    const written = JSON.parse(readFileSync(settings, 'utf8'));
    expect(written.permissions).toEqual({ allow: ['Bash(ls)'] });
    expect(written.hooks.Stop.map((entry: { hooks: { command: string }[] }) => entry.hooks[0]?.command)).toEqual([
      'echo bye',
      'npx shallowlint hook stop',
    ]);
    expect(written.hooks.SessionStart[0].hooks[0].command).toBe('npx shallowlint hook session-start');
  });
});

describe('the agent gate', () => {
  it('blocks once on new findings and on a moved gate, and stays out of the way otherwise', () => {
    const folder = temp();
    cpSync(fixture, folder, { recursive: true });
    git(folder, 'init', '--quiet');
    git(folder, 'add', '.');
    git(folder, 'commit', '--quiet', '-m', 'start');
    // A change the person made before the session: not the agent's.
    writeFileSync(path.join(folder, 'src/before.ts'), "import type { RunQueue } from './queue/ring';\n\nexport const first = (queue: RunQueue): string | undefined => queue.items[0];\n");
    git(folder, 'add', 'src/before.ts');

    const input = JSON.stringify({ session_id: 'one', cwd: folder });
    expect(run(['hook', 'session-start'], input)).toEqual({ code: 0, out: '', err: '' });
    expect(run(['hook', 'stop'], input)).toEqual({ code: 0, out: '', err: '' });

    writeFileSync(path.join(folder, 'src/extra.ts'), "import type { RunQueue } from './queue/ring';\n\nexport const size = (queue: RunQueue): number => queue.items.length;\n");
    const blocked = run(['hook', 'stop'], input);
    expect(blocked.code).toBe(0);
    const output = JSON.parse(blocked.out);
    expect(output.decision).toBe('block');
    expect(output.reason).toContain('worse than the baseline: 4 → 5');
    expect(output.reason).toContain('Run `npx shallowlint`');

    expect(JSON.parse(run(['hook', 'stop'], input).out)).toEqual({
      systemMessage: 'shallowlint: 1 new or worse finding remains; not blocking again',
    });
    unlinkSync(path.join(folder, 'src/extra.ts'));
    expect(run(['hook', 'stop'], input).out).toBe('');

    writeFileSync(path.join(folder, 'shallowlint.config.json'), '{"heldInMind": 9}');
    expect(JSON.parse(run(['hook', 'stop'], input).out).reason).toMatch(/^shallowlint: this session changed the shallowlint config/);

    expect(run(['hook', 'stop'], JSON.stringify({ session_id: 'never-started', cwd: folder })).out).toBe('');
    expect(run(['hook', 'boot'], input).code).toBe(2);
  });
});
