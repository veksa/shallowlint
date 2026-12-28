import { count, level, started } from '../state';

export function b() {
  return count() + level.get() + started;
}
