/**
 * Findings as text in the style of rustc: a headline, the place, then notes
 * and help. With a baseline only the new and worse findings are shown in full
 * (all of them with `all`), then the stale keys, then one summary line.
 */
import { changed, compare, type Comparison, type Judged } from '../ratchet/baseline.js';
import type { Finding } from '../rules/finding.js';

const MAX_STALE = 10;

function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? '' : 's'}`;
}

function block(finding: Judged, baselined: boolean): string {
  const lines = [`${finding.severity}[${finding.rule}]: ${finding.message}`, `  --> ${finding.file}:${finding.line}:${finding.column}`];
  for (const note of finding.notes) lines.push(`   = ${note.kind}: ${note.text}`);
  if (baselined) {
    if (finding.status === 'new') lines.push('   = note: new: not in the baseline');
    else if (finding.status === 'worse') lines.push(`   = note: worse than the baseline: ${finding.was} → ${finding.metric}`);
    else if (finding.status === 'better') lines.push(`   = note: better than the baseline: ${finding.was} → ${finding.metric}`);
  }
  lines.push(`   = key: ${finding.key}`);
  return lines.join('\n');
}

/** The last line, for badges: `shallowlint: 3 errors (1 new), 0 warnings`. */
export function summaryLine(comparison: Comparison, baselined: boolean): string {
  const { findings } = comparison;
  if (findings.length === 0) return 'shallowlint: clean';
  const errors = findings.filter((finding) => finding.severity === 'error').length;
  const warnings = findings.length - errors;
  if (!baselined) return `shallowlint: ${plural(errors, 'error')}, ${plural(warnings, 'warning')}`;
  const fresh = findings.filter((finding) => finding.severity === 'error' && finding.status === 'new').length;
  const worse = findings.filter((finding) => finding.severity === 'error' && finding.status === 'worse').length;
  return `shallowlint: ${plural(errors, 'error')} (${fresh} new${worse ? `, ${worse} worse` : ''}), ${plural(warnings, 'warning')}`;
}

export function formatComparison(comparison: Comparison, baselined: boolean, all = false): string {
  const shown = comparison.findings.filter((finding) => !baselined || all || changed(finding));
  const blocks = shown.map((finding) => block(finding, baselined));
  if (baselined) {
    const hidden = comparison.findings.length - shown.length;
    if (hidden > 0) blocks.push(`${plural(hidden, 'finding')} no worse than the baseline (--all lists them)`);
    if (comparison.stale.length > 0) {
      const count = comparison.stale.length;
      const lines = [`${plural(count, 'baseline key')} no longer ${count === 1 ? 'fires' : 'fire'}:`];
      for (const { key } of comparison.stale.slice(0, MAX_STALE)) lines.push(`  ${key}`);
      if (comparison.stale.length > MAX_STALE) lines.push(`  … and ${comparison.stale.length - MAX_STALE} more`);
      lines.push('   = help: run with --shrink to drop them from the baseline');
      blocks.push(lines.join('\n'));
    }
  }
  return `${[...blocks, summaryLine(comparison, baselined)].join('\n\n')}\n`;
}

/** Findings without a baseline. */
export function formatFindings(findings: readonly Finding[]): string {
  return formatComparison(compare(findings, null), false);
}
