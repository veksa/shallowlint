import { count, started } from '../state';

export function b() {
  return count() + started;
}
