import { counter, hooks, seen, Registry } from '../state';

export function a() {
  hooks.onTap = () => {};
  seen.push('a');
  Registry.current = 'a';
  return counter;
}
