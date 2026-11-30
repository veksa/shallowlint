import { RunQueue } from '../queue/ring';

export function drain(queue: RunQueue): number {
  const count = queue.items.length;
  queue.items = [];
  queue.push(0);
  return count;
}
