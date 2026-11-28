import { QueueFull } from '../errors/full';

export function explain(error: unknown): string {
  return error instanceof QueueFull ? `${error.size} queued, retry in ${error.retryAfter ?? 0}` : 'unknown';
}

import { ProtocolError } from '../errors/protocol';
import type { Connection } from '../cache/connection';

export function describe(error: unknown): string {
  return error instanceof ProtocolError ? `${error.code}: ${error.description}` : '';
}

export function follow(connection: Connection): void {
  connection.connect$.subscribe(() => undefined);
}
