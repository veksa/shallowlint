import { counter, hooks, seen, LIMIT, Registry } from '../state';

export function b() {
  hooks.onTap?.();
  return counter + seen.length + LIMIT + (Registry.current ? 1 : 0);
}
