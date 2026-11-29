import { bump, count, LIMIT, NAMES, Registry } from '../state';

export function a() {
  bump();
  return count() + LIMIT + NAMES.length + Registry.id;
}
