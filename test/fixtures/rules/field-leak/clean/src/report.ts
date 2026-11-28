import type { Point } from './queue/ring';
import type { State } from './state/types';

export function show(point: Point, state: State): string {
  return `${point.x},${point.y} ${state.count}`;
}
