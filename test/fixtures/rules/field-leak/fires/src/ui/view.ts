import type { State } from '../state/types';

export function reset(state: State): void {
  state.count = 0;
}
