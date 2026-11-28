/**
 * Findings as GitHub workflow commands: an annotation on the line for each
 * finding — every one without a baseline, the new and worse ones with it.
 */
import { changed, type Comparison } from '../ratchet/baseline.js';
import { summaryLine } from './text.js';

/** Data of a workflow command: `%`, CR and LF are escaped. */
function escapeData(text: string): string {
  return text.replaceAll('%', '%25').replaceAll('\r', '%0D').replaceAll('\n', '%0A');
}

/** A property value: also `:` and `,`. */
function escapeProperty(text: string): string {
  return escapeData(text).replaceAll(':', '%3A').replaceAll(',', '%2C');
}

export function formatGithub(comparison: Comparison, baselined: boolean): string {
  const lines: string[] = [];
  for (const finding of comparison.findings) {
    if (baselined && !changed(finding)) continue;
    const command = finding.severity === 'error' ? 'error' : 'warning';
    const properties = [
      `file=${escapeProperty(finding.file)}`,
      `line=${finding.line}`,
      `col=${finding.column}`,
      `title=${escapeProperty(`shallowlint ${finding.rule}`)}`,
    ].join(',');
    const body = [finding.message, ...finding.notes.map((note) => `${note.kind}: ${note.text}`), `key: ${finding.key}`];
    lines.push(`::${command} ${properties}::${escapeData(body.join('\n'))}`);
  }
  lines.push(summaryLine(comparison, baselined));
  return `${lines.join('\n')}\n`;
}
