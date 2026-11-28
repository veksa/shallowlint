/**
 * The ratchet: `.shallowlint-baseline.json` records the findings a repository
 * already has, each with its metric. A check fails only on a finding that is
 * new or worse than its record; one that no longer fires is stale. The file is
 * sorted and stable, so it diffs well in review.
 */
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

import type { Finding } from '../rules/finding.js';

export const BASELINE_FILE = '.shallowlint-baseline.json';
const FORMAT = 1;

/** Finding key → metric. */
export type Baseline = ReadonlyMap<string, number>;

/** A baseline that cannot be read, a revision that cannot be checked out, options that clash. */
export class RatchetError extends Error {}

/**
 * - `new`: not in the baseline;
 * - `worse`: in it with a smaller metric;
 * - `known`: in it, as bad as recorded;
 * - `better`: in it, but better than recorded (`--shrink` lowers the record).
 */
export type Status = 'new' | 'worse' | 'known' | 'better';

export interface Judged extends Finding {
  readonly status: Status;
  /** The metric the baseline holds for this key, `null` when it holds none. */
  readonly was: number | null;
}

export interface Comparison {
  readonly findings: readonly Judged[];
  /** Keys of the baseline that no longer fire. */
  readonly stale: readonly { readonly key: string; readonly metric: number }[];
}

function readBaseline(file: string): Baseline | null {
  if (!existsSync(file)) return null;
  let data: unknown;
  try {
    data = JSON.parse(readFileSync(file, 'utf8'));
  } catch (error) {
    throw new RatchetError(`${file}: ${(error as Error).message}`);
  }
  const record = data as { shallowlint?: unknown; findings?: unknown };
  if (typeof data !== 'object' || data === null || record.shallowlint !== FORMAT) {
    throw new RatchetError(`${file}: not a shallowlint baseline (expected "shallowlint": ${FORMAT})`);
  }
  const findings = record.findings;
  if (typeof findings !== 'object' || findings === null || Array.isArray(findings)) {
    throw new RatchetError(`${file}: "findings" must be an object of key → metric`);
  }
  const baseline = new Map<string, number>();
  for (const [key, metric] of Object.entries(findings)) {
    if (typeof metric !== 'number' || !Number.isFinite(metric)) throw new RatchetError(`${file}: "${key}" needs a number`);
    baseline.set(key, metric);
  }
  return baseline;
}

/** The baseline of a set of findings; two findings under one key keep the worse metric. */
export function baselineOf(findings: readonly Finding[]): Map<string, number> {
  const baseline = new Map<string, number>();
  for (const finding of findings) baseline.set(finding.key, Math.max(baseline.get(finding.key) ?? -Infinity, finding.metric));
  return baseline;
}

export function compare(findings: readonly Finding[], baseline: Baseline | null): Comparison {
  const judged = findings.map((finding): Judged => {
    const was = baseline?.get(finding.key);
    if (was === undefined) return { ...finding, status: 'new', was: null };
    const status = finding.metric > was ? 'worse' : finding.metric < was ? 'better' : 'known';
    return { ...finding, status, was };
  });
  const firing = new Set(findings.map((finding) => finding.key));
  const stale = [...(baseline ?? [])]
    .filter(([key]) => !firing.has(key))
    .map(([key, metric]) => ({ key, metric }))
    .toSorted((a, b) => a.key.localeCompare(b.key));
  return { findings: judged, stale };
}

/** A finding the baseline does not cover: new, or worse than recorded. */
export function changed(finding: Judged): boolean {
  return finding.status === 'new' || finding.status === 'worse';
}

/** A finding the check fails on: an error the baseline does not cover. */
export function failing(finding: Judged): boolean {
  return finding.severity === 'error' && changed(finding);
}

/**
 * `--shrink`: drop stale keys and lower the metrics that got better. It never adds a key or raises one, so it is safe
 * to run unattended: only a person, with `--update-baseline`, lets a finding in.
 */
export function shrink(baseline: Baseline, findings: readonly Finding[]): Map<string, number> {
  const current = baselineOf(findings);
  const shrunk = new Map<string, number>();
  for (const [key, metric] of baseline) {
    const now = current.get(key);
    if (now !== undefined) shrunk.set(key, Math.min(metric, now));
  }
  return shrunk;
}

function writeBaseline(file: string, baseline: Baseline): void {
  const findings = Object.fromEntries([...baseline].toSorted(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)));
  writeFileSync(file, `${JSON.stringify({ shallowlint: FORMAT, findings }, null, 2)}\n`);
}

/**
 * The baseline in `file` after `action`: `check` reads it (`null` when there is none), `update` records `findings`,
 * `shrink` drops what no longer fires. `notice` tells what happened to the file.
 */
export function useBaseline(
  file: string,
  action: 'check' | 'update' | 'shrink',
  findings: readonly Finding[],
): { readonly baseline: Baseline | null; readonly notice: string | null } {
  const shown = path.relative(process.cwd(), file) || file;
  if (action === 'update') {
    const recorded = baselineOf(findings);
    writeBaseline(file, recorded);
    return { baseline: recorded, notice: `recorded ${recorded.size} ${recorded.size === 1 ? 'key' : 'keys'} in ${shown}` };
  }
  const baseline = readBaseline(file);
  if (action === 'check') return { baseline, notice: null };
  if (!baseline) throw new RatchetError(`no baseline to shrink at ${shown}: record one with --update-baseline`);
  const shrunk = shrink(baseline, findings);
  const dropped = baseline.size - shrunk.size;
  const lowered = [...shrunk].filter(([key, metric]) => metric < (baseline.get(key) ?? metric)).length;
  if (dropped > 0 || lowered > 0) writeBaseline(file, shrunk);
  return { baseline: shrunk, notice: `baseline shrunk: ${dropped} stale ${dropped === 1 ? 'key' : 'keys'} dropped, ${lowered} lowered` };
}
