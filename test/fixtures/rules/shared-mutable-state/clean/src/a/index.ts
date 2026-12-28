import { bump, count, level, LIMIT, NAMES, Registry } from '../state';

export function a() {
  bump();
  level.set(count());
  return count() + LIMIT + NAMES.length + Registry.id;
}
