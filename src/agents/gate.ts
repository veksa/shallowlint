/**
 * The agent gate, as Claude Code hooks. `session-start` records where the
 * session began: a snapshot of the working tree (`git stash create`, or HEAD
 * when it is clean) and a hash of the gate itself — the config and the
 * baseline. `stop` checks the tree against that snapshot and blocks the agent
 * while there are new or worse findings, or when the session moved the gate:
 * only a person changes the config or the baseline. The same set of findings
 * blocks once; after that the hook only tells, so a gate that cannot be
 * satisfied does not loop forever.
 */
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

import { failing, type Ratchet } from '../ratchet/index.js';
import { formatComparison } from '../report/text.js';
import { AGENTS_BLOCK } from './guide.js';

/** What Claude Code passes to a hook on stdin; only these keys are used. */
export interface HookInput {
  readonly session_id?: string;
  readonly cwd?: string;
}

interface Session {
  /** The commit the session started from. */
  readonly start: string;
  /** Hash of the config and the baseline at the start. */
  readonly gate: string;
  /** Fingerprint of the findings the hook last blocked on. */
  readonly blocked: string | null;
}

/** What the hook prints on stdout: Claude Code's hook output. */
export type HookOutput = { decision: 'block'; reason: string } | { systemMessage: string } | null;

const MAX_REASON = 12_000;

function git(cwd: string, ...args: string[]): string | null {
  try {
    return execFileSync('git', args, { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim();
  } catch {
    return null;
  }
}

function sessionFile(root: string, input: HookInput): string | null {
  const common = git(root, 'rev-parse', '--git-common-dir');
  if (common === null) return null;
  const id = (input.session_id ?? 'default').replaceAll(/[^\w.-]/g, '_');
  return path.join(path.resolve(root, common), 'shallowlint', 'sessions', `${id}.json`);
}

function readSession(file: string): Session | null {
  try {
    return JSON.parse(readFileSync(file, 'utf8')) as Session;
  } catch {
    return null;
  }
}

function writeSession(file: string, session: Session): void {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, `${JSON.stringify(session)}\n`);
}

/** Hash of the gate: the effective config and the baseline file's bytes. */
export function gateHash(config: unknown, baselineFile: string): string {
  const baseline = existsSync(baselineFile) ? readFileSync(baselineFile, 'utf8') : '';
  return createHash('sha256').update(JSON.stringify(config)).update('\0').update(baseline).digest('hex');
}

/** `session-start`: remember the snapshot and the gate. Quiet; nothing to do outside a git repository. */
export function startSession(root: string, input: HookInput, gate: string): void {
  const file = sessionFile(root, input);
  if (file === null) return;
  const start = git(root, 'stash', 'create') || git(root, 'rev-parse', '--verify', '--quiet', 'HEAD');
  if (!start) return;
  writeSession(file, { start, gate, blocked: null });
}

/**
 * `stop`: `check(start)` compares the tree with the session's start. The agent is blocked on findings that are new or
 * worse since then, or on a moved gate.
 */
export function stopSession(
  root: string,
  input: HookInput,
  gate: string,
  check: (start: string) => Ratchet | number,
): HookOutput {
  const file = sessionFile(root, input);
  const session = file === null ? null : readSession(file);
  if (file === null || session === null) return null;

  const moved = session.gate !== gate;
  const result = moved ? null : check(session.start);
  if (typeof result === 'number') return { systemMessage: 'shallowlint: the check could not run, the gate is open' };
  const blocking = result === null ? [] : result.comparison.findings.filter(failing);
  if (!moved && blocking.length === 0) {
    if (session.blocked !== null) writeSession(file, { ...session, blocked: null });
    return null;
  }

  const fingerprint = createHash('sha256')
    .update(moved ? 'gate' : blocking.map((finding) => `${finding.key}=${finding.metric}`).toSorted().join('\n'))
    .digest('hex');
  if (session.blocked === fingerprint) {
    return {
      systemMessage: moved
        ? 'shallowlint: the config or the baseline changed in this session; not blocking again'
        : `shallowlint: ${blocking.length} new or worse ${blocking.length === 1 ? 'finding remains' : 'findings remain'}; not blocking again`,
    };
  }
  writeSession(file, { ...session, blocked: fingerprint });
  if (moved) {
    return {
      decision: 'block',
      reason:
        'shallowlint: this session changed the shallowlint config or .shallowlint-baseline.json. Only a person moves ' +
        'the gate: restore them and fix the findings instead, or ask the user to make that change.',
    };
  }
  const report = result === null ? '' : formatComparison(result.comparison, true);
  const reason = `shallowlint found structural findings that are new or worse since this session started:\n\n${report}\n${AGENTS_BLOCK}`;
  return { decision: 'block', reason: reason.length > MAX_REASON ? `${reason.slice(0, MAX_REASON)}\n…` : reason };
}
