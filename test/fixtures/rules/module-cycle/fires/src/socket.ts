import { KINDS } from './kinds';

export const known = new Set(KINDS);

export function send(kind: string): string | null {
  return known.has(kind) ? kind : null;
}
