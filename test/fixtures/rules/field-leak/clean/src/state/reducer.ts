import type { State } from './types';

export function increment(state: State): void {
  state.count++;
}
