import type { RunQueue } from './queue/ring';

export function show(queue: RunQueue): string {
  return queue.items.join(', ');
}
