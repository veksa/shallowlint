/**
 * Large JSON written in pieces. The model of a big repository is hundreds of megabytes as text; built as one string,
 * then copied into the output buffer, it would cost that twice at the end of a run that already peaks.
 */

const CHUNK = 1 << 20;

/** A value one or two levels down, indented as it would be in place. */
function nested(inner: unknown, indent: string): string {
  return (JSON.stringify(inner, null, 2) ?? 'null').replaceAll('\n', `\n${indent}`);
}

/** `value` exactly as `JSON.stringify(value, null, 2)` would write it, passed to `write` about a megabyte at a time. */
export function writeJson(value: unknown, write: (text: string) => void): void {
  let pending = '';
  const push = (text: string): void => {
    pending += text;
    if (pending.length >= CHUNK) {
      write(pending);
      pending = '';
    }
  };

  const isPlain = typeof value === 'object' && value !== null && !Array.isArray(value) && !('toJSON' in value);
  if (!isPlain) {
    write(JSON.stringify(value, null, 2) ?? '');
    return;
  }
  // `JSON.stringify` leaves out keys whose value it cannot write.
  const entries = Object.entries(value).filter(
    ([, inner]) => inner !== undefined && typeof inner !== 'function' && typeof inner !== 'symbol',
  );
  if (entries.length === 0) {
    write('{}');
    return;
  }
  push('{');
  entries.forEach(([key, inner], index) => {
    push(`${index === 0 ? '' : ','}\n  ${JSON.stringify(key)}: `);
    if (Array.isArray(inner) && inner.length > 0) {
      push('[');
      inner.forEach((row: unknown, at) => push(`${at === 0 ? '' : ','}\n    ${nested(row, '    ')}`));
      push('\n  ]');
    } else {
      push(nested(inner, '  '));
    }
  });
  push('\n}');
  write(pending);
}
