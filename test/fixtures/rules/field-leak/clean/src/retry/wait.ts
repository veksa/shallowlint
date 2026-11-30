import { QueueFull } from '../errors/full';

export function waitFor(error: unknown): number {
  return error instanceof QueueFull ? (error.retryAfter ?? error.size) : 0;
}

import { ProtocolError } from '../errors/protocol';
import type { Connection } from '../cache/connection';

export function codeOf(error: unknown): number {
  return error instanceof ProtocolError ? error.code : 0;
}

export function watch(connection: Connection): void {
  connection.connect$.subscribe(() => undefined);
  connection.open();
}
