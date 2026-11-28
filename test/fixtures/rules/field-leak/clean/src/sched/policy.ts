import type { Point, RunQueue } from '../queue/ring';
import type { State } from '../state/types';

export function describe(queue: RunQueue, point: Point, state: State): string {
  return `${queue.size} ${queue.label} ${point.x} ${point.y} ${state.count}`;
}
