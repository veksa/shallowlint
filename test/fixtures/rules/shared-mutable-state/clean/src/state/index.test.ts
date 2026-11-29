import { NAMES, started } from '.';

// A test may reset what it likes.
export function reset() {
  (NAMES as string[]).length = 0;
  return started;
}
