/**
 * The ratchet in one call: what to compare the findings with — the baseline
 * file or a git revision — and what to do with the file: only read it, record
 * the findings (`update`) or drop what no longer fires (`shrink`).
 */
import path from 'node:path';

import type { Finding } from '../rules/finding.js';
import { findingsAt } from './base.js';
import { BASELINE_FILE, baselineOf, compare, failing, RatchetError, useBaseline, type Baseline, type Comparison } from './baseline.js';

export { BASELINE_FILE, failing, RatchetError } from './baseline.js';
export type { Comparison, Judged, Status } from './baseline.js';

export interface RatchetOptions {
  /** The folder that was checked. */
  readonly root: string;
  /** The repository root of the check: the baseline file sits here by default. */
  readonly workspaceRoot: string;
  /** Another baseline file. */
  readonly file?: string | undefined;
  /** A git revision to compare with instead of the file. */
  readonly base?: string | undefined;
  readonly action: 'check' | 'update' | 'shrink';
  /** What else the findings depend on (the config): part of the cache key of a revision's findings. */
  readonly settings: unknown;
  /** The findings of the same folder in another checkout. */
  readonly analyseAt: (folder: string) => readonly Finding[];
}

export interface Ratchet {
  readonly comparison: Comparison;
  /** There was something to compare with. */
  readonly baselined: boolean;
  /** What the findings were compared with, for JSON: the file relative to the root, or `rev:<rev>`. */
  readonly against: string | null;
  /** What happened to the file, for the person running it. */
  readonly notice: string | null;
  /** An error is new or worse. */
  readonly failed: boolean;
}

export function ratchet(findings: readonly Finding[], options: RatchetOptions): Ratchet {
  const { action, base } = options;
  if (base !== undefined && (action !== 'check' || options.file !== undefined)) {
    throw new RatchetError('--base compares with a revision: it does not read or write a baseline file');
  }
  const file = options.file === undefined ? path.join(options.workspaceRoot, BASELINE_FILE) : path.resolve(options.file);

  let baseline: Baseline | null;
  let notice: string | null = null;
  if (base !== undefined) {
    baseline = baselineOf(findingsAt(options.root, base, options.settings, options.analyseAt));
  } else {
    ({ baseline, notice } = useBaseline(file, action, findings));
  }

  const comparison = compare(findings, baseline);
  return {
    comparison,
    baselined: baseline !== null,
    against: base !== undefined ? `rev:${base}` : baseline !== null ? path.relative(options.workspaceRoot, file) : null,
    notice,
    failed: comparison.findings.some(failing),
  };
}
