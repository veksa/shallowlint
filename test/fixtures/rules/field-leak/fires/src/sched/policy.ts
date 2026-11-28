import { RunQueue } from '../queue/ring';

export function drain(queue: RunQueue): number {
  const count = queue.items.length;
  queue.items = [];
  return count;
}
