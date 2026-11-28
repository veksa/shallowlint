/** Findings as text in the style of rustc: a headline, the place, then notes and help. */
import type { Finding } from '../rules/finding.js';

function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? '' : 's'}`;
}

export function formatFindings(findings: readonly Finding[]): string {
  const blocks = findings.map((finding) => {
    const lines = [`${finding.severity}[${finding.rule}]: ${finding.message}`, `  --> ${finding.file}:${finding.line}:${finding.column}`];
    for (const note of finding.notes) lines.push(`   = ${note.kind}: ${note.text}`);
    lines.push(`   = key: ${finding.key}`);
    return lines.join('\n');
  });
  const errors = findings.filter((finding) => finding.severity === 'error').length;
  const warnings = findings.length - errors;
  const summary =
    findings.length === 0 ? 'shallowlint: clean' : `shallowlint: ${plural(errors, 'error')}, ${plural(warnings, 'warning')}`;
  return `${[...blocks, summary].join('\n\n')}\n`;
}
