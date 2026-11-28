import type { State } from '../state/types';

export function parse(counts: readonly number[]): State[] {
  const first = {} as State;
  first.count = counts[0] ?? 0;
  const states: State[] = counts.map((count) => ({ count }));
  for (const state of states) if (state.count < 0) state.count = 0;
  const raise = (): void => {
    first.count++;
  };
  raise();
  return [first, ...states];
}
