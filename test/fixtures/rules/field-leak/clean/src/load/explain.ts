import { QueueFull } from '../errors/full';

export function explain(error: unknown): string {
  return error instanceof QueueFull ? `${error.size} queued, retry in ${error.retryAfter ?? 0}` : 'unknown';
}
