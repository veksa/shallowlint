import { RunQueue } from './ring';

export function poke(queue: RunQueue): void {
  queue.label = 'test';
}
