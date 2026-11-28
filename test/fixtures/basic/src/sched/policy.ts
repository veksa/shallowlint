import { Queue } from '@/queue';
import type { Item } from '@/queue';
import { describe } from '../report';

export function admit(queue: Queue, item: Item): void {
  queue.items.push(item);
  queue.items[0] = item;
  const { items } = queue;
  describe({ items });
}

export async function later(): Promise<void> {
  const report = await import('../report');
  report.describe({ items: new Queue().items });
}
