import { QueueFull } from '../errors/full';

export function waitFor(error: unknown): number {
  return error instanceof QueueFull ? (error.retryAfter ?? error.size) : 0;
}
